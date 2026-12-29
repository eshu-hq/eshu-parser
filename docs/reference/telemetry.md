# Telemetry and Diagnostic Logging

`eshu-parser` is a standalone parsing library. It emits no global metrics,
no OpenTelemetry spans, and no process-global `slog.Default()` log lines.
Runtime timing, counters, and traces belong to the caller (such as
`eshu-collector-git` or the Eshu ingestion pipeline).

## Logger Injection Contract

Callers that want structured diagnostic logs from the parser inject a
`*slog.Logger`. When no logger is supplied (`nil`), every entry point falls
back to `shared.LoggerOrDiscard(nil)`, which returns a no-op logger backed by
`slog.DiscardHandler`.

### Precedence

1. **Per-call `Options.Logger`** (`parser.Options.Logger` or `shared.Options.Logger`)
   takes precedence for a single `ParsePath` or subpackage `Parse` call.
2. **Engine logger** (`engine.WithLogger(logger)`) applies to all `ParsePath`
   calls whose `Options.Logger` is `nil` and to all `Engine.PreScan*` calls.
   `WithLogger` returns a shallow copy of `*Engine` sharing the same registry
   and runtime, so configuring a logger never races with concurrent calls on
   the original engine. Passing `nil` resets the copy to discard logs.
3. **Discard fallback** (`slog.New(slog.DiscardHandler)`) is used when neither
   is configured.

### Subpackage Entry Points

| Entry point | How to inject `*slog.Logger` | Default when unset |
| --- | --- | --- |
| `parser.Engine` (`ParsePath`, `PreScan*`) | `engine.WithLogger(logger)` and/or `parser.Options{Logger: logger}` | `slog.DiscardHandler` |
| `parser.LanguageProvider` | `ParseRequest.Options.Logger` and `PreScanRequest.Logger` | `slog.DiscardHandler` |
| `sql.Parse` | `sql.Options{Logger: logger}` | `slog.DiscardHandler` |
| `hcl.Parse` | `shared.Options{Logger: logger}` | `slog.DiscardHandler` |
| `php.Parse` | `shared.Options{Logger: logger}` | `slog.DiscardHandler` |
| `php.PreScanWithLogger` | Explicit `logger` argument (`php.PreScan` discards) | `slog.DiscardHandler` |
| `javascript.Parse` | `shared.Options{Logger: logger}` | `slog.DiscardHandler` |
| `javascript.PreScanWithLogger` | Explicit `logger` argument (`javascript.PreScan` discards) | `slog.DiscardHandler` |

### Zero Global `slog.Default()` Leakage

No non-test Go file in this module may call package-level `slog.Debug`,
`slog.Info`, `slog.Warn`, `slog.Error`, `slog.Log`, `slog.LogAttrs`,
`slog.Default`, `slog.SetDefault`, or `slog.With`. This invariant is enforced
in CI by `TestNoDirectGlobalSlogCalls` (AST scan across all non-test `.go`
files) and end-to-end runtime tests (`TestDefaultEngineDoesNotLeakToGlobalSlogDefault`).

## Example

```go
logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
	Level: slog.LevelWarn,
}))

baseEngine, err := parser.DefaultEngine()
if err != nil {
	return err
}
engine := baseEngine.WithLogger(logger)

// Uses engine logger for both parse and pre-scan:
payload, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
importsMap, err := engine.PreScanRepositoryPaths(repoRoot, paths)

// Or override for a single parse call (e.g. to capture debug HCL drift logs):
payload, err = engine.ParsePath(repoRoot, tfPath, false, parser.Options{
	Logger: debugLogger,
})
```

## Diagnostic Log Events

Every structured log record emitted by `eshu-parser` is listed below. All
events are emitted through the caller-injected `*slog.Logger` only.

| Package | Level | Message | Key attributes | Trigger condition | Paired payload bucket |
| --- | --- | --- | --- | --- | --- |
| `sql` | `WARN` | `sql parse segment bounded` | `component="parser.sql"`, `path`, `segment_offset`, `original_bytes`, `action` (`body_elided` or `segment_skipped`) | Statement segment exceeds `maxSQLSegmentBytes` (256 KiB) | `payload["sql_parse_bounded"]` |
| `hcl` | `DEBUG` | `drift parser walk truncated multi-element repeated block` | `multi_element.prefix` (`telemetrycontract.LogKeyDriftMultiElementPrefix`), `multi_element.source="parser_walk"` (`telemetrycontract.LogKeyDriftMultiElementSource`) | Repeated unlabeled nested block inside a Terraform `resource` or `ephemeral` block collapsed via first-wins | None (first occurrence kept in `attributes`) |
| `php` | `WARN` | `php parse file bounded` | `component="parser.php"`, `path`, `original_bytes`, `action="file_skipped"` | PHP source file exceeds `phpParseByteCap` (1 MiB) during `Parse` | `payload["php_parse_bounded"]` |
| `php` | `WARN` | `php pre-scan file bounded` | `component="parser.php"`, `path`, `original_bytes`, `action="file_skipped"` | PHP source file exceeds `phpParseByteCap` (1 MiB) during `PreScan` | None (pre-scan returns names only) |
| `javascript` | `WARN` | `javascript-family parse file bounded` | `component="parser.javascript"`, `path`, `original_bytes`, `action="file_skipped"` | JS/TS/TSX file exceeds `jsParseByteCap` (1 MiB) during `Parse` | `payload["js_parse_bounded"]` |
| `javascript` | `WARN` | `javascript-family pre-scan file bounded` | `component="parser.javascript"`, `path`, `original_bytes`, `action="file_skipped"` | JS/TS/TSX file exceeds `jsParseByteCap` (1 MiB) during `PreScan` | None (pre-scan returns names only) |
| `javascript` | `WARN` | `javascript-family import source exceeds bound` | `component="parser.javascript"`, `path`, `import_type`, `line_number`, `source_bytes`, `max_source_bytes`, `action="import_dropped"` | Extracted JS/TS/TSX import specifier exceeds `maxImportSourceBytes` (1024 bytes) | Entry dropped from `payload["imports"]` |

## Payload and Return-Value Diagnostic Signals

In addition to optional structured logs, `eshu-parser` surfaces bounded-work
and timing diagnostics directly in return values so callers can record metrics
or surface warnings deterministically even without a logger attached:

- **Bounded-parse payload buckets**: `sql_parse_bounded`, `php_parse_bounded`,
  `js_parse_bounded`, `terragrunt_include_warnings`, `observability_coverage_warnings`,
  and PHP config skip/drop counters (`php_config_dropped`, `php_config_unparsed`,
  `php_config_skips`).
- **Fingerprint outcomes**: `payload["fingerprint_stats"]` (`fingerprint.StatsKey`)
  carries per-file code-divergence fingerprint counts for collector telemetry.
- **Pre-scan attribution**: `Engine.PreScanRepositoryPathsWithWorkersStats` and
  `Engine.PreScanRepositoryPathsSkippingOversizeStats` return `[]PreScanFileStat`
  (per-file language and wall duration) and `[]PreScanSkip` (oversize read-cap skips).
