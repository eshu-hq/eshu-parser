// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func (c *tfEvidenceCollector) inspectIAMPolicyDocument(block *hclsyntax.Block) {
	for _, stmt := range block.Body.Blocks {
		if stmt.Type != "statement" || stmt.Body == nil {
			continue
		}
		if effect := attributeValue(stmt.Body.Attributes["effect"], c.source); strings.EqualFold(effect, "Deny") {
			continue
		}
		actions := exprStringListForScan(stmt.Body.Attributes["actions"])
		resources := exprStringListForScan(stmt.Body.Attributes["resources"])
		c.recordIAMSSMStatement(actions, resources, stmt.TypeRange.Start.Line)
	}
}

func (c *tfEvidenceCollector) inspectIAMPolicyExpr(expr hclsyntax.Expression, fallbackLine int) {
	if expr == nil {
		return
	}
	line := expr.Range().Start.Line
	if line <= 0 {
		line = fallbackLine
	}
	if fn, ok := expr.(*hclsyntax.FunctionCallExpr); ok && fn.Name == "jsonencode" && len(fn.Args) == 1 {
		c.inspectJSONEncodePolicyObject(fn.Args[0], line)
		return
	}
	if raw := reconstructTemplateForScan(expr); strings.Contains(raw, "Statement") {
		c.inspectRawPolicyJSON(raw, line)
	}
}

func (c *tfEvidenceCollector) inspectJSONEncodePolicyObject(expr hclsyntax.Expression, fallbackLine int) {
	obj, ok := expr.(*hclsyntax.ObjectConsExpr)
	if !ok {
		return
	}
	for _, item := range obj.Items {
		if !strings.EqualFold(objectKeyLiteral(item.KeyExpr), "Statement") {
			continue
		}
		for _, stmtExpr := range expandExprList(item.ValueExpr) {
			stmtObj, ok := stmtExpr.(*hclsyntax.ObjectConsExpr)
			if !ok {
				continue
			}
			var effect string
			var actions, resources []string
			stmtLine := stmtObj.Range().Start.Line
			if stmtLine <= 0 {
				stmtLine = fallbackLine
			}
			for _, field := range stmtObj.Items {
				switch strings.ToLower(objectKeyLiteral(field.KeyExpr)) {
				case "effect":
					if v, ok := evalStringExpression(field.ValueExpr); ok {
						effect = v
					}
				case "action":
					actions = append(actions, exprListStrings(field.ValueExpr)...)
				case "resource":
					resources = append(resources, exprListStrings(field.ValueExpr)...)
				}
			}
			if strings.EqualFold(effect, "Deny") {
				continue
			}
			c.recordIAMSSMStatement(actions, resources, stmtLine)
		}
	}
}

func (c *tfEvidenceCollector) inspectRawPolicyJSON(raw string, line int) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return
	}
	var stmts []any
	switch typed := doc["Statement"].(type) {
	case []any:
		stmts = typed
	case map[string]any:
		stmts = []any{typed}
	}
	for _, rawStmt := range stmts {
		stmt, ok := rawStmt.(map[string]any)
		if !ok {
			continue
		}
		if eff, _ := stmt["Effect"].(string); strings.EqualFold(eff, "Deny") {
			continue
		}
		actions := anyToStrings(stmt["Action"])
		resources := anyToStrings(stmt["Resource"])
		c.recordIAMSSMStatement(actions, resources, line)
	}
}

func (c *tfEvidenceCollector) recordIAMSSMStatement(actions, resources []string, line int) {
	ssmActions := filterSSMReadActions(actions)
	if len(ssmActions) == 0 || len(resources) == 0 {
		return
	}
	if line <= 0 {
		line = 1
	}
	for _, res := range resources {
		for _, m := range tfConfigPathPattern.FindAllStringSubmatch(res, -1) {
			if len(m) < 2 {
				continue
			}
			svc := strings.TrimSpace(m[1])
			if svc == "" {
				continue
			}
			key := svc + "|" + res
			if _, exists := c.seenReads[key]; exists {
				continue
			}
			c.seenReads[key] = struct{}{}
			c.iamSSMReads = append(c.iamSSMReads, map[string]any{
				"name":         svc,
				"service_name": svc,
				"resource":     res,
				"actions":      ssmActions,
				"line_number":  line,
				"path":         c.path,
				"lang":         "hcl",
			})
		}
	}
}

func isIAMPolicyResourceType(resourceType string) bool {
	switch resourceType {
	case "aws_iam_policy", "aws_iam_role_policy", "aws_iam_group_policy", "aws_iam_user_policy":
		return true
	default:
		return false
	}
}

func filterSSMReadActions(actions []string) []string {
	var matched []string
	seen := map[string]struct{}{}
	for _, action := range actions {
		trimmed := strings.TrimSpace(action)
		switch strings.ToLower(trimmed) {
		case "ssm:getparameter", "ssm:getparameters", "ssm:getparametersbypath", "ssm:get*", "ssm:*":
			if _, ok := seen[trimmed]; !ok {
				seen[trimmed] = struct{}{}
				matched = append(matched, trimmed)
			}
		}
	}
	sort.Strings(matched)
	return matched
}

func exprStringListForScan(attr *hclsyntax.Attribute) []string {
	if attr == nil || attr.Expr == nil {
		return nil
	}
	return exprListStrings(attr.Expr)
}

func exprListStrings(expr hclsyntax.Expression) []string {
	items := expandExprList(expr)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s := reconstructTemplateForScan(item); strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func expandExprList(expr hclsyntax.Expression) []hclsyntax.Expression {
	if expr == nil {
		return nil
	}
	if tuple, ok := expr.(*hclsyntax.TupleConsExpr); ok {
		return tuple.Exprs
	}
	return []hclsyntax.Expression{expr}
}

func anyToStrings(raw any) []string {
	switch typed := raw.(type) {
	case string:
		if strings.TrimSpace(typed) != "" {
			return []string{strings.TrimSpace(typed)}
		}
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	return nil
}
