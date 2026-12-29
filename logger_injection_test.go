// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"context"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"io/fs"
	"log/slog"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	jsparser "github.com/eshu-hq/eshu-parser/javascript"
	phpparser "github.com/eshu-hq/eshu-parser/php"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/telemetrycontract"
)

type testLogRecorder struct {
	mu      sync.Mutex
	level   slog.Level
	records []slog.Record
}

func newTestLogRecorder(level slog.Level) *testLogRecorder {
	return &testLogRecorder{level: level}
}

func (r *testLogRecorder) Enabled(_ context.Context, level slog.Level) bool {
	return level >= r.level
}

func (r *testLogRecorder) Handle(_ context.Context, rec slog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = append(r.records, rec.Clone())
	return nil
}

func (r *testLogRecorder) WithAttrs(_ []slog.Attr) slog.Handler { return r }
func (r *testLogRecorder) WithGroup(_ string) slog.Handler      { return r }

func (r *testLogRecorder) snapshot() []slog.Record {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]slog.Record, len(r.records))
	copy(out, r.records)
	return out
}

func testRecordAttrs(r slog.Record) map[string]slog.Value {
	out := make(map[string]slog.Value)
	r.Attrs(func(a slog.Attr) bool {
		out[a.Key] = a.Value
		return true
	})
	return out
}

func oversizedSQLFunctionSource() string {
	var b strings.Builder
	b.WriteString("CREATE FUNCTION public.big_fn() RETURNS void AS $$\n")
	for b.Len() < 300*1024 {
		b.WriteString("  UPDATE users SET x = x + 1 WHERE id = 5;\n")
	}
	b.WriteString("$$ LANGUAGE plpgsql;\n")
	return b.String()
}

func oversizedJSImportSource() string {
	return `import x from "` + strings.Repeat("a", 1200) + `";` + "\n"
}

const repeatedHCLIngressSource = `resource "aws_security_group" "ex" {
  ingress {
    from_port = 80
  }
  ingress {
    from_port = 443
  }
}
`

// NOTE: does not call t.Parallel() because it temporarily replaces slog.Default().
func TestDefaultEngineDoesNotLeakToGlobalSlogDefault(t *testing.T) {
	t.Setenv("ESHU_TEST_GLOBAL_LOG_CAPTURE", "1")
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	defaultRecorder := newTestLogRecorder(slog.LevelDebug)
	slog.SetDefault(slog.New(defaultRecorder))

	repoRoot := t.TempDir()
	sqlPath := filepath.Join(repoRoot, "big.sql")
	hclPath := filepath.Join(repoRoot, "main.tf")
	phpPath := filepath.Join(repoRoot, "big.php")
	jsPath := filepath.Join(repoRoot, "big.js")
	jsImportPath := filepath.Join(repoRoot, "huge_import.js")

	writeTestFile(t, sqlPath, oversizedSQLFunctionSource())
	writeTestFile(t, hclPath, repeatedHCLIngressSource)
	writeTestFile(t, phpPath, oversizedPHPFunctionArraySource(t))
	writeTestFile(t, jsPath, oversizedJSFunctionArraySource(t))
	writeTestFile(t, jsImportPath, oversizedJSImportSource())

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v", err)
	}

	for _, path := range []string{sqlPath, hclPath, phpPath, jsPath, jsImportPath} {
		if _, err := engine.ParsePath(repoRoot, path, false, Options{}); err != nil {
			t.Fatalf("ParsePath(%q) error = %v", path, err)
		}
	}
	if _, err := engine.PreScanRepositoryPaths(repoRoot, []string{phpPath, jsPath}); err != nil {
		t.Fatalf("PreScanRepositoryPaths() error = %v", err)
	}

	// Direct backwards-compatible PreScan entrypoints must also stay silent.
	phpParser, err := engine.runtime.Parser("php")
	if err != nil {
		t.Fatalf("runtime.Parser(php) error = %v", err)
	}
	defer engine.runtime.PutParser("php", phpParser)
	if _, err := phpparser.PreScan(phpPath, phpParser); err != nil {
		t.Fatalf("php.PreScan() error = %v", err)
	}
	if _, err := jsparser.PreScan(engine.runtime.Parser, engine.runtime.PutParser, repoRoot, jsPath, "javascript", "javascript"); err != nil {
		t.Fatalf("javascript.PreScan() error = %v", err)
	}

	if recs := defaultRecorder.snapshot(); len(recs) != 0 {
		for i, rec := range recs {
			t.Logf("leaked record[%d]: level=%v msg=%q attrs=%+v", i, rec.Level, rec.Message, testRecordAttrs(rec))
		}
		t.Fatalf("slog.Default() captured %d leaked records, want 0", len(recs))
	}
}

func TestInjectedLoggerReceivesAllSevenDiagnosticEvents(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	sqlPath := filepath.Join(repoRoot, "big.sql")
	hclPath := filepath.Join(repoRoot, "main.tf")
	phpPath := filepath.Join(repoRoot, "big.php")
	jsPath := filepath.Join(repoRoot, "big.js")
	jsImportPath := filepath.Join(repoRoot, "huge_import.js")

	writeTestFile(t, sqlPath, oversizedSQLFunctionSource())
	writeTestFile(t, hclPath, repeatedHCLIngressSource)
	writeTestFile(t, phpPath, oversizedPHPFunctionArraySource(t))
	writeTestFile(t, jsPath, oversizedJSFunctionArraySource(t))
	writeTestFile(t, jsImportPath, oversizedJSImportSource())

	baseEngine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v", err)
	}

	t.Run("engine_with_logger_receives_all_parse_and_prescan_events", func(t *testing.T) {
		t.Parallel()

		recorder := newTestLogRecorder(slog.LevelDebug)
		engine := baseEngine.WithLogger(slog.New(recorder))

		for _, path := range []string{sqlPath, hclPath, phpPath, jsPath, jsImportPath} {
			if _, err := engine.ParsePath(repoRoot, path, false, Options{}); err != nil {
				t.Fatalf("ParsePath(%q) error = %v", path, err)
			}
		}
		if _, err := engine.PreScanRepositoryPaths(repoRoot, []string{phpPath, jsPath}); err != nil {
			t.Fatalf("PreScanRepositoryPaths() error = %v", err)
		}

		records := recorder.snapshot()
		wantMessages := map[string]struct {
			level     slog.Level
			component string
			action    string
		}{
			"sql parse segment bounded": {
				level:     slog.LevelWarn,
				component: "parser.sql",
				action:    "body_elided",
			},
			"drift parser walk truncated multi-element repeated block": {
				level: slog.LevelDebug,
			},
			"php parse file bounded": {
				level:     slog.LevelWarn,
				component: "parser.php",
				action:    "file_skipped",
			},
			"php pre-scan file bounded": {
				level:     slog.LevelWarn,
				component: "parser.php",
				action:    "file_skipped",
			},
			"javascript-family parse file bounded": {
				level:     slog.LevelWarn,
				component: "parser.javascript",
				action:    "file_skipped",
			},
			"javascript-family pre-scan file bounded": {
				level:     slog.LevelWarn,
				component: "parser.javascript",
				action:    "file_skipped",
			},
			"javascript-family import source exceeds bound": {
				level:     slog.LevelWarn,
				component: "parser.javascript",
				action:    "import_dropped",
			},
		}

		seen := make(map[string]bool, len(wantMessages))
		for _, rec := range records {
			spec, ok := wantMessages[rec.Message]
			if !ok {
				t.Errorf("unexpected log message %q", rec.Message)
				continue
			}
			seen[rec.Message] = true
			if rec.Level != spec.level {
				t.Errorf("%q level = %v, want %v", rec.Message, rec.Level, spec.level)
			}
			attrs := testRecordAttrs(rec)
			if spec.component != "" && attrs["component"].String() != spec.component {
				t.Errorf("%q component = %q, want %q", rec.Message, attrs["component"].String(), spec.component)
			}
			if spec.action != "" && attrs["action"].String() != spec.action {
				t.Errorf("%q action = %q, want %q", rec.Message, attrs["action"].String(), spec.action)
			}
			if rec.Message == "drift parser walk truncated multi-element repeated block" {
				if got := attrs[telemetrycontract.LogKeyDriftMultiElementPrefix].String(); got != "ingress" {
					t.Errorf("hcl prefix = %q, want %q", got, "ingress")
				}
				if got := attrs[telemetrycontract.LogKeyDriftMultiElementSource].String(); got != "parser_walk" {
					t.Errorf("hcl source = %q, want %q", got, "parser_walk")
				}
			}
		}
		for msg := range wantMessages {
			if !seen[msg] {
				t.Errorf("missing expected diagnostic log event %q", msg)
			}
		}
	})

	t.Run("options_logger_overrides_engine_logger_without_mutating_base", func(t *testing.T) {
		t.Parallel()

		engineRec := newTestLogRecorder(slog.LevelDebug)
		callRec := newTestLogRecorder(slog.LevelDebug)
		engine := baseEngine.WithLogger(slog.New(engineRec))

		if _, err := engine.ParsePath(repoRoot, sqlPath, false, Options{Logger: slog.New(callRec)}); err != nil {
			t.Fatalf("ParsePath() error = %v", err)
		}
		if got := len(callRec.snapshot()); got != 1 {
			t.Fatalf("per-call Options.Logger captured %d records, want 1", got)
		}
		if got := len(engineRec.snapshot()); got != 0 {
			t.Fatalf("engine logger captured %d records despite per-call override, want 0", got)
		}

		// Resetting to nil discards without mutating engine.
		silentEngine := engine.WithLogger(nil)
		if _, err := silentEngine.ParsePath(repoRoot, sqlPath, false, Options{}); err != nil {
			t.Fatalf("silentEngine.ParsePath() error = %v", err)
		}
		if got := len(engineRec.snapshot()); got != 0 {
			t.Fatalf("engine logger captured %d records after silentEngine call, want 0", got)
		}
	})
}

var forbiddenGlobalSlogCalls = map[string]bool{
	"Debug":        true,
	"DebugContext": true,
	"Info":         true,
	"InfoContext":  true,
	"Warn":         true,
	"WarnContext":  true,
	"Error":        true,
	"ErrorContext": true,
	"Log":          true,
	"LogAttrs":     true,
	"Default":      true,
	"SetDefault":   true,
	"With":         true,
}

func findGlobalSlogCallViolations(fset *token.FileSet, file *ast.File, relPath string) []string {
	slogAliases := make(map[string]bool)
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil || importPath != "log/slog" {
			continue
		}
		if spec.Name != nil {
			if spec.Name.Name != "_" && spec.Name.Name != "." {
				slogAliases[spec.Name.Name] = true
			}
			continue
		}
		slogAliases["slog"] = true
	}
	if len(slogAliases) == 0 {
		return nil
	}

	var violations []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok || !slogAliases[ident.Name] {
			return true
		}
		if forbiddenGlobalSlogCalls[sel.Sel.Name] {
			pos := fset.Position(call.Pos())
			violations = append(violations, relPath+":"+strconv.Itoa(pos.Line)+": "+ident.Name+"."+sel.Sel.Name+"()")
		}
		return true
	})
	return violations
}

func TestNoDirectGlobalSlogCalls(t *testing.T) {
	t.Parallel()

	t.Run("seeded_ast_guard", func(t *testing.T) {
		t.Parallel()

		fset := token.NewFileSet()
		badSrc := `package sample
import mylog "log/slog"
func f() {
	mylog.Warn("boom")
	mylog.Default().Info("leak")
}
`
		badFile, err := goparser.ParseFile(fset, "bad.go", badSrc, 0)
		if err != nil {
			t.Fatalf("ParseFile(bad) error = %v", err)
		}
		if got := findGlobalSlogCallViolations(fset, badFile, "bad.go"); len(got) != 2 {
			t.Fatalf("bad.go violations = %v, want 2", got)
		}

		goodSrc := `package sample
import "log/slog"
func f(logger *slog.Logger) {
	l := slog.New(slog.DiscardHandler)
	_ = l
	logger.Warn("ok", slog.String("k", "v"))
}
`
		goodFile, err := goparser.ParseFile(fset, "good.go", goodSrc, 0)
		if err != nil {
			t.Fatalf("ParseFile(good) error = %v", err)
		}
		if got := findGlobalSlogCallViolations(fset, goodFile, "good.go"); len(got) != 0 {
			t.Fatalf("good.go violations = %v, want 0", got)
		}
	})

	t.Run("non_test_go_sources_have_zero_global_slog_calls", func(t *testing.T) {
		t.Parallel()

		root, err := filepath.Abs(".")
		if err != nil {
			t.Fatalf("resolve repo root: %v", err)
		}

		fset := token.NewFileSet()
		var violations []string
		scanned := 0

		walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				switch entry.Name() {
				case ".git", "testdata", "vendor":
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, parseErr := goparser.ParseFile(fset, path, nil, 0)
			if parseErr != nil {
				return parseErr
			}
			scanned++
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			violations = append(violations, findGlobalSlogCallViolations(fset, file, filepath.ToSlash(rel))...)
			return nil
		})
		if walkErr != nil {
			t.Fatalf("walk module sources: %v", walkErr)
		}
		if scanned < 100 {
			t.Fatalf("scanned %d non-test .go files, want >= 100", scanned)
		}
		if len(violations) > 0 {
			sort.Strings(violations)
			t.Fatalf("forbidden global slog calls found:\n  %s", strings.Join(violations, "\n  "))
		}
	})
}
