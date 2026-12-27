// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

var discoverySafeBackendAttributes = map[string]struct{}{
	"bucket":               {},
	"container_name":       {},
	"dynamodb_table":       {},
	"environment":          {},
	"hostname":             {},
	"key":                  {},
	"organization":         {},
	"path":                 {},
	"prefix":               {},
	"region":               {},
	"resource_group_name":  {},
	"storage_account_name": {},
	"use_azuread_auth":     {},
	"use_lockfile":         {},
	"workspace_key_prefix": {},
}

// backendAttributeRowKey returns the row map key used to store one parsed
// backend attribute value. Every row already carries a "path" key set to the
// repo-relative path of the .tf file the backend block was found in (see the
// row literal below); Terraform's local backend also names its state-file
// locator attribute "path" (see
// https://developer.hashicorp.com/terraform/language/backend/local). Storing
// the attribute under the same key would silently overwrite the file path
// with the state-file locator, breaking every consumer that reads row["path"]
// expecting the file path (backendModuleDir's variable/local scoping in
// go/internal/tfstate/backend_config_resolution.go). The
// attribute is stored under "state_path" instead so both values survive.
// "state_path" was chosen over an earlier "local_path" candidate because the
// durable `repository` fact ALREADY has an established, differently-scoped
// "local_path" payload field meaning the repo checkout root (see
// go/internal/collector/git/content/envelopes.go); reusing that name
// here for a completely different value (the backend's own path attribute)
// would recreate the exact class of collision this function exists to avoid
// (issue #5594).
func backendAttributeRowKey(name string) string {
	if name == "path" {
		return "state_path"
	}
	return name
}

func parseTerraformBackends(body *hclsyntax.Body, source []byte, path string) []map[string]any {
	rows := make([]map[string]any, 0)
	for _, block := range body.Blocks {
		if block.Type != "terraform" {
			continue
		}
		for _, child := range block.Body.Blocks {
			switch child.Type {
			case "backend":
				if len(child.Labels) == 0 {
					continue
				}
				backendKind := strings.TrimSpace(child.Labels[0])
				if backendKind == "" {
					continue
				}
				row := map[string]any{
					"name":         backendKind,
					"backend_kind": backendKind,
					"line_number":  child.TypeRange.Start.Line,
					"path":         path,
					"lang":         "hcl",
				}
				addDiscoverySafeBackendAttributes(row, child.Body, source)
				addBackendWorkspaces(row, child.Body, source, false)
				rows = append(rows, row)
			case "cloud":
				row := map[string]any{
					"name":         "cloud",
					"backend_kind": "cloud",
					"line_number":  child.TypeRange.Start.Line,
					"path":         path,
					"lang":         "hcl",
				}
				addDiscoverySafeBackendAttributes(row, child.Body, source)
				addBackendWorkspaces(row, child.Body, source, true)
				rows = append(rows, row)
			}
		}
	}
	return rows
}

// addDiscoverySafeBackendAttributes copies allowlisted backend attributes
// onto row. Boolean literals (use_lockfile, use_azuread_auth) keep their
// bool type; everything else follows the string convention.
func addDiscoverySafeBackendAttributes(row map[string]any, body *hclsyntax.Body, source []byte) {
	for _, item := range sortedAttributes(body.Attributes) {
		if _, ok := discoverySafeBackendAttributes[item.name]; !ok {
			continue
		}
		rowKey := backendAttributeRowKey(item.name)
		if literal, ok := item.attribute.Expr.(*hclsyntax.LiteralValueExpr); ok &&
			literal.Val.IsKnown() && !literal.Val.IsNull() && literal.Val.Type() == cty.Bool {
			row[rowKey] = literal.Val.True()
			row[rowKey+"_is_literal"] = true
			row[rowKey+"_line_number"] = item.attribute.NameRange.Start.Line
			continue
		}
		value := attributeValue(item.attribute, source)
		if value == "" {
			continue
		}
		row[rowKey] = value
		row[rowKey+"_is_literal"] = isLiteralStringAttribute(item.attribute, source)
		row[rowKey+"_line_number"] = item.attribute.NameRange.Start.Line
	}
}

// addBackendWorkspaces copies a nested workspaces {} block onto row:
// name -> workspace and prefix -> workspace_prefix for every backend, and
// (cloud only) tags -> workspace_tags and project -> workspace_project.
func addBackendWorkspaces(row map[string]any, body *hclsyntax.Body, source []byte, cloud bool) {
	for _, nested := range body.Blocks {
		if nested.Type != "workspaces" {
			continue
		}
		if attr := nested.Body.Attributes["name"]; attr != nil {
			if value := attributeValue(attr, source); value != "" {
				row["workspace"] = value
				row["workspace_is_literal"] = isLiteralStringAttribute(attr, source)
				row["workspace_line_number"] = attr.NameRange.Start.Line
			}
		}
		if attr := nested.Body.Attributes["prefix"]; attr != nil {
			if value := attributeValue(attr, source); value != "" {
				row["workspace_prefix"] = value
				row["workspace_prefix_is_literal"] = isLiteralStringAttribute(attr, source)
				row["workspace_prefix_line_number"] = attr.NameRange.Start.Line
			}
		}
		if !cloud {
			continue
		}
		if attr := nested.Body.Attributes["project"]; attr != nil && isLiteralStringAttribute(attr, source) {
			if value := attributeValue(attr, source); value != "" {
				row["workspace_project"] = value
			}
		}
		if attr := nested.Body.Attributes["tags"]; attr != nil {
			if tags := literalStringList(attr); tags != nil {
				row["workspace_tags"] = tags
			} else if isLiteralStringAttribute(attr, source) {
				if value := attributeValue(attr, source); value != "" {
					row["workspace_tags"] = value
				}
			}
		}
	}
}

// literalStringList returns the string elements of a tuple literal, or nil
// when the expression is not a tuple of known strings.
func literalStringList(attribute *hclsyntax.Attribute) []string {
	tuple, ok := attribute.Expr.(*hclsyntax.TupleConsExpr)
	if !ok {
		return nil
	}
	values := make([]string, 0, len(tuple.Exprs))
	for _, expr := range tuple.Exprs {
		literal, ok := expr.(*hclsyntax.LiteralValueExpr)
		if !ok || !literal.Val.IsKnown() || literal.Val.IsNull() || literal.Val.Type() != cty.String {
			if template, ok := expr.(*hclsyntax.TemplateExpr); ok && len(template.Variables()) == 0 {
				if v, diags := template.Value(nil); !diags.HasErrors() && v.Type() == cty.String {
					values = append(values, v.AsString())
					continue
				}
			}
			return nil
		}
		values = append(values, literal.Val.AsString())
	}
	return values
}

func isLiteralStringAttribute(attribute *hclsyntax.Attribute, source []byte) bool {
	if attribute == nil {
		return false
	}
	switch expr := attribute.Expr.(type) {
	case *hclsyntax.LiteralValueExpr:
		return expr.Val.Type() == cty.String
	case *hclsyntax.TemplateExpr:
		raw := strings.TrimSpace(sourceRange(source, expr.Range()))
		return len(expr.Variables()) == 0 && strings.HasPrefix(raw, `"`) && strings.HasSuffix(raw, `"`)
	default:
		return false
	}
}

var dataRemoteStateSafeConfigAttributes = map[string]struct{}{
	"bucket":               {},
	"container_name":       {},
	"dynamodb_table":       {},
	"hostname":             {},
	"key":                  {},
	"organization":         {},
	"path":                 {},
	"prefix":               {},
	"region":               {},
	"storage_account_name": {},
	"workspace":            {},
	"workspace_key_prefix": {},
}

// enrichTerraformRemoteStateDataRow attaches non-secret backend and locator
// metadata from a `data "terraform_remote_state" "<name>"` block onto its
// `terraform_data_sources` row. Only config keys in
// dataRemoteStateSafeConfigAttributes are kept; every other key (tokens,
// secrets, access keys, role ARNs, profiles) is excluded fail-closed.
//
// Two maps are emitted:
//   - remote_state_config holds literal values only. Existing readers
//     (tfstate.remoteStateLocatorHash) hash these values directly, so an
//     interpolated value must never appear here.
//   - remote_state_locator holds every allowlisted value, literal or
//     interpolated (raw expression text), each with a "<attr>_is_literal"
//     bool, matching parseTerraformBackends' row convention. Cross-repo
//     resolution (issue #12701) reads it to tell an unresolved bucket from an
//     absent one.
func enrichTerraformRemoteStateDataRow(row map[string]any, block *hclsyntax.Block, source []byte) {
	if row == nil || block == nil || len(block.Labels) < 2 || block.Labels[0] != "terraform_remote_state" {
		return
	}
	if backendAttr := block.Body.Attributes["backend"]; backendAttr != nil && isLiteralRemoteStateConfigValue(backendAttr.Expr, source) {
		if backendKind := strings.TrimSpace(attributeValue(backendAttr, source)); backendKind != "" {
			row["backend"] = backendKind
			row["backend_is_literal"] = true
		}
	}
	configAttr := block.Body.Attributes["config"]
	if configAttr == nil {
		return
	}
	objectExpr, ok := configAttr.Expr.(*hclsyntax.ObjectConsExpr)
	if !ok {
		return
	}
	cfg := make(map[string]any)
	locator := make(map[string]any)
	for _, item := range objectExpr.Items {
		name := strings.TrimSpace(strings.Trim(expressionText(item.KeyExpr, source), `"`))
		if name == "workspaces" {
			// Remote backend: workspaces = { name = "..." }.
			if nested, ok := item.ValueExpr.(*hclsyntax.ObjectConsExpr); ok {
				for _, sub := range nested.Items {
					subName := strings.TrimSpace(strings.Trim(expressionText(sub.KeyExpr, source), `"`))
					if subName != "name" {
						continue
					}
					subValue := strings.TrimSpace(expressionText(sub.ValueExpr, source))
					if subValue == "" {
						continue
					}
					lit := isLiteralRemoteStateConfigValue(sub.ValueExpr, source)
					locator["workspace"] = subValue
					locator["workspace_is_literal"] = lit
					locator["workspaces.name"] = subValue
					locator["workspaces.name_is_literal"] = lit
					if lit {
						cfg["workspace"] = subValue
						cfg["workspaces.name"] = subValue
					}
				}
			}
			continue
		}
		if _, allowed := dataRemoteStateSafeConfigAttributes[name]; !allowed {
			continue
		}
		value := strings.TrimSpace(expressionText(item.ValueExpr, source))
		if value == "" {
			continue
		}
		literal := isLiteralRemoteStateConfigValue(item.ValueExpr, source)
		locator[name] = value
		locator[name+"_is_literal"] = literal
		if literal {
			cfg[name] = value
		}
	}
	if len(cfg) > 0 {
		row["remote_state_config"] = cfg
	}
	if len(locator) > 0 {
		row["remote_state_locator"] = locator
	}
}
