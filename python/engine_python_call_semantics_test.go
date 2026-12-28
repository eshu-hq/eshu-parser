// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package python_test

import (
	"path/filepath"
	"testing"

	"github.com/eshu-hq/eshu-parser"

	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathPythonEmitsDottedCallMetadata(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "dotted_calls.py")
	writeTestFile(
		t,
		filePath,
		`class Client:
    def service(self):
        return self

client = Client()
client.service.request()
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

	call := parsertest.AssertBucketItemByName(t, got, "function_calls", "request")
	parsertest.AssertStringFieldValue(t, call, "full_name", "client.service.request")
}

func TestDefaultEngineParsePathPythonEmitsMethodContextAndInferredReceiverType(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "handlers.py")
	writeTestFile(
		t,
		filePath,
		`class LogProcessor:
    def create_partition(self, partition):
        return partition

class LogPartition:
    @staticmethod
    def from_event(source, target):
        return LogPartition()

def lambda_handler(event, context):
    log_processor = LogProcessor()
    partition = LogPartition.from_event(source=event, target="bucket")
    log_processor.create_partition(partition=partition)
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

	parsertest.AssertStringFieldValue(t, parsertest.AssertBucketItemByName(t, got, "functions", "create_partition"), "class_context", "LogProcessor")
	parsertest.AssertStringFieldValue(t, parsertest.AssertBucketItemByName(t, got, "functions", "from_event"), "class_context", "LogPartition")
	staticCall := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", "LogPartition.from_event")
	parsertest.AssertStringFieldValue(t, staticCall, "name", "from_event")
	memberCall := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", "log_processor.create_partition")
	parsertest.AssertStringFieldValue(t, memberCall, "name", "create_partition")
	parsertest.AssertStringFieldValue(t, memberCall, "inferred_obj_type", "LogProcessor")
}

func TestDefaultEngineParsePathPythonInfersSelfReceiverType(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "processor.py")
	writeTestFile(
		t,
		filePath,
		`class LogProcessor:
    def object(self, bucket, key):
        return bucket, key

    def create_partition(self, partition):
        return self.object(bucket=partition.bucket, key=partition.key)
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

	memberCall := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", "self.object")
	parsertest.AssertStringFieldValue(t, memberCall, "name", "object")
	parsertest.AssertStringFieldValue(t, memberCall, "inferred_obj_type", "LogProcessor")
}

func TestDefaultEngineParsePathPythonNestedDefDoesNotInheritOuterClassContext(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "nested.py")
	writeTestFile(
		t,
		filePath,
		`class Foo:
    def guard(self, x):
        return x

    def outer(self, raw):
        def parse(x):
            return self.guard(x)
        return parse(raw)

class Bar:
    def outer(self):
        def __getattr__(name):
            return name
        return __getattr__

def top_outer():
    def top_inner():
        return 1
    return top_inner()

def factory():
    class Inner:
        def method(self):
            return self
    return Inner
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

	outerFn := parsertest.AssertBucketItemByName(t, got, "functions", "outer")
	parsertest.AssertStringFieldValue(t, outerFn, "class_context", "Foo")
	if _, ok := outerFn["enclosing_function"]; ok {
		t.Fatalf("outer enclosing_function = %#v, want absent", outerFn["enclosing_function"])
	}

	parseFn := parsertest.AssertBucketItemByName(t, got, "functions", "parse")
	if _, ok := parseFn["class_context"]; ok {
		t.Fatalf("nested parse class_context = %#v, want absent", parseFn["class_context"])
	}
	parsertest.AssertStringFieldValue(t, parseFn, "enclosing_function", "outer")

	guardCall := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", "self.guard")
	parsertest.AssertStringFieldValue(t, guardCall, "name", "guard")
	parsertest.AssertStringFieldValue(t, guardCall, "inferred_obj_type", "Foo")

	nestedGetAttr := parsertest.AssertBucketItemByName(t, got, "functions", "__getattr__")
	if _, ok := nestedGetAttr["class_context"]; ok {
		t.Fatalf("nested __getattr__ class_context = %#v, want absent", nestedGetAttr["class_context"])
	}
	parsertest.AssertStringFieldValue(t, nestedGetAttr, "enclosing_function", "outer")
	if roots := nestedGetAttr["dead_code_root_kinds"]; roots != nil {
		t.Fatalf("nested __getattr__ dead_code_root_kinds = %#v, want nil", roots)
	}

	topInner := parsertest.AssertBucketItemByName(t, got, "functions", "top_inner")
	if _, ok := topInner["class_context"]; ok {
		t.Fatalf("top_inner class_context = %#v, want absent", topInner["class_context"])
	}
	parsertest.AssertStringFieldValue(t, topInner, "enclosing_function", "top_outer")

	innerMethod := parsertest.AssertBucketItemByName(t, got, "functions", "method")
	parsertest.AssertStringFieldValue(t, innerMethod, "class_context", "Inner")
	if _, ok := innerMethod["enclosing_function"]; ok {
		t.Fatalf("Inner.method enclosing_function = %#v, want absent", innerMethod["enclosing_function"])
	}
}

func TestDefaultEngineParsePathPythonInfersSelfAttributeReceiverTypes(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "service.py")
	writeTestFile(
		t,
		filePath,
		`from typing import Optional
import pkg

class Service:
    metrics: MetricsClient
    queue: pkg.Queue | None = None

    def __init__(self, store: Optional[Store] = None, raw=None):
        self.cache = Cache()
        self.store = store
        self.limiter: RateLimiter = make_limiter()
        self.client = pkg.HttpClient()
        self.unknown = raw
        self.count: int = 0

    def setup(self):
        self.worker = Worker()

    def guard(self):
        return True

    async def run(self):
        self.guard()
        self.cache.set("k", "v")
        self.store.save("v")
        self.limiter.check()
        self.metrics.record("ok")
        self.queue.enqueue("job")
        self.client.fetch("/health")
        self.worker.start()
        self.unknown.ping()
        self.count.bit_length()
        def helper():
            return self.cache.get("k")
        return helper()

def handle(cache: Cache):
    return cache.flush()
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

	expected := []struct {
		fullName string
		name     string
		wantType string
	}{
		{fullName: "self.guard", name: "guard", wantType: "Service"},
		{fullName: "self.cache.set", name: "set", wantType: "Cache"},
		{fullName: "self.cache.get", name: "get", wantType: "Cache"},
		{fullName: "self.store.save", name: "save", wantType: "Store"},
		{fullName: "self.limiter.check", name: "check", wantType: "RateLimiter"},
		{fullName: "self.metrics.record", name: "record", wantType: "MetricsClient"},
		{fullName: "self.queue.enqueue", name: "enqueue", wantType: "Queue"},
		{fullName: "self.client.fetch", name: "fetch", wantType: "HttpClient"},
		{fullName: "self.worker.start", name: "start", wantType: "Worker"},
		{fullName: "cache.flush", name: "flush", wantType: "Cache"},
	}
	for _, tc := range expected {
		call := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", tc.fullName)
		parsertest.AssertStringFieldValue(t, call, "name", tc.name)
		parsertest.AssertStringFieldValue(t, call, "inferred_obj_type", tc.wantType)
	}

	for _, fullName := range []string{"self.unknown.ping", "self.count.bit_length"} {
		call := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", fullName)
		if _, ok := call["inferred_obj_type"]; ok {
			t.Fatalf("%s inferred_obj_type = %#v, want absent", fullName, call["inferred_obj_type"])
		}
	}
	for _, call := range got["function_calls"].([]map[string]any) {
		if _, ok := call["class_context"]; ok {
			t.Fatalf("python function_calls entry unexpectedly has class_context: %#v", call)
		}
		if _, ok := call["enclosing_class_contexts"]; ok {
			t.Fatalf("python function_calls entry unexpectedly has enclosing_class_contexts: %#v", call)
		}
	}
}

func TestDefaultEngineParsePathPythonSelfAttributeAndNestingEdgeCases(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "edge_cases.py")
	writeTestFile(
		t,
		filePath,
		`from typing import Union

class Outer:
    class Inner:
        def __init__(self):
            self.inner_only = InnerCache()

        def run_inner(self):
            self.inner_only.set("k", "v")

    def __init__(self):
        c = LocalCache()
        self.from_local = c
        self.fwd: "ForwardCache" = None
        self.ambig: CacheA | CacheB = None
        self.ambig_union: Union[CacheA, CacheB] = None

    def guard(self):
        return True

    def run_outer(self):
        self.from_local.put("k", "v")
        self.fwd.get("k")
        self.inner_only.leak()
        self.ambig.pick()
        self.ambig_union.pick_union()

    def override(self):
        self.from_local = OverrideCache()
        self.from_local.reset()

    async def deep(self):
        async def mid():
            def leaf():
                return self.guard()
            return leaf()
        return await mid()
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

	expected := []struct {
		fullName string
		name     string
		wantType string
	}{
		{fullName: "self.inner_only.set", name: "set", wantType: "InnerCache"},
		{fullName: "self.from_local.put", name: "put", wantType: "LocalCache"},
		{fullName: "self.fwd.get", name: "get", wantType: "ForwardCache"},
		{fullName: "self.from_local.reset", name: "reset", wantType: "OverrideCache"},
		{fullName: "self.guard", name: "guard", wantType: "Outer"},
	}
	for _, tc := range expected {
		call := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", tc.fullName)
		parsertest.AssertStringFieldValue(t, call, "name", tc.name)
		parsertest.AssertStringFieldValue(t, call, "inferred_obj_type", tc.wantType)
	}

	for _, fullName := range []string{"self.inner_only.leak", "self.ambig.pick", "self.ambig_union.pick_union"} {
		call := assertBucketItemByFieldValue(t, got, "function_calls", "full_name", fullName)
		if _, ok := call["inferred_obj_type"]; ok {
			t.Fatalf("%s inferred_obj_type = %#v, want absent", fullName, call["inferred_obj_type"])
		}
	}

	midFn := parsertest.AssertBucketItemByName(t, got, "functions", "mid")
	if _, ok := midFn["class_context"]; ok {
		t.Fatalf("mid class_context = %#v, want absent", midFn["class_context"])
	}
	parsertest.AssertStringFieldValue(t, midFn, "enclosing_function", "deep")

	leafFn := parsertest.AssertBucketItemByName(t, got, "functions", "leaf")
	if _, ok := leafFn["class_context"]; ok {
		t.Fatalf("leaf class_context = %#v, want absent", leafFn["class_context"])
	}
	parsertest.AssertStringFieldValue(t, leafFn, "enclosing_function", "mid")
}
