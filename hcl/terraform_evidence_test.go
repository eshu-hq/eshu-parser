// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-parser/shared"
)

func TestParseTerraformProviderMajorPinLegacyBareVersionAndRuntimeModules(t *testing.T) {
	t.Parallel()

	tfPath := writeHCLTestFile(t, "main.tf", `terraform {
  required_providers {
    aws = "~> 4.67"
    random = {
      source  = "hashicorp/random"
      version = "~> 3.5"
    }
  }
}

resource "aws_db_instance" "primary" {
  identifier  = "orders-db"
  password    = "SUPER_SECRET_DB_PASS"
  password_wo = "WRITE_ONLY_SECRET"
}

module "orders_service" {
  source   = "registry.terraform.io/acme/ecs-application/aws"
  name     = "orders-prod"
  app_name = "orders"
  app_repo = "acme/orders-service"
}

module "edge_worker" {
  source = "git::https://github.com/acme/cloudflare-worker-module.git"
  name   = "edge-router"
}
`)
	got, err := Parse(tfPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	blocks := got["terraform_blocks"].([]map[string]any)
	versions := blocks[0]["required_provider_versions"].(map[string]string)
	if versions["aws"] != "~> 4.67" || versions["random"] != "~> 3.5" {
		t.Fatalf("required_provider_versions = %#v", versions)
	}

	resources := got["terraform_resources"].([]map[string]any)
	if len(resources) != 1 {
		t.Fatalf("len(terraform_resources) = %d, want 1", len(resources))
	}
	if resources[0]["provider_major"] != 4 {
		t.Errorf("provider_major = %#v, want 4", resources[0]["provider_major"])
	}
	attrs, _ := resources[0]["attributes"].(map[string]any)
	if _, leaked := attrs["password"]; leaked {
		t.Fatalf("sensitive password leaked: %#v", attrs)
	}
	if _, leaked := attrs["password_wo"]; leaked {
		t.Fatalf("write-only password_wo leaked: %#v", attrs)
	}

	rtMods := got["terraform_runtime_service_modules"].([]map[string]any)
	if len(rtMods) != 2 {
		t.Fatalf("len(terraform_runtime_service_modules) = %d, want 2: %#v", len(rtMods), rtMods)
	}
	if rtMods[0]["name"] != "orders_service" || rtMods[0]["runtime_platform_kind"] != "ecs" || rtMods[0]["app_name"] != "orders" || rtMods[0]["app_repo"] != "acme/orders-service" {
		t.Errorf("rtMods[0] = %#v", rtMods[0])
	}
	if rtMods[1]["name"] != "edge_worker" || rtMods[1]["runtime_platform_kind"] != "cloudflare_workers" {
		t.Errorf("rtMods[1] = %#v", rtMods[1])
	}
}

func TestParseTerraformRepoReferencesAndIAMSSMReadsSkipCommentsAndRedactions(t *testing.T) {
	t.Parallel()

	tfPath := writeHCLTestFile(t, "iam.tf", `# Commented repo must be ignored: https://github.com/acme/commented.git
# Commented OIDC: repo:acme/commented-oidc:ref:refs/heads/main
locals {
  repo_url      = "https://github.com/acme/orders-service.git"
  oidc_subject  = "repo:acme/deploy-runner:ref:refs/heads/main"
  redacted_repo = "REDACTED_GENERIC_SECRET"
  api_token     = "https://github.com/acme/secret-attr-ignored.git"
}

data "aws_iam_policy_document" "orders_ssm" {
  statement {
    effect    = "Allow"
    actions   = ["ssm:GetParameter", "ssm:GetParametersByPath"]
    resources = ["arn:aws:ssm:${var.region}:123456789012:parameter/configd/orders/*"]
  }
  statement {
    effect    = "Deny"
    actions   = ["ssm:GetParameter"]
    resources = ["arn:aws:ssm:us-east-1:123456789012:parameter/configd/denied-svc/*"]
  }
}

resource "aws_iam_role_policy" "payments_ssm" {
  name = "payments-ssm"
  role = "payments"
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect   = "Allow"
        Action   = ["ssm:GetParameters"]
        Resource = ["arn:aws:ssm:${var.region}:123456789012:parameter/api/payments/*"]
      }
    ]
  })
}
`)
	got, err := Parse(tfPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	refs := got["terraform_repo_references"].([]map[string]any)
	foundKinds := map[string][]string{}
	for _, r := range refs {
		kind := r["ref_kind"].(string)
		val := r["value"].(string)
		foundKinds[kind] = append(foundKinds[kind], val)
		if line, ok := r["line_number"].(int); !ok || line < 1 {
			t.Errorf("repo ref missing positive line_number: %#v", r)
		}
	}
	if !reflect.DeepEqual(foundKinds["github_repo"], []string{"acme/orders-service"}) {
		t.Errorf("github_repo refs = %#v, want [acme/orders-service]", foundKinds["github_repo"])
	}
	if !reflect.DeepEqual(foundKinds["github_actions_oidc"], []string{"acme/deploy-runner"}) {
		t.Errorf("github_actions_oidc refs = %#v, want [acme/deploy-runner]", foundKinds["github_actions_oidc"])
	}

	ssmReads := got["terraform_iam_ssm_config_reads"].([]map[string]any)
	if len(ssmReads) != 2 {
		t.Fatalf("len(terraform_iam_ssm_config_reads) = %d, want 2: %#v", len(ssmReads), ssmReads)
	}
	if ssmReads[0]["service_name"] != "orders" || ssmReads[1]["service_name"] != "payments" {
		t.Errorf("ssmReads = %#v, want orders and payments (and NOT denied-svc)", ssmReads)
	}
}

func TestParseTFVarsScalarValuesWithSkeletonRedaction(t *testing.T) {
	t.Parallel()

	tfvarsPath := writeHCLTestFile(t, "prod.tfvars", `region      = "us-east-1"
bucket      = "acme-tfstate-prod"
replicas    = 3
enabled     = true
dynamic_key = "${var.env}/terraform.tfstate"
redacted_v  = "REDACTED_TOKEN"
db_password = "SUPER_SECRET_PASSWORD"
tags        = { env = "prod" }
REDACTED_value
REDACTED_aws_access_key
REDACTED_password_literal
`)
	got, err := Parse(tfvarsPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse(prod.tfvars) error = %v", err)
	}
	scalars, ok := got["tfvars_scalar_values"].(map[string]string)
	if !ok {
		t.Fatalf("tfvars_scalar_values = %T, want map[string]string", got["tfvars_scalar_values"])
	}
	want := map[string]string{
		"bucket":   "acme-tfstate-prod",
		"enabled":  "true",
		"region":   "us-east-1",
		"replicas": "3",
	}
	if !reflect.DeepEqual(scalars, want) {
		t.Fatalf("tfvars_scalar_values = %#v, want %#v", scalars, want)
	}

	jsonPath := writeHCLTestFile(t, "prod.tfvars.json", `{
  "region": "us-east-1",
  "bucket": "acme-tfstate-prod",
  "replicas": 3,
  "enabled": true,
  "redacted_v": "redacted:secret",
  "db_password": "SUPER_SECRET_PASSWORD",
  "tags": { "env": "prod" }
}`)
	gotJSON, err := Parse(jsonPath, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse(prod.tfvars.json) error = %v", err)
	}
	if !reflect.DeepEqual(gotJSON["tfvars_scalar_values"], want) {
		t.Fatalf("tfvars.json scalars = %#v, want %#v", gotJSON["tfvars_scalar_values"], want)
	}
}
