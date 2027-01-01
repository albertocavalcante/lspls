// SPDX-License-Identifier: MIT

package golang_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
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
