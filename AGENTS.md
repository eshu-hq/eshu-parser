# eshu-parser Agent Rules

`eshu-parser` (`github.com/eshu-hq/eshu-parser`) is the standalone CGO
tree-sitter and structured-file parsing library for Eshu. It extracts
deterministic code symbols, call graphs, dead-code roots, dataflow evidence,
infrastructure resources, and dependency manifests without depending on Eshu
core.

Checks enforce formatting (`gofumpt`), lint (`golangci-lint`), SPDX MIT
headers, file-size and directory-size caps, boundary imports, admission-table
freshness, and Go tests (including `-race`). Fix the root cause whenever a
check fails; never bypass checks (`--no-verify`, weakened assertions, or
skipped guards).

## Boundaries and Contracts

- **Zero core imports**: Never import `github.com/eshu-hq/eshu` or any
  subpackage under it (`TestNoCoreModuleImports` enforces this). Shared
  contracts belong in `github.com/eshu-hq/eshu-sdk`.
- **Child package isolation**: Language subpackages must not import the root
  `github.com/eshu-hq/eshu-parser` package from production code (external
  `*_test` packages may import it for black-box engine tests). Language-neutral
  helpers live in `shared/`.
- **Library logging discipline**: Never call process-global `slog` functions
  (`slog.Default`, `slog.Debug`, `slog.Info`, `slog.Warn`, `slog.Error`,
  `slog.Log`, `slog.LogAttrs`, `slog.SetDefault`, `slog.With`) from non-test
  code (`TestNoDirectGlobalSlogCalls` enforces this). Accept `*slog.Logger` via
  `Engine.WithLogger`, `Options.Logger` / `shared.Options.Logger`, or a
  `*WithLogger` entry point and default `nil` through `shared.LoggerOrDiscard`
  (`slog.DiscardHandler`). See `docs/reference/telemetry.md`.
- **Determinism**: Payload buckets must remain deterministically sorted and
  stable across retries and concurrent executions.
- **File and directory caps**: Keep every `.go` file at or under 500 lines
  (`TestFileCap500Lines`) and every directory at or under 40 non-test `.go`
  files (`TestDirectoryCap40NonTestGoFiles`). Every `.go` file must begin with
  the `SPDX-License-Identifier: MIT` header.
- **Package documentation**: Every non-test Go package keeps its contract in
  `doc.go` and `README.md`. Read them before changing a package and update them
  when its contract changes.

## Workflow and Verification

- Read the call path end to end before editing a leaf.
- Start bug fixes with a regression test that fails before the fix.
- Tree-sitter C grammars require CGO with C17:
  `CGO_ENABLED=1 CGO_CFLAGS="-O2 -g -std=gnu17"`.
- Run before pushing or handing back:
  - `make pre-push` (`vet`, `lint`, `tidy-check`, `file-cap`, `dir-cap`,
    `boundary`, `build`, `test`)
  - `make race` (`go test -race -count=1 ./...`)
  - When registry definitions or path rules change:
    `CGO_ENABLED=1 CGO_CFLAGS="-O2 -g -std=gnu17" go run ./cmd/parser-admission-doc -repo-root . -check`
- Use `rg` and `rg --files` for searching; never leave AI attribution in code,
  docs, or commit messages.
