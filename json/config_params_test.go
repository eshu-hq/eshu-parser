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
	if _, truncated := got["config_params_truncated"]; truncated {
		t.Fatalf("unexpected config_params_truncated on small config: %#v", got["config_params_truncated"])
	}
}

func TestParseGenericJSONDropsSecretValuesAndSignalsTruncation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "secrets.json")
	content := `{
  "service": "billing",
  "db_pass": "hunter2",
  "smtp_pwd": "hunter3",
  "dbPass": "hunter4",
  "api_auth": "hunter5",
  "aws_val": "AKIAIOSFODNN7EXAMPLE",
  "stripe_val": "sk_live_1234567890",
  "dsn": "https://u:tok@host/x",
  "database_url": "postgres://user:s3cret@db/x",
  "jdbc_url": "jdbc:postgresql://db/x?user=a&password=hunter2",
  "connection_string": "Server=a;Password=zzz",
  "odbc_dsn": "Server=a;Pwd=zzz",
  "webhook": "https://hooks.example.com/notify?api_key=abc123",
  "vault_blob": "$ANSIBLE_VAULT;1.1;AES256\ndeadbeef",
  "redacted": "REDACTED_GENERIC_SECRET",
  "safe_scp": "git@github.com:org/repo.git",
  "safe_email": "ops@example.com"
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
	for _, secretKey := range []string{"db_pass", "smtp_pwd", "dbPass", "api_auth", "aws_val", "stripe_val", "dsn", "database_url", "jdbc_url", "connection_string", "odbc_dsn", "webhook", "vault_blob", "redacted"} {
		if val, leaked := params[secretKey]; leaked {
			t.Fatalf("secret value leaked under non-secret key %q = %q", secretKey, val)
		}
	}
	if params["service"] != "billing" || params["safe_scp"] != "git@github.com:org/repo.git" || params["safe_email"] != "ops@example.com" {
		t.Fatalf("safe values altered/dropped: %#v", params)
	}
	if _, truncated := got["config_params_truncated"]; truncated {
		t.Fatalf("secret screening should not set config_params_truncated")
	}

	// Oversized value (>512 chars) sets config_params_truncated: true.
	oversizePath := filepath.Join(dir, "oversize.json")
	longVal := make([]byte, 520)
	for i := range longVal {
		longVal[i] = 'a'
	}
	if err := os.WriteFile(oversizePath, []byte(`{"ok":"yes","big":"`+string(longVal)+`"}`), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	gotOver, err := Parse(oversizePath, false, shared.Options{}, Config{})
	if err != nil {
		t.Fatalf("Parse(oversize) error = %v", err)
	}
	if gotOver["config_params_truncated"] != true {
		t.Fatalf("oversize config_params_truncated = %#v, want true", gotOver["config_params_truncated"])
	}

	// >256 entries sets config_params_truncated: true; exactly 256 does not.
	buildJSON := func(n int) []byte {
		var b []byte
		b = append(b, '{')
		for i := 0; i < n; i++ {
			if i > 0 {
				b = append(b, ',')
			}
			b = append(b, []byte(`"k`+string(rune('0'+i/100))+string(rune('0'+(i/10)%10))+string(rune('0'+i%10))+`":"v"`)...)
		}
		b = append(b, '}')
		return b
	}
	exactPath := filepath.Join(dir, "exact256.json")
	if err := os.WriteFile(exactPath, buildJSON(256), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	gotExact, err := Parse(exactPath, false, shared.Options{}, Config{})
	if err != nil {
		t.Fatalf("Parse(exact256) error = %v", err)
	}
	if _, truncated := gotExact["config_params_truncated"]; truncated {
		t.Fatalf("exact 256 entries should not set config_params_truncated")
	}
	capPath := filepath.Join(dir, "over256.json")
	if err := os.WriteFile(capPath, buildJSON(260), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	gotCap, err := Parse(capPath, false, shared.Options{}, Config{})
	if err != nil {
		t.Fatalf("Parse(over256) error = %v", err)
	}
	if gotCap["config_params_truncated"] != true {
		t.Fatalf("260 entries config_params_truncated = %#v, want true", gotCap["config_params_truncated"])
	}
}
