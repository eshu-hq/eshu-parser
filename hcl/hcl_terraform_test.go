// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl_test

import (
	"path/filepath"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathHCLTerraformBlockMetadata(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "main.tf")
	writeTestFile(
		t,
		filePath,
		`terraform {
  required_providers {
    aws = {
      source = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	parsertest.AssertNamedBucketContains(t, got, "terraform_blocks", "terraform")
	parsertest.AssertBucketContainsFieldValue(t, got, "terraform_blocks", "required_providers", "aws")
	parsertest.AssertBucketContainsFieldValue(t, got, "terraform_blocks", "required_provider_sources", "aws=hashicorp/aws")

	blocks, ok := got["terraform_blocks"].([]map[string]any)
	if !ok {
		t.Fatalf("terraform_blocks = %T, want []map[string]any", got["terraform_blocks"])
	}
	if len(blocks) != 1 {
		t.Fatalf("len(terraform_blocks) = %d, want 1", len(blocks))
	}
	if got, want := blocks[0]["required_provider_count"], 1; got != want {
		t.Fatalf("terraform_blocks[0].required_provider_count = %#v, want %#v", got, want)
	}
	versions, ok := blocks[0]["required_provider_versions"].(map[string]string)
	if !ok {
		t.Fatalf("terraform_blocks[0].required_provider_versions = %T, want map[string]string", blocks[0]["required_provider_versions"])
	}
	if got, want := versions["aws"], "~> 5.0"; got != want {
		t.Fatalf("terraform_blocks[0].required_provider_versions[aws] = %q, want %q", got, want)
	}
}

func TestDefaultEngineParsePathHCLRequiredProviderVersionsWithoutProviderBlock(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "versions.tf")
	writeTestFile(
		t,
		filePath,
		`terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 4.10, < 6.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "3.6.2"
    }
    null = {
      source = "hashicorp/null"
    }
  }
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}
	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	providers, ok := got["terraform_providers"].([]map[string]any)
	if !ok || len(providers) != 0 {
		t.Fatalf("terraform_providers = %#v, want empty slice", got["terraform_providers"])
	}
	blocks, ok := got["terraform_blocks"].([]map[string]any)
	if !ok || len(blocks) != 1 {
		t.Fatalf("terraform_blocks = %#v, want 1 block", got["terraform_blocks"])
	}
	versions, ok := blocks[0]["required_provider_versions"].(map[string]string)
	if !ok {
		t.Fatalf("required_provider_versions = %T, want map[string]string", blocks[0]["required_provider_versions"])
	}
	if versions["aws"] != ">= 4.10, < 6.0" {
		t.Fatalf("versions[aws] = %q, want %q", versions["aws"], ">= 4.10, < 6.0")
	}
	if versions["random"] != "3.6.2" {
		t.Fatalf("versions[random] = %q, want %q", versions["random"], "3.6.2")
	}
	if _, exists := versions["null"]; exists {
		t.Fatalf("versions[null] = %q, want omitted when version attribute is absent", versions["null"])
	}
}

func TestDefaultEngineParsePathHCLMultipleTerraformBlocksDoNotDuplicateRequiredProviders(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "main.tf")
	writeTestFile(
		t,
		filePath,
		`terraform {
  backend "s3" {
    bucket = "app-tfstate"
    key    = "app/terraform.tfstate"
    region = "us-east-1"
  }
}

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}
	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	blocks, ok := got["terraform_blocks"].([]map[string]any)
	if !ok || len(blocks) != 2 {
		t.Fatalf("terraform_blocks = %#v, want 2 blocks", got["terraform_blocks"])
	}

	var backendBlock, providersBlock map[string]any
	for _, b := range blocks {
		switch b["line_number"] {
		case 1:
			backendBlock = b
		case 9:
			providersBlock = b
		}
	}
	if backendBlock == nil || providersBlock == nil {
		t.Fatalf("expected blocks at lines 1 and 9, got %#v", blocks)
	}
	if _, hasVersions := backendBlock["required_provider_versions"]; hasVersions {
		t.Fatalf("backend terraform block unexpectedly duplicated required_provider_versions: %#v", backendBlock)
	}
	if count := backendBlock["required_provider_count"]; count != 0 {
		t.Fatalf("backend terraform block required_provider_count = %#v, want 0", count)
	}
	versions, ok := providersBlock["required_provider_versions"].(map[string]string)
	if !ok || versions["aws"] != "~> 5.0" {
		t.Fatalf("providers terraform block required_provider_versions = %#v, want aws=~> 5.0", providersBlock["required_provider_versions"])
	}
}

func TestDefaultEngineParsePathHCLTerraformBackendMetadata(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "backend.tf")
	writeTestFile(
		t,
		filePath,
		`terraform {
  backend "s3" {
    bucket = "app-tfstate-prod"
    key    = "services/api/terraform.tfstate"
    region = "us-east-1"
    secret_key = "should-not-be-indexed"
  }
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	backend := parsertest.AssertBucketItemByName(t, got, "terraform_backends", "s3")
	if got, want := backend["backend_kind"], "s3"; got != want {
		t.Fatalf("terraform_backends[0].backend_kind = %#v, want %#v", got, want)
	}
	if got, want := backend["bucket"], "app-tfstate-prod"; got != want {
		t.Fatalf("terraform_backends[0].bucket = %#v, want %#v", got, want)
	}
	if got, want := backend["key"], "services/api/terraform.tfstate"; got != want {
		t.Fatalf("terraform_backends[0].key = %#v, want %#v", got, want)
	}
	if got, want := backend["region"], "us-east-1"; got != want {
		t.Fatalf("terraform_backends[0].region = %#v, want %#v", got, want)
	}
	if got, want := backend["key_is_literal"], true; got != want {
		t.Fatalf("terraform_backends[0].key_is_literal = %#v, want %#v", got, want)
	}
	if _, ok := backend["secret_key"]; ok {
		t.Fatalf("terraform_backends[0].secret_key = %#v, want omitted", backend["secret_key"])
	}
	if _, ok := backend["secret_key_is_literal"]; ok {
		t.Fatalf("terraform_backends[0].secret_key_is_literal = %#v, want omitted", backend["secret_key_is_literal"])
	}
}

func TestDefaultEngineParsePathHCLTerraformBackendMarksDynamicMetadata(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "backend.tf")
	writeTestFile(
		t,
		filePath,
		`terraform {
  backend "s3" {
    bucket = var.state_bucket
    key    = "services/${terraform.workspace}/terraform.tfstate"
    region = "us-east-1"
  }
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	backend := parsertest.AssertBucketItemByName(t, got, "terraform_backends", "s3")
	if got, want := backend["bucket_is_literal"], false; got != want {
		t.Fatalf("terraform_backends[0].bucket_is_literal = %#v, want %#v", got, want)
	}
	if got, want := backend["key_is_literal"], false; got != want {
		t.Fatalf("terraform_backends[0].key_is_literal = %#v, want %#v", got, want)
	}
	if got, want := backend["region_is_literal"], true; got != want {
		t.Fatalf("terraform_backends[0].region_is_literal = %#v, want %#v", got, want)
	}
}
