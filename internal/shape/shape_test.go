// SPDX-License-Identifier: MIT

package shape

import (
	"slices"
	"testing"

	"github.com/albertocavalcante/lspls/model"
)

func base(name string) *model.Type { return &model.Type{Kind: "base", Name: name} }

func ref(name string) *model.Type { return &model.Type{Kind: "reference", Name: name} }

func TestPropertiesOwnReplacesInherited(t *testing.T) {
	m := &model.Model{Structures: []*model.Structure{
		{Name: "Parent", Properties: []model.Property{
			{Name: "kind", Type: base("string")},
			{Name: "id", Type: base("integer")},
		}},
		{Name: "Child", Extends: []*model.Type{ref("Parent")}, Properties: []model.Property{
			{Name: "kind", Type: base("boolean")},
		}},
	}}

	got := make([]string, 0, 2)
	for _, p := range Properties(m, m.Structures[1]) {
		got = append(got, p.Name+":"+p.Type.Name)
	}
	if want := []string{"kind:boolean", "id:integer"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestOfStopsOnCycles(t *testing.T) {
	m := &model.Model{
		TypeAliases: []*model.TypeAlias{{Name: "Tree", Type: &model.Type{Kind: "array", Element: ref("Tree")}}},
		Structures: []*model.Structure{{Name: "Node", Properties: []model.Property{
			{Name: "next", Type: ref("Node")},
		}}},
	}
	b := NewBuilder(m, false)

	if s := b.Of(ref("Tree")); s.Kind != Array || s.Elem.Kind != Any {
		t.Errorf("Tree: got %+v", s)
	}
	if s := b.Of(ref("Node")); s.Name != "Node" || b.Object("Node")[0].Shape.Name != "Node" {
		t.Errorf("Node: got %+v", s)
	}
}

func TestUnionListsAShapeOnce(t *testing.T) {
	b := NewBuilder(&model.Model{}, false)
	if s := b.Union([]*model.Type{base("integer"), base("integer")}); s.Kind != Int {
		t.Errorf("got %+v", s)
	}
	if s := b.Union([]*model.Type{base("integer"), base("string")}); s.Kind != Or || len(s.Items) != 2 {
		t.Errorf("got %+v", s)
	}
}

func TestCompareOrder(t *testing.T) {
	object := func(required int) *Shape {
		s := &Shape{Kind: Object}
		for range required {
			s.Fields = append(s.Fields, Field{Shape: &Shape{Kind: Any}})
		}
		return s
	}
	b := NewBuilder(&model.Model{}, false)
	shapes := []*Shape{{Kind: Any}, object(1), {Kind: String}, object(2), {Kind: Uint}, {Kind: Literal}}
	slices.SortStableFunc(shapes, b.Compare)

	got := make([]Kind, 0, len(shapes))
	for _, s := range shapes {
		got = append(got, s.Kind)
	}
	if want := []Kind{Literal, Uint, String, Object, Object, Any}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if len(shapes[3].Fields) != 2 {
		t.Error("the object with more required properties must come first")
	}
}
