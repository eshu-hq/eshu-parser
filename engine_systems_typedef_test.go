// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultEngineParsePathCTypedefAliasEmitsDedicatedEntities(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "types.c")
	writeTestFile(
		t,
		filePath,
		`typedef int my_int;
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	typedefs, ok := got["typedefs"].([]map[string]any)
	if !ok {
		t.Fatalf("typedefs = %T, want []map[string]any", got["typedefs"])
	}
	want := []map[string]any{{
		"name":        "my_int",
		"line_number": 1,
		"end_line":    1,
		"lang":        "c",
		"type":        "int",
	}}
	if !reflect.DeepEqual(typedefs, want) {
		t.Fatalf("typedefs = %#v, want %#v", typedefs, want)
	}
}

func TestDefaultEngineParsePathCTypedefAliases(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "types.c")
	writeTestFile(
		t,
		filePath,
		`typedef enum {
    STATUS_OK = 0,
    STATUS_ERROR = 1,
    STATUS_NOT_FOUND = 2
} StatusCode;

typedef union {
    int intVal;
    float floatVal;
    char strVal[64];
} GenericValue;

typedef struct {
    int type;
    GenericValue value;
} TypedValue;
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertNamedBucketContains(t, got, "enums", "StatusCode")
	assertNamedBucketContains(t, got, "unions", "GenericValue")
	assertNamedBucketContains(t, got, "structs", "TypedValue")
	assertNamedBucketContains(t, got, "typedefs", "StatusCode")
	assertNamedBucketContains(t, got, "typedefs", "GenericValue")
	assertNamedBucketContains(t, got, "typedefs", "TypedValue")
}

// TestDefaultEngineParsePathCTypedefAliasesFromASTOnly pins that C typedef
// aliases are extracted from the tree-sitter type_definition AST after the
// whole-source typedef scan was removed (issue #3540). It covers function
// pointer, nested-brace anonymous struct, and named-struct forms that the old
// single-level regex scan could mishandle.
func TestDefaultEngineParsePathCTypedefAliasesFromASTOnly(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "types.c")
	writeTestFile(
		t,
		filePath,
		`typedef int (*Handler)(int code);

typedef struct {
    struct {
        int inner;
    } nested;
} Outer;

typedef struct Node {
    int value;
} NodeAlias;
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertNamedBucketContains(t, got, "typedefs", "Handler")
	assertNamedBucketContains(t, got, "typedefs", "Outer")
	assertNamedBucketContains(t, got, "typedefs", "NodeAlias")
	assertNamedBucketContains(t, got, "structs", "Outer")
	assertNamedBucketContains(t, got, "structs", "NodeAlias")
}

// TestDefaultEngineParsePathCTypedefAliasMultiDeclaratorAndArray pins the C
// typedef alias extraction once the cTypedefAliasPattern regex fallback was
// removed (issue #3573). The alias comes solely from the tree-sitter
// type_definition declarator field. A multi-declarator typedef
// (`typedef struct {...} Multi, *MultiPtr;`) yields the first declarator alias
// `Multi`, matching the prior single-alias behavior; the array form
// (`typedef char buffer[64];`) unwraps the array_declarator to `buffer`.
func TestDefaultEngineParsePathCTypedefAliasMultiDeclaratorAndArray(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "types.c")
	writeTestFile(
		t,
		filePath,
		`typedef struct {
    int a;
} Multi, *MultiPtr;

typedef char buffer[64];
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertNamedBucketContains(t, got, "typedefs", "Multi")
	assertNamedBucketContains(t, got, "structs", "Multi")
	assertNamedBucketContains(t, got, "typedefs", "buffer")
}

// TestDefaultEngineParsePathCPPNodeModuleRegistrationFromAST pins that the
// Node.js addon registration root is read from the call-expression AST after
// the whole-source NODE_MODULE regex scan was removed (issue #3540).
func TestDefaultEngineParsePathCPPNodeModuleRegistrationFromAST(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "addon.cpp")
	writeTestFile(
		t,
		filePath,
		`void InitAddon() {}

NODE_MODULE(NODE_GYP_MODULE_NAME, InitAddon)
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	init := assertFunctionByName(t, got, "InitAddon")
	roots, _ := init["dead_code_root_kinds"].([]string)
	found := false
	for _, root := range roots {
		if root == "cpp.node_addon_entrypoint" {
			found = true
		}
	}
	if !found {
		t.Fatalf("InitAddon dead_code_root_kinds = %#v, want cpp.node_addon_entrypoint", roots)
	}
}

func TestDefaultEngineParsePathSystemsEmptyFiles(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	cPath := filepath.Join(repoRoot, "empty.c")
	cppPath := filepath.Join(repoRoot, "empty.cpp")
	rustPath := filepath.Join(repoRoot, "empty.rs")

	writeTestFile(t, cPath, "")
	writeTestFile(t, cppPath, "")
	writeTestFile(t, rustPath, "")

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	cResult, err := engine.ParsePath(repoRoot, cPath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath(c) error = %v, want nil", err)
	}
	cppResult, err := engine.ParsePath(repoRoot, cppPath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath(cpp) error = %v, want nil", err)
	}
	rustResult, err := engine.ParsePath(repoRoot, rustPath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath(rust) error = %v, want nil", err)
	}

	assertEmptyNamedBucket(t, cResult, "functions")
	assertEmptyNamedBucket(t, cppResult, "functions")
	assertEmptyNamedBucket(t, rustResult, "functions")
}
