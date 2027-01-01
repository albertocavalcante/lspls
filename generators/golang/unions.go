// SPDX-License-Identifier: MIT
//
// Copyright 2026 Alberto Cavalcante. All rights reserved.
// Use of this source code is governed by a MIT-style license
// that can be found in the LICENSE file.

package golang

import (
	"bytes"
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/albertocavalcante/lspls/internal/shape"
	"github.com/albertocavalcante/lspls/model"
)

// unionRuntime is the generated code that picks the member of a union.
//
//go:embed unions.go.txt
var unionRuntime string

// unionMember is one Go type of a union. Several model types can share it.
type unionMember struct {
	goType string
	types  []*model.Type
}

// orTypeInfo holds information about a generated Or_* type.
type orTypeInfo struct {
	name    string // Type name (e.g., "Or_TextEdit_AnnotatedTextEdit")
	members []*unionMember
}

func (o *orTypeInfo) add(goType string, t *model.Type) {
	for _, m := range o.members {
		if m.goType == goType {
			m.types = append(m.types, t)
			return
		}
	}
	o.members = append(o.members, &unionMember{goType: goType, types: []*model.Type{t}})
}

func (o *orTypeInfo) goTypes() []string {
	names := make([]string, len(o.members))
	for i, m := range o.members {
		names[i] = m.goType
	}
	return names
}

// generateOrTypes generates all registered Or_* union types, their JSON
// methods and the code that matches JSON against their members.
func (g *Generator) generateOrTypes() string {
	keys := g.orTypes.keys()
	if len(keys) == 0 {
		return ""
	}

	var buf bytes.Buffer
	shapes := shape.NewBuilder(g.model, g.config.IncludeProposed)
	for _, name := range keys {
		g.generateOrType(&buf, shapes, g.orTypes.get(name))
	}

	// Rendering the members above registered every structure they reach.
	for _, name := range shapes.Objects() {
		fmt.Fprintf(&buf, "func lspShape%s(v any, missing *int) int {\n", exportName(name))
		fmt.Fprintf(&buf, "\treturn %s\n}\n\n", objectExpr(shapes.Object(name)))
	}
	buf.WriteString(unionRuntime)

	return buf.String()
}

// generateOrType generates a single Or_* union type with its MarshalJSON and UnmarshalJSON methods.
func (g *Generator) generateOrType(buf *bytes.Buffer, shapes *shape.Builder, info *orTypeInfo) {
	goTypes := info.goTypes()

	// Type comment listing the union members
	fmt.Fprintf(buf, "// %s is a union type for: %s\n", info.name, strings.Join(goTypes, " | "))
	fmt.Fprintf(buf, "type %s struct {\n", info.name)
	fmt.Fprintf(buf, "\tValue any `json:\"value\"`\n")
	buf.WriteString("}\n\n")

	// MarshalJSON method. An "any" member must be the last case: it accepts everything.
	fmt.Fprintf(buf, "func (t %s) MarshalJSON() ([]byte, error) {\n", info.name)
	buf.WriteString("\tswitch x := t.Value.(type) {\n")
	buf.WriteString("\tcase nil:\n")
	buf.WriteString("\t\treturn []byte(\"null\"), nil\n")
	for _, name := range goTypes {
		if name != "any" {
			fmt.Fprintf(buf, "\tcase %s:\n", name)
			buf.WriteString("\t\treturn json.Marshal(x)\n")
		}
	}
	if slices.Contains(goTypes, "any") {
		buf.WriteString("\tdefault:\n")
		buf.WriteString("\t\treturn json.Marshal(x)\n")
		buf.WriteString("\t}\n")
	} else {
		buf.WriteString("\t}\n")
		fmt.Fprintf(buf, "\treturn nil, fmt.Errorf(\"type %%T not one of %v\", t.Value)\n", goTypes)
	}
	buf.WriteString("}\n\n")

	// UnmarshalJSON method
	type candidate struct {
		goType string
		shape  *shape.Shape
	}
	candidates := make([]candidate, 0, len(info.members))
	for _, m := range info.members {
		candidates = append(candidates, candidate{m.goType, shapes.Union(m.types)})
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		return shapes.Compare(a.shape, b.shape)
	})

	fmt.Fprintf(buf, "// UnmarshalJSON decodes into the member that matches x best.\n")
	fmt.Fprintf(buf, "func (t *%s) UnmarshalJSON(x []byte) error {\n", info.name)
	fmt.Fprintf(buf, "\treturn lspDecode(x, %q, &t.Value,\n", info.name)
	for _, c := range candidates {
		fmt.Fprintf(buf, "\t\tlspMember{%s, lspAs[%s]},\n", shapeExpr(c.shape), c.goType)
	}
	buf.WriteString("\t)\n}\n\n")
}

// shapeExpr renders s as a value of the generated lspShape type.
func shapeExpr(s *shape.Shape) string {
	switch s.Kind {
	case shape.Literal:
		return fmt.Sprintf("lspLiteral(%q)", s.Literal)
	case shape.Null:
		return "lspNull"
	case shape.Bool:
		return "lspBool"
	case shape.Uint:
		return "lspUint"
	case shape.Int:
		return "lspInt"
	case shape.Decimal:
		return "lspDecimal"
	case shape.String:
		return "lspString"
	case shape.Tuple:
		return "lspTuple(" + shapeList(s.Items) + ")"
	case shape.Array:
		return "lspArray(" + shapeExpr(s.Elem) + ")"
	case shape.Map:
		return "lspMap(" + shapeExpr(s.Elem) + ")"
	case shape.Or:
		return "lspOr(" + shapeList(s.Items) + ")"
	case shape.Object:
		if s.Name != "" {
			return "lspShape" + exportName(s.Name)
		}
		return "func(v any, missing *int) int { return " + objectExpr(s.Fields) + " }"
	default:
		return "lspAny"
	}
}

func shapeList(shapes []*shape.Shape) string {
	exprs := make([]string, len(shapes))
	for i, s := range shapes {
		exprs[i] = shapeExpr(s)
	}
	return strings.Join(exprs, ", ")
}

func objectExpr(fields []shape.Field) string {
	var b strings.Builder
	b.WriteString("lspObject(v, missing,\n")
	for _, f := range fields {
		switch {
		case f.Shape == nil:
			fmt.Fprintf(&b, "lspField{name: %q},\n", f.Name)
		case f.Shape.Kind == shape.Literal:
			fmt.Fprintf(&b, "lspField{name: %q, required: %s, literal: true},\n", f.Name, shapeExpr(f.Shape))
		default:
			fmt.Fprintf(&b, "lspField{name: %q, required: %s},\n", f.Name, shapeExpr(f.Shape))
		}
	}
	b.WriteString(")")
	return b.String()
}
