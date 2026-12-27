// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
	"github.com/eshu-hq/eshu-parser/shared"
)

func attrsOf(row map[string]any) map[string]any {
	attrs, _ := row["attributes"].(map[string]any)
	return attrs
}

func unknownOf(row map[string]any) []string {
	unknown, _ := row["unknown_attributes"].([]string)
	return unknown
}

// F1: a map/object attribute in JSON twin must stay an attribute, never a
// nested block, so secrets inside maps never become attribute values.
func TestJSONNativeTwinAppSettingsSecretNotLeaked(t *testing.T) {
	t.Parallel()
	native := parseHCLFixture(t, "main.tf", `
resource "azurerm_linux_web_app" "app" {
  name         = "app1"
  app_settings = { DB_PASSWORD = "plain-secret-1" }
}
`)
	jsonGot := parseHCLFixture(t, "main.tf.json", `{
  "resource": {"azurerm_linux_web_app": {"app": {
    "name": "app1",
    "app_settings": {"DB_PASSWORD": "plain-secret-1"}
  }}}
}`)
	for name, got := range map[string]map[string]any{"native": native, "json": jsonGot} {
		row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "azurerm_linux_web_app.app")
		if !slices.Contains(unknownOf(row), "app_settings") {
			t.Fatalf("%s unknown_attributes = %#v, want app_settings", name, unknownOf(row))
		}
		if _, ok := attrsOf(row)["app_settings.DB_PASSWORD"]; ok {
			t.Fatalf("%s leaked app_settings.DB_PASSWORD: %#v", name, attrsOf(row))
		}
		if dump := fmt.Sprintf("%#v", row); strings.Contains(dump, "plain-secret-1") {
			t.Fatalf("%s secret leaked in row: %s", name, dump)
		}
	}
	nRow := parsertest.AssertBucketItemByName(t, native, "terraform_resources", "azurerm_linux_web_app.app")
	jRow := parsertest.AssertBucketItemByName(t, jsonGot, "terraform_resources", "azurerm_linux_web_app.app")
	if !reflect.DeepEqual(attrsOf(nRow), attrsOf(jRow)) || !slices.Equal(unknownOf(nRow), unknownOf(jRow)) {
		t.Fatalf("twin mismatch native attrs=%#v unknown=%#v json attrs=%#v unknown=%#v",
			attrsOf(nRow), unknownOf(nRow), attrsOf(jRow), unknownOf(jRow))
	}
}

// F1: tags_all is not in any old allowlist, so JSON twin must match native.
func TestJSONNativeTwinTagsAll(t *testing.T) {
	t.Parallel()
	native := parseHCLFixture(t, "main.tf", `
resource "aws_s3_bucket" "b" {
  bucket   = "b1"
  tags_all = { env = "prod" }
}
`)
	jsonGot := parseHCLFixture(t, "main.tf.json",
		`{"resource": {"aws_s3_bucket": {"b": {"bucket": "b1", "tags_all": {"env": "prod"}}}}}`)
	nRow := parsertest.AssertBucketItemByName(t, native, "terraform_resources", "aws_s3_bucket.b")
	jRow := parsertest.AssertBucketItemByName(t, jsonGot, "terraform_resources", "aws_s3_bucket.b")
	if !reflect.DeepEqual(attrsOf(nRow), attrsOf(jRow)) {
		t.Fatalf("attributes twin mismatch native=%#v json=%#v", attrsOf(nRow), attrsOf(jRow))
	}
	if !slices.Equal(unknownOf(nRow), unknownOf(jRow)) || !slices.Contains(unknownOf(jRow), "tags_all") {
		t.Fatalf("unknown twin mismatch native=%#v json=%#v, want tags_all", unknownOf(nRow), unknownOf(jRow))
	}
}

// F1: non-identifier map keys must not silently drop the whole attribute.
func TestJSONKubernetesConfigMapDataDottedKey(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "resource": {"kubernetes_config_map": {"cm": {
    "metadata": [{"name": "cm1"}],
    "data": {"app.properties": "k=v"}
  }}}
}`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "kubernetes_config_map.cm")
	if !slices.Contains(unknownOf(row), "data") {
		t.Fatalf("unknown_attributes = %#v, want data (dotted-key map must survive)", unknownOf(row))
	}
}

// F2: array forms, duplicate top-level keys, and "//" comments everywhere.
func TestJSONArraysDuplicatesAndComments(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "//": "top comment",
  "resource": [{"aws_s3_bucket": {"a": {"bucket": "b1", "//": "inside body"}}}],
  "resource": {"aws_s3_bucket": {"//": "name level", "b": {"bucket": "b2"}}},
  "data": {"aws_ami": [{"latest": {"most_recent": true}}]}
}`)
	parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.a")
	parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.b")
	parsertest.AssertBucketItemByName(t, got, "terraform_data_sources", "aws_ami.latest")
	for _, bucket := range []string{"terraform_resources", "terraform_data_sources"} {
		rows, _ := got[bucket].([]map[string]any)
		for _, row := range rows {
			if name, _ := row["name"].(string); strings.Contains(name, "//") {
				t.Fatalf("phantom // row in %s: %#v", bucket, row)
			}
		}
	}
	if rows, _ := got["terraform_resources"].([]map[string]any); len(rows) != 2 {
		t.Fatalf("terraform_resources = %#v, want exactly 2 rows", rows)
	}
}

// The "//"-diagnostic filter must stay narrow: a real block whose body
// value is mistyped still fails the parse instead of being swallowed.
func TestJSONMistypedBlockBodyStillErrors(t *testing.T) {
	t.Parallel()
	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "main.tf.json")
	writeTestFile(t, filePath, `{"resource": {"aws_s3_bucket": {"b": "oops"}}}`)
	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v", err)
	}
	if _, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{}); err == nil {
		t.Fatal("ParsePath error = nil, want mistyped block body to fail")
	}
}

// F5: valid JSON control-character escapes parse cleanly.
func TestJSONControlCharacterEscapes(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json",
		`{"resource": {"aws_s3_bucket": {"b": {"bucket": "x\u0007y\by\fz\u000bq"}}}}`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.b")
	want := "x\u0007y\by\fz\vq"
	if attrsOf(row)["bucket"] != want {
		t.Fatalf("bucket = %q, want %q", attrsOf(row)["bucket"], want)
	}
	// "//" inside a resource body must not produce an HCL syntax error.
	got2 := parseHCLFixture(t, "main.tf.json",
		`{"resource": {"aws_s3_bucket": {"b": {"//": "c", "bucket": "b1"}}}}`)
	parsertest.AssertBucketItemByName(t, got2, "terraform_resources", "aws_s3_bucket.b")
}

// F4: line numbers come from the original JSON file. Line layout below is
// fixed: terraform=2, required_version=3, bucket resource name=7, env=13.
func TestJSONOriginalLineNumbers(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "terraform": {
    "required_version": ">= 1.5"
  },
  "resource": {
    "aws_s3_bucket": {
      "logs": {
        "bucket": "b1"
      }
    }
  },
  "variable": {
    "env": {
      "default": "prod"
    }
  }
}
`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.logs")
	if row["line_number"] != 7 {
		t.Fatalf("resource line_number = %#v, want 7", row["line_number"])
	}
	v := parsertest.AssertBucketItemByName(t, got, "terraform_variables", "env")
	if v["line_number"] != 13 {
		t.Fatalf("variable line_number = %#v, want 13", v["line_number"])
	}
	ev, ok := got["iac_runtime_evidence"].(shared.RuntimeEvidence)
	if !ok || len(ev.Values) != 1 {
		t.Fatalf("iac_runtime_evidence = %#v", got["iac_runtime_evidence"])
	}
	if ev.Values[0].SourceKind != "terraform_required_version" || ev.Values[0].Line != 3 {
		t.Fatalf("runtime evidence = %+v, want terraform_required_version line 3", ev.Values[0])
	}
}

// F3: enabled only from lifecycle {}; a real provider attribute named
// enabled stays a plain attribute.
func TestLifecycleEnabledOnly(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf", `
resource "aws_cloudfront_distribution" "cdn" {
  enabled = true
}
resource "aws_s3_bucket" "b" {
  bucket = "b1"
  lifecycle {
    enabled = var.create
  }
}
data "aws_ami" "ubuntu" {
  most_recent = true
  lifecycle {
    enabled = var.create
  }
}
ephemeral "random_password" "db" {
  length = 16
  lifecycle {
    enabled = var.create
  }
}
module "app" {
  source = "./app"
  lifecycle {
    enabled = var.create
  }
}
module "plain" {
  source  = "./plain"
  enabled = true
}
`)
	cdn := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_cloudfront_distribution.cdn")
	if attrsOf(cdn)["enabled"] != "true" {
		t.Fatalf("cloudfront attributes = %#v, want enabled=true attribute", attrsOf(cdn))
	}
	if cdn["enabled"] != nil || cdn["enabled_expression"] != nil {
		t.Fatalf("cloudfront top-level enabled mislabeled as meta: %#v", cdn)
	}
	for _, tc := range []struct{ bucket, name string }{
		{"terraform_resources", "aws_s3_bucket.b"},
		{"terraform_data_sources", "aws_ami.ubuntu"},
		{"terraform_ephemeral_resources", "random_password.db"},
		{"terraform_modules", "app"},
	} {
		row := parsertest.AssertBucketItemByName(t, got, tc.bucket, tc.name)
		gotEnabled, _ := row["enabled"].(string)
		gotExpr, _ := row["enabled_expression"].(string)
		if !strings.Contains(gotEnabled, "var.create") || !strings.Contains(gotExpr, "var.create") {
			t.Fatalf("%s/%s lifecycle enabled = %#v / %#v, want var.create", tc.bucket, tc.name, row["enabled"], row["enabled_expression"])
		}
	}
	plain := parsertest.AssertBucketItemByName(t, got, "terraform_modules", "plain")
	if plain["enabled"] != nil || plain["enabled_expression"] != nil {
		t.Fatalf("module input enabled mislabeled as meta: %#v", plain)
	}
}

// Whole-string JSON interpolations keep native reference-capture shape.
func TestJSONCognitoLambdaConfigReferences(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "resource": {"aws_cognito_user_pool": {"pool": {
    "name": "users",
    "lambda_config": [{"user_migration": "${module.user_migration_lambda.arn}"}]
  }}}
}`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_cognito_user_pool.pool")
	refs, _ := row["attribute_references"].(map[string]any)
	if refs["lambda_config.user_migration"] != "module.user_migration_lambda.arn" {
		t.Fatalf("attribute_references = %#v, want lambda_config.user_migration traversal", refs)
	}
	if !slices.Contains(unknownOf(row), "lambda_config.user_migration") {
		t.Fatalf("unknown_attributes = %#v, want lambda_config.user_migration", unknownOf(row))
	}
}

// F3 in JSON syntax: lifecycle enabled parses, top-level enabled does not.
func TestLifecycleEnabledJSON(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "resource": {
    "aws_s3_bucket": {"b": {"bucket": "b1", "lifecycle": [{"enabled": "${var.create}"}]}},
    "aws_cloudfront_distribution": {"cdn": {"enabled": true}}
  },
  "module": {"plain": {"source": "./plain", "enabled": true}}
}`)
	b := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.b")
	if s, _ := b["enabled"].(string); !strings.Contains(s, "var.create") {
		t.Fatalf("json lifecycle enabled = %#v, want var.create", b["enabled"])
	}
	cdn := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_cloudfront_distribution.cdn")
	if attrsOf(cdn)["enabled"] != "true" || cdn["enabled"] != nil {
		t.Fatalf("json cloudfront = %#v, want attributes.enabled only", cdn)
	}
	plain := parsertest.AssertBucketItemByName(t, got, "terraform_modules", "plain")
	if plain["enabled"] != nil || plain["enabled_expression"] != nil {
		t.Fatalf("json module input enabled mislabeled: %#v", plain)
	}
}
