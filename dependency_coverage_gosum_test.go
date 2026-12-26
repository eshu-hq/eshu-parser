// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDependencyCoverageGoSumDoesNotEmitConsumptionRows enforces the
// checksum-only ambiguity rule: parsing go.sum through the parent engine
// MUST NOT produce config_kind=dependency rows. go.sum records every module
// version any tool has verified, so on its own it cannot prove which version
// is currently selected. The reducer treats go.sum as missing evidence
// until paired with a go.mod require.
func TestDependencyCoverageGoSumDoesNotEmitConsumptionRows(t *testing.T) {
	t.Parallel()

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "go.sum")
	body := `golang.org/x/text v0.3.7 h1:olpwvP2KacW1ZWvsR7uQhoyTYvKAupfQrRGBFM352Gk=
golang.org/x/text v0.3.7/go.mod h1:5Zf9MlPGSHRzGAY0xqgNYbsmkNibR7P++ZRPSqVbA0Q=
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write fixture error = %v", err)
	}
	payload, err := engine.ParsePath(dir, path, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}
	rows, _ := payload["variables"].([]map[string]any)
	for _, row := range rows {
		if row["config_kind"] == "dependency" {
			t.Fatalf("go.sum emitted a config_kind=dependency row %#v; checksum-only evidence must never be admitted as consumption", row)
		}
	}
}

func dependencyConfigKindRowsByName(rows []map[string]any) map[string]map[string]any {
	out := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		if row["config_kind"] != "dependency" {
			continue
		}
		name, _ := row["name"].(string)
		if name != "" {
			out[name] = row
		}
	}
	return out
}
