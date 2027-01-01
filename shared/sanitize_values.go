// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package shared

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/eshu-hq/eshu-parser/internal/secret/detect"
)

const (
	ansibleVaultValuePrefix = "$ANSIBLE_VAULT"
	redactedValueMarker     = "REDACTED_"
)

var secretParamValuePattern = regexp.MustCompile(`(?i)(?:^|[?;&,\s_.-])(?:password|passwd|pwd|pass|token|secret|apikey|api_key|auth)\s*=`)

var secretKeySegments = map[string]struct{}{
	"apikey":      {},
	"bearer":      {},
	"cred":        {},
	"credential":  {},
	"credentials": {},
	"creds":       {},
	"jwt":         {},
	"keystore":    {},
	"pass":        {},
	"passphrase":  {},
	"passwd":      {},
	"password":    {},
	"pwd":         {},
	"secret":      {},
	"secrets":     {},
	"token":       {},
	"tokens":      {},
	"truststore":  {},
}

var nonSecretEndpointOrFileSuffixes = map[string]struct{}{
	"domain":   {},
	"endpoint": {},
	"file":     {},
	"host":     {},
	"issuer":   {},
	"method":   {},
	"mode":     {},
	"path":     {},
	"provider": {},
	"type":     {},
	"uri":      {},
	"url":      {},
}

var secretKeyAdjacentPairs = map[[2]string]struct{}{
	{"access", "key"}:     {},
	{"api", "key"}:        {},
	{"auth", "key"}:       {},
	{"client", "secret"}:  {},
	{"encryption", "key"}: {},
	{"master", "key"}:     {},
	{"private", "cert"}:   {},
	{"private", "key"}:    {},
	{"secret", "key"}:     {},
	{"signing", "key"}:    {},
	{"ssh", "key"}:        {},
	{"ssl", "key"}:        {},
	{"tls", "key"}:        {},
}

// IsSecretConfigKeyName reports whether key names a credential-bearing field
// for generic config-parameter and tfvars scalar screening. It applies
// IsSecretKeyName plus delimited/camelCase segment matching (catching
// db_pass, smtp_pwd, dbPass, api_auth, privateKey) while preserving ordinary
// endpoint/file-path keys such as auth_url, authorization_endpoint, and
// pem_file.
func IsSecretConfigKeyName(key string) bool {
	return IsSecretKeyName(key) || hasSecretKeySegment(key)
}

// hasSecretKeySegment splits a configuration key on delimiters (_, -, ., /,
// whitespace) and camelCase boundaries and reports whether any segment or
// adjacent pair names a credential (for example db_pass, smtp_pwd, dbPass,
// api_auth, privateKey) without flagging innocuous substrings such as bypass
// or endpoint/path keys such as auth_url, authorization_endpoint, and pem_file.
func hasSecretKeySegment(key string) bool {
	segments := splitKeySegments(key)
	if len(segments) == 0 {
		return false
	}
	last := segments[len(segments)-1]
	_, hasNonSecretSuffix := nonSecretEndpointOrFileSuffixes[last]
	for i, seg := range segments {
		if _, ok := secretKeySegments[seg]; ok {
			return true
		}
		if (seg == "auth" || seg == "authorization" || seg == "pem") && !hasNonSecretSuffix {
			return true
		}
		if i+1 < len(segments) {
			if _, ok := secretKeyAdjacentPairs[[2]string{seg, segments[i+1]}]; ok {
				return true
			}
		}
	}
	return false
}

func splitKeySegments(raw string) []string {
	runes := []rune(strings.TrimSpace(raw))
	if len(runes) == 0 {
		return nil
	}
	var out []string
	start := -1
	flush := func(end int) {
		if start >= 0 && end > start {
			out = append(out, strings.ToLower(string(runes[start:end])))
		}
		start = -1
	}
	for i, r := range runes {
		if r == '_' || r == '-' || r == '.' || r == '/' || unicode.IsSpace(r) {
			flush(i)
			continue
		}
		if start < 0 {
			start = i
			continue
		}
		prev := runes[i-1]
		if unicode.IsUpper(r) && unicode.IsLower(prev) {
			flush(i)
			start = i
			continue
		}
		if unicode.IsUpper(r) && unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1]) {
			flush(i)
			start = i
		}
	}
	flush(len(runes))
	return out
}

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
// carry inline credentials, vault ciphertext, detector-matched credential
// shapes (AWS access keys, live API keys, private key headers, userinfo), or
// redaction markers and must be omitted even when stored under an innocuous
// key name.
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
	if secretParamValuePattern.MatchString(trimmed) {
		return true
	}
	return len(detect.Spans(trimmed)) > 0 || detect.Finding(trimmed) != ""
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
