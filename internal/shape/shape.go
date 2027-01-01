// SPDX-License-Identifier: MIT
//
// Copyright 2026 Alberto Cavalcante. All rights reserved.
// Use of this source code is governed by a MIT-style license
// that can be found in the LICENSE file.

// Package shape describes the JSON that each member of a union type accepts,
// so that every generator picks members by the same rules.
package shape

import (
	"cmp"
	"reflect"
	"slices"

	"github.com/albertocavalcante/lspls/internal/lspbase"
	"github.com/albertocavalcante/lspls/model"
)

// Kind is the kind of JSON value a Shape accepts. The order is the order in
// which union members are preferred when they match equally well.
type Kind int

// The kinds, from the most to the least specific.
const (
	Literal Kind = iota // one fixed string
	Null
	Bool
	Uint
	Int
	Decimal
	String
	Tuple // an array with a fixed length
	Array
	Object // an object with known properties
	Map    // an object with arbitrary keys
	Or
	Any
)

// Shape describes a set of JSON values.
type Shape struct {
	Kind    Kind
	Literal string   // for Literal
	Elem    *Shape   // for Array and Map
	Items   []*Shape // for Tuple and Or

	// Name is the structure name of a named Object. Its properties are in
	// [Builder.Object]. Anonymous objects carry them in Fields.
	Name   string
	Fields []Field
}

// Field is a property of an object.
type Field struct {
	Name string
	// Shape is what a required property accepts, and nil for an optional one.
	Shape *Shape
}

// Builder builds shapes from a model.
type Builder struct {
	model    *model.Model
	proposed bool
	objects  map[string][]Field
	aliases  map[string]bool // aliases being expanded, to stop cycles
}

// NewBuilder returns a Builder. Proposed properties are ignored unless
// includeProposed is set.
func NewBuilder(m *model.Model, includeProposed bool) *Builder {
	return &Builder{
		model:    m,
		proposed: includeProposed,
		objects:  make(map[string][]Field),
		aliases:  make(map[string]bool),
	}
}

// Object returns the properties of a named Object shape.
func (b *Builder) Object(name string) []Field {
	return b.objects[name]
}

// Objects returns the names of all named objects built so far, sorted.
func (b *Builder) Objects() []string {
	names := make([]string, 0, len(b.objects))
	for name := range b.objects {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Of returns the shape of the JSON values of t.
func (b *Builder) Of(t *model.Type) *Shape {
	if t == nil {
		return &Shape{Kind: Any}
	}
	switch t.Kind {
	case "base":
		return &Shape{Kind: baseKind(t.Name)}
	case "reference":
		return b.reference(t.Name)
	case "array":
		return &Shape{Kind: Array, Elem: b.Of(t.Element)}
	case "map":
		value, _ := t.Value.(*model.Type)
		return &Shape{Kind: Map, Elem: b.Of(value)}
	case "stringLiteral":
		literal, _ := t.Value.(string)
		return &Shape{Kind: Literal, Literal: literal}
	case "literal":
		literal, _ := t.Value.(model.Literal)
		return &Shape{Kind: Object, Fields: b.fields(literal.Properties)}
	case "tuple":
		return &Shape{Kind: Tuple, Items: b.list(t.Items)}
	case "or":
		return &Shape{Kind: Or, Items: b.list(t.Items)}
	case "and":
		return &Shape{Kind: Map, Elem: &Shape{Kind: Any}}
	default:
		return &Shape{Kind: Any}
	}
}

// Union returns the shape of the values of any of types, which share one type
// in the generated code. The same shape is listed once.
func (b *Builder) Union(types []*model.Type) *Shape {
	var items []*Shape
	for _, t := range types {
		s := b.Of(t)
		if !slices.ContainsFunc(items, func(o *Shape) bool { return reflect.DeepEqual(o, s) }) {
			items = append(items, s)
		}
	}
	if len(items) == 1 {
		return items[0]
	}
	return &Shape{Kind: Or, Items: items}
}

func (b *Builder) list(types []*model.Type) []*Shape {
	shapes := make([]*Shape, len(types))
	for i, t := range types {
		shapes[i] = b.Of(t)
	}
	return shapes
}

func (b *Builder) fields(props []model.Property) []Field {
	var fields []Field
	for _, p := range props {
		if p.Proposed && !b.proposed {
			continue
		}
		f := Field{Name: p.Name}
		if !p.Optional {
			f.Shape = b.Of(p.Type)
		}
		fields = append(fields, f)
	}
	return fields
}

func (b *Builder) reference(name string) *Shape {
	// LSPAny is a union of every JSON value.
	if name == lspbase.TypeLSPAny {
		return &Shape{Kind: Any}
	}
	for _, s := range b.model.Structures {
		if s.Name != name {
			continue
		}
		if _, ok := b.objects[name]; !ok {
			b.objects[name] = nil // reserve the name: structures can be recursive
			b.objects[name] = b.fields(Properties(b.model, s))
		}
		return &Shape{Kind: Object, Name: name}
	}
	for _, e := range b.model.Enumerations {
		if e.Name == name {
			return b.Of(e.Type)
		}
	}
	for _, a := range b.model.TypeAliases {
		if a.Name == name && !b.aliases[name] {
			return b.alias(a)
		}
	}
	return &Shape{Kind: Any}
}

func (b *Builder) alias(a *model.TypeAlias) *Shape {
	b.aliases[a.Name] = true
	defer delete(b.aliases, a.Name)
	return b.Of(a.Type)
}

func baseKind(name string) Kind {
	switch {
	case lspbase.IsStringLike(name):
		return String
	case name == lspbase.TypeInteger:
		return Int
	case name == lspbase.TypeUinteger:
		return Uint
	case name == lspbase.TypeDecimal:
		return Decimal
	case name == lspbase.TypeBoolean:
		return Bool
	case name == lspbase.TypeNull:
		return Null
	default:
		return Any
	}
}

// Compare orders union members that match a value equally well: narrower kinds
// first, then objects with more required properties, then with more properties.
func (b *Builder) Compare(x, y *Shape) int {
	for x.Kind == Array && y.Kind == Array {
		x, y = x.Elem, y.Elem
	}
	if c := cmp.Compare(x.Kind, y.Kind); c != 0 {
		return c
	}
	if x.Kind != Object {
		return 0
	}
	xRequired, xAll := b.size(x)
	yRequired, yAll := b.size(y)
	return cmp.Or(cmp.Compare(yRequired, xRequired), cmp.Compare(yAll, xAll))
}

func (b *Builder) size(s *Shape) (required, all int) {
	fields := s.Fields
	if s.Name != "" {
		fields = b.objects[s.Name]
	}
	for _, f := range fields {
		if f.Shape != nil {
			required++
		}
	}
	return required, len(fields)
}

// Properties returns the properties of s including those inherited through
// extends and mixins. A property replaces an inherited one with the same name.
func Properties(m *model.Model, s *model.Structure) []model.Property {
	var props []model.Property
	index := make(map[string]int)
	add := func(p model.Property) {
		if i, ok := index[p.Name]; ok {
			props[i] = p
			return
		}
		index[p.Name] = len(props)
		props = append(props, p)
	}

	seen := map[string]bool{s.Name: true}
	var walk func(*model.Structure)
	walk = func(s *model.Structure) {
		for _, parent := range append(slices.Clone(s.Extends), s.Mixins...) {
			if parent.Kind != "reference" || seen[parent.Name] {
				continue
			}
			for _, ps := range m.Structures {
				if ps.Name == parent.Name {
					seen[ps.Name] = true
					walk(ps)
				}
			}
		}
		for _, p := range s.Properties {
			add(p)
		}
	}
	walk(s)
	return props
}
