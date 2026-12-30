// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml_test

import (
	"path/filepath"
	"slices"
	"sort"
	"testing"

	esyaml "github.com/eshu-hq/eshu-parser/yaml"
)

// parseCrossplaneComposition parses body as a single YAML file and returns the
// named crossplane_compositions row.
func parseCrossplaneCompositionRow(t *testing.T, body string, name string) map[string]any {
	t.Helper()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "composition.yaml")
	writeTestFile(t, filePath, body)

	engine, err := defaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}
	got, err := engine.ParsePath(repoRoot, filePath, false, parserOptions{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}
	return findNamedItem(t, got, "crossplane_compositions", name)
}

func assertCompositionRow(t *testing.T, row map[string]any, wantCount int, wantNames string) {
	t.Helper()

	if got := row["resource_count"]; got != wantCount {
		t.Errorf("resource_count = %#v, want %d", got, wantCount)
	}
	if got := row["resource_names"]; got != wantNames {
		t.Errorf("resource_names = %#v, want %q", got, wantNames)
	}
}

func TestCrossplaneLegacyCompositionRowShapeUnchanged(t *testing.T) {
	t.Parallel()

	row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: legacy
spec:
  compositeTypeRef:
    apiVersion: example.org/v1alpha1
    kind: XThing
  resources:
    - name: zeta
    - name: alpha
`, "legacy")

	assertCompositionRow(t, row, 2, "alpha,zeta")
	gotKeys := make([]string, 0, len(row))
	for key := range row {
		gotKeys = append(gotKeys, key)
	}
	sort.Strings(gotKeys)
	wantKeys := []string{
		"composite_api_version", "composite_kind", "lang", "line_number",
		"name", "path", "resource_count", "resource_names",
	}
	if len(gotKeys) != len(wantKeys) {
		t.Fatalf("row keys = %v, want %v", gotKeys, wantKeys)
	}
	for i := range wantKeys {
		if gotKeys[i] != wantKeys[i] {
			t.Fatalf("row keys = %v, want %v", gotKeys, wantKeys)
		}
	}
}

func TestCrossplanePipelineCompositionCombinesSteps(t *testing.T) {
	t.Parallel()

	row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: pipeline-mixed
spec:
  compositeTypeRef:
    apiVersion: example.org/v1alpha1
    kind: XThing
  mode: Pipeline
  pipeline:
    - step: render
      functionRef:
        name: function-kcl
      input:
        apiVersion: krm.kcl.dev/v1alpha1
        kind: KCLInput
        spec:
          source: oci://registry.example.org/modules/thing:1.0.0
    - step: patch
      functionRef:
        name: function-patch-and-transform
      input:
        apiVersion: pt.fn.crossplane.io/v1beta1
        kind: Resources
        resources:
          - name: bucket
          - name: role
    - step: ready
      functionRef:
        name: function-auto-ready
`, "pipeline-mixed")

	assertCompositionRow(t, row, 2, "bucket,role")
	if got := row["composition_mode"]; got != "Pipeline" {
		t.Errorf("composition_mode = %#v, want Pipeline", got)
	}
	want := "function-auto-ready,function-kcl,function-patch-and-transform"
	if got := row["pipeline_functions"]; got != want {
		t.Errorf("pipeline_functions = %#v, want %q", got, want)
	}
}

func TestCrossplanePipelineInlineKCLResourceNames(t *testing.T) {
	t.Parallel()

	row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: inline-kcl
spec:
  mode: Pipeline
  pipeline:
    - step: render
      functionRef:
        name: function-kcl
      input:
        apiVersion: krm.kcl.dev/v1alpha1
        kind: KCLInput
        spec:
          source: |
            items = [
                {
                    apiVersion = "s3.aws.upbound.io/v1beta1"
                    kind = "Bucket"
                    metadata.annotations = {
                        "krm.kcl.dev/composition-resource-name" = "logs-bucket"
                    }
                }
                {
                    kind = "Role"
                    metadata.annotations = {
                        "krm.kcl.dev/composition-resource-name": 'iam-role'
                    }
                }
                {
                    kind = "Policy"
                    metadata = {}
                }
            ]
            items[2].metadata.annotations = {}
            items[2]["metadata"] = {}
            _policy = {}
            _policy.metadata.annotations["krm.kcl.dev/composition-resource-name"] = "policy"
            items += [_policy]
`, "inline-kcl")

	assertCompositionRow(t, row, 3, "iam-role,logs-bucket,policy")
}

func TestCrossplanePipelineInlineKCLSubscriptSyntax(t *testing.T) {
	t.Parallel()

	row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: subscript-kcl
spec:
  mode: Pipeline
  pipeline:
    - step: render
      functionRef:
        name: render-step
      input:
        kind: KCLInput
        spec:
          source: |
            _a = {}
            _a.metadata.annotations["krm.kcl.dev/composition-resource-name"] = "first"
            _b = {}
            _b.metadata.annotations['krm.kcl.dev/composition-resource-name'] = 'second'
`, "subscript-kcl")

	assertCompositionRow(t, row, 2, "first,second")
}

func TestCrossplanePipelineGoTemplatingResourceNames(t *testing.T) {
	t.Parallel()

	row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: go-templating
spec:
  mode: Pipeline
  pipeline:
    - step: render
      functionRef:
        name: function-go-templating
      input:
        apiVersion: gotemplating.fn.crossplane.io/v1beta1
        kind: GoTemplate
        source: Inline
        inline:
          template: |
            {{- $region := .observed.composite.resource.spec.region }}
            ---
            apiVersion: s3.aws.upbound.io/v1beta1
            kind: Bucket
            metadata:
              annotations:
                gotemplating.fn.crossplane.io/composition-resource-name: data-bucket
            ---
            apiVersion: iam.aws.upbound.io/v1beta1
            kind: Role
            metadata:
              annotations:
                gotemplating.fn.crossplane.io/composition-resource-name: "access-role" # trailing comment
            ---
            kind: Dynamic
            metadata:
              annotations:
                gotemplating.fn.crossplane.io/composition-resource-name: "item-{{ $region }}"
            ---
            kind: AlsoDynamic
            metadata:
              annotations:
                gotemplating.fn.crossplane.io/composition-resource-name: {{ $region }}
            ---
            # gotemplating.fn.crossplane.io/composition-resource-name: commented-out
`, "go-templating")

	assertCompositionRow(t, row, 2, "access-role,data-bucket")
	if got := row["pipeline_functions"]; got != "function-go-templating" {
		t.Errorf("pipeline_functions = %#v, want function-go-templating", got)
	}
}

func TestCrossplanePipelineExternalKCLFailsClosed(t *testing.T) {
	t.Parallel()

	row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: external-kcl
spec:
  mode: Pipeline
  pipeline:
    - step: render
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://registry.example.org/modules/thing:1.0.0
    - step: ready
      functionRef:
        name: function-auto-ready
`, "external-kcl")

	assertCompositionRow(t, row, 0, "")
	if got := row["composition_mode"]; got != "Pipeline" {
		t.Errorf("composition_mode = %#v, want Pipeline", got)
	}
	if got := row["pipeline_functions"]; got != "function-auto-ready,function-kcl" {
		t.Errorf("pipeline_functions = %#v, want function-auto-ready,function-kcl", got)
	}
	if got, ok := row["kcl_sources"].([]string); !ok || !slices.Equal(got, []string{"oci://registry.example.org/modules/thing:1.0.0"}) {
		t.Errorf("kcl_sources = %#v, want [oci://registry.example.org/modules/thing:1.0.0]", row["kcl_sources"])
	}
}

func TestCrossplanePipelineKCLSourcesDedupAndInlineOmission(t *testing.T) {
	t.Parallel()

	multi := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: multi-external
spec:
  mode: Pipeline
  pipeline:
    - step: second
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://registry.example.org/modules/zeta:v2.0.0
    - step: first
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://registry.example.org/modules/alpha:v1.0.0
    - step: dup
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://registry.example.org/modules/alpha:v1.0.0
    - step: guard
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: |
            items = []
`, "multi-external")
	assertCompositionRow(t, multi, 0, "")
	wantSources := []string{
		"oci://registry.example.org/modules/alpha:v1.0.0",
		"oci://registry.example.org/modules/zeta:v2.0.0",
	}
	if got, ok := multi["kcl_sources"].([]string); !ok || !slices.Equal(got, wantSources) {
		t.Errorf("kcl_sources = %#v, want %#v", multi["kcl_sources"], wantSources)
	}

	inline := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: inline-only
spec:
  mode: Pipeline
  pipeline:
    - step: render
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: |
            _b = { "krm.kcl.dev/composition-resource-name" = "bucket" }
`, "inline-only")
	assertCompositionRow(t, inline, 1, "bucket")
	if _, present := inline["kcl_sources"]; present {
		t.Errorf("inline-only composition unexpectedly emitted kcl_sources: %#v", inline["kcl_sources"])
	}
}

func TestExtractCrossplaneKCLResourceNamesAndFormatPlaceholders(t *testing.T) {
	t.Parallel()

	src := `
# "krm.kcl.dev/composition-resource-name" = "commented"
_a = {
    "krm.kcl.dev/composition-resource-name" = "s3-bucket"
}
_b = {
    "krm.kcl.dev/composition-resource-name": 'public-access-block'
}
_c.metadata.annotations["krm.kcl.dev/composition-resource-name"] = "s3-bucket"
_dyn1 = {
    "krm.kcl.dev/composition-resource-name" = "target-attachment-{}".format(i)
}
_dyn2 = {
    "krm.kcl.dev/composition-resource-name" = "sg-ingress-rule-{0}".format(i)
}
_dyn3 = {
    "krm.kcl.dev/composition-resource-name" = "rule-${name}"
}
_doc = """
"krm.kcl.dev/composition-resource-name" = "in-docstring"
"""
`
	got := esyaml.ExtractCrossplaneKCLResourceNames(src)
	want := []string{"public-access-block", "s3-bucket"}
	if !slices.Equal(got, want) {
		t.Fatalf("ExtractCrossplaneKCLResourceNames() = %#v, want %#v", got, want)
	}
	if ext := esyaml.ExtractCrossplaneKCLResourceNames("oci://registry.example.org/modules/s3:v0.0.1"); len(ext) != 0 {
		t.Fatalf("ExtractCrossplaneKCLResourceNames(external) = %#v, want empty", ext)
	}
}

func TestCrossplanePipelineIgnoresCommentsAndDedupesAcrossSteps(t *testing.T) {
	t.Parallel()

	row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: dedupe
spec:
  mode: Pipeline
  pipeline:
    - step: render
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: |
            # "krm.kcl.dev/composition-resource-name" = "commented-out"
            a = {
                "krm.kcl.dev/composition-resource-name" = "shared"  # "krm.kcl.dev/composition-resource-name" = "trailing"
            }
            b = {
                "krm.kcl.dev/composition-resource-name" = "dynamic-${suffix}"
            }
            c = """
            "krm.kcl.dev/composition-resource-name" = "docstring"
            """
            d = {
                "krm.kcl.dev/composition-resource-name" == "compared"
            }
    - step: patch
      functionRef:
        name: function-patch-and-transform
      input:
        kind: Resources
        resources:
          - name: shared
`, "dedupe")

	assertCompositionRow(t, row, 1, "shared")
}

func TestCrossplanePipelineMalformedShapesFailClosed(t *testing.T) {
	t.Parallel()

	row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: malformed
spec:
  mode: Pipeline
  pipeline:
    - not-a-map
    - step: no-input
      functionRef:
        name: function-kcl
    - step: bad-source
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source:
            - a
            - list
    - step: bad-template
      functionRef:
        name: function-go-templating
      input:
        inline:
          template:
            nested: map
`, "malformed")

	assertCompositionRow(t, row, 0, "")
	if got := row["pipeline_functions"]; got != "function-go-templating,function-kcl" {
		t.Errorf("pipeline_functions = %#v, want function-go-templating,function-kcl", got)
	}
}
