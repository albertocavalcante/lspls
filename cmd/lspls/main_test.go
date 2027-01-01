// SPDX-License-Identifier: MIT

package main

import (
	"flag"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unionSpec has a union and a request in each direction, so that split output
// has several files.
const unionSpec = `{
  "metaData": {"version": "3.17.0"},
  "requests": [
    {"method": "client/ask", "messageDirection": "clientToServer", "result": {"kind": "base", "name": "string"}},
    {"method": "server/ask", "messageDirection": "serverToClient", "result": {"kind": "base", "name": "string"}}
  ],
  "structures": [
    {"name": "Hover", "properties": [{"name": "contents", "type": {"kind": "or", "items": [
      {"kind": "base", "name": "string"}, {"kind": "base", "name": "integer"}]}}]},
    {"name": "Later", "proposed": true, "properties": []}
  ],
  "enumerations": [{"name": "Severity", "type": {"kind": "base", "name": "uinteger"}, "values": [{"name": "Error", "value": 1}]}],
  "typeAliases": [{"name": "Selector", "type": {"kind": "base", "name": "string"}}]
}`

// lspls runs the command with args against unionSpec and returns its stdout.
func lspls(t *testing.T, args ...string) (string, error) {
	t.Helper()

	spec := filepath.Join(t.TempDir(), "metaModel.json")
	if err := os.WriteFile(spec, []byte(unionSpec), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdout.Close() }()

	oldArgs, oldFlags, oldStdout := os.Args, flag.CommandLine, os.Stdout
	defer func() { os.Args, flag.CommandLine, os.Stdout = oldArgs, oldFlags, oldStdout }()
	os.Args = append([]string{"lspls", "--spec", spec}, args...)
	flag.CommandLine = flag.NewFlagSet("lspls", flag.ContinueOnError)
	os.Stdout = stdout

	runErr := run()

	if _, err := stdout.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(stdout)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), runErr
}

func assertCompleteGoFile(t *testing.T, content string) {
	t.Helper()
	if _, err := parser.ParseFile(token.NewFileSet(), "types.go", content, 0); err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, want := range []string{"type Hover struct", "type Or_int32_string struct", "type Server interface", "type Client interface"} {
		if !strings.Contains(content, want) {
			t.Fatalf("output lacks %q:\n%s", want, content)
		}
	}
}

// A file target got one of the split files, picked by map order, so one run
// is not enough to see it.
const runs = 30

func TestFileOutputIsComplete(t *testing.T) {
	for range runs {
		path := filepath.Join(t.TempDir(), "types.go")
		if _, err := lspls(t, "-o", path); err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		assertCompleteGoFile(t, string(content))
	}
}

func TestDryRunWithOutputPrintsEverything(t *testing.T) {
	for _, target := range []string{"types.go", t.TempDir()} {
		for range runs {
			out, err := lspls(t, "--dry-run", "-o", target)
			if err != nil {
				t.Fatal(err)
			}
			assertCompleteGoFile(t, out)
		}
	}
}

func TestUnknownTypeNameFails(t *testing.T) {
	tests := []struct {
		types string
		want  string
	}{
		{"Hovr", `unknown type "Hovr" (did you mean "Hover"?)`},
		{"Hover,Nothing", `unknown type "Nothing"`},
		{"Later", `type "Later" is proposed, use --proposed to include it`},
		{",", `no type names in ","`},
	}
	for _, tt := range tests {
		t.Run(tt.types, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "types.go")
			_, err := lspls(t, "-t", tt.types, "-o", path)
			if err == nil || err.Error() != tt.want {
				t.Errorf("error = %v, want %s", err, tt.want)
			}
			if _, err := os.Stat(path); err == nil {
				t.Error("a file was written")
			}
		})
	}
}

func TestKnownTypeNames(t *testing.T) {
	for _, args := range [][]string{{"-t", " Hover, "}, {"-t", "Severity,Selector"}, {"-t", "Later", "--proposed"}} {
		if _, err := lspls(t, args...); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
}
