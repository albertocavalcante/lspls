// SPDX-License-Identifier: MIT

package proto

import (
	"strings"
	"testing"

	"github.com/albertocavalcante/lspls/model"
)

// Without --proposed nothing proposed is written, and the numbers of what
// remains are the same with and without it.
func TestProposedItems(t *testing.T) {
	str := &model.Type{Kind: "base", Name: "string"}
	m := &model.Model{
		Structures: []*model.Structure{{
			Name: "Command",
			Properties: []model.Property{
				{Name: "title", Type: str},
				{Name: "tooltip", Type: str, Proposed: true},
				{Name: "command", Type: str},
			},
		}},
		Enumerations: []*model.Enumeration{{
			Name: "Kind",
			Type: str,
			Values: []model.EnumValue{
				{Name: "Log", Value: "log"},
				{Name: "Debug", Value: "debug", Proposed: true},
				{Name: "Info", Value: "info"},
			},
		}},
	}

	for _, proposed := range []bool{false, true} {
		out, err := New(m, Config{PackageName: "lsp", IncludeProposed: proposed}).Generate()
		if err != nil {
			t.Fatal(err)
		}
		got := string(out.Proto)
		for _, want := range []string{"string command = 3;", "KIND_INFO = 3;"} {
			if !strings.Contains(got, want) {
				t.Errorf("proposed=%t: output lacks %q:\n%s", proposed, want, got)
			}
		}
		for _, item := range []string{"string tooltip = 2;", "KIND_DEBUG = 2;"} {
			if strings.Contains(got, item) != proposed {
				t.Errorf("proposed=%t: wrong presence of %q:\n%s", proposed, item, got)
			}
		}
	}
}
