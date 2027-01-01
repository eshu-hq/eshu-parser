// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"bytes"
	"math/big"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

const (
	redactedMarkerPrefix = "REDACTED_"
	maxTFVarsNumberExp   = 300
)

func isTFVarsPath(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(base, ".tfvars") || strings.HasSuffix(base, ".tfvars.json")
}

// sanitizeTFVarsSkeleton blanks out bare `REDACTED_<kind>` lines emitted by
// skeleton redaction in *.tfvars files while preserving line numbers, so the
// remaining valid variable assignments still parse cleanly with HCL.
func sanitizeTFVarsSkeleton(source []byte) []byte {
	if !bytes.Contains(source, []byte(redactedMarkerPrefix)) {
		return source
	}
	lines := strings.Split(string(source), "\n")
	changed := false
	for i, line := range lines {
		if isBareRedactedSkeletonLine(line) {
			lines[i] = ""
			changed = true
		}
	}
	if !changed {
		return source
	}
	return []byte(strings.Join(lines, "\n"))
}

func isBareRedactedSkeletonLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, redactedMarkerPrefix) {
		return false
	}
	if strings.ContainsAny(trimmed, "={}[],\"' \t") {
		return false
	}
	for i := len(redactedMarkerPrefix); i < len(trimmed); i++ {
		c := trimmed[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return len(trimmed) > len(redactedMarkerPrefix)
}

// extractTFVarsScalarValues evaluates context-free primitive scalar variables
// (string, number, bool) from a parsed *.tfvars or *.tfvars.json body while
// excluding secret-named variables, redacted placeholders, and dynamic
// expressions. The returned map matches the backend variable-input contract.
func extractTFVarsScalarValues(body *hclsyntax.Body) map[string]string {
	if body == nil || len(body.Attributes) == 0 {
		return nil
	}
	values := make(map[string]string)
	for _, item := range sortedAttributes(body.Attributes) {
		name := strings.TrimSpace(item.name)
		if name == "" || shared.IsSecretKeyName(name) {
			continue
		}
		if item.attribute == nil || item.attribute.Expr == nil {
			continue
		}
		val, diags := item.attribute.Expr.Value(nil)
		if diags.HasErrors() || !val.IsKnown() || val.IsNull() || !val.Type().IsPrimitiveType() {
			continue
		}
		rendered, ok := renderTFVarsScalar(val)
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(rendered)
		if trimmed == "" || isRedactedTFValue(trimmed) || isDynamicTFBackendValue(trimmed) || shared.IsSecretConfigValue(trimmed) {
			continue
		}
		values[name] = trimmed
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

func renderTFVarsScalar(v cty.Value) (string, bool) {
	switch v.Type() {
	case cty.String:
		return v.AsString(), true
	case cty.Bool:
		if v.True() {
			return "true", true
		}
		return "false", true
	case cty.Number:
		return renderBoundedBigFloat(v.AsBigFloat())
	default:
		return "", false
	}
}

func renderBoundedBigFloat(bf *big.Float) (string, bool) {
	if bf == nil || bf.IsInf() {
		return "", false
	}
	if bf.Sign() == 0 {
		return "0", true
	}
	if bf.IsInt() {
		if i, acc := bf.Int64(); acc == big.Exact {
			return strconv.FormatInt(i, 10), true
		}
	}
	exp := bf.MantExp(nil)
	if exp < -maxTFVarsNumberExp || exp > maxTFVarsNumberExp {
		return "", false
	}
	return bf.Text('f', -1), true
}

func isRedactedTFValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	upper := strings.ToUpper(trimmed)
	return strings.HasPrefix(upper, redactedMarkerPrefix) ||
		strings.HasPrefix(strings.ToLower(trimmed), "redacted:") ||
		strings.Contains(upper, redactedMarkerPrefix)
}

func isDynamicTFBackendValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	if strings.Contains(trimmed, "${") || strings.Contains(trimmed, "(") {
		return true
	}
	for _, prefix := range []string{"var.", "local.", "module.", "path.", "terraform.", "cty."} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}
