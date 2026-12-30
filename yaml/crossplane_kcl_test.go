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
    - step: http-cred
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: http://user:pass@example.com/org/kcl-http.k?token=secret#frag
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
    - step: oci-digest
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://user:secret@registry.example.org/org/kcl-s3@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef?token=t
    - step: oci-digest-sha512
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://registry.example.org/org/kcl-s3@sha512:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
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
			"http://example.com/org/kcl-http.k",
			"https://example.com/a,b/mod.k",
			"https://example.com/bare-query/mod.k",
			"oci://registry.example.org/org/kcl-s3:v1.0.0",
			"oci://registry.example.org/org/kcl-s3@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			"oci://registry.example.org/org/kcl-s3@sha512:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			"ssh://git.example.com/org/kcl-ssh.git",
		}
		got, ok := row["kcl_sources"].([]string)
		if !ok || !slices.Equal(got, want) {
			t.Fatalf("kcl_sources = %#v, want %#v", row["kcl_sources"], want)
		}
	})

	t.Run("malformed URLs, split-userinfo, bad SCP, and disallowed git inner schemes fail closed", func(t *testing.T) {
		t.Parallel()

		row := parseCrossplaneCompositionRow(t, `apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata:
  name: invalid-external
spec:
  mode: Pipeline
  pipeline:
    - step: empty-oci
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://
    - step: empty-git-prefix
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: "git::"
    - step: bad-port-url
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://example.com:badport/org/mod.k
    - step: trailing-colon-host
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://example.com:/org/mod.k
    - step: hostless-port-only-url
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://:8080/org/mod.k
    - step: trailing-space-url
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://example.com/org/mod.k extra
    - step: non-oci-sha256-digest
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://example.com/org/mod@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
    - step: oci-uppercase-digest
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://registry.example.org/org/kcl-s3@sha256:0123456789ABCDEF0123456789abcdef0123456789abcdef0123456789abcdef
    - step: oci-short-digest
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://registry.example.org/org/kcl-s3@sha256:012345
    - step: oci-multi-at-digest
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://registry.example.org/org/kcl-s3@v1@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
    - step: split-userinfo-empty-port
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://user:/pw@example.com/org/mod.k
    - step: split-userinfo-numeric-port
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://user:123/pw@example.com/org/mod.k
    - step: split-userinfo-query
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://secret-token?x=@example.com/org/mod.k
    - step: split-userinfo-port-query
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://secret-token:123?token=abc@example.com/org/mod.k
    - step: split-userinfo-fragment
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: https://secret-token#frag@example.com/org/mod.k
    - step: oci-fake-digest-userinfo
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: oci://user:123/pw@example.com/org/mod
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
    - step: cred-in-scp-path
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git@user:pass@example.com:org/mod.git
    - step: cred-in-git-prefix-scp-path
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git::git@token:secret@example.com:org/mod.git?ref=main
    - step: split-userinfo-scp-query
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git@user:secret?x=1@example.com:org/mod.git
    - step: split-userinfo-scp-fragment
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git@user:secret#frag@example.com:org/mod.git
    - step: split-userinfo-git-prefix-scp-query
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: git::git@token:secret?ref=main@example.com:org/mod.git
    - step: control-byte-scp
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: "git@example.com:org/mod.git\vsecret"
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
    - step: bad-oci
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: |
            oci://registry.example.org/org/kcl-s3:v1.0.0
            _x = { "krm.kcl.dev/composition-resource-name" = "should-not-extract" }
    - step: bad-scp
      functionRef:
        name: function-kcl
      input:
        kind: KCLInput
        spec:
          source: |
            git@example.com:org/kcl-mod.git
            second-line-without-spaces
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
_brace_only_template = {
    "krm.kcl.dev/composition-resource-name" = "rule-{name}"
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
_and_expr = {
    "krm.kcl.dev/composition-resource-name" = "prefix" and suffix
}
_kw_backslash = {
    "krm.kcl.dev/composition-resource-name" = "fallback-cont" or\
        other
}
_kw_quote = {
    "krm.kcl.dev/composition-resource-name" = "cond-quote" if"x"else"y"
}
_adjacent_dq = {
    "krm.kcl.dev/composition-resource-name" = "adj-dq" "b"
}
_adjacent_sq = {
    "krm.kcl.dev/composition-resource-name" = "adj-sq" 'b'
}
_repeat = {
    "krm.kcl.dev/composition-resource-name" = "x" * 2
}
_subscript = {
    "krm.kcl.dev/composition-resource-name" = "abc"[0]
}
_line_cont = {
    "krm.kcl.dev/composition-resource-name" = "s3-bucket-" \
        + name
}
_next_line_operator = {
    "krm.kcl.dev/composition-resource-name" = "static-before-next-line"
    + other
}
_comment_after = {
    "krm.kcl.dev/composition-resource-name" = "literal-with-comment" # + trailing comment
}
`
	got := esyaml.ExtractCrossplaneKCLResourceNames(src)
	want := []string{"literal-with-comment", "static-before-next-line", "static-bucket"}
	if !slices.Equal(got, want) {
		t.Fatalf("ExtractCrossplaneKCLResourceNames() = %#v, want %#v", got, want)
	}
}
