// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package shared

import "testing"

func TestStripURLUserinfo(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "https user and token stripped",
			raw:  "https://user:tok@github.com/org/repo.git",
			want: "https://github.com/org/repo.git",
		},
		{
			name: "http token only stripped",
			raw:  "http://ghp_secret@example.com/repo.git",
			want: "http://example.com/repo.git",
		},
		{
			name: "ssh userinfo stripped",
			raw:  "ssh://git@github.com/org/repo.git",
			want: "ssh://github.com/org/repo.git",
		},
		{
			name: "git+https userinfo stripped",
			raw:  "git+https://x-token:ghs_abc@github.com/org/repo.git",
			want: "git+https://github.com/org/repo.git",
		},
		{
			name: "git::https terraform prefix stripped",
			raw:  "git::https://u:p@github.com/org/repo.git//mod?ref=v1",
			want: "git::https://github.com/org/repo.git//mod?ref=v1",
		},
		{
			name: "oci userinfo stripped",
			raw:  "oci://user:pass@ghcr.io/org/chart",
			want: "oci://ghcr.io/org/chart",
		},
		{
			name: "password containing at-sign uses last at in authority",
			raw:  "https://user:p@ss@github.com:8443/org/repo.git#v2",
			want: "https://github.com:8443/org/repo.git#v2",
		},
		{
			name: "scp style git reference preserved intact",
			raw:  "git@github.com:org/repo.git",
			want: "git@github.com:org/repo.git",
		},
		{
			name: "at-sign in path preserved intact",
			raw:  "https://github.com/org/repo/blob/main/file@2.txt",
			want: "https://github.com/org/repo/blob/main/file@2.txt",
		},
		{
			name: "plain URL without userinfo preserved",
			raw:  "https://github.com/org/repo.git",
			want: "https://github.com/org/repo.git",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := StripURLUserinfo(tc.raw); got != tc.want {
				t.Errorf("StripURLUserinfo(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestIsSecretConfigValue(t *testing.T) {
	t.Parallel()

	secrets := []string{
		"postgres://user:s3cret@db/x",
		"https://u:tok@host/x",
		"https://ghp_token@github.com/org/repo.git",
		"jdbc:postgresql://db/x?user=a&password=hunter2",
		"Server=a;Password=zzz",
		"Server=a;Pwd=zzz",
		"https://api.example.com/v1?token=abc",
		"https://api.example.com/v1?api_key=abc",
		"https://api.example.com/v1?apikey=abc",
		"client_secret=supersecret",
		"$ANSIBLE_VAULT;1.1;AES256\n313233",
		"REDACTED_GENERIC_SECRET",
		"redacted:secret",
	}
	for _, val := range secrets {
		if !IsSecretConfigValue(val) {
			t.Errorf("IsSecretConfigValue(%q) = false, want true", val)
		}
	}

	safe := []string{
		"",
		"orders",
		"https://github.com/org/repo.git",
		"git@github.com:org/repo.git",
		"ssh://git@github.com/org/repo.git",
		"ops@example.com",
		"https://github.com/org/repo/blob/main/file@2.txt",
		"password_file=/etc/secret-path",
		"charts/{{ .service }}",
	}
	for _, val := range safe {
		if IsSecretConfigValue(val) {
			t.Errorf("IsSecretConfigValue(%q) = true, want false", val)
		}
	}
}
