// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"reflect"
	"testing"
	"time"

	"github.com/eshu-hq/eshu-parser/shared"
)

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
file = "my-var.json"
mod_note = "see-module.txt"
path_note = "app/path.yaml"
cty_note = "city.cty.example"
dyn_var = "var.state_key"
dyn_local = "local.bucket"
dyn_module = "module.net.id"
dyn_path = "path.module"
dyn_tf = "terraform.workspace"
dyn_cty = "cty.string"
dyn_interp = "${var.env}/state"
dyn_call = "lower(x)"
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
		"cty_note":  "city.cty.example",
		"domain":    "mail.local.example.com",
		"file":      "my-var.json",
		"key":       "prod/terraform.tfstate",
		"mod_note":  "see-module.txt",
		"path_note": "app/path.yaml",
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
