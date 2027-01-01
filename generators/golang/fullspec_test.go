// SPDX-License-Identifier: MIT

package golang_test

import (
	"fmt"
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
