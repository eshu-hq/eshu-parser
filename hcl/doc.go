// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package hcl extracts Terraform and Terragrunt parser payloads for the parent
// parser engine.
//
// Parse reads one HCL file, preserves the Terraform and Terragrunt bucket
// contract, and returns deterministic rows sorted by name. Terraform parsing
// covers authored configuration blocks, declared PagerDuty module/tfvars
// evidence, declared Grafana folder/dashboard/datasource/rule-group metadata,
// modern import/refactor/check blocks, provider lock files without mixing
// lockfile providers into provider configuration rows, legacy bare version
// strings in required_providers, resolved provider_source/provider_major pins
// on terraform_resources, structured repo/config references
// (terraform_repo_references), IAM SSM config reads
// (terraform_iam_ssm_config_reads), runtime-service module blocks
// (terraform_runtime_service_modules), and allowlist-screened scalar maps
// (tfvars_scalar_values: booleans, bounded numbers, version constraints, and
// allowlisted backend/scope/topology string keys with per-key grammar checks
// plus single-token non-colon and detector-based secret screening, tolerating
// bare REDACTED_* skeleton lines) for *.tfvars and *.tfvars.json files. The
// package owns HCL syntax
// parsing, local Terragrunt helper-expression
// extraction, and per-resource attribute extraction for drift comparison.
// Literal version constraints are handed to the collector as private,
// digest-bound evidence. Registry dispatch and parse timing remain in the
// parent parser package.
//
// A terraform_resources row carries "environment" when its file sits under a
// directory that declares one (environments/<env>, envs/<env>,
// overlays/<env>; shared.ApplyPathEnvironment). A module or root with no such
// directory leaves the key absent.
//
// OpenTofu files (.tofu) and JSON-syntax files (.tf.json, .tofu.json) parse
// through the same walks as native .tf files: JSON bodies are walked
// directly from hclparse's ParseJSON result (never rendered to synthetic
// native HCL), with provider-schema block types deciding block-versus-
// attribute placement for schema-known types across the 29 bundled
// providers, so every line number points into the authored JSON file. For
// unbundled custom resource types, JSON projects nested objects other than
// metadata and Terraform meta-blocks (lifecycle, provisioner, connection,
// dynamic) as attributes (routing them to unknown_attributes) so unknown
// map attributes never leak literal values. Ephemeral blocks land in
// terraform_ephemeral_resources. The OpenTofu 1.11 enabled meta-argument
// is read only from lifecycle {} blocks; a top-level enabled attribute is
// an ordinary provider attribute. Within redaction scope — schema-known
// types across the 29 bundled Terraform/OpenTofu providers, plus any
// _wo-suffixed leaf attribute on any type — sensitive and write-only
// literal attributes never enter a row's attributes: their paths are
// reported as redacted_attributes and write_only_attributes instead.
// Arbitrary unbundled custom provider types are outside that scope beyond
// the _wo rule.
//
// Resource attribute extraction uses cty-value evaluation via
// hclsyntax.Expression.Value so that heredoc strings and escaped-quote strings
// produce the same canonical values the state-side flattener stores, rather
// than raw source bytes that would never match. Repeated unlabeled nested
// blocks collapse via first-wins and emit a debug record to
// shared.Options.Logger (falling back to slog.DiscardHandler when nil, never
// slog.Default()).
//
// Terragrunt parsing also extracts remote_state blocks into the
// terragrunt_remote_states bucket and follows local include chains
// (find_in_parent_folders, read_terragrunt_config, literal include paths) up
// to a bounded depth so a child terragrunt.hcl that inherits its remote_state
// from a parent file is recorded with the parent's backend evidence. Each
// row carries source_path for parser provenance, kept distinct from the
// local backend's path attribute so the two values cannot collide. Walker
// failures (depth exceeded, cycle detected, unsafe-file rejection from the
// include chain's regular-file and size guards) surface as rows in the
// terragrunt_include_warnings bucket so downstream consumers see them.
//
// The terraform_backends bucket (terraform_backend.go) solves the identical
// path/path-attribute collision the opposite way round: its row["path"] is
// the parser provenance field (set first, for every backend block regardless
// of kind) and the local backend's own "path" attribute is stored under
// row["state_path"] instead, because row["path"] here was already the
// provenance field before backends carried a path attribute of their own
// . "state_path", not "local_path", because the durable
// `repository` fact already has an established "local_path" payload field
// meaning the repo checkout root; reusing that name for the backend's path
// attribute would recreate the exact collision this split exists to avoid.
// The two buckets are independent and intentionally keep their own
// established convention; do not "align" one to the other without checking
// every existing consumer of the field each convention actually uses for
// provenance.
package hcl
