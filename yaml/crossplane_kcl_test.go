// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml_test

import (
	"slices"
	"testing"

	esyaml "github.com/eshu-hq/eshu-parser/yaml"
)

func TestCrossplanePipelineExternalKCLSanitizationSchemesAndNewlines(t *testing.T) {
	t.Parallel()

	t.Run("strips embedded credentials, query strings, and fragments across schemes and preserves commas", func(t *testing.T) {
		t.Parallel()

		row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: schemes
spec:
  mode: Pipeline
  pipeline:
    - step: oci-cred
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://user:topsecret@registry.example.org/org/kcl-s3:v1.0.0?token=abc#frag
    - step: https-comma
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://tok:sec@example.com/a,b/mod.k?access_token=secret
    - step: git-https
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git::https://bot:pwd@example.com/org/kcl-mod.git?token=xyz
    - step: git-scp
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git@example.com:org/kcl-mod.git?token=secret#frag
    - step: git-prefix-scp
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git::git@example.com:org/kcl-prefixed.git?ref=main#sec
    - step: bare-query
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://example.com/bare-query/mod.k?
    - step: ssh-block-scalar
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: |
            ssh://user:pass@git.example.com/org/kcl-ssh.git
`, "schemes")

		assertCompositionRow(t, row, 0, "")
		want := []string{
			"git::git@example.com:org/kcl-prefixed.git",
			"git::https://example.com/org/kcl-mod.git",
			"git@example.com:org/kcl-mod.git",
			"https://example.com/a,b/mod.k",
			"https://example.com/bare-query/mod.k",
			"oci://registry.example.org/org/kcl-s3:v1.0.0",
			"ssh://git.example.com/org/kcl-ssh.git",
		}
		got, ok := row["kcl_sources"].([]string)
		if !ok || !slices.Equal(got, want) {
			t.Fatalf("kcl_sources = %#v, want %#v", row["kcl_sources"], want)
		}
	})

	t.Run("malformed SCP and disallowed git inner schemes fail closed", func(t *testing.T) {
		t.Parallel()

		row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: invalid-external
spec:
  mode: Pipeline
  pipeline:
    - step: empty-scp
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git@
    - step: no-path-scp
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git@example.com
    - step: empty-host-scp
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git@:org/repo.git
    - step: empty-repo-scp
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: "git@example.com:"
    - step: whitespace-scp
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git@example.com:org/repo.git extra
    - step: nested-git-prefix
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git::git::https://example.com/org/mod.git
    - step: disallowed-inner-scheme
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git::ftp://example.com/org/mod.git
`, "invalid-external")

		assertCompositionRow(t, row, 0, "")
		if _, present := row["kcl_sources"]; present {
			t.Fatalf("malformed external sources unexpectedly emitted kcl_sources: %#v", row["kcl_sources"])
		}
	})

	t.Run("multiline source starting with external prefix omits kcl_sources and fails closed", func(t *testing.T) {
		t.Parallel()

		row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: multiline-external
spec:
  mode: Pipeline
  pipeline:
    - step: bad
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: |
            oci://registry.example.org/org/kcl-s3:v1.0.0
            _x = { "krm.kcl.dev/composition-resource-name" = "should-not-extract" }
`, "multiline-external")

		assertCompositionRow(t, row, 0, "")
		if _, present := row["kcl_sources"]; present {
			t.Fatalf("multiline external source unexpectedly emitted kcl_sources: %#v", row["kcl_sources"])
		}
	})
}

func TestExtractCrossplaneKCLResourceNamesRejectsDynamicTrailingExpressions(t *testing.T) {
	t.Parallel()

	src := `
_static = {
    "krm.kcl.dev/composition-resource-name" = "static-bucket"
}
_concat = {
    "krm.kcl.dev/composition-resource-name" = "target-attachment-" + "{}".format(i)
}
_concat_var = {
    "krm.kcl.dev/composition-resource-name" = "s3-bucket-" + name
}
_percent = {
    "krm.kcl.dev/composition-resource-name" = "s3-bucket-%s" % name
}
_join = {
    "krm.kcl.dev/composition-resource-name" = "-".join([a, b])
}
_cond = {
    "krm.kcl.dev/composition-resource-name" = "primary" if enabled else "secondary"
}
_or_expr = {
    "krm.kcl.dev/composition-resource-name" = "fallback" or other
}
_repeat = {
    "krm.kcl.dev/composition-resource-name" = "x" * 2
}
_subscript = {
    "krm.kcl.dev/composition-resource-name" = "abc"[0]
}
_comment_after = {
    "krm.kcl.dev/composition-resource-name" = "literal-with-comment" # + trailing comment
}
`
	got := esyaml.ExtractCrossplaneKCLResourceNames(src)
	want := []string{"literal-with-comment", "static-bucket"}
	if !slices.Equal(got, want) {
		t.Fatalf("ExtractCrossplaneKCLResourceNames() = %#v, want %#v", got, want)
	}
}
