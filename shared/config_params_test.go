// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package shared

import (
	"encoding/json"
	"reflect"
	"testing"
)

type testStringer string

func (s testStringer) String() string { return string(s) }

func TestIsSecretKeyNameSegmentsAndCamelCase(t *testing.T) {
	t.Parallel()

	secrets := []string{
		"db_pass",
		"smtp_pwd",
		"dbPass",
		"smtpPwd",
		"api_auth",
		"apiAuth",
		"db_creds",
		"privateKey",
		"apiKey",
		"accessKey",
		"signingKey",
		"clientSecret",
		"nested.db_pass",
		"nested.smtp_pwd",
		"jwt_value",
		"bearer_header",
	}
	for _, key := range secrets {
		if !IsSecretKeyName(key) {
			t.Errorf("IsSecretKeyName(%q) = false, want true", key)
		}
	}

	safe := []string{
		"region",
		"service",
		"bypass_cache",
		"compass_url",
		"private_subnet",
		"state_key",
		"key",
		"api_user",
	}
	for _, key := range safe {
		if IsSecretKeyName(key) {
			t.Errorf("IsSecretKeyName(%q) = true, want false", key)
		}
	}
}

func TestFlattenSafeConfigParamsUnifiedTypesAndScreening(t *testing.T) {
	t.Parallel()

	doc := map[string]any{
		"__eshu_line_number": 1,
		"service":            "orders",
		"bypass_cache":       true,
		"count_int":          int(4),
		"count_i64":          int64(8),
		"count_u64":          uint64(16),
		"ratio":              float64(1.5),
		"port":               json.Number("8080"),
		"custom":             testStringer("v1"),
		"db_pass":            "hunter2",
		"smtp_pwd":           "hunter3",
		"dbPass":             "hunter4",
		"api_auth":           "hunter5",
		"nested": map[string]any{
			"__eshu_line_number": 10,
			"region":             "us-east-1",
			"smtp_pwd":           "hunter6",
		},
		"aws_key":    "AKIAIOSFODNN7EXAMPLE",
		"stripe_val": "sk_live_1234567890",
	}
	got, truncated := FlattenSafeConfigParams(doc)
	if truncated {
		t.Fatalf("unexpected truncation on small doc")
	}
	want := map[string]string{
		"bypass_cache":  "true",
		"count_i64":     "8",
		"count_int":     "4",
		"count_u64":     "16",
		"custom":        "v1",
		"nested.region": "us-east-1",
		"port":          "8080",
		"ratio":         "1.5",
		"service":       "orders",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FlattenSafeConfigParams() = %#v, want %#v", got, want)
	}
}
