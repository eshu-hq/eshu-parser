# Changelog

All notable changes to `github.com/eshu-hq/eshu-parser` are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.2.0] - 2026-12-27

### Added

- OpenTofu and Terraform 1.10+ HCL parity: `.tofu`, `.tf.json`, and `.tofu.json` admission with JSON-syntax parsing that walks the `ParseJSON` body directly (array block forms, duplicate keys, and `//` comment keys included; line numbers point into the authored JSON file; for schema-known types across the 29 bundled providers, provider-schema block types decide block-versus-attribute placement so map attributes stay attributes, while unbundled custom types conservatively project nested objects other than `metadata` and meta-blocks as attributes in JSON); `ephemeral` blocks in a new `terraform_ephemeral_resources` bucket; the OpenTofu 1.11 `enabled` meta-argument read only from `lifecycle { enabled = ... }` (a top-level `enabled` stays a plain provider attribute or module input) and `provider_local_name` on resource-like rows; non-secret OpenTofu `encryption {}` metadata on `terraform_blocks`; modern `s3` (`use_lockfile`), `gcs`, `azurerm`, and `remote` backend attributes plus `cloud {}` backends and remote-backend `terraform_remote_state` locators.
- Schema-backed sensitive and write-only redaction for resource attributes via `github.com/eshu-hq/eshu-sdk/terraformschema`, scoped to schema-known types across the 29 bundled Terraform/OpenTofu providers plus any `_wo`-suffixed leaf attribute on any type (arbitrary unbundled custom provider types are covered only by the `_wo` rule): in-scope sensitive/write-only literal values are dropped from `attributes` and reported as sorted `redacted_attributes` / `write_only_attributes` paths instead.

## [0.1.0] - 2026-12-26

### Added

- Extracted Eshu's CGO tree-sitter and structured-file parsing engine into standalone module `github.com/eshu-hq/eshu-parser` with zero imports of Eshu core (`github.com/eshu-hq/eshu`).
- Exposed root `package parser` API (`DefaultRegistry`, `DefaultEngine`, `NewEngine`, `NewRuntime`, `Options`, `PathDispatches`, `ContentStorePathPattern`, `AdmissionTableMarkdown`) and language/format subpackages directly at module root.
- Adopted `github.com/eshu-hq/eshu-sdk/parsercontract/terraform/resource` for Terraform resource classification and `github.com/eshu-hq/eshu-sdk/runtimecontract/telemetrycontract` for structured drift-walk debug log keys.
- Ported `cmd/parser-admission-doc` CLI and `docs/public/languages/admitted-files.md` verification gate.
- Added `TestNoCoreModuleImports` boundary guard enforcing zero circular imports back to Eshu core (`github.com/eshu-hq/eshu`).
- Added day-1 repository hygiene: `CODEOWNERS`, `.golangci.yml`, `.github/dependabot.yml`, `.dockerignore`, `Makefile`, and `.github/workflows/ci.yml` pinned to `eshu-hq/.github` reusable Go CI.
