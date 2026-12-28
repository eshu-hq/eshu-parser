// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package python

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-parser/shared"
	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

// TestWalkCountPythonReduction pins the exact number of shared.WalkNamed
// full-tree traversals Parse performs on a single file. Uses
// shared.SetWalkNamedHookForTest to count every call site — no manual
// annotation and no log-only comment. A future full-tree walk reintroduction
// (e.g. adding a per-framework walk back) will bump this count and fail.
//
// Not parallel: SetWalkNamedHookForTest installs a process-global hook.
func TestWalkCountPythonReduction(t *testing.T) {
	source := `from fastapi import FastAPI, APIRouter
from flask import Flask

app = FastAPI()
flask_app = Flask(__name__)
router = APIRouter(prefix="/api")

@router.get("/items")
def list_items():
    return []

@app.get("/health")
async def health():
    return {"ok": True}

@flask_app.route("/status")
def status():
    return "ok"
`

	dir := t.TempDir()
	path := filepath.Join(dir, "app.py")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v, want nil", err)
	}

	parser := tree_sitter.NewParser()
	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_python.Language())); err != nil {
		t.Fatalf("SetLanguage(python) error = %v, want nil", err)
	}

	var walkNamedCalls int
	restore := shared.SetWalkNamedHookForTest(func() { walkNamedCalls++ })
	defer restore()

	payload, err := Parse(dir, path, false, shared.Options{}, parser)
	if err != nil {
		t.Fatalf("Parse() error = %v, want nil", err)
	}

	fwSemantics, ok := payload["framework_semantics"].(map[string]any)
	if !ok {
		t.Fatal("payload[\"framework_semantics\"] not a map")
	}
	frameworks, ok := fwSemantics["frameworks"].([]string)
	if !ok || len(frameworks) == 0 {
		t.Fatal("expected at least one framework detected")
	}

	// The parse calls shared.WalkNamed for:
	//   - embeddedShellCommandPayloads (1 tree walk: walkNamed)
	//   - buildPythonPrimaryIndexes (1 tree walk: walkNamed)
	//   - pythonPublicAPIRootKinds base-root pass (1 tree walk: walkNamed)
	//   - the main declaration walk (1 tree walk: walkNamed)
	//   - gatherPythonFrameworkNodes (1 tree walk: walkNamed)
	//   - emitValueFlowBuckets may or may not call walkNamed depending on options
	//
	// Call receiver inference uses the lazy per-file pythonCallInferenceIndex
	// (single-cursor scoped scans cached per scope/class) so decorator and
	// member calls add zero shared.WalkNamed rescans.
	//
	// The critical invariant: this count does NOT include the ~20 per-framework
	// walks the old code added or per-call scope rescans. If it ever goes up, a
	// full-tree or per-call walk was reintroduced.
	const wantWalkNamedCalls = 5
	if walkNamedCalls != wantWalkNamedCalls {
		t.Fatalf("shared.WalkNamed call count = %d, want %d (main walk + primary-index walk + public-API walk + gather walk + embedded-shell walk; per-framework and per-call re-walks eliminated)", walkNamedCalls, wantWalkNamedCalls)
	}
}

// TestDjangoPathImportOnlyMatchesImportFrom asserts the Django path-import
// predicate matches ONLY import_from_statement shapes (from django.urls import
// path). An import_statement (import django.urls as path) must NOT produce
// false Django route entries. This guards the #4844 trap.
//
// Not parallel: SetWalkNamedHookForTest installs a process-global hook.
func TestDjangoPathImportOnlyMatchesImportFrom(t *testing.T) {
	t.Run("negative import_statement no false routes", func(t *testing.T) {
		source := `import django.urls as path

urlpatterns = [path("admin/", admin_view)]
`

		dir := t.TempDir()
		path := filepath.Join(dir, "urls.py")
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		parser := tree_sitter.NewParser()
		if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_python.Language())); err != nil {
			t.Fatalf("SetLanguage(python) error = %v", err)
		}

		payload, err := Parse(dir, path, false, shared.Options{}, parser)
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}

		fwSemantics, ok := payload["framework_semantics"].(map[string]any)
		if !ok {
			t.Fatal("framework_semantics not a map")
		}
		django, _ := fwSemantics["django"].(map[string]any)
		if django != nil {
			entries, _ := django["route_entries"].([]map[string]string)
			if len(entries) > 0 {
				t.Fatalf("expected 0 Django route_entries for import django.urls as path, got %d: %v", len(entries), entries)
			}
			t.Fatal("expected nil django semantics for import django.urls as path, but got a non-nil map")
		}
		// Also check with gathered path directly.
		sourceBytes := []byte(source)
		ptree := parser.Parse(sourceBytes, nil)
		if ptree == nil {
			t.Fatal("nil parse tree")
		}
		defer ptree.Close()
		old := detectPythonDjangoSemantics(ptree.RootNode(), sourceBytes)
		if old != nil {
			t.Fatalf("OLD detectPythonDjangoSemantics returned non-nil for import django.urls as path: %v", old)
		}
		gathered := gatherPythonFrameworkNodes(ptree.RootNode())
		newDjango := detectPythonDjangoSemanticsGathered(gathered, sourceBytes)
		if newDjango != nil {
			t.Fatalf("NEW detectPythonDjangoSemanticsGathered returned non-nil for import django.urls as path (BUG: g.imports includes import_statement): %v", newDjango)
		}
		t.Log("negative case PASS: import django.urls as path produces no Django routes in both OLD and NEW")
	})

	t.Run("positive import_from_statement produces routes", func(t *testing.T) {
		source := `from django.urls import path

def admin_view(request):
    return None

urlpatterns = [path("admin/", admin_view)]
`

		dir := t.TempDir()
		path := filepath.Join(dir, "urls.py")
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		parser := tree_sitter.NewParser()
		if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_python.Language())); err != nil {
			t.Fatalf("SetLanguage(python) error = %v", err)
		}

		payload, err := Parse(dir, path, false, shared.Options{}, parser)
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}

		fwSemantics, ok := payload["framework_semantics"].(map[string]any)
		if !ok {
			t.Fatal("framework_semantics not a map")
		}
		django, ok := fwSemantics["django"].(map[string]any)
		if !ok || django == nil {
			t.Fatal("expected django semantics for from django.urls import path, got nil")
		}
		entries, ok := django["route_entries"].([]map[string]string)
		if !ok || len(entries) == 0 {
			t.Fatalf("expected at least 1 Django route_entry, got %d", len(entries))
		}
		t.Logf("positive case PASS: from django.urls import path produces route_entries: %v", entries)
	})
}

// TestPythonLargeClassSelfAttrInferenceBoundedWalks guards against O(N^2) class
// and scope rescans when a large class contains many methods and unresolved
// `self.<attr>.<method>()` or local receiver calls.
//
// Not parallel: SetWalkNamedHookForTest installs a process-global hook.
func TestPythonLargeClassSelfAttrInferenceBoundedWalks(t *testing.T) {
	buildSource := func(callsPerMethod int) string {
		var b strings.Builder
		b.WriteString("class BigService:\n")
		b.WriteString("    def __init__(self):\n")
		b.WriteString("        self.cache = Cache()\n")
		for i := range 50 {
			fmt.Fprintf(&b, "    def method_%d(self):\n", i)
			b.WriteString("        local = Worker()\n")
			for j := range callsPerMethod {
				fmt.Fprintf(&b, "        local.run(%d)\n", j)
				fmt.Fprintf(&b, "        self.cache.get(%d)\n", j)
				fmt.Fprintf(&b, "        self.unknown.ping(%d)\n", j)
			}
		}
		return b.String()
	}

	parseAndCount := func(name, src string) (map[string]any, int) {
		t.Helper()
		dir := t.TempDir()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		parser := tree_sitter.NewParser()
		if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_python.Language())); err != nil {
			t.Fatalf("SetLanguage(python) error = %v", err)
		}
		var walkNamedCalls int
		restore := shared.SetWalkNamedHookForTest(func() { walkNamedCalls++ })
		defer restore()

		payload, err := Parse(dir, path, false, shared.Options{}, parser)
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		return payload, walkNamedCalls
	}

	_, walksOneCall := parseAndCount("big_service_1.py", buildSource(1))
	payload, walksFiveCalls := parseAndCount("big_service_5.py", buildSource(5))

	// Adding 4x more member calls per method must add zero shared.WalkNamed calls.
	if walksFiveCalls != walksOneCall {
		t.Fatalf("shared.WalkNamed grew with call count: 1 call/method=%d, 5 calls/method=%d", walksOneCall, walksFiveCalls)
	}

	calls, ok := payload["function_calls"].([]map[string]any)
	if !ok {
		t.Fatalf("function_calls = %T, want []map[string]any", payload["function_calls"])
	}
	var cacheHits, workerHits, unknownCalls int
	for _, call := range calls {
		switch call["full_name"] {
		case "self.cache.get":
			if call["inferred_obj_type"] == "Cache" {
				cacheHits++
			}
		case "local.run":
			if call["inferred_obj_type"] == "Worker" {
				workerHits++
			}
		case "self.unknown.ping":
			if _, exists := call["inferred_obj_type"]; exists {
				t.Fatalf("self.unknown.ping unexpectedly inferred %#v", call["inferred_obj_type"])
			}
			unknownCalls++
		}
	}
	const wantEach = 50 * 5
	if cacheHits != wantEach || workerHits != wantEach || unknownCalls != wantEach {
		t.Fatalf("counts cacheHits=%d workerHits=%d unknownCalls=%d, want %d each", cacheHits, workerHits, unknownCalls, wantEach)
	}
}
