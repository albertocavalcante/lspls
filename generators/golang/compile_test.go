// SPDX-License-Identifier: MIT

package golang_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/albertocavalcante/lspls/generators/golang"
	"github.com/albertocavalcante/lspls/model"
)

// typeCheck fails the test unless the generated files form a valid package.
func typeCheck(t *testing.T, files map[string][]byte) {
	t.Helper()

	fset := token.NewFileSet()
	var parsed []*ast.File
	for name, content := range files {
		if content == nil {
			continue
		}
		f, err := parser.ParseFile(fset, name, content, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		parsed = append(parsed, f)
	}

	var errs []error
	conf := types.Config{
		Importer: importer.Default(),
		Error:    func(err error) { errs = append(errs, err) },
	}
	// The returned error repeats the first entry of errs.
	_, _ = conf.Check("protocol", fset, parsed, nil)
	for i, err := range errs {
		if i == 20 {
			t.Errorf("and %d more errors", len(errs)-i)
			break
		}
		t.Error(err)
	}
}

func TestSplitFilesWithBothInterfacesCompile(t *testing.T) {
	m := &model.Model{
		Requests: []*model.Request{
			{Method: "client/ask", Direction: "clientToServer"},
			{Method: "server/ask", Direction: "serverToClient"},
		},
	}
	for _, r := range m.Requests {
		r.Result = &model.Type{Kind: "base", Name: "string"}
	}

	out, err := golang.New(m, golang.Config{
		PackageName:    "protocol",
		GenerateClient: true,
		GenerateServer: true,
		SplitFiles:     true,
	}).Generate()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	typeCheck(t, map[string][]byte{
		"protocol.go": out.Protocol,
		"server.go":   out.Server,
		"client.go":   out.Client,
		"json.go":     out.JSON,
	})
}

// An unset optional field must not appear in JSON, and a set one must, also
// when it holds a zero value.
func TestOptionalFields(t *testing.T) {
	base := func(name string) *model.Type { return &model.Type{Kind: "base", Name: name} }
	ref := func(name string) *model.Type { return &model.Type{Kind: "reference", Name: name} }
	either := &model.Type{Kind: "or", Items: []*model.Type{base("string"), base("integer")}}
	optional := func(name string, typ *model.Type) model.Property {
		return model.Property{Name: name, Type: typ, Optional: true}
	}
	m := &model.Model{
		Structures: []*model.Structure{{
			Name: "Node",
			Properties: []model.Property{
				optional("parent", ref("Node")),
				optional("version", base("integer")),
				optional("preferred", base("boolean")),
				optional("choice", either),
				optional("tags", &model.Type{Kind: "array", Element: base("string")}),
				optional("data", ref("LSPAny")),
				optional("names", ref("Names")),
				{Name: "label", Type: base("string")},
			},
		}},
		TypeAliases: []*model.TypeAlias{
			{Name: "LSPAny", Type: either},
			{Name: "Names", Type: &model.Type{Kind: "array", Element: base("string")}},
		},
	}

	out, err := golang.New(m, golang.Config{PackageName: "protocol"}).Generate()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	// Compare with single spaces, so that gofmt's alignment does not matter.
	got := strings.Join(strings.Fields(string(out.Protocol)), " ")
	for _, want := range []string{
		"Parent *Node `json:\"parent,omitempty\"`",
		"Version *int32 `json:\"version,omitempty\"`",
		"Preferred *bool `json:\"preferred,omitempty\"`",
		"Choice *Or_int32_string `json:\"choice,omitempty\"`",
		"Tags []string `json:\"tags,omitzero\"`",
		"Data LSPAny `json:\"data,omitzero\"`",
		"Names Names `json:\"names,omitzero\"`",
		"Label string `json:\"label\"`",
		"type LSPAny = any",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, out.Protocol)
		}
	}
}

func TestProposedEnumValues(t *testing.T) {
	str := &model.Type{Kind: "base", Name: "string"}
	m := &model.Model{Enumerations: []*model.Enumeration{{
		Name: "Kind",
		Type: str,
		Values: []model.EnumValue{
			{Name: "Log", Value: "log"},
			{Name: "Debug", Value: "debug", Proposed: true},
		},
	}}}

	for _, proposed := range []bool{false, true} {
		out, err := golang.New(m, golang.Config{PackageName: "protocol", IncludeProposed: proposed}).Generate()
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		got := string(out.Protocol)
		if !strings.Contains(got, "KindLog") || strings.Contains(got, "KindDebug") != proposed {
			t.Errorf("proposed=%t: wrong values:\n%s", proposed, got)
		}
	}
}
