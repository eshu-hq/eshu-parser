// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package golang

import (
	"reflect"
	"testing"
)

// Compile-time pin: deleting PrescanFileEvidence or dropping `=` in
// compat_prescan.go fails compilation.
var _ func(*FileEvidence) = func(*PrescanFileEvidence) {} //nolint:staticcheck // SA1019: intentionally pins backward-compatible alias

func TestCompatPrescanFileEvidenceAlias(t *testing.T) {
	t.Parallel()

	got := reflect.TypeFor[*PrescanFileEvidence]() //nolint:staticcheck // SA1019: intentionally pins backward-compatible alias
	want := reflect.TypeFor[*FileEvidence]()
	if got != want {
		t.Fatalf("reflect.TypeFor[*PrescanFileEvidence]() = %v, want %v", got, want)
	}
}
