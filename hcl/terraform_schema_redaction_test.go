// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"errors"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/terraformschema"
)

// F8: a schema loader failure must surface as an error, never be swallowed
// into unredacted output.
func TestNewAttributeRedactorLoaderErrorSurfaces(t *testing.T) {
	sentinel := errors.New("schema boom")
	redactor, err := newAttributeRedactorWithLoader("", "zz_never_cached_type_for_loader_test",
		func() (*terraformschema.Registry, error) { return nil, sentinel })
	if err == nil {
		t.Fatalf("newAttributeRedactorWithLoader error = nil, redactor = %#v", redactor)
	}
	if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), "load terraform schema registry") {
		t.Fatalf("error = %v, want wrapped sentinel", err)
	}
	if redactor != nil {
		t.Fatalf("redactor = %#v, want nil on loader error", redactor)
	}
}
