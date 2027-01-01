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

//go:embed testdata/samples.json
var samplesJSON []byte

// Spec returns the complete LSP model.
func Spec(t *testing.T) *model.Model {
	t.Helper()
	var m model.Model
	if err := json.Unmarshal(specJSON, &m); err != nil {
		t.Fatalf("parse spec: %v", err)
	}
	return &m
}

// Sample is an LSP JSON value that generated code must keep unchanged.
type Sample struct {
	Type   string          `json:"type"`             // the LSP type name
	Groovy string          `json:"groovy,omitempty"` // for aliases, which Groovy lacks
	JSON   json.RawMessage `json:"json"`
}

// SamplesJSON returns the samples as a JSON array.
func SamplesJSON(t *testing.T) []byte {
	t.Helper()
	return samplesJSON
}

// Samples returns the sample values.
func Samples(t *testing.T) []Sample {
	t.Helper()
	var samples []Sample
	if err := json.Unmarshal(samplesJSON, &samples); err != nil {
		t.Fatalf("parse samples: %v", err)
	}
	return samples
}
