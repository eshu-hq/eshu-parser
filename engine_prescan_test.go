// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"path/filepath"
	"testing"
)

func TestDefaultEnginePreScanPaths(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	pythonPath := filepath.Join(repoRoot, "service.py")
	goPath := filepath.Join(repoRoot, "main.go")
	writeTestFile(
		t,
		pythonPath,
		`class Greeter:
    pass

def hello(name):
    return name
`,
	)
	writeTestFile(
		t,
		goPath,
		`package main

type Point struct{}

func Greet() {}
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.PreScanPaths([]string{pythonPath, goPath})
	if err != nil {
		t.Fatalf("PreScanPaths() error = %v, want nil", err)
	}

	assertPrescanContains(t, got, "Greeter", pythonPath)
	assertPrescanContains(t, got, "hello", pythonPath)
	assertPrescanContains(t, got, "Point", goPath)
	assertPrescanContains(t, got, "Greet", goPath)
}

func TestDefaultEnginePreScanRepositoryPathsWithWorkersMatchesSequential(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	pythonPath := filepath.Join(repoRoot, "service.py")
	goPath := filepath.Join(repoRoot, "main.go")
	writeTestFile(
		t,
		pythonPath,
		`class Greeter:
    pass

def hello(name):
    return name
`,
	)
	writeTestFile(
		t,
		goPath,
		`package main

type Point struct{}

func Greet() {}
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	paths := []string{pythonPath, goPath}
	want, err := engine.PreScanRepositoryPaths(repoRoot, paths)
	if err != nil {
		t.Fatalf("PreScanRepositoryPaths() error = %v, want nil", err)
	}
	got, err := engine.PreScanRepositoryPathsWithWorkers(repoRoot, paths, 2)
	if err != nil {
		t.Fatalf("PreScanRepositoryPathsWithWorkers() error = %v, want nil", err)
	}

	if !prescanMapsEqual(got, want) {
		t.Fatalf("parallel prescan = %#v, want %#v", got, want)
	}
}

func TestDefaultEnginePreScanPathsJavaScriptAndTypeScript(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	jsPath := filepath.Join(repoRoot, "sample.js")
	tsPath := filepath.Join(repoRoot, "sample.ts")
	writeTestFile(
		t,
		jsPath,
		`class Greeter {}
function hello() {}
const world = () => world;
`,
	)
	writeTestFile(
		t,
		tsPath,
		`interface Reader {}
class ConfigReader implements Reader {}
function loadConfig() {}
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.PreScanPaths([]string{jsPath, tsPath})
	if err != nil {
		t.Fatalf("PreScanPaths() error = %v, want nil", err)
	}

	assertPrescanContains(t, got, "Greeter", jsPath)
	assertPrescanContains(t, got, "hello", jsPath)
	assertPrescanContains(t, got, "Reader", tsPath)
	assertPrescanContains(t, got, "ConfigReader", tsPath)
	assertPrescanContains(t, got, "loadConfig", tsPath)
}

func writeTestFile(t *testing.T, path string, body string) {
	t.Helper()

	if err := ensureParentDirectory(path); err != nil {
		t.Fatalf("ensureParentDirectory(%q) error = %v, want nil", path, err)
	}
	if err := osWriteFile(path, []byte(body)); err != nil {
		t.Fatalf("osWriteFile(%q) error = %v, want nil", path, err)
	}
}

// mustParsePath parses filePath through the default engine and fails the test
// if engine construction or parsing returns an error. It lives here rather
// than in the JavaScript engine tests because engine_bare_cr_test.go, which
// covers the parent Runtime's carriage-return handling across languages,
// also calls it. The Go-only carriage-return case moved to
// golang/engine_data_carriage_return_test.go under #6062 and calls the
// equivalent parsertest.MustParsePath there instead.
func mustParsePath(t *testing.T, repoRoot string, filePath string) map[string]any {
	t.Helper()

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}
	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}
	return got
}

func assertNamedBucketContains(t *testing.T, payload map[string]any, key string, wantName string) {
	t.Helper()

	items, ok := payload[key].([]map[string]any)
	if !ok {
		t.Fatalf("%s = %T, want []map[string]any", key, payload[key])
	}
	for _, item := range items {
		name, _ := item["name"].(string)
		if name == wantName {
			return
		}
	}
	t.Fatalf("%s missing name %q in %#v", key, wantName, items)
}

func assertEmptyNamedBucket(t *testing.T, payload map[string]any, key string) {
	t.Helper()

	items, ok := payload[key].([]map[string]any)
	if !ok {
		t.Fatalf("%s = %T, want []map[string]any", key, payload[key])
	}
	if len(items) != 0 {
		t.Fatalf("%s = %#v, want empty bucket", key, items)
	}
}

func assertBucketContainsFieldValue(
	t *testing.T,
	payload map[string]any,
	key string,
	field string,
	wantValue string,
) {
	t.Helper()

	items, ok := payload[key].([]map[string]any)
	if !ok {
		t.Fatalf("%s = %T, want []map[string]any", key, payload[key])
	}
	for _, item := range items {
		value, _ := item[field].(string)
		if value == wantValue {
			return
		}
	}
	t.Fatalf("%s missing %s=%q in %#v", key, field, wantValue, items)
}

func assertPrescanContains(t *testing.T, importsMap map[string][]string, name string, wantPath string) {
	t.Helper()

	paths, ok := importsMap[name]
	if !ok {
		t.Fatalf("imports map missing %q", name)
	}
	for _, path := range paths {
		if path == wantPath {
			return
		}
	}
	t.Fatalf("imports map[%q] = %#v, want path %q", name, paths, wantPath)
}

func prescanMapsEqual(left, right map[string][]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, leftPaths := range left {
		rightPaths, ok := right[key]
		if !ok || len(leftPaths) != len(rightPaths) {
			return false
		}
		for i := range leftPaths {
			if leftPaths[i] != rightPaths[i] {
				return false
			}
		}
	}
	return true
}
