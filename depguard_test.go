// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	goparser "go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func isForbiddenCoreModulePath(path string) bool {
	return path == "github.com/eshu-hq/eshu" || strings.HasPrefix(path, "github.com/eshu-hq/eshu/")
}

func TestNoCoreModuleImports(t *testing.T) {
	t.Parallel()

	t.Run("seeded_boundary_classifier", func(t *testing.T) {
		t.Parallel()

		const coreRoot = "github.com/eshu-hq/eshu"
		for _, forbidden := range []string{
			coreRoot,
			coreRoot + "/go",
			coreRoot + "/go/internal/parser",
			coreRoot + "/go/internal/telemetry",
		} {
			if !isForbiddenCoreModulePath(forbidden) {
				t.Errorf("isForbiddenCoreModulePath(%q) = false, want true", forbidden)
			}
		}
		for _, allowed := range []string{
			"github.com/eshu-hq/eshu-parser",
			"github.com/eshu-hq/eshu-parser/shared",
			"github.com/eshu-hq/eshu-sdk/factschema",
			"github.com/eshu-hq/eshu-sdk/parsercontract/pathrule",
			"github.com/eshu-hq/tree-sitter-elixir/bindings/go",
		} {
			if isForbiddenCoreModulePath(allowed) {
				t.Errorf("isForbiddenCoreModulePath(%q) = true, want false", allowed)
			}
		}
	})

	t.Run("go_sources_have_zero_core_imports", func(t *testing.T) {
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
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			file, parseErr := goparser.ParseFile(fset, path, nil, goparser.ImportsOnly)
			if parseErr != nil {
				return parseErr
			}
			scanned++
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			for _, spec := range file.Imports {
				importPath, unquoteErr := strconv.Unquote(spec.Path.Value)
				if unquoteErr != nil {
					continue
				}
				if isForbiddenCoreModulePath(importPath) {
					violations = append(violations, filepath.ToSlash(rel)+": "+importPath)
				}
			}
			return nil
		})
		if walkErr != nil {
			t.Fatalf("walk module sources: %v", walkErr)
		}
		if scanned < 100 {
			t.Fatalf("scanned %d .go files, want >= 100", scanned)
		}
		if len(violations) > 0 {
			sort.Strings(violations)
			t.Fatalf("forbidden github.com/eshu-hq/eshu/ imports found:\n  %s", strings.Join(violations, "\n  "))
		}
	})

	t.Run("go_mod_has_zero_core_requirements", func(t *testing.T) {
		t.Parallel()

		raw, err := os.ReadFile("go.mod")
		if err != nil {
			t.Fatalf("read go.mod: %v", err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			for _, field := range strings.Fields(line) {
				if isForbiddenCoreModulePath(field) {
					t.Errorf("go.mod references forbidden core module path %q", field)
				}
			}
		}
	})
}

const maxNonTestGoFilesPerDir = 40

func TestDirectoryCap40NonTestGoFiles(t *testing.T) {
	t.Parallel()

	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	counts := make(map[string]int)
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
		relDir, relErr := filepath.Rel(root, filepath.Dir(path))
		if relErr != nil {
			return relErr
		}
		counts[filepath.ToSlash(relDir)]++
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk module directories: %v", walkErr)
	}
	if len(counts) < 20 {
		t.Fatalf("scanned %d Go package directories, want >= 20", len(counts))
	}

	var violations []string
	for dir, count := range counts {
		if count > maxNonTestGoFilesPerDir {
			violations = append(violations, dir+": "+strconv.Itoa(count)+" non-test .go files (cap "+strconv.Itoa(maxNonTestGoFilesPerDir)+")")
		}
	}
	if len(violations) > 0 {
		sort.Strings(violations)
		t.Fatalf("directories exceed %d non-test .go file cap:\n  %s", maxNonTestGoFilesPerDir, strings.Join(violations, "\n  "))
	}
}

const maxGoFileLines = 500

func TestFileCap500Lines(t *testing.T) {
	t.Parallel()

	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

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
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		raw, readErr := os.ReadFile(path) // #nosec G304 -- walks Go source files within repo root.
		if readErr != nil {
			return readErr
		}
		scanned++
		lines := strings.Count(string(raw), "\n")
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			lines++
		}
		if lines > maxGoFileLines {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			violations = append(violations, filepath.ToSlash(rel)+": "+strconv.Itoa(lines)+" lines (cap "+strconv.Itoa(maxGoFileLines)+")")
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk module sources: %v", walkErr)
	}
	if scanned < 100 {
		t.Fatalf("scanned %d .go files, want >= 100", scanned)
	}
	if len(violations) > 0 {
		sort.Strings(violations)
		t.Fatalf(".go files exceed %d-line cap:\n  %s", maxGoFileLines, strings.Join(violations, "\n  "))
	}
}
