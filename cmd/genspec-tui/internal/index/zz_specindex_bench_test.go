// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package index_test

import (
	"encoding/json"
	"os"
	"testing"

	yaml "go.yaml.in/yaml/v3"

	"github.com/go-openapi/codescan/cmd/genspec-tui/internal/index"
)

// k8sSpec is the Kubernetes OpenAPI specification, the largest document a
// session is likely to open.
const k8sSpec = "/home/fred/src/github.com/go-openapi/validate/testdata/go-swagger/canary/kubernetes/swagger.json"

// specAsYAML renders the specification the way the TUI does before it indexes
// the YAML view: a reparse into map[string]any and then the emitter.
func specAsYAML(tb testing.TB) []byte {
	tb.Helper()

	raw, err := os.ReadFile(k8sSpec)
	if err != nil {
		tb.Skipf("no specification at %s: %v", k8sSpec, err)
	}

	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		tb.Fatal(err)
	}
	body, err := yaml.Marshal(v)
	if err != nil {
		tb.Fatal(err)
	}

	return body
}

// BenchmarkBuildYAMLIndex indexes the YAML view of the Kubernetes
// specification, which is what a session pays every time it opens that view.
func BenchmarkBuildYAMLIndex(b *testing.B) {
	body := specAsYAML(b)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()

	for b.Loop() {
		if idx := index.BuildYAMLIndex(body); idx.Spec == nil {
			b.Fatal("no index")
		}
	}
}

// BenchmarkBuildJSONIndex is the same work over the JSON view, for scale: it
// runs on the default lexer and is untouched by which YAML engine is in use.
func BenchmarkBuildJSONIndex(b *testing.B) {
	raw, err := os.ReadFile(k8sSpec)
	if err != nil {
		b.Skipf("no specification at %s: %v", k8sSpec, err)
	}

	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()

	for b.Loop() {
		if idx := index.BuildJSONIndex(raw); idx.Spec == nil {
			b.Fatal("no index")
		}
	}
}
