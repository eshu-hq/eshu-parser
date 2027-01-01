// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package json

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eshu-hq/eshu-parser/shared"
)

func TestParseGenericJSONEmitsSafeConfigParams(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	content := `{
  "service": "billing",
  "replicas": 3,
  "enabled": true,
  "git": {
    "repoURL": "https://github.com/acme/billing.git",
    "branch": "main"
  },
  "api_token": "SECRET_TOKEN_DO_NOT_EMIT",
  "nested": {
    "db_password": "SECRET_PASSWORD_DO_NOT_EMIT"
  }
}`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	got, err := Parse(cfgPath, false, shared.Options{}, Config{})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	params, ok := got["config_params"].(map[string]string)
	if !ok {
		t.Fatalf("config_params = %T, want map[string]string", got["config_params"])
	}
	if params["service"] != "billing" || params["replicas"] != "3" || params["enabled"] != "true" || params["git.repoURL"] != "https://github.com/acme/billing.git" {
		t.Errorf("config_params = %#v", params)
	}
	if _, leaked := params["api_token"]; leaked {
		t.Fatalf("api_token leaked into config_params: %#v", params)
	}
	if _, leaked := params["nested.db_password"]; leaked {
		t.Fatalf("nested.db_password leaked into config_params: %#v", params)
	}
}
