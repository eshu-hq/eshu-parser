// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestCAndCPPBodylessTypeReferencesOmittedFromDeclarations(t *testing.T) {
	t.Parallel()

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v", err)
	}

	t.Run("c bodyless struct enum union references omitted", func(t *testing.T) {
		t.Parallel()
		repoRoot := t.TempDir()
		filePath := filepath.Join(repoRoot, "sample.c")
		writeTestFile(t, filePath, `struct Point {
    int x;
};

enum Color {
    RED = 0
};

union Payload {
    int i;
};

typedef struct Opaque Opaque;
typedef	int (*TabTypedef)(int);
typedef
long NewlineTypedef;
/* lead */ typedef short CommentTypedef;

int compute(struct Point a, enum Color c, union Payload p) {
    struct Point local = a;
    return local.x;
}
`)
		got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath() error = %v", err)
		}
		structs, _ := got["structs"].([]map[string]any)
		var pointCount int
		for _, item := range structs {
			if item["name"] == "Point" {
				pointCount++
			}
		}
		if pointCount != 1 {
			t.Fatalf("structs Point count = %d, want 1 (bodyless param/local refs must not emit): %#v", pointCount, structs)
		}
		assertNamedBucketContains(t, got, "structs", "Opaque")
		assertNamedBucketContains(t, got, "typedefs", "Opaque")
		assertNamedBucketContains(t, got, "typedefs", "TabTypedef")
		assertNamedBucketContains(t, got, "typedefs", "NewlineTypedef")
		assertNamedBucketContains(t, got, "typedefs", "CommentTypedef")

		enums, _ := got["enums"].([]map[string]any)
		if len(enums) != 1 || enums[0]["name"] != "Color" {
			t.Fatalf("enums = %#v, want single Color declaration", enums)
		}
		unions, _ := got["unions"].([]map[string]any)
		if len(unions) != 1 || unions[0]["name"] != "Payload" {
			t.Fatalf("unions = %#v, want single Payload declaration", unions)
		}
	})

	t.Run("cpp variables do not leak into typedefs and using alias emits", func(t *testing.T) {
		t.Parallel()
		repoRoot := t.TempDir()
		filePath := filepath.Join(repoRoot, "sample.cpp")
		writeTestFile(t, filePath, `struct Metric {
    int value;
};

using CounterId = int;
typedef unsigned long TickCount;
typedef	int TabAlias;
typedef
long NewlineAlias;
/* lead */ typedef short CommentAlias;
const char* FAKE_RAW = "struct Ghost {};";

int compute(struct Metric m) {
    return m.value;
}
`)
		got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath() error = %v", err)
		}
		structs, _ := got["structs"].([]map[string]any)
		if len(structs) != 1 || structs[0]["name"] != "Metric" {
			t.Fatalf("structs = %#v, want single Metric declaration", structs)
		}
		assertNamedBucketContains(t, got, "typedefs", "CounterId")
		assertNamedBucketContains(t, got, "typedefs", "TickCount")
		assertNamedBucketContains(t, got, "typedefs", "TabAlias")
		assertNamedBucketContains(t, got, "typedefs", "NewlineAlias")
		assertNamedBucketContains(t, got, "typedefs", "CommentAlias")
		for _, item := range got["typedefs"].([]map[string]any) {
			if item["name"] == "FAKE_RAW" {
				t.Fatalf("non-typedef variable FAKE_RAW leaked into typedefs: %#v", got["typedefs"])
			}
		}

		preScan, err := engine.PreScanRepositoryPaths(repoRoot, []string{filePath})
		if err != nil {
			t.Fatalf("PreScanRepositoryPaths() error = %v", err)
		}
		if _, ok := preScan["CounterId"]; !ok {
			t.Fatalf("PreScan missing C++ using alias CounterId: %#v", preScan)
		}
	})
}

func TestCSharpLocalFunctionOmitsClassContext(t *testing.T) {
	t.Parallel()

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v", err)
	}
	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "Service.cs")
	writeTestFile(t, filePath, `namespace Demo;

public interface IRunner {
    int Execute(int x);
}

public class Runner : IRunner {
    public int Execute(int x) {
        int LocalAdjust(int v) => v + 1;
        return LocalAdjust(x);
    }
}
`)
	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v", err)
	}
	localFn := assertFunctionByName(t, got, "LocalAdjust")
	if ctx, ok := localFn["class_context"].(string); ok && ctx != "" {
		t.Fatalf("LocalAdjust class_context = %q, want empty (local function is not a class method)", ctx)
	}
	if roots, ok := localFn["dead_code_root_kinds"].([]string); ok && len(roots) > 0 {
		t.Fatalf("LocalAdjust dead_code_root_kinds = %#v, want none", roots)
	}
	execFn := assertFunctionByName(t, got, "Execute")
	if execFn["class_context"] != "IRunner" && execFn["class_context"] != "Runner" {
		t.Fatalf("Execute class_context = %#v, want IRunner or Runner", execFn["class_context"])
	}
}

func TestPHPEnumDeclarationEmitsEnumsAndMethodsAndPreScanParity(t *testing.T) {
	t.Parallel()

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v", err)
	}
	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "Stage.php")
	writeTestFile(t, filePath, `<?php

namespace Demo;

interface Labelled {
    public function label(): string;
}

enum Stage: string implements Labelled {
    case Draft = 'draft';
    case Live = 'live';

    public static function formatValue(string $v): string {
        return $v;
    }

    public function label(): string {
        return self::formatValue($this->value);
    }
}
`)
	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v", err)
	}
	assertNamedBucketContains(t, got, "enums", "Stage")
	var foundEnumMethod bool
	var foundImplRoot bool
	for _, fn := range got["functions"].([]map[string]any) {
		if fn["name"] == "label" && fn["class_context"] == "Stage" {
			foundEnumMethod = true
			if roots, ok := fn["dead_code_root_kinds"].([]string); ok && slices.Contains(roots, "php.interface_implementation_method") {
				foundImplRoot = true
			}
		}
	}
	if !foundEnumMethod {
		t.Fatalf("missing Stage::label enum method in functions: %#v", got["functions"])
	}
	if !foundImplRoot {
		t.Fatalf("Stage::label missing php.interface_implementation_method root: %#v", got["functions"])
	}
	var foundSelfCall bool
	for _, call := range got["function_calls"].([]map[string]any) {
		if call["name"] == "formatValue" && call["full_name"] == "Stage.formatValue" {
			foundSelfCall = true
		}
	}
	if !foundSelfCall {
		t.Fatalf("self::formatValue inside enum method did not resolve to Stage.formatValue: %#v", got["function_calls"])
	}

	derived := DerivePreScanNames(got)
	legacy, err := engine.PreScanRepositoryPaths(repoRoot, []string{filePath})
	if err != nil {
		t.Fatalf("PreScanRepositoryPaths() error = %v", err)
	}
	var legacyNames []string
	for name := range legacy {
		legacyNames = append(legacyNames, name)
	}
	slices.Sort(derived)
	slices.Sort(legacyNames)
	if !slices.Equal(derived, legacyNames) {
		t.Fatalf("PHP DerivePreScanNames() = %v, want legacy %v", derived, legacyNames)
	}
	if !slices.Contains(derived, "Stage") {
		t.Fatalf("PHP DerivePreScanNames() missing enum Stage: %v", derived)
	}
}

func TestSwiftTypeAliasEmitsAndPreScans(t *testing.T) {
	t.Parallel()

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v", err)
	}
	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "Sample.swift")
	writeTestFile(t, filePath, `typealias ScoreValue = Int

struct Point {
    let x: ScoreValue
}
`)
	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v", err)
	}
	assertNamedBucketContains(t, got, "type_aliases", "ScoreValue")

	preScan, err := engine.PreScanRepositoryPaths(repoRoot, []string{filePath})
	if err != nil {
		t.Fatalf("PreScanRepositoryPaths() error = %v", err)
	}
	if _, ok := preScan["ScoreValue"]; !ok {
		t.Fatalf("Swift PreScan missing typealias ScoreValue: %#v", preScan)
	}
}

func TestRustAndKotlinDeclarationKindMetadataPreservesClassesBucket(t *testing.T) {
	t.Parallel()

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v", err)
	}

	t.Run("rust struct enum union stamp declaration_kind in classes", func(t *testing.T) {
		t.Parallel()
		repoRoot := t.TempDir()
		filePath := filepath.Join(repoRoot, "sample.rs")
		writeTestFile(t, filePath, `pub struct Engine {
    pub id: u32,
}

pub enum Status {
    Ready,
}

pub union RawWord {
    pub a: u32,
    pub b: f32,
}
`)
		got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath() error = %v", err)
		}
		want := map[string]string{
			"Engine":  "struct",
			"Status":  "enum",
			"RawWord": "union",
		}
		seen := make(map[string]string)
		for _, item := range got["classes"].([]map[string]any) {
			name, _ := item["name"].(string)
			dk, _ := item["declaration_kind"].(string)
			seen[name] = dk
		}
		for name, wantKind := range want {
			if seen[name] != wantKind {
				t.Fatalf("rust classes[%q] declaration_kind = %q, want %q (all=%#v)", name, seen[name], wantKind, got["classes"])
			}
		}
	})

	t.Run("kotlin class enum object companion stamp declaration_kind in classes", func(t *testing.T) {
		t.Parallel()
		repoRoot := t.TempDir()
		filePath := filepath.Join(repoRoot, "Sample.kt")
		writeTestFile(t, filePath, `package demo

enum class Mode {
    FAST,
    SAFE
}

object Defaults {
    fun value(): Int = 1
}

class Runner {
    companion object {
        fun build(): Runner = Runner()
    }
}
`)
		got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath() error = %v", err)
		}
		want := map[string]string{
			"Mode":      "enum",
			"Defaults":  "object",
			"Runner":    "class",
			"Companion": "companion_object",
		}
		seen := make(map[string]string)
		for _, item := range got["classes"].([]map[string]any) {
			name, _ := item["name"].(string)
			dk, _ := item["declaration_kind"].(string)
			seen[name] = dk
		}
		for name, wantKind := range want {
			if seen[name] != wantKind {
				t.Fatalf("kotlin classes[%q] declaration_kind = %q, want %q (all=%#v)", name, seen[name], wantKind, got["classes"])
			}
		}
	})
}
