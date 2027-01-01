// SPDX-License-Identifier: MIT

package golang_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/albertocavalcante/lspls/generators/golang"
	"github.com/albertocavalcante/lspls/internal/testutil"
)

func TestFullSpecTypeChecks(t *testing.T) {
	m := testutil.Spec(t)
	for _, split := range []bool{false, true} {
		for _, proposed := range []bool{false, true} {
			t.Run(fmt.Sprintf("split=%t,proposed=%t", split, proposed), func(t *testing.T) {
				out, err := golang.New(m, golang.Config{
					PackageName:     "protocol",
					ResolveDeps:     true,
					IncludeProposed: proposed,
					GenerateClient:  true,
					GenerateServer:  true,
					SplitFiles:      split,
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
			})
		}
	}
}

// TestFullSpecRoundTrip compiles the full output together with a program that
// decodes and re-encodes sample messages.
func TestFullSpecRoundTrip(t *testing.T) {
	out, err := golang.New(testutil.Spec(t), golang.Config{
		PackageName:    "protocol",
		GenerateClient: true,
		GenerateServer: true,
	}).Generate()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	samples := testutil.Samples(t)
	var types []string
	for _, s := range samples {
		if !slices.Contains(types, s.Type) {
			types = append(types, s.Type)
		}
	}
	var registry bytes.Buffer
	registry.WriteString("package protocol\n\nvar newValue = map[string]func() any{\n")
	for _, name := range types {
		fmt.Fprintf(&registry, "%q: func() any { return new(%s) },\n", name, name)
	}
	registry.WriteString("}\n")

	// Wrappers of unions that only appear in request results and fields.
	result := func(method string) string {
		m := regexp.MustCompile(`\) \(\*(Or_\w+), error\)`)
		_, after, found := strings.Cut(string(out.Protocol), "\t"+method+"(context.Context, ")
		line, _, _ := strings.Cut(after, "\n")
		match := m.FindStringSubmatch(line)
		if !found || match == nil {
			t.Fatalf("no union result for %s", method)
		}
		return match[1]
	}
	field := func(name string) string {
		match := regexp.MustCompile(`\s` + name + ` +(?:\[\]|\*)(Or_\w+)`).FindStringSubmatch(string(out.Protocol))
		if match == nil {
			t.Fatalf("no union in %s", name)
		}
		return match[1]
	}
	registry.WriteString("\nvar laxValue = map[string]func() any{\n")
	for name, union := range map[string]string{
		"Completion":  result("TextDocumentCompletion"),
		"Report":      "DocumentDiagnosticReport",
		"Change":      field("DocumentChanges"),
		"Tokens":      field("SemanticTokensProvider"),
		"Diagnostics": field("DiagnosticProvider"),
		"Action":      "Or_CodeAction_Command",
	} {
		fmt.Fprintf(&registry, "%q: func() any { return new(%s) },\n", name, union)
	}
	registry.WriteString("}\n")

	harness, err := os.ReadFile("testdata/roundtrip_test.go.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, content := range map[string][]byte{
		"go.mod":            []byte("module protocol\n\ngo 1.24\n"),
		"protocol.go":       out.Protocol,
		"registry_test.go":  registry.Bytes(),
		"roundtrip_test.go": harness,
		"samples.json":      testutil.SamplesJSON(t),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go test: %v\n%s", err, output)
	}
}
