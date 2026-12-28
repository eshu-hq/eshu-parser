// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package python_test

import (
	"path/filepath"
	"testing"

	"github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathPythonScopeIsolationAndOpaqueReassignment(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "scoping.py")
	writeTestFile(
		t,
		filePath,
		`def inner_fn():
    leaked_from_fn = Cache()
    return leaked_from_fn

class Holder:
    leaked_from_class = Store()

leaked_from_fn.get("k")
leaked_from_class.save("v")

def outer():
    def inner():
        nested_only = Cache()
        return nested_only
    nested_only.get("k")

def reassign(svc: Service):
    svc.first_call()
    svc = get_opaque()
    svc.after_opaque()
    x = Cache()
    x.before_opaque()
    x = get_opaque()
    x.stale_call()
    y = x
    y.propagated_stale()
    x = Store()
    x.reassigned_call()
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	wantTyped := []struct {
		fullName string
		name     string
		wantType string
	}{
		{fullName: "svc.first_call", name: "first_call", wantType: "Service"},
		{fullName: "x.before_opaque", name: "before_opaque", wantType: "Cache"},
		{fullName: "x.reassigned_call", name: "reassigned_call", wantType: "Store"},
	}
	for _, tc := range wantTyped {
		call := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", tc.fullName)
		parsertest.AssertStringFieldValue(t, call, "name", tc.name)
		parsertest.AssertStringFieldValue(t, call, "inferred_obj_type", tc.wantType)
	}

	wantAbsent := []string{
		"leaked_from_fn.get",
		"leaked_from_class.save",
		"nested_only.get",
		"svc.after_opaque",
		"x.stale_call",
		"y.propagated_stale",
	}
	for _, fullName := range wantAbsent {
		call := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", fullName)
		if _, ok := call["inferred_obj_type"]; ok {
			t.Fatalf("%s inferred_obj_type = %#v, want absent", fullName, call["inferred_obj_type"])
		}
	}
}

func TestDefaultEngineParsePathPythonUnionAnnotationRejectsNonPipeOperators(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "unions.py")
	writeTestFile(
		t,
		filePath,
		`class BadUnion:
    bad: Store | (Cache + Other) = None
    also_bad: Store + Other = None
    good: Store | None = None

    def run(self):
        self.bad.save()
        self.also_bad.save_other()
        self.good.save_good()
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	goodCall := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", "self.good.save_good")
	parsertest.AssertStringFieldValue(t, goodCall, "inferred_obj_type", "Store")

	for _, fullName := range []string{"self.bad.save", "self.also_bad.save_other"} {
		call := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", fullName)
		if _, ok := call["inferred_obj_type"]; ok {
			t.Fatalf("%s inferred_obj_type = %#v, want absent", fullName, call["inferred_obj_type"])
		}
	}
}

func TestDefaultEngineParsePathPythonMalformedASTCallInferenceSmoke(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "malformed.py")
	writeTestFile(
		t,
		filePath,
		`class Broken(:
    attr: Store | =
    def __init__(self, x: Cache | ):
        self.cache = Cache(
        self. = broken
    def run(self):
        self.cache.get(
        self.unknown.ping()
        local =
        local.call()
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}
	calls, ok := got["function_calls"].([]map[string]any)
	if !ok {
		t.Fatalf("function_calls = %T, want []map[string]any", got["function_calls"])
	}
	for _, call := range calls {
		if _, exists := call["class_context"]; exists {
			t.Fatalf("malformed python function_calls entry unexpectedly has class_context: %#v", call)
		}
		if _, exists := call["enclosing_class_contexts"]; exists {
			t.Fatalf("malformed python function_calls entry unexpectedly has enclosing_class_contexts: %#v", call)
		}
	}
}
