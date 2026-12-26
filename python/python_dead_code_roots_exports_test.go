// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package python_test

import (
	"path/filepath"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathPythonEmitsPublicAPIRootKinds(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	packageDir := filepath.Join(repoRoot, "library")
	writeTestFile(
		t,
		filepath.Join(packageDir, "__init__.py"),
		`from .models import PublicService as Service
`,
	)
	filePath := filepath.Join(packageDir, "models.py")
	writeTestFile(
		t,
		filePath,
		`__all__ = ["module_factory"]

class BaseService:
    def inherited(self):
        return "ok"

class PublicService(BaseService):
    def run(self):
        return "ok"

def module_factory():
    return PublicService()

def private_helper():
    return "candidate"
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertParserStringSliceFieldValue(
		t,
		parsertest.AssertBucketItemByName(t, got, "classes", "PublicService"),
		"dead_code_root_kinds",
		[]string{"python.package_init_export"},
	)
	assertParserStringSliceFieldValue(
		t,
		parsertest.AssertBucketItemByName(t, got, "classes", "BaseService"),
		"dead_code_root_kinds",
		[]string{"python.public_api_base"},
	)
	assertParserStringSliceFieldValue(
		t,
		assertFunctionByName(t, got, "run"),
		"dead_code_root_kinds",
		[]string{"python.public_api_member"},
	)
	assertParserStringSliceFieldValue(
		t,
		assertFunctionByName(t, got, "inherited"),
		"dead_code_root_kinds",
		[]string{"python.public_api_member"},
	)
	assertParserStringSliceFieldValue(
		t,
		assertFunctionByName(t, got, "module_factory"),
		"dead_code_root_kinds",
		[]string{"python.module_all_export"},
	)
	if _, ok := assertFunctionByName(t, got, "private_helper")["dead_code_root_kinds"]; ok {
		t.Fatalf("private_helper dead_code_root_kinds present, want absent")
	}
}

// TestDefaultEngineParsePathPythonConcatenatedAllExportsAreRoots proves that the
// split `__all__ = [...] + [...]` pattern still marks every exported symbol as a
// python.module_all_export root. The AST right-hand side is a binary_operator,
// not a list, so the export names must be collected from both operands (#3544
// Codex P2 regression).
func TestDefaultEngineParsePathPythonConcatenatedAllExportsAreRoots(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "concat_all.py")
	writeTestFile(
		t,
		filePath,
		`__all__ = ["foo"] + ["bar"]

def foo():
    return "foo"

def bar():
    return "bar"

def private_helper():
    return "candidate"
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertParserStringSliceFieldValue(
		t,
		assertFunctionByName(t, got, "foo"),
		"dead_code_root_kinds",
		[]string{"python.module_all_export"},
	)
	assertParserStringSliceFieldValue(
		t,
		assertFunctionByName(t, got, "bar"),
		"dead_code_root_kinds",
		[]string{"python.module_all_export"},
	)
	if _, ok := assertFunctionByName(t, got, "private_helper")["dead_code_root_kinds"]; ok {
		t.Fatalf("private_helper dead_code_root_kinds present, want absent")
	}
}

func TestDefaultEngineParsePathPythonDoesNotMarkUnknownDecoratorsAsDeadCodeRoots(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "decorators.py")
	writeTestFile(
		t,
		filePath,
		`def tracked(fn):
    return fn

@tracked
def helper():
    return "ok"
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	functionItem := assertFunctionByName(t, got, "helper")
	if _, ok := functionItem["dead_code_root_kinds"]; ok {
		t.Fatalf("dead_code_root_kinds = %#v, want absent for unknown decorator", functionItem["dead_code_root_kinds"])
	}
}
