// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package swift_test

import (
	"path/filepath"
	"testing"

	"github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

// TestSwiftVaporGoldenFixtureDiscriminatesRouteHandler pins the swift_vapor_app
// ecosystem fixture's positive-vs-foil discrimination for the
// vapor_route_handler dead-code root: routes.swift has `import Vapor` so its
// `use: healthCheck` handler is rooted, while plain.swift carries the identical
// `use:` shape without `import Vapor`, so its statusReport handler must NOT be
// rooted. This is the unit/package-layer proof that the fixture exercises the
// detector; end-to-end verification runs in the End-to-End Integration Suite
// dead-code scenario scoped to swift_vapor_app.
func TestSwiftVaporGoldenFixtureDiscriminatesRouteHandler(t *testing.T) {
	t.Parallel()

	repoRoot := swiftFixturePath(t, "ecosystems", "swift_vapor_app")
	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	routesPath := filepath.Join(repoRoot, "Sources", "App", "routes.swift")
	routesPayload, err := engine.ParsePath(repoRoot, routesPath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath(%q) error = %v, want nil", routesPath, err)
	}
	parsertest.AssertStringSliceContains(
		t,
		parsertest.AssertBucketItemByName(t, routesPayload, "functions", "healthCheck"),
		"dead_code_root_kinds",
		"swift.vapor_route_handler",
	)

	plainPath := filepath.Join(repoRoot, "Sources", "App", "plain.swift")
	plainPayload, err := engine.ParsePath(repoRoot, plainPath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath(%q) error = %v, want nil", plainPath, err)
	}
	if foil := parsertest.AssertBucketItemByName(t, plainPayload, "functions", "statusReport"); foil["dead_code_root_kinds"] != nil {
		t.Fatalf("statusReport dead_code_root_kinds = %#v, want nil (no import Vapor)", foil["dead_code_root_kinds"])
	}
}
