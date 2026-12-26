# Changelog

All notable changes to `github.com/eshu-hq/eshu-parser` are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.0] - 2026-12-26

### Added

- Extracted Eshu's CGO tree-sitter and structured-file parsing engine into standalone module `github.com/eshu-hq/eshu-parser` with zero imports of Eshu core (`github.com/eshu-hq/eshu`).
- Exposed root `package parser` API (`DefaultRegistry`, `DefaultEngine`, `NewEngine`, `NewRuntime`, `Options`, `PathDispatches`, `ContentStorePathPattern`, `AdmissionTableMarkdown`) and language/format subpackages directly at module root.
- Adopted `github.com/eshu-hq/eshu-sdk/parsercontract/terraform/resource` for Terraform resource classification and `github.com/eshu-hq/eshu-sdk/runtimecontract/telemetrycontract` for structured drift-walk debug log keys.
- Ported `cmd/parser-admission-doc` CLI and `docs/public/languages/admitted-files.md` verification gate.
- Added `TestNoCoreModuleImports` boundary guard enforcing zero circular imports back to Eshu core (`github.com/eshu-hq/eshu`).
- Added day-1 repository hygiene: `CODEOWNERS`, `.golangci.yml`, `.github/dependabot.yml`, `.dockerignore`, `Makefile`, and `.github/workflows/ci.yml` pinned to `eshu-hq/.github` reusable Go CI.
