// SPDX-License-Identifier: MIT AND BSD-3-Clause

package golang

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/albertocavalcante/lspls/internal/lspbase"
	"github.com/albertocavalcante/lspls/model"
)

func (g *Generator) generateStructure(s *model.Structure) {
	var buf bytes.Buffer

	// Doc comment
	if s.Documentation != "" {
		writeDocComment(&buf, s.Documentation)
	}
	// Add @since only if not already in documentation (check for version pattern)
	if s.Since != "" && !strings.Contains(s.Documentation, "@since "+s.Since) {
		fmt.Fprintf(&buf, "//\n// @since %s\n", s.Since)
	}

	// Type declaration
	fmt.Fprintf(&buf, "type %s struct {\n", exportName(s.Name))

	// Embedded types (extends)
	for _, ext := range s.Extends {
		if ext.Kind == "reference" {
			fmt.Fprintf(&buf, "\t%s\n", exportName(ext.Name))
		}
	}

	// Mixins
	for _, mix := range s.Mixins {
		if mix.Kind == "reference" {
			fmt.Fprintf(&buf, "\t%s\n", exportName(mix.Name))
		}
	}

	// Properties
	for _, p := range s.Properties {
		// Skip proposed properties when not including proposed types
		if p.Proposed && !g.config.IncludeProposed {
			continue
		}
		g.generateProperty(&buf, &p)
	}

	buf.WriteString("}\n\n")
	g.types.set(s.Name, buf.String())
}

func (g *Generator) generateProperty(buf *bytes.Buffer, p *model.Property) {
	// Doc comment for property
	if p.Documentation != "" {
		for line := range strings.SplitSeq(p.Documentation, "\n") {
			fmt.Fprintf(buf, "\t// %s\n", line)
		}
	}

	// Field declaration
	goName := exportName(p.Name)
	goType := g.goType(p.Type)

	// An unset optional field must be left out, and a set one must be kept,
	// even when it holds a zero value.
	jsonTag := p.Name
	if p.Optional {
		switch {
		case strings.HasPrefix(goType, "*"):
			jsonTag += ",omitempty"
		case g.nilable(p.Type, nil):
			jsonTag += ",omitzero" // unlike omitempty, keeps [] and {}
		default:
			goType = "*" + goType
			jsonTag += ",omitempty"
		}
	}

	fmt.Fprintf(buf, "\t%s %s `json:\"%s\"`\n", goName, goType, jsonTag)
}

func (g *Generator) generateEnumeration(e *model.Enumeration) {
	// Generate type
	var typeBuf bytes.Buffer
	if e.Documentation != "" {
		writeDocComment(&typeBuf, e.Documentation)
	}
	// Add @since only if not already in documentation (check for version pattern)
	if e.Since != "" && !strings.Contains(e.Documentation, "@since "+e.Since) {
		fmt.Fprintf(&typeBuf, "//\n// @since %s\n", e.Since)
	}

	baseType := g.goBaseType(e.Type)
	fmt.Fprintf(&typeBuf, "type %s %s\n\n", exportName(e.Name), baseType)
	g.types.set(e.Name, typeBuf.String())

	// Generate constants
	for _, v := range e.Values {
		if v.Proposed && !g.config.IncludeProposed {
			continue
		}

		var constBuf bytes.Buffer
		if v.Documentation != "" {
			writeDocComment(&constBuf, v.Documentation)
		}

		constName := exportName(e.Name) + exportName(v.Name)
		constValue := formatConstValue(v.Value, baseType)
		fmt.Fprintf(&constBuf, "%s %s = %s\n", constName, exportName(e.Name), constValue)

		g.consts.set(constName, constBuf.String())
	}
}

func (g *Generator) generateTypeAlias(a *model.TypeAlias) {
	var buf bytes.Buffer

	if a.Documentation != "" {
		writeDocComment(&buf, a.Documentation)
	}
	// Add @since only if not already in documentation (check for version pattern)
	if a.Since != "" && !strings.Contains(a.Documentation, "@since "+a.Since) {
		fmt.Fprintf(&buf, "//\n// @since %s\n", a.Since)
	}
	if a.Deprecated != "" {
		fmt.Fprintf(&buf, "//\n// Deprecated: %s\n", a.Deprecated)
	}

	// LSPAny is any JSON value, which a union struct cannot hold without loss.
	goType := "any"
	if a.Name != lspbase.TypeLSPAny {
		goType = g.goType(a.Type)
	}
	fmt.Fprintf(&buf, "type %s = %s\n\n", exportName(a.Name), goType)

	g.types.set(a.Name, buf.String())
}

// nilable reports whether the Go type of t has a nil value of its own, so that
// an optional field of that type needs no pointer.
func (g *Generator) nilable(t *model.Type, seen []string) bool {
	if t == nil || t.IsOptional() {
		return true
	}
	switch t.Kind {
	case "base":
		return g.goBaseType(t) == "any"
	case "stringLiteral":
		return false
	case "reference":
		if t.Name == lspbase.TypeLSPAny {
			return true
		}
		for _, a := range g.model.TypeAliases {
			if a.Name == t.Name && !slices.Contains(seen, a.Name) {
				return g.nilable(a.Type, append(seen, a.Name))
			}
		}
		return false
	case "or":
		items := g.unionItems(t)
		if len(items) == 1 {
			return g.nilable(items[0], seen)
		}
		return len(items) == 0
	default:
		return true
	}
}

// goType converts an LSP type to its Go equivalent.
func (g *Generator) goType(t *model.Type) string {
	if t == nil {
		return "any"
	}

	// Handle optional types (T | null)
	if t.IsOptional() {
		inner := t.NonNullType()
		return "*" + g.goType(inner)
	}

	switch t.Kind {
	case "base":
		return g.goBaseType(t)

	case "reference":
		return exportName(t.Name)

	case "array":
		return "[]" + g.goType(t.Element)

	case "map":
		keyType := g.goType(t.Key)
		valType := "any"
		if vt, ok := t.Value.(*model.Type); ok {
			valType = g.goType(vt)
		}
		return fmt.Sprintf("map[%s]%s", keyType, valType)

	case "literal":
		// Anonymous struct - for now, use any
		// TODO: Generate named type
		return "any"

	case "stringLiteral":
		return "string"

	case "or":
		// Union type - generate Or_* type with JSON marshaling
		return g.getOrType(t)

	case "and":
		// Intersection - use embedded structs
		return "any"

	case "tuple":
		// Tuple - use slice for now
		return "[]any"

	default:
		return "any"
	}
}

func (g *Generator) goBaseType(t *model.Type) string {
	if t == nil {
		return "any"
	}
	switch t.Name {
	case lspbase.TypeString, lspbase.TypeURI, lspbase.TypeDocumentURI:
		return "string"
	case lspbase.TypeInteger:
		return "int32"
	case lspbase.TypeUinteger:
		return "uint32"
	case lspbase.TypeDecimal:
		return "float64"
	case lspbase.TypeBoolean:
		return "bool"
	case lspbase.TypeNull, lspbase.TypeLSPAny:
		return "any"
	default:
		return "any"
	}
}

// typeNameForIdent returns a Go-identifier-safe name for a type.
// This is used when building Or_* type names where []Location or map[K]V
// would be invalid in an identifier.
func (g *Generator) typeNameForIdent(t *model.Type) string {
	if t == nil {
		return "any"
	}

	switch t.Kind {
	case "base":
		// Base types are already safe identifiers (int32, string, etc.)
		return g.goBaseType(t)
	case "reference":
		return exportName(t.Name)
	case "array":
		return "Arr" + g.typeNameForIdent(t.Element)
	case "map":
		keyName := g.typeNameForIdent(t.Key)
		valName := "any"
		if vt, ok := t.Value.(*model.Type); ok {
			valName = g.typeNameForIdent(vt)
		}
		return "Map" + keyName + valName
	case "literal":
		return "Literal"
	case "stringLiteral":
		return "string"
	case "or":
		// Nested unions are rare, but handle them
		return "Union"
	case "and":
		return "Intersection"
	case "tuple":
		return "Tuple"
	default:
		return "any"
	}
}

// unionItems returns the members of a union that get a Go type: all but null
// and, without proposed features, proposed types.
func (g *Generator) unionItems(t *model.Type) []*model.Type {
	var items []*model.Type
	for _, item := range t.Items {
		if item.Kind == "base" && item.Name == "null" {
			continue
		}
		if !g.config.IncludeProposed && item.Kind == "reference" && g.isProposed(item.Name) {
			continue
		}
		items = append(items, item)
	}
	return items
}

// getOrType returns the Go type name for an "or" union type, registering it
// for generation if not already done. Returns "any" for empty or single-item unions.
func (g *Generator) getOrType(t *model.Type) string {
	if t.Kind != "or" || len(t.Items) == 0 {
		return "any"
	}

	nonNullItems := g.unionItems(t)

	// If only one non-null item, just use that type directly
	if len(nonNullItems) == 1 {
		return g.goType(nonNullItems[0])
	}

	// If no items left, return any
	if len(nonNullItems) == 0 {
		return "any"
	}

	// Sort by identifier-safe name (for deterministic Or_* type names)
	type namePair struct {
		identName string
		item      *model.Type
	}
	var pairs []namePair
	for _, item := range nonNullItems {
		pairs = append(pairs, namePair{g.typeNameForIdent(item), item})
	}
	slices.SortStableFunc(pairs, func(a, b namePair) int {
		return cmp.Compare(a.identName, b.identName)
	})

	identNames := make([]string, len(pairs))
	for i, p := range pairs {
		identNames[i] = p.identName
	}

	// Generate the type name: Or_Type1_Type2_... (using identifier-safe names)
	typeName := "Or_" + strings.Join(identNames, "_")

	// Register the members. Unions that share a name can add members.
	info, exists := g.orTypes.m[typeName]
	if !exists {
		info = &orTypeInfo{name: typeName}
		g.orTypes.set(typeName, info)
	}
	for _, p := range pairs {
		info.add(g.goType(p.item), p.item)
	}

	return typeName
}

func exportName(name string) string {
	return lspbase.ExportName(name)
}

func writeDocComment(buf *bytes.Buffer, doc string) {
	for line := range strings.SplitSeq(doc, "\n") {
		fmt.Fprintf(buf, "// %s\n", line)
	}
}

func formatConstValue(v any, baseType string) string {
	switch val := v.(type) {
	case string:
		return fmt.Sprintf("%q", val)
	case float64:
		if baseType == "string" {
			return fmt.Sprintf("%q", fmt.Sprintf("%v", val))
		}
		return fmt.Sprintf("%d", int64(val))
	default:
		return fmt.Sprintf("%v", v)
	}
}
