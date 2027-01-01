// SPDX-License-Identifier: MIT

package testutil

import (
	_ "embed"
	"encoding/json"
	"testing"

	"github.com/albertocavalcante/lspls/model"
)

// specJSON is the metaModel.json of the default ref, see fetch.DefaultRef.
//
//go:embed testdata/metaModel.json
var specJSON []byte

// Spec returns the complete LSP model.
func Spec(t *testing.T) *model.Model {
	t.Helper()
	var m model.Model
	if err := json.Unmarshal(specJSON, &m); err != nil {
		t.Fatalf("parse spec: %v", err)
	}
	return &m
}
