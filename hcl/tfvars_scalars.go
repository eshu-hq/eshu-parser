// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"bytes"
	"math/big"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/eshu-hq/eshu-parser/internal/secret/detect"
	"github.com/eshu-hq/eshu-parser/shared"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

const (
	redactedMarkerPrefix       = "REDACTED_"
	maxTFVarsNumberExp         = 300
	maxTFVarsAllowedStringSize = 256
)

var (
	// tfvarsVersionPattern matches version/constraint literals that carry no
	// credential material regardless of variable name.
	tfvarsVersionPattern = regexp.MustCompile(`^(?:(?:~>|>=|<=|!=|=|>|<)\s*)?v?[0-9]+(?:\.[0-9]+){1,2}(?:-[0-9A-Za-z.+-]+)?(?:\s*,\s*(?:(?:~>|>=|<=|!=|=|>|<)\s*)?v?[0-9]+(?:\.[0-9]+){1,2}(?:-[0-9A-Za-z.+-]+)?)*$`)
	tfvarsAccountIDPat   = regexp.MustCompile(`^[0-9]{12}$`)
	tfvarsIAMRoleARNPat  = regexp.MustCompile(`^arn:aws[a-z0-9-]*:iam::[0-9]{12}:(?:role|user)/[A-Za-z0-9_+=,.@/-]+$`)
	tfvarsKMSKeyIDPat    = regexp.MustCompile(`^(?:arn:aws[a-z0-9-]*:kms:[a-z0-9-]+:[0-9]{12}:(?:key|alias)/[A-Za-z0-9/_-]+|alias/[A-Za-z0-9/_-]+|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
)

// allowlistedTFVarsStringKeys names the curated Terraform backend, cloud
// scope, and workload topology variables eligible for tfvars_scalar_values.
// Open-schema *.tfvars files are bound to RedactorSkeleton in the content
// store because arbitrary variable sensitivity is declared in variables.tf,
// not in the variable name. Here, arbitrary string variables outside this
// allowlist are withheld; allowlisted keys undergo key-specific grammar checks
// (AWS account ID, IAM ARN, KMS key ID, or state-path shape for "key") plus
// single-token non-colon and detector-based secret screening rather than
// key-agnostic skeleton redaction, so non-ARN allowlisted keys still accept
// arbitrary single-token non-colon strings that do not match credential shapes.
var allowlistedTFVarsStringKeys = map[string]struct{}{
	"account":              {},
	"account_id":           {},
	"app":                  {},
	"app_name":             {},
	"app_repo":             {},
	"assume_role_arn":      {},
	"aws_account":          {},
	"aws_account_id":       {},
	"aws_profile":          {},
	"aws_region":           {},
	"backend_bucket":       {},
	"backend_key":          {},
	"bucket":               {},
	"cluster":              {},
	"cluster_name":         {},
	"domain":               {},
	"dynamodb_table":       {},
	"env":                  {},
	"environment":          {},
	"key":                  {},
	"kms_key_id":           {},
	"location":             {},
	"namespace":            {},
	"org":                  {},
	"organization":         {},
	"prefix":               {},
	"profile":              {},
	"project":              {},
	"project_id":           {},
	"region":               {},
	"role_arn":             {},
	"service":              {},
	"service_name":         {},
	"stack":                {},
	"stack_name":           {},
	"stage":                {},
	"state_bucket":         {},
	"state_key":            {},
	"state_prefix":         {},
	"tenant":               {},
	"tfstate_bucket":       {},
	"tfstate_key":          {},
	"tier":                 {},
	"workspace":            {},
	"workspace_key_prefix": {},
}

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
	trimmed = strings.TrimSuffix(trimmed, ",")
	trimmed = strings.TrimSpace(trimmed)
	if !strings.HasPrefix(trimmed, redactedMarkerPrefix) {
		return false
	}
	if strings.ContainsAny(trimmed, "={}[],\"' \t") {
		return false
	}
	for i := len(redactedMarkerPrefix); i < len(trimmed); i++ {
		c := trimmed[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return len(trimmed) > len(redactedMarkerPrefix)
}

// extractTFVarsScalarValues evaluates context-free primitive scalar variables
// from a parsed *.tfvars or *.tfvars.json body under key-allowlist and
// shape-based screening:
//   - Booleans and bounded numbers are kept for any non-secret variable name.
//   - Strings are kept only when they are version/constraint literals OR
//     assigned to an allowlisted backend/scope/topology variable name whose
//     value passes per-key grammar checks (AWS account ID, IAM ARN, KMS key,
//     state-path shape for "key"), single-token non-colon checks, and
//     detector-based secret screening.
//   - Every other string variable (including arbitrary open-schema variables
//     whose sensitivity may be declared only in variables.tf) is withheld.
func extractTFVarsScalarValues(body *hclsyntax.Body) map[string]string {
	if body == nil || len(body.Attributes) == 0 {
		return nil
	}
	values := make(map[string]string)
	for _, item := range sortedAttributes(body.Attributes) {
		name := strings.TrimSpace(item.name)
		if name == "" || shared.IsSecretConfigKeyName(name) {
			continue
		}
		if item.attribute == nil || item.attribute.Expr == nil {
			continue
		}
		val, diags := item.attribute.Expr.Value(nil)
		if diags.HasErrors() || !val.IsKnown() || val.IsNull() || !val.Type().IsPrimitiveType() {
			continue
		}
		rendered, ok := renderTFVarsScalar(name, val)
		if !ok {
			continue
		}
		values[name] = rendered
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

func renderTFVarsScalar(name string, v cty.Value) (string, bool) {
	switch v.Type() {
	case cty.Bool:
		if v.True() {
			return "true", true
		}
		return "false", true
	case cty.Number:
		return renderBoundedBigFloat(v.AsBigFloat())
	case cty.String:
		return renderAllowlistedTFVarsString(name, v.AsString())
	default:
		return "", false
	}
}

func renderAllowlistedTFVarsString(name, raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxTFVarsAllowedStringSize {
		return "", false
	}
	if isRedactedTFValue(trimmed) || isDynamicTFBackendValue(trimmed) || shared.IsSecretConfigValue(trimmed) {
		return "", false
	}
	if detect.Finding(name+" = "+trimmed) != "" {
		return "", false
	}
	if tfvarsVersionPattern.MatchString(trimmed) {
		return trimmed, true
	}
	lowerName := strings.ToLower(strings.TrimSpace(name))
	if !isAllowlistedTFVarsStringKey(lowerName) {
		return "", false
	}
	if !matchesAllowlistedTFVarsKeyGrammar(lowerName, trimmed) {
		return "", false
	}
	return trimmed, true
}

func isAllowlistedTFVarsStringKey(lowerName string) bool {
	_, ok := allowlistedTFVarsStringKeys[lowerName]
	return ok
}

func matchesAllowlistedTFVarsKeyGrammar(lowerName, value string) bool {
	switch lowerName {
	case "role_arn", "assume_role_arn":
		return tfvarsIAMRoleARNPat.MatchString(value)
	case "kms_key_id":
		return tfvarsKMSKeyIDPat.MatchString(value)
	case "account_id", "aws_account_id":
		return tfvarsAccountIDPat.MatchString(value)
	case "key":
		// Generic "key" is only accepted when shaped like a Terraform state
		// object path (contains "/" or ends with ".tfstate"/".json"), never a
		// bare opaque token.
		if !isSafeSingleTokenTFVarsString(value) {
			return false
		}
		lower := strings.ToLower(value)
		return strings.Contains(value, "/") || strings.HasSuffix(lower, ".tfstate") || strings.HasSuffix(lower, ".json")
	default:
		return isSafeSingleTokenTFVarsString(value)
	}
}

func isSafeSingleTokenTFVarsString(value string) bool {
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == ':' {
			return false
		}
	}
	return true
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
