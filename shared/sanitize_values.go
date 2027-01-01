// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package shared

import (
	"regexp"
	"strings"
)

const (
	ansibleVaultValuePrefix = "$ANSIBLE_VAULT"
	redactedValueMarker     = "REDACTED_"
)

var secretParamValuePattern = regexp.MustCompile(`(?i)(?:^|[?;&,\s_.-])(?:password|pwd|token|secret|apikey|api_key)\s*=`)

// StripURLUserinfo removes embedded `user[:pass]@` credentials from the
// authority component of scheme-bearing URLs (such as http://, https://,
// ssh://, git://, git+https://, git::https://, and oci://) while leaving
// scp-style git references (git@host:org/repo.git) and `@` characters in
// paths, queries, or fragments intact.
func StripURLUserinfo(raw string) string {
	trimmed := strings.TrimSpace(raw)
	schemeIdx := strings.Index(trimmed, "://")
	if schemeIdx <= 0 {
		return raw
	}
	scheme := trimmed[:schemeIdx]
	if strings.ContainsAny(scheme, " \t\r\n/?#") {
		return raw
	}
	restStart := schemeIdx + len("://")
	rest := trimmed[restStart:]
	authEnd := strings.IndexAny(rest, "/?#")
	if authEnd < 0 {
		authEnd = len(rest)
	}
	authority := rest[:authEnd]
	atIdx := strings.LastIndex(authority, "@")
	if atIdx < 0 {
		return raw
	}
	return trimmed[:restStart] + authority[atIdx+1:] + rest[authEnd:]
}

// IsSecretConfigValue reports whether a scalar configuration value appears to
// carry inline credentials, vault ciphertext, or redaction markers and must be
// omitted even when stored under an innocuous key name.
func IsSecretConfigValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	upper := strings.ToUpper(trimmed)
	if strings.HasPrefix(upper, ansibleVaultValuePrefix) ||
		strings.Contains(upper, redactedValueMarker) ||
		strings.HasPrefix(strings.ToLower(trimmed), "redacted:") {
		return true
	}
	if hasURLUserinfoSecret(trimmed) {
		return true
	}
	return secretParamValuePattern.MatchString(trimmed)
}

func hasURLUserinfoSecret(value string) bool {
	remaining := value
	for {
		schemeIdx := strings.Index(remaining, "://")
		if schemeIdx < 0 {
			return false
		}
		schemeStart := strings.LastIndexAny(remaining[:schemeIdx], " \t\r\n,;\"'(") + 1
		scheme := strings.ToLower(remaining[schemeStart:schemeIdx])
		rest := remaining[schemeIdx+len("://"):]
		authEnd := strings.IndexAny(rest, "/?# \t\r\n")
		if authEnd < 0 {
			authEnd = len(rest)
		}
		authority := rest[:authEnd]
		if atIdx := strings.LastIndex(authority, "@"); atIdx >= 0 {
			userinfo := authority[:atIdx]
			if strings.Contains(userinfo, ":") {
				return true
			}
			if userinfo != "" && (scheme == "http" || scheme == "https" || strings.HasSuffix(scheme, "+http") || strings.HasSuffix(scheme, "+https")) {
				return true
			}
		}
		remaining = rest[authEnd:]
	}
}
