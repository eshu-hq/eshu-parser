// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"reflect"
	"testing"
	"time"

	"github.com/eshu-hq/eshu-parser/shared"
)

func TestParseTFVarsAllowlistScreening(t *testing.T) {
	t.Parallel()

	tfvarsPath := writeHCLTestFile(t, "secrets.tfvars", `region = "us-east-1"
aws_profile = "acme-qa"
account_id = "111122223333"
role_arn = "arn:aws:iam::111122223333:role/deploy"
environment = "qa"
bucket = "acme-qa-terraform-state"
key = "stack-a/terraform.tfstate"
replicas = 3
enabled = true
tf_version = ">= 1.5.0, < 2.0.0"
db_pass = "hunter2"
db_pass_num = 12345678
smtp_pwd = "hunter3"
smtp_pwd_flag = true
admin_password = "hunter4"
opaque_custom_secret = "hunter5"
unallowlisted_single_token = "db.internal.acme"
opaque_value = "s3cr3tvalue"
unallowlisted_note = "some arbitrary string"
workspace = "user:hunter2"
assume_role_arn = "not-an-arn"
project = "AKIAIOSFODNN7EXAMPLE"
stack = "sk_live_1234567890"
domain = "https://user:pass@example.com/path"
service = "has spaces secret phrase"
`)
	got, err := Parse(tfvarsPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse(secrets.tfvars) error = %v", err)
	}
	scalars, ok := got["tfvars_scalar_values"].(map[string]string)
	if !ok {
		t.Fatalf("tfvars_scalar_values = %T, want map[string]string", got["tfvars_scalar_values"])
	}
	want := map[string]string{
		"account_id":  "111122223333",
		"aws_profile": "acme-qa",
		"bucket":      "acme-qa-terraform-state",
		"enabled":     "true",
		"environment": "qa",
		"key":         "stack-a/terraform.tfstate",
		"region":      "us-east-1",
		"replicas":    "3",
		"role_arn":    "arn:aws:iam::111122223333:role/deploy",
		"tf_version":  ">= 1.5.0, < 2.0.0",
	}
	if !reflect.DeepEqual(scalars, want) {
		t.Fatalf("tfvars_scalar_values = %#v, want %#v", scalars, want)
	}
	withheld := []string{
		"db_pass", "db_pass_num", "smtp_pwd", "smtp_pwd_flag", "admin_password", "opaque_custom_secret",
		"unallowlisted_single_token", "opaque_value", "unallowlisted_note",
		"workspace", "assume_role_arn", "project", "stack", "domain", "service",
	}
	for _, k := range withheld {
		if val, leaked := scalars[k]; leaked {
			t.Fatalf("withheld tfvars key %q leaked value %q", k, val)
		}
	}

	// Bare opaque token under generic "key" must also be withheld.
	opaqueKeyPath := writeHCLTestFile(t, "opaque-key.tfvars", `key = "hunter2"
`)
	gotOpaqueKey, err := Parse(opaqueKeyPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse(opaque-key.tfvars) error = %v", err)
	}
	if scalars, exists := gotOpaqueKey["tfvars_scalar_values"]; exists {
		t.Fatalf("opaque key leaked into tfvars_scalar_values: %#v", scalars)
	}

	jsonPath := writeHCLTestFile(t, "secrets.tfvars.json", `{
  "region": "us-east-1",
  "aws_profile": "acme-qa",
  "account_id": "111122223333",
  "role_arn": "arn:aws:iam::111122223333:role/deploy",
  "environment": "qa",
  "bucket": "acme-qa-terraform-state",
  "key": "stack-a/terraform.tfstate",
  "replicas": 3,
  "enabled": true,
  "tf_version": ">= 1.5.0, < 2.0.0",
  "db_pass": "hunter2",
  "db_pass_num": 12345678,
  "smtp_pwd": "hunter3",
  "smtp_pwd_flag": true,
  "admin_password": "hunter4",
  "opaque_custom_secret": "hunter5",
  "unallowlisted_single_token": "db.internal.acme",
  "opaque_value": "s3cr3tvalue",
  "workspace": "user:hunter2",
  "assume_role_arn": "not-an-arn",
  "project": "AKIAIOSFODNN7EXAMPLE",
  "stack": "sk_live_1234567890",
  "domain": "https://user:pass@example.com/path"
}`)
	gotJSON, err := Parse(jsonPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse(secrets.tfvars.json) error = %v", err)
	}
	if !reflect.DeepEqual(gotJSON["tfvars_scalar_values"], want) {
		t.Fatalf("tfvars.json scalars = %#v, want %#v", gotJSON["tfvars_scalar_values"], want)
	}
}

func TestParseTFVarsHugeExponentNoHang(t *testing.T) {
	t.Parallel()

	tfvarsPath := writeHCLTestFile(t, "huge.tfvars", `region = "us-east-1"
replicas = 3
ratio = 1.5
huge = 1e100000000
tiny = 1e-100000000
`)
	start := time.Now()
	got, err := Parse(tfvarsPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse(huge.tfvars) error = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Parse(huge.tfvars) took %v, expected milliseconds", elapsed)
	}
	scalars, ok := got["tfvars_scalar_values"].(map[string]string)
	if !ok {
		t.Fatalf("tfvars_scalar_values = %T, want map[string]string", got["tfvars_scalar_values"])
	}
	want := map[string]string{
		"ratio":    "1.5",
		"region":   "us-east-1",
		"replicas": "3",
	}
	if !reflect.DeepEqual(scalars, want) {
		t.Fatalf("tfvars_scalar_values = %#v, want %#v", scalars, want)
	}

	jsonPath := writeHCLTestFile(t, "huge.tfvars.json", `{
  "region": "us-east-1",
  "replicas": 3,
  "ratio": 1.5,
  "huge": 1e100000000,
  "tiny": 1e-100000000
}`)
	startJSON := time.Now()
	gotJSON, err := Parse(jsonPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse(huge.tfvars.json) error = %v", err)
	}
	if elapsed := time.Since(startJSON); elapsed > 2*time.Second {
		t.Fatalf("Parse(huge.tfvars.json) took %v, expected milliseconds", elapsed)
	}
	if !reflect.DeepEqual(gotJSON["tfvars_scalar_values"], want) {
		t.Fatalf("tfvars.json scalars = %#v, want %#v", gotJSON["tfvars_scalar_values"], want)
	}
}

func TestParseTFVarsDynamicValuePrefixOnly(t *testing.T) {
	t.Parallel()

	tfvarsPath := writeHCLTestFile(t, "backend.tfvars", `key = "prod/terraform.tfstate"
domain = "mail.local.example.com"
bucket = "my-var.bucket"
stack = "see-module.stack"
prefix = "app/path.yaml"
project = "city.cty.example"
service = "var.state_key"
stage = "local.bucket"
tenant = "module.net.id"
tier = "path.module"
workspace = "terraform.workspace"
cluster = "cty.string"
namespace = "${var.env}/state"
app = "lower(x)"
`)
	got, err := Parse(tfvarsPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse(backend.tfvars) error = %v", err)
	}
	scalars, ok := got["tfvars_scalar_values"].(map[string]string)
	if !ok {
		t.Fatalf("tfvars_scalar_values = %T, want map[string]string", got["tfvars_scalar_values"])
	}
	want := map[string]string{
		"bucket":  "my-var.bucket",
		"domain":  "mail.local.example.com",
		"key":     "prod/terraform.tfstate",
		"prefix":  "app/path.yaml",
		"project": "city.cty.example",
		"stack":   "see-module.stack",
	}
	if !reflect.DeepEqual(scalars, want) {
		t.Fatalf("tfvars_scalar_values = %#v, want %#v", scalars, want)
	}
}

func TestParseTerraformRepoReferencesDeterministicTieBreak(t *testing.T) {
	t.Parallel()

	// Both app_repo and github_repo fire on the exact same line with the same name
	// when app_repo holds a GitHub URL, or two refs share (line_number, name).
	tfPath := writeHCLTestFile(t, "tiebreak.tf", `locals {
  same_line = { a = "https://github.com/acme/orders.git", b = "repo:acme/orders:ref:refs/heads/main" }
}
`)
	got, err := Parse(tfPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	refs := got["terraform_repo_references"].([]map[string]any)
	if len(refs) != 2 {
		t.Fatalf("len(terraform_repo_references) = %d, want 2: %#v", len(refs), refs)
	}
	// Tie on (line_number=2, name="acme/orders") must break deterministically on ref_kind:
	// "github_actions_oidc" < "github_repo".
	if refs[0]["ref_kind"] != "github_actions_oidc" || refs[1]["ref_kind"] != "github_repo" {
		t.Fatalf("tie-break order = [%v, %v], want [github_actions_oidc, github_repo]", refs[0]["ref_kind"], refs[1]["ref_kind"])
	}
}
