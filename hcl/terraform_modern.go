// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

func parseTerraformImportBlock(block *hclsyntax.Block, source []byte, path string) map[string]any {
	to := attributeValue(block.Body.Attributes["to"], source)
	row := map[string]any{
		"name":        fallbackTerraformName(to, "import", block.TypeRange.Start.Line),
		"line_number": block.TypeRange.Start.Line,
		"to":          to,
		"provider":    attributeValue(block.Body.Attributes["provider"], source),
		"id":          attributeValue(block.Body.Attributes["id"], source),
		"path":        path,
		"lang":        "hcl",
	}
	if idAttr := block.Body.Attributes["id"]; idAttr != nil {
		row["id_is_literal"] = isLiteralStringAttribute(idAttr, source)
	}
	if forEach := attributeSourceText(block.Body.Attributes["for_each"], source); forEach != "" {
		row["for_each"] = forEach
	}
	return row
}

func parseTerraformMovedBlock(block *hclsyntax.Block, source []byte, path string) map[string]any {
	from := attributeValue(block.Body.Attributes["from"], source)
	to := attributeValue(block.Body.Attributes["to"], source)
	name := fallbackTerraformName(strings.TrimSpace(from+" -> "+to), "moved", block.TypeRange.Start.Line)
	return map[string]any{
		"name":        name,
		"line_number": block.TypeRange.Start.Line,
		"from":        from,
		"to":          to,
		"path":        path,
		"lang":        "hcl",
	}
}

func parseTerraformRemovedBlock(block *hclsyntax.Block, source []byte, path string) map[string]any {
	from := attributeValue(block.Body.Attributes["from"], source)
	row := map[string]any{
		"name":        fallbackTerraformName(from, "removed", block.TypeRange.Start.Line),
		"line_number": block.TypeRange.Start.Line,
		"from":        from,
		"path":        path,
		"lang":        "hcl",
	}
	if destroy := terraformRemovedLifecycleDestroy(block, source); destroy != "" {
		row["lifecycle_destroy"] = destroy
	}
	return row
}

func parseTerraformCheckBlock(block *hclsyntax.Block, path string) map[string]any {
	assertCount := 0
	for _, child := range block.Body.Blocks {
		if child.Type == "assert" {
			assertCount++
		}
	}
	return map[string]any{
		"name":         block.Labels[0],
		"line_number":  block.TypeRange.Start.Line,
		"assert_count": assertCount,
		"path":         path,
		"lang":         "hcl",
	}
}

func terraformRemovedLifecycleDestroy(block *hclsyntax.Block, source []byte) string {
	for _, child := range block.Body.Blocks {
		if child.Type != "lifecycle" {
			continue
		}
		return attributeSourceText(child.Body.Attributes["destroy"], source)
	}
	return ""
}

func fallbackTerraformName(value string, prefix string, line int) string {
	name := strings.TrimSpace(value)
	if name != "" {
		return name
	}
	return fmt.Sprintf("%s:%d", prefix, line)
}

// addTerraformEncryptionMetadata records non-secret OpenTofu encryption {}
// metadata on a terraform_blocks row: that encryption is configured, and
// the key_provider / method type.label pairs. Attribute values inside
// those blocks (passphrases, key material) are never read.
func addTerraformEncryptionMetadata(row map[string]any, block *hclsyntax.Block) {
	var keyProviders, methods []string
	found := false
	for _, child := range block.Body.Blocks {
		if child.Type != "encryption" {
			continue
		}
		found = true
		for _, nested := range child.Body.Blocks {
			label := strings.Join(nested.Labels, ".")
			switch nested.Type {
			case "key_provider":
				if label != "" {
					keyProviders = append(keyProviders, label)
				}
			case "method":
				if label != "" {
					methods = append(methods, label)
				}
			}
		}
	}
	if !found {
		return
	}
	sort.Strings(keyProviders)
	sort.Strings(methods)
	row["has_encryption"] = true
	if keyProviders == nil {
		keyProviders = []string{}
	}
	if methods == nil {
		methods = []string{}
	}
	row["encryption_key_providers"] = keyProviders
	row["encryption_methods"] = methods
}

// lifecycleEnabledText returns the enabled expression from the first
// lifecycle {} nested block that sets one, or "" when none does. OpenTofu
// 1.11's enabled is a lifecycle sub-argument, never a top-level attribute.
func lifecycleEnabledText(block *hclsyntax.Block, source []byte) string {
	for _, nested := range block.Body.Blocks {
		if nested.Type != "lifecycle" {
			continue
		}
		if text := metaArgumentText(nested.Body.Attributes["enabled"], source); text != "" {
			return text
		}
	}
	return ""
}

// metaArgumentText renders one meta-argument attribute's source text in
// native-spelling canonical form: JSON's quoted whole-string interpolation
// ("${var.create}") and native traversal (var.create) both yield
// "var.create". Native expressions return their raw source untouched, so
// `var.mode == "on"` keeps its closing quote. Only a single
// TemplateWrapExpr is unwrapped, using the already-unescaped template
// text; multi-part templates such as "${var.a}${var.b}" stay intact.
func metaArgumentText(attr *hclsyntax.Attribute, source []byte) string {
	if attr == nil {
		return ""
	}
	switch attr.Expr.(type) {
	case *hclsyntax.TemplateWrapExpr:
		if inner, ok := singleInterpolationInner(templateStringText(attr, source)); ok {
			return inner
		}
	case *hclsyntax.TemplateExpr:
		if text := templateStringText(attr, source); text != "" {
			return text
		}
	case *hclsyntax.LiteralValueExpr:
		if lit := attr.Expr.(*hclsyntax.LiteralValueExpr); lit.Val.IsKnown() && !lit.Val.IsNull() && lit.Val.Type().Equals(cty.String) {
			return lit.Val.AsString()
		}
	}
	if text := strings.TrimSpace(sourceRange(source, attr.Expr.Range())); text != "" {
		return text
	}
	return strings.TrimSpace(expressionText(attr.Expr, source))
}

// templateStringText returns the decoded content of an attribute whose
// source is one quoted string: the outer quotes are removed and escapes
// are unescaped ("${var.x == \"y\"}" becomes ${var.x == "y"}). A source
// that is not a quoted string (a heredoc template) returns its raw
// trimmed text, and an empty source range returns "".
func templateStringText(attr *hclsyntax.Attribute, source []byte) string {
	raw := strings.TrimSpace(sourceRange(source, attr.Expr.Range()))
	if raw == "" {
		return ""
	}
	if unquoted, err := strconv.Unquote(raw); err == nil {
		return unquoted
	}
	var jsonString string
	if err := json.Unmarshal([]byte(raw), &jsonString); err == nil {
		return jsonString
	}
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		return raw[1 : len(raw)-1]
	}
	return raw
}

// singleInterpolationInner returns the inner expression text when s is
// exactly one "${...}" interpolation, brace-matched so nested maps and
// quoted strings inside do not end it early. Multi-part templates such
// as "${var.a}${var.b}" report false.
func singleInterpolationInner(s string) (string, bool) {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "${") {
		return "", false
	}
	depth := 1
	inString := false
	escaped := false
	for i := 2; i < len(trimmed); i++ {
		c := trimmed[i]
		switch {
		case escaped:
			escaped = false
		case inString && c == '\\':
			escaped = true
		case c == '"':
			inString = !inString
		case inString:
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				if i != len(trimmed)-1 {
					return "", false
				}
				return strings.TrimSpace(trimmed[2:i]), true
			}
		}
	}
	return "", false
}

func isTerraformLockFile(path string) bool {
	return strings.EqualFold(filepath.Base(path), ".terraform.lock.hcl")
}
