// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package prescan

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_go "github.com/tree-sitter/tree-sitter-go/bindings/go"
)

func TestPreScanFileEvidenceReturnsFileEvidence(t *testing.T) {
	t.Parallel()

	src := `package sample

type Runner interface {
	Run()
}

type worker struct{}

func (worker) Run() {}

func Execute[T Runner](t T) {
	t.Run()
}
`
	path := filepath.Join(t.TempDir(), "sample.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v, want nil", err)
	}

	parser := tree_sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_go.Language())); err != nil {
		t.Fatalf("SetLanguage(go) error = %v, want nil", err)
	}

	evidence, err := PreScanFileEvidence(parser, path)
	if err != nil {
		t.Fatalf("PreScanFileEvidence() error = %v, want nil", err)
	}

	// Verify the deprecated alias remains identical to FileEvidence.
	var _ func(*FileEvidence) = func(*PrescanFileEvidence) {} //nolint:staticcheck // SA1019: intentionally pins backward-compatible alias
	if evidence == nil {
		t.Fatal("PreScanFileEvidence() returned nil evidence")
	}

	if got := evidence.LocalInterfaceMethods["runner"]; !slices.Equal(got, []string{"run"}) {
		t.Fatalf("LocalInterfaceMethods[runner] = %v, want [run]", got)
	}
	if !slices.Contains(evidence.MethodDeclarationKeys, "worker.run") {
		t.Fatalf("MethodDeclarationKeys = %v, want worker.run", evidence.MethodDeclarationKeys)
	}
	if !slices.Contains(evidence.GenericConstraintInterfaceNames, "runner") {
		t.Fatalf("GenericConstraintInterfaceNames = %v, want runner", evidence.GenericConstraintInterfaceNames)
	}
}
