// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func parseHCLFixture(t *testing.T, name, body string) map[string]any {
	t.Helper()
	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, name)
	writeTestFile(t, filePath, body)
	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v", err)
	}
	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath(%s) error = %v", name, err)
	}
	return got
}

func stringSliceField(t *testing.T, row map[string]any, key string) []string {
	t.Helper()
	v, ok := row[key].([]string)
	if !ok {
		t.Fatalf("%s = %#v (%T), want []string", key, row[key], row[key])
	}
	return v
}

func TestOpenTofuRegistryAdmission(t *testing.T) {
	t.Parallel()
	reg := parser.DefaultRegistry()
	for _, p := range []string{"main.tofu", "main.tf.json", "main.tofu.json", "MAIN.TF.JSON"} {
		def, ok := reg.LookupByPath(p)
		if !ok || def.ParserKey != "hcl" {
			t.Fatalf("LookupByPath(%q) = %q ok=%v, want hcl", p, def.ParserKey, ok)
		}
	}
	if def, ok := reg.LookupByPath("prod.tfvars.json"); !ok || def.ParserKey != "tfvars" {
		t.Fatalf("LookupByPath(prod.tfvars.json) = %q ok=%v, want tfvars", def.ParserKey, ok)
	}
}

func TestOpenTofuEphemeralAndSensitiveRedaction(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tofu", `
terraform {
  required_providers {
    aws = { source = "hashicorp/aws" }
  }
}
ephemeral "random_password" "db" {
  length = 16
  lifecycle {
    enabled = true
  }
}
resource "aws_db_instance" "main" {
  provider     = aws.west
  identifier   = "db1"
  username     = "${var.user}"
  password     = "hunter2-secret"
  password_wo  = "wo-secret"
  lifecycle {
    enabled = var.on
  }
}
resource "example_widget" "w" {
  name       = "visible"
  api_key_wo = "custom-secret"
}
`)
	eph := parsertest.AssertBucketItemByName(t, got, "terraform_ephemeral_resources", "random_password.db")
	if eph["resource_type"] != "random_password" || eph["resource_name"] != "db" {
		t.Fatalf("ephemeral identity = %#v", eph)
	}
	if eph["enabled"] == nil && eph["enabled_expression"] == nil {
		t.Fatalf("ephemeral enabled missing: %#v", eph)
	}
	db := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_db_instance.main")
	if db["provider_local_name"] != "aws" {
		t.Fatalf("provider_local_name = %#v, want aws", db["provider_local_name"])
	}
	attrs, _ := db["attributes"].(map[string]any)
	if attrs["identifier"] != "db1" {
		t.Fatalf("attributes = %#v, want identifier db1", attrs)
	}
	if _, ok := attrs["password"]; ok {
		t.Fatalf("password leaked into attributes: %#v", attrs)
	}
	if _, ok := attrs["password_wo"]; ok {
		t.Fatalf("password_wo leaked into attributes: %#v", attrs)
	}
	if dump := fmt.Sprintf("%#v", db); strings.Contains(dump, "hunter2-secret") || strings.Contains(dump, "wo-secret") {
		t.Fatalf("secret leaked in row: %s", dump)
	}
	redacted := stringSliceField(t, db, "redacted_attributes")
	if !slices.Contains(redacted, "password") || !slices.Contains(redacted, "password_wo") {
		t.Fatalf("redacted_attributes = %#v, want password,password_wo", redacted)
	}
	if !slices.IsSorted(redacted) {
		t.Fatalf("redacted_attributes not sorted: %#v", redacted)
	}
	wo := stringSliceField(t, db, "write_only_attributes")
	if !slices.Contains(wo, "password_wo") {
		t.Fatalf("write_only_attributes = %#v, want password_wo", wo)
	}
	unknown, _ := db["unknown_attributes"].([]string)
	if !slices.Contains(unknown, "username") {
		t.Fatalf("unknown_attributes = %#v, want username (interpolated)", unknown)
	}
	if slices.Contains(unknown, "provider") {
		t.Fatalf("provider must be excluded from unknown_attributes: %#v", unknown)
	}
	if db["enabled"] == nil && db["enabled_expression"] == nil {
		t.Fatalf("enabled missing on resource: %#v", db)
	}
	w := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "example_widget.w")
	wattrs, _ := w["attributes"].(map[string]any)
	if wattrs["name"] != "visible" {
		t.Fatalf("widget attributes = %#v", wattrs)
	}
	if dump := fmt.Sprintf("%#v", w); strings.Contains(dump, "custom-secret") {
		t.Fatalf("_wo secret leaked for unknown type: %s", dump)
	}
	if wo := stringSliceField(t, w, "write_only_attributes"); !slices.Contains(wo, "api_key_wo") {
		t.Fatalf("widget write_only = %#v, want api_key_wo", wo)
	}
}

func TestTerraformJSONSyntaxParity(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "terraform": {"required_providers": {"aws": {"source": "hashicorp/aws", "version": "~> 5.0"}}, "backend": {"s3": {"bucket": "st", "key": "k", "use_lockfile": true}}},
  "resource": {"aws_s3_bucket": {"logs": {"bucket": "my-logs", "versioning": [{"enabled": true}]}}},
  "data": {"aws_ami": {"ubuntu": {"most_recent": true}}},
  "ephemeral": {"random_password": {"db": {"length": 16}}},
  "variable": {"env": {"type": "string", "default": "prod"}},
  "output": {"bucket": {"value": "my-logs"}},
  "module": {"vpc": {"source": "./vpc"}},
  "provider": {"aws": {"region": "us-east-1"}},
  "locals": {"name": "x"},
  "import": [{"to": "aws_s3_bucket.logs", "id": "my-logs"}],
  "moved": [{"from": "aws_s3_bucket.old", "to": "aws_s3_bucket.logs"}],
  "removed": [{"from": "aws_s3_bucket.gone", "lifecycle": [{"destroy": true}]}],
  "check": {"health": {"assert": [{"condition": "true", "error_message": "bad"}]}}
}`)
	b := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.logs")
	attrs, _ := b["attributes"].(map[string]any)
	if attrs["bucket"] != "my-logs" || attrs["versioning.enabled"] != "true" {
		t.Fatalf("json resource attributes = %#v", attrs)
	}
	parsertest.AssertBucketItemByName(t, got, "terraform_data_sources", "aws_ami.ubuntu")
	parsertest.AssertBucketItemByName(t, got, "terraform_ephemeral_resources", "random_password.db")
	parsertest.AssertBucketItemByName(t, got, "terraform_variables", "env")
	parsertest.AssertBucketItemByName(t, got, "terraform_outputs", "bucket")
	parsertest.AssertBucketItemByName(t, got, "terraform_modules", "vpc")
	parsertest.AssertBucketItemByName(t, got, "terraform_providers", "aws")
	parsertest.AssertBucketItemByName(t, got, "terraform_locals", "name")
	parsertest.AssertBucketItemByName(t, got, "terraform_blocks", "terraform")
	parsertest.AssertBucketItemByName(t, got, "terraform_imports", "aws_s3_bucket.logs")
	parsertest.AssertBucketItemByName(t, got, "terraform_checks", "health")
	backend := parsertest.AssertBucketItemByName(t, got, "terraform_backends", "s3")
	if backend["use_lockfile"] != true {
		t.Fatalf("use_lockfile = %#v, want true", backend["use_lockfile"])
	}
	if len(got["terraform_moved_blocks"].([]map[string]any)) != 1 {
		t.Fatalf("moved = %#v", got["terraform_moved_blocks"])
	}
	if len(got["terraform_removed_blocks"].([]map[string]any)) != 1 {
		t.Fatalf("removed = %#v", got["terraform_removed_blocks"])
	}
	// .tofu.json dispatches the same way.
	got2 := parseHCLFixture(t, "main.tofu.json", `{"resource": {"aws_s3_bucket": {"b": {"bucket": "x"}}}}`)
	parsertest.AssertBucketItemByName(t, got2, "terraform_resources", "aws_s3_bucket.b")
}

func TestModernBackendsAndCloud(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "backend.tf", `
terraform {
  backend "s3" {
    bucket       = "b"
    key          = "k"
    use_lockfile = true
  }
}
terraform {
  backend "gcs" {
    bucket = "gb"
    prefix = "p"
  }
}
terraform {
  backend "azurerm" {
    storage_account_name = "sa"
    container_name       = "c"
    resource_group_name  = "rg"
    key                  = "k"
    use_azuread_auth     = true
  }
}
terraform {
  backend "remote" {
    hostname     = "app.terraform.io"
    organization = "org"
    workspaces {
      name = "prod"
    }
  }
}
terraform {
  cloud {
    organization = "my-org"
    hostname     = "app.terraform.io"
    workspaces {
      name    = "ws1"
      tags    = ["app"]
      project = "proj"
    }
  }
}
`)
	s3 := parsertest.AssertBucketItemByName(t, got, "terraform_backends", "s3")
	if s3["use_lockfile"] != true || s3["use_lockfile_is_literal"] != true {
		t.Fatalf("s3 = %#v", s3)
	}
	gcs := parsertest.AssertBucketItemByName(t, got, "terraform_backends", "gcs")
	if gcs["bucket"] != "gb" || gcs["prefix"] != "p" {
		t.Fatalf("gcs = %#v", gcs)
	}
	az := parsertest.AssertBucketItemByName(t, got, "terraform_backends", "azurerm")
	if az["storage_account_name"] != "sa" || az["container_name"] != "c" || az["use_azuread_auth"] != true {
		t.Fatalf("azurerm = %#v", az)
	}
	rem := parsertest.AssertBucketItemByName(t, got, "terraform_backends", "remote")
	if rem["organization"] != "org" || rem["workspace"] != "prod" {
		t.Fatalf("remote = %#v", rem)
	}
	cloud := parsertest.AssertBucketItemByName(t, got, "terraform_backends", "cloud")
	if cloud["backend_kind"] != "cloud" || cloud["organization"] != "my-org" || cloud["workspace"] != "ws1" {
		t.Fatalf("cloud = %#v", cloud)
	}
}

func TestRemoteStateRemoteBackendConfig(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf", `
data "terraform_remote_state" "shared" {
  backend = "remote"
  config = {
    hostname     = "app.terraform.io"
    organization = "org"
    token        = "should-not-leak"
    workspaces   = { name = "prod" }
  }
}
`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_data_sources", "terraform_remote_state.shared")
	cfg, _ := row["remote_state_config"].(map[string]any)
	loc, _ := row["remote_state_locator"].(map[string]any)
	merged := fmt.Sprintf("%#v %#v", cfg, loc)
	if !strings.Contains(merged, "app.terraform.io") || !strings.Contains(merged, "org") || !strings.Contains(merged, "prod") {
		t.Fatalf("remote state config missing remote keys: cfg=%#v loc=%#v", cfg, loc)
	}
	if strings.Contains(merged, "should-not-leak") {
		t.Fatalf("token leaked: %s", merged)
	}
}

func TestEncryptionBlockMetadataOnly(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf", `
terraform {
  encryption {
    key_provider "pbkdf2" "main" {
      passphrase = "super-secret-pass"
    }
    method "aes_gcm" "main" {
      keys = key_provider.pbkdf2.main
    }
  }
}
`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_blocks", "terraform")
	if row["has_encryption"] != true {
		t.Fatalf("has_encryption = %#v", row)
	}
	if dump := fmt.Sprintf("%#v", row); strings.Contains(dump, "super-secret-pass") {
		t.Fatalf("passphrase leaked: %s", dump)
	}
	kps := fmt.Sprintf("%#v", row["encryption_key_providers"])
	if !strings.Contains(kps, "pbkdf2") {
		t.Fatalf("encryption_key_providers = %s", kps)
	}
	ms := fmt.Sprintf("%#v", row["encryption_methods"])
	if !strings.Contains(ms, "aes_gcm") {
		t.Fatalf("encryption_methods = %s", ms)
	}
}

func TestCRLFAndCommentsInResource(t *testing.T) {
	t.Parallel()
	body := "resource \"aws_s3_bucket\" \"logs\" {\r\n  # a comment\r\n  bucket = \"my-bucket\" // trailing\r\n  /* block */\r\n}\r\n"
	got := parseHCLFixture(t, "main.tf", body)
	b := parsertest.AssertBucketItemByName(t, got, "terraform_resources", "aws_s3_bucket.logs")
	attrs, _ := b["attributes"].(map[string]any)
	if attrs["bucket"] != "my-bucket" {
		t.Fatalf("attributes = %#v", attrs)
	}
}

func TestTerraformJSONEncryptionAndCloud(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf.json", `{
  "terraform": {
    "encryption": {
      "key_provider": {"pbkdf2": {"main": {"passphrase": "json-secret"}}},
      "method": {"aes_gcm": {"main": {}}}
    },
    "cloud": {"organization": "org", "workspaces": {"name": "ws"}}
  }
}`)
	row := parsertest.AssertBucketItemByName(t, got, "terraform_blocks", "terraform")
	if row["has_encryption"] != true {
		t.Fatalf("json has_encryption missing: %#v", row)
	}
	if dump := fmt.Sprintf("%#v", row); strings.Contains(dump, "json-secret") {
		t.Fatalf("json passphrase leaked: %s", dump)
	}
	cloud := parsertest.AssertBucketItemByName(t, got, "terraform_backends", "cloud")
	if cloud["organization"] != "org" || cloud["workspace"] != "ws" {
		t.Fatalf("json cloud = %#v", cloud)
	}
}

func TestEnabledOnDataAndModule(t *testing.T) {
	t.Parallel()
	got := parseHCLFixture(t, "main.tf", `
data "aws_ami" "ubuntu" {
  most_recent = true
  lifecycle {
    enabled = true
  }
}
module "vpc" {
  source = "./vpc"
  count  = 1
  lifecycle {
    enabled = var.on
  }
}
`)
	d := parsertest.AssertBucketItemByName(t, got, "terraform_data_sources", "aws_ami.ubuntu")
	if d["enabled"] == nil && d["enabled_expression"] == nil {
		t.Fatalf("data enabled missing: %#v", d)
	}
	m := parsertest.AssertBucketItemByName(t, got, "terraform_modules", "vpc")
	if m["enabled"] == nil && m["enabled_expression"] == nil {
		t.Fatalf("module enabled missing: %#v", m)
	}
}
