// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl_test

import (
	"path/filepath"
	"slices"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

// Finding 1: a JSON template with no variables must not become a literal.
func TestJSONStringTemplateFunctionCallIsUnknown(t *testing.T) {
	t.Parallel()
	native := parseHCLFixture(t, "main.tf", `
resource "aws_iam_policy" "p" {
  policy = jsonencode({ Version = "2012-10-17" })
}
`)
	jsonGot := parseHCLFixture(t, "main.tf.json", `{
  "resource": {"aws_iam_policy": {"p": {
    "policy": "${jsonencode({\"Version\":\"2012-10-17\"})}"
  }}}
}`)
	for name, got := range map[string]map[string]any{"native": native, "json": jsonGot} {
		row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_iam_policy.p")
		if !slices.Contains(unknownOf(row), "policy") {
			t.Fatalf("%s unknown_attributes = %#v, want policy", name, unknownOf(row))
		}
		if _, ok := attrsOf(row)["policy"]; ok {
			t.Fatalf("%s attributes[policy] = %#v, want absent", name, attrsOf(row)["policy"])
		}
	}
}

func TestJSONStringTemplateUpperIsUnknown(t *testing.T) {
	t.Parallel()
	jsonGot := parseHCLFixture(t, "main.tf.json", `{
  "resource": {"aws_s3_bucket": {"b": {
    "bucket": "b1",
    "desc": "${upper(\"x\")}"
  }}}
}`)
	row := parsertest.AssertBucketItemByName(t, jsonGot, "terraform_resources", "aws_s3_bucket.b")
	if !slices.Contains(unknownOf(row), "desc") {
		t.Fatalf("unknown_attributes = %#v, want desc", unknownOf(row))
	}
	if _, ok := attrsOf(row)["desc"]; ok {
		t.Fatalf("attributes[desc] = %#v, want absent", attrsOf(row)["desc"])
	}
}

func TestJSONStringEscapedDollarIsLiteral(t *testing.T) {
	t.Parallel()
	native := parseHCLFixture(t, "main.tf", `
resource "aws_s3_bucket" "b" {
  bucket         = "b1"
  literal_dollar = "$${x}"
}
`)
	jsonGot := parseHCLFixture(t, "main.tf.json", `{
  "resource": {"aws_s3_bucket": {"b": {
    "bucket": "b1",
    "literal_dollar": "$${x}"
  }}}
}`)
	for name, got := range map[string]map[string]any{"native": native, "json": jsonGot} {
		row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.b")
		if attrsOf(row)["literal_dollar"] != "${x}" {
			t.Fatalf("%s literal_dollar = %#v, want ${x}", name, attrsOf(row)["literal_dollar"])
		}
	}
}

// Finding 2: metaArgumentText must not mangle native or JSON expressions.
func TestMetaArgumentNativeBinaryOpPreservesClosingQuote(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf", `
resource "aws_s3_bucket" "b" {
  bucket = "b1"
  lifecycle {
    enabled = var.mode == "on"
  }
}
`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.b")
	if row["enabled"] != `var.mode == "on"` {
		t.Fatalf("enabled = %#v, want %q", row["enabled"], `var.mode == "on"`)
	}
}

func TestMetaArgumentJSONMultiPartTemplateNotMangled(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "resource": {"aws_s3_bucket": {"b": {
    "bucket": "b1",
    "count": "${var.a}${var.b}"
  }}}
}`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.b")
	if row["count"] == `var.a}${var.b` {
		t.Fatalf("count mangled to %#v", row["count"])
	}
	if row["count"] != `${var.a}${var.b}` {
		t.Fatalf("count = %#v, want %q", row["count"], `${var.a}${var.b}`)
	}
}

func TestMetaArgumentJSONLifecycleBinaryOpMatchesNative(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "resource": {"aws_s3_bucket": {"b": {
    "bucket": "b1",
    "lifecycle": [{"enabled": "${var.x == \"y\"}"}]
  }}}
}`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.b")
	if row["enabled"] != `var.x == "y"` {
		t.Fatalf("enabled = %#v, want %q", row["enabled"], `var.x == "y"`)
	}
}

// Finding 3: a key merely ending in "//" is not a comment.
func TestJSONKeyEndingInSlashesStillErrors(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		`{"resource": {"x\"//": "oops"}}`,
		`{"resource": {"aws_s3_bucket": {"a\"//": "oops"}}}`,
	} {
		repoRoot := t.TempDir()
		filePath := filepath.Join(repoRoot, "main.tf.json")
		writeTestFile(t, filePath, body)
		engine, err := parser.DefaultEngine()
		if err != nil {
			t.Fatalf("parser.DefaultEngine() error = %v", err)
		}
		if _, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{}); err == nil {
			t.Fatalf("ParsePath(%s) error = nil, want parse failure", body)
		}
	}
}

func TestJSONGenuineCommentsStillIgnored(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "//": "top",
  "resource": {
    "//": "type level",
    "aws_s3_bucket": {
      "//": "name level",
      "b": {"//": "inside body", "bucket": "b1"}
    }
  }
}`)
	parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.b")
}
