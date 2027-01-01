# HCL Parser

## Purpose

This package owns Terraform and Terragrunt HCL parsing for the parser engine.
It reads native HCL (`.tf`, `.tofu`, `.hcl`) and JSON-syntax files
(`.tf.json`, `.tofu.json`), and extracts Terraform blocks, resources,
ephemeral resources (`terraform_ephemeral_resources`), variables, outputs,
modules, providers, data sources (including curated non-secret locator
metadata for `data "terraform_remote_state"`: literal-only
`remote_state_config` plus `remote_state_locator`, which keeps interpolated
allowlisted values with `<attr>_is_literal` flags), locals, backends, imports, moved blocks,
removed blocks, checks, lockfile providers, resolved `provider_source`/
`provider_major` resource pins (including legacy bare version strings in
`required_providers`), structured repo/OIDC/config references
(`terraform_repo_references`), IAM SSM parameter config reads
(`terraform_iam_ssm_config_reads`), runtime-service module blocks (`terraform_runtime_service_modules`),
allowlist-screened scalar `.tfvars`/`.tfvars.json` variable maps
(`tfvars_scalar_values`: booleans, bounded numbers, version constraints, and
allowlisted backend/scope/topology string keys with per-key grammar checks
plus single-token non-colon and detector-based secret screening, tolerating
skeleton-redacted `REDACTED_*` lines), declared PagerDuty
module/tfvars evidence, declared Grafana Terraform resource metadata,
Terragrunt configs, dependencies, inputs, local config asset paths, and
Terragrunt `remote_state` blocks (including blocks inherited via the include
chain), then returns the parser payload shape. Literal Terraform and Terragrunt version
constraints are carried as private digest-bound runtime evidence.

OpenTofu (`.tofu`) files parse through the same native walks as `.tf`.
JSON-syntax files (`.tf.json`, `.tofu.json`) are walked directly from the
`hcl.Body` that `hclparse.ParseJSON` returns — they are never rendered to
synthetic native HCL — with bundled provider schemas deciding
block-versus-attribute placement inside resource-like bodies, `"//"` keys
treated as comments, and JSON string values re-parsed as HCL templates so
interpolations and function calls match their native twins instead of
reading as literals. Every range therefore points into the authored JSON
file. HCL's JSON syntax treats an array value where a block is expected as
repeated blocks (one per element); each projected block keeps that
element body's definition range in the original JSON, so `line_number` is
the line of the element's body object (for a labelled block, the innermost
label's value), in both the object and array forms — never a line in a
generated document. The OpenTofu `lifecycle { enabled }` sub-argument is
recorded as a row's `enabled` / `enabled_expression`; a top-level
attribute named `enabled` stays an ordinary provider attribute or module
input. Sensitive literal attribute values are dropped from `attributes`
and reported by path in `redacted_attributes`, and write-only paths are
also reported in `write_only_attributes`.

Black-box coverage lives beside the implementation in external `hcl_test`
files, and it reaches the code two ways. The Terraform block, backend, and
modern-block tests go through the parent engine, importing
`github.com/eshu-hq/eshu-parser` and
`github.com/eshu-hq/eshu-parser/parsertest` to drive public dispatch.
The Terragrunt tests import neither; they call this package's `Parse` directly
with `shared.Options` and assert on the returned payload.

## HCL parse flow

```mermaid
flowchart LR
    File["Terraform, Terragrunt, or lockfile HCL"]
    Parser["hcl parser adapter"]
    Include["Terragrunt include-chain walker"]
    Schema["Terraform schema classification"]
    Buckets["deterministic payload buckets"]
    Parent["parent parser Engine"]

    File --> Parser
    Parser --> Include
    Parser --> Schema
    Include --> Buckets
    Schema --> Buckets
    Parser --> Buckets
    Buckets --> Parent
```

The package emits parser evidence only. Discovery, fact storage, and graph
projection stay with the parent parser, collector, and reducer paths.

## Ownership boundary

The package is responsible for HCL syntax parsing and language-specific payload
rows. The parent parser package (`github.com/eshu-hq/eshu-parser`) still owns
registry dispatch, engine path parsing, repo path normalization, parse
timing, and final content metadata inference.

## Exported surface

The godoc contract is in `doc.go`. Current export:

- `Parse` reads one HCL file and returns the Terraform/Terragrunt payload
  buckets used by the parent parser.

## Dependencies

This package imports `github.com/eshu-hq/eshu-parser/shared` for shared parser
options, source reading, base payload construction, bucket appends,
deterministic bucket sorting, and the path-declared environment. It imports
`github.com/eshu-hq/eshu-sdk/terraformschema` for Terraform resource type
classification and the provider block schemas that decide block-versus-
attribute placement in JSON bodies. No production file here may import the
parent parser package (`github.com/eshu-hq/eshu-parser`); the external
`hcl_test` files may, which is how the relocated Terraform coverage drives
the engine.

## Telemetry

File parse timing is owned by the parent parser engine and caller runtime.
The resource attribute walker emits one debug-level structured log record per
duplicate multi-element repeated nested block in
`terraform_resource_attributes.go` — the
`drift parser walk truncated multi-element repeated block` message, with the
frozen log keys `LogKeyDriftMultiElementPrefix` and
`LogKeyDriftMultiElementSource` (value `"parser_walk"`). The record is routed
through `shared.Options.Logger` (falling back to `slog.DiscardHandler` when
`nil`, never `slog.Default()`). See `docs/reference/telemetry.md`.

## Gotchas / invariants

`terragrunt.hcl` is treated as Terragrunt. `.terraform.lock.hcl` is treated as
a provider lockfile, so its `provider` blocks produce `terraform_lock_providers`
instead of `terraform_providers`. Packer HCL2 files (`*.pkr.hcl` and
`*.pkrvars.hcl`) dispatch to `github.com/eshu-hq/eshu-parser/packer` before
`parseTerraformBlocks` runs so Packer variables and locals never emit
`terraform_variables` or `terraform_locals` rows. Other HCL files use the
Terraform block path.

A `terraform_resources` row carries `environment` when its file sits under a
directory that declares one, such as `environments/retail-qa/main.tf`. The
value is the directory name after `environment.Canonical`, so
`platform-qa` and `retail-qa` stay distinct and `staging` becomes `stage`. A resource in
`modules/` or at a root with no such directory has no `environment` key, and
the infrastructure inventory counts it as `unknown`. The directory is read
relative to `Options.RepoRoot`. The reducer's applied-state provenance lookup
reads this field as the resource's config environment
(`reducer/workloadinstance/cloud_provenance.go`). The Grafana and PagerDuty
declaration rows keep their own `environments/<env>` reading and are not
changed by this.

Terragrunt local config asset extraction is intentionally bounded to static
string, join, lookup, file, templatefile, and local interpolation shapes already
covered by HCL-focused parser tests.

Terragrunt include-chain walking is bounded by depth, cycle detection, a
regular-file check (`include_chain.go:112` rejects symlinks, devices, FIFOs),
and a per-file size cap (`terragruntIncludeMaxFileBytes` at
`include_chain.go:30`, 1 MiB). Each rejection emits a row in the
`terragrunt_include_warnings` payload bucket so downstream consumers can
observe walker failures rather than infer them from missing rows.

The walker reads every file it visits -- the starting `terragrunt.hcl` and
each parent it follows -- with its own `os.ReadFile`, so it bypasses
`shared.ReadSource` and normalizes line endings itself with
`shared.NormalizeLineEndings` (`include_chain.go:141`). This is not
cosmetic. `hclsyntax` recognises only `\n` and `\r\n` as a newline (its
scanner defines `Newline = '\r' ? '\n'` and ends a `#` or `//` comment at
end-of-line), so on a classic-Mac file one leading comment swallows the rest
of the file: every `remote_state` block after it disappears, the parse reports
no error, and any surviving block is stamped `line_number` 1. Regression
coverage is in `include_chain_line_endings_test.go`.

Beware a false green here: `collectTerragruntIncludeTargets` also recovers
include targets from a raw-source regex that never looks at line endings, so
the include *declaration* survives an unnormalized bare-CR file while the
`remote_state` *block* is lost. An end-to-end case that still resolves is not
proof the parse is intact.

Terragrunt `remote_state` rows store the parser-side source file path under
`source_path`, kept distinct from the local backend's `path` attribute so
neither value silently overwrites the other (`terragrunt_remote_state.go:54`).

`terraform_backends` rows (`terraform_backend.go`) solve the same collision
the other way round: `row["path"]` was already the parser-side source file
path before backends had a `path` attribute of their own, so the local
backend's `path` attribute is captured under `row["state_path"]` instead
 (`backendAttributeRowKey`) — not `row["local_path"]`, because the
durable `repository` fact already has an established `local_path` field
meaning the repo checkout root, and reusing that name here would recreate the
exact collision this split exists to avoid. A bare `backend "local" {}` with
no `path` attribute omits `state_path` entirely — the config-vs-state drift
resolver (`go/internal/tfstate.EvaluateBackendConfig`)
applies Terraform's own default in that case, not this parser package.

Terraform resource attribute extraction (`terraform_resource_attributes.go`)
uses cty-value evaluation via `hclsyntax.Expression.Value(nil)` rather than
byte-level source reads to produce the `attributes` and
`unknown_attributes` fields on each `terraform_resources` row. This correctly handles heredoc strings (which
evaluate to the unindented body content) and escaped-quote strings (which
evaluate to the unescaped character). The encoding must stay in lockstep with
the state-side flattener in `tfstate_drift_evidence_state_row.go` — see
`literalAttributeValue` and `ctyValueToDriftString` in
`terraform_resource_attributes.go`.

PagerDuty declaration extraction (`pagerduty_declarations.go`) is declared
source evidence only. It recognizes supported PagerDuty service modules and
tfvars service objects, preserves repo path, environment/workspace, module
source fingerprint, module name, bounded input values, resolution state,
redaction state, and duplicate/malformed/unsupported outcomes. It never runs
Terraform, evaluates arbitrary expressions, calls PagerDuty, or stores endpoint,
token, key, URL, or secret-bearing values.

Grafana declaration extraction (`grafana_declarations.go`) is declared source
evidence only. It recognizes Terraform resources for Grafana folders,
dashboards, datasources, and rule groups, preserves repo path,
environment/workspace, resource identity, folder UID/title fingerprint,
dashboard UID/title fingerprint, datasource refs, datasource UID/type,
rule-group identity, redaction state, and unsupported datasource outcomes. It
never evaluates Terraform, calls Grafana, stores dashboard JSON, folder titles,
datasource URLs, alert model bodies, PromQL, LogQL, TraceQL, contact routes,
tokens, passwords, or secret-bearing values.

Payload buckets must stay deterministic. Rows are sorted before `Parse`
returns so ingestion retries and repair runs converge on the same facts.

## Related docs

- `README.md` (repo root)
- `docs/public/languages/`
