// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	"github.com/eshu-hq/eshu-sdk/terraformschema"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

var (
	tfGitHubRepoPattern = regexp.MustCompile(`(?i)github\.com[:/]([A-Za-z0-9._-]+/[A-Za-z0-9._-]+?)(?:\.git)?(?:[^A-Za-z0-9._-]|$)`)
	tfOIDCRepoPattern   = regexp.MustCompile(`(?i)\brepo:([A-Za-z0-9._-]+/[A-Za-z0-9._-]+):`)
	tfConfigPathPattern = regexp.MustCompile(`/(?:configd|api)/([A-Za-z0-9._-]+)(?:/|\*|$)`)
)

func classifyRuntimePlatformKind(source string) string {
	lower := strings.ToLower(strings.TrimSpace(source))
	if lower == "" {
		return ""
	}
	switch {
	case strings.Contains(lower, "ecs-application/aws") || strings.Contains(lower, "ecs-service"):
		return "ecs"
	case strings.Contains(lower, "lambda-function") || strings.Contains(lower, "serverless-function"):
		return "lambda"
	case strings.Contains(lower, "cloudflare-worker"):
		return "cloudflare_workers"
	case strings.Contains(lower, "cloud-run"):
		return "cloud_run"
	default:
		return ""
	}
}

func enrichTerraformModuleRow(row map[string]any, block *hclsyntax.Block, source []byte) {
	if appName := attributeValue(block.Body.Attributes["app_name"], source); appName != "" {
		row["app_name"] = appName
	}
	if appRepo := attributeValue(block.Body.Attributes["app_repo"], source); appRepo != "" {
		row["app_repo"] = appRepo
	}
	modSource, _ := row["source"].(string)
	if platform := classifyRuntimePlatformKind(modSource); platform != "" {
		row["runtime_platform_kind"] = platform
	}
}

func attachTerraformResourceProviderPin(
	row map[string]any,
	block *hclsyntax.Block,
	source []byte,
	providerMetadata map[string]map[string]string,
) {
	if len(block.Labels) < 1 {
		return
	}
	local := providerLocalName(block, source)
	if local == "" {
		local = defaultProviderLocalName(block.Labels[0])
	}
	meta, ok := providerMetadata[local]
	if !ok {
		return
	}
	if provSource := strings.TrimSpace(meta["source"]); provSource != "" {
		row["provider_source"] = provSource
	}
	if version := strings.TrimSpace(meta["version"]); version != "" {
		if major, ok := terraformschema.ParseMajorVersion(version); ok && major > 0 {
			row["provider_major"] = major
		}
	}
}

func sortHCLBuckets(payload map[string]any) {
	for _, bucket := range []string{
		"terraform_blocks",
		"terraform_resources",
		"terraform_variables",
		"terraform_outputs",
		"terraform_modules",
		"terraform_data_sources",
		"terraform_ephemeral_resources",
		"terraform_providers",
		"terraform_locals",
		"terraform_backends",
		"terraform_imports",
		"terraform_moved_blocks",
		"terraform_removed_blocks",
		"terraform_checks",
		"terraform_lock_providers",
		"terraform_repo_references",
		"terraform_iam_ssm_config_reads",
		"terraform_runtime_service_modules",
		"pagerduty_declarations",
		"observability_declared_folders",
		"observability_declared_dashboards",
		"observability_declared_datasources",
		"observability_declared_alert_rules",
		"observability_coverage_warnings",
		"terragrunt_configs",
		"terragrunt_dependencies",
		"terragrunt_locals",
		"terragrunt_inputs",
		"terragrunt_remote_states",
		"terragrunt_include_warnings",
	} {
		shared.SortNamedBucket(payload, bucket)
	}
	sortTerraformRepoReferences(payload)
}

func sortTerraformRepoReferences(payload map[string]any) {
	items, _ := payload["terraform_repo_references"].([]map[string]any)
	slices.SortFunc(items, func(left, right map[string]any) int {
		if delta := shared.IntValue(left["line_number"]) - shared.IntValue(right["line_number"]); delta != 0 {
			return delta
		}
		leftName, _ := left["name"].(string)
		rightName, _ := right["name"].(string)
		if cmp := strings.Compare(leftName, rightName); cmp != 0 {
			return cmp
		}
		leftKind, _ := left["ref_kind"].(string)
		rightKind, _ := right["ref_kind"].(string)
		if cmp := strings.Compare(leftKind, rightKind); cmp != 0 {
			return cmp
		}
		leftVal, _ := left["value"].(string)
		rightVal, _ := right["value"].(string)
		if cmp := strings.Compare(leftVal, rightVal); cmp != 0 {
			return cmp
		}
		return shared.IntValue(left["byte_offset"]) - shared.IntValue(right["byte_offset"])
	})
	payload["terraform_repo_references"] = items
}

// extractTerraformEvidence emits structured terraform_repo_references,
// terraform_iam_ssm_config_reads, and terraform_runtime_service_modules rows
// directly from the parsed HCL/JSON AST (never raw comments or redacted values).
func extractTerraformEvidence(payload map[string]any, body *hclsyntax.Body, source []byte, path string) {
	if body == nil {
		return
	}
	collector := &tfEvidenceCollector{
		path:      path,
		source:    source,
		seenRefs:  map[string]struct{}{},
		seenReads: map[string]struct{}{},
	}
	collector.walkBody(body)
	for _, row := range collector.repoRefs {
		shared.AppendBucket(payload, "terraform_repo_references", row)
	}
	for _, row := range collector.iamSSMReads {
		shared.AppendBucket(payload, "terraform_iam_ssm_config_reads", row)
	}
	for _, row := range collector.runtimeModules {
		shared.AppendBucket(payload, "terraform_runtime_service_modules", row)
	}
}

type tfEvidenceCollector struct {
	path           string
	source         []byte
	repoRefs       []map[string]any
	iamSSMReads    []map[string]any
	runtimeModules []map[string]any
	seenRefs       map[string]struct{}
	seenReads      map[string]struct{}
}

func (c *tfEvidenceCollector) walkBody(body *hclsyntax.Body) {
	if body == nil {
		return
	}
	for _, item := range sortedAttributes(body.Attributes) {
		if shared.IsSecretKeyName(item.name) {
			continue
		}
		c.walkAttr(item.name, item.attribute)
	}
	for _, block := range body.Blocks {
		c.walkBlock(block)
	}
}

func (c *tfEvidenceCollector) walkBlock(block *hclsyntax.Block) {
	if block == nil || block.Body == nil {
		return
	}
	switch block.Type {
	case "module":
		c.inspectRuntimeModule(block)
	case "data":
		if len(block.Labels) >= 2 && block.Labels[0] == "aws_iam_policy_document" {
			c.inspectIAMPolicyDocument(block)
		}
	case "resource":
		if len(block.Labels) >= 2 && isIAMPolicyResourceType(block.Labels[0]) {
			if policyAttr := block.Body.Attributes["policy"]; policyAttr != nil {
				c.inspectIAMPolicyExpr(policyAttr.Expr, block.TypeRange.Start.Line)
			}
		}
	}
	c.walkBody(block.Body)
}

func (c *tfEvidenceCollector) inspectRuntimeModule(block *hclsyntax.Block) {
	if len(block.Labels) == 0 {
		return
	}
	modSource := attributeValue(block.Body.Attributes["source"], c.source)
	platform := classifyRuntimePlatformKind(modSource)
	if platform == "" {
		return
	}
	row := map[string]any{
		"name":                  block.Labels[0],
		"line_number":           block.TypeRange.Start.Line,
		"source":                modSource,
		"runtime_platform_kind": platform,
		"path":                  c.path,
		"lang":                  "hcl",
	}
	if deploymentName := attributeValue(block.Body.Attributes["name"], c.source); deploymentName != "" {
		row["deployment_name"] = deploymentName
	}
	if appName := attributeValue(block.Body.Attributes["app_name"], c.source); appName != "" {
		row["app_name"] = appName
	}
	if appRepo := attributeValue(block.Body.Attributes["app_repo"], c.source); appRepo != "" {
		row["app_repo"] = appRepo
	}
	if repoName := attributeValue(block.Body.Attributes["repo_name"], c.source); repoName != "" {
		row["repo_name"] = repoName
	}
	if cluster := attributeValue(block.Body.Attributes["cluster_name"], c.source); cluster != "" {
		row["cluster_name"] = cluster
	}
	c.runtimeModules = append(c.runtimeModules, row)
}

func (c *tfEvidenceCollector) walkAttr(attrName string, attr *hclsyntax.Attribute) {
	if attr == nil || attr.Expr == nil {
		return
	}
	lowerName := strings.ToLower(strings.TrimSpace(attrName))
	if lowerName == "app_repo" || lowerName == "app_name" {
		if lit, ok := evalStringExpression(attr.Expr); ok && !isRedactedTFValue(lit) {
			c.addRepoRef(lowerName, lit, attr.Expr.Range())
		}
	}
	c.walkExpr(attr.Expr)
}

func (c *tfEvidenceCollector) walkExpr(expr hclsyntax.Expression) {
	if expr == nil {
		return
	}
	switch typed := expr.(type) {
	case *hclsyntax.LiteralValueExpr:
		if typed.Val.IsKnown() && !typed.Val.IsNull() && typed.Val.Type().Equals(cty.String) {
			c.inspectStringLiteral(typed.Val.AsString(), typed.Range())
		}
	case *hclsyntax.TemplateExpr:
		if text := reconstructTemplateForScan(typed); text != "" {
			c.inspectStringLiteral(text, typed.Range())
		}
		for _, part := range typed.Parts {
			if _, isLit := part.(*hclsyntax.LiteralValueExpr); !isLit {
				c.walkExpr(part)
			}
		}
	case *hclsyntax.TemplateWrapExpr:
		c.walkExpr(typed.Wrapped)
	case *hclsyntax.TupleConsExpr:
		for _, elem := range typed.Exprs {
			c.walkExpr(elem)
		}
	case *hclsyntax.ObjectConsExpr:
		for _, item := range typed.Items {
			keyName := objectKeyLiteral(item.KeyExpr)
			if keyName != "" && shared.IsSecretKeyName(keyName) {
				continue
			}
			lowerKey := strings.ToLower(keyName)
			if lowerKey == "app_repo" || lowerKey == "app_name" {
				if lit, ok := evalStringExpression(item.ValueExpr); ok && !isRedactedTFValue(lit) {
					c.addRepoRef(lowerKey, lit, item.ValueExpr.Range())
				}
			}
			c.walkExpr(item.ValueExpr)
		}
	case *hclsyntax.FunctionCallExpr:
		for _, arg := range typed.Args {
			c.walkExpr(arg)
		}
	case *hclsyntax.ConditionalExpr:
		c.walkExpr(typed.TrueResult)
		c.walkExpr(typed.FalseResult)
	case *hclsyntax.ParenthesesExpr:
		c.walkExpr(typed.Expression)
	}
}

func (c *tfEvidenceCollector) inspectStringLiteral(text string, rng hcl.Range) {
	text = strings.TrimSpace(text)
	if text == "" || isRedactedTFValue(text) {
		return
	}
	for _, m := range tfGitHubRepoPattern.FindAllStringSubmatch(text, -1) {
		if len(m) >= 2 {
			val := strings.TrimSuffix(strings.TrimSpace(m[1]), ".git")
			if val != "" && !strings.Contains(val, "*") {
				c.addRepoRef("github_repo", val, rng)
			}
		}
	}
	for _, m := range tfOIDCRepoPattern.FindAllStringSubmatch(text, -1) {
		if len(m) >= 2 {
			val := strings.TrimSpace(m[1])
			if val != "" && !strings.Contains(val, "*") {
				c.addRepoRef("github_actions_oidc", val, rng)
			}
		}
	}
	for _, m := range tfConfigPathPattern.FindAllStringSubmatch(text, -1) {
		if len(m) >= 2 {
			val := strings.TrimSpace(m[1])
			if val != "" {
				c.addRepoRef("config_path", val, rng)
			}
		}
	}
}

func (c *tfEvidenceCollector) addRepoRef(refKind, value string, rng hcl.Range) {
	value = strings.TrimSpace(value)
	if value == "" || isRedactedTFValue(value) {
		return
	}
	line := rng.Start.Line
	if line <= 0 {
		line = 1
	}
	dedupeKey := refKind + "|" + value + "|" + strconv.Itoa(line)
	if _, exists := c.seenRefs[dedupeKey]; exists {
		return
	}
	c.seenRefs[dedupeKey] = struct{}{}
	byteLength := rng.End.Byte - rng.Start.Byte
	if byteLength < 0 {
		byteLength = 0
	}
	c.repoRefs = append(c.repoRefs, map[string]any{
		"name":        value,
		"ref_kind":    refKind,
		"value":       value,
		"line_number": line,
		"byte_offset": rng.Start.Byte,
		"byte_length": byteLength,
		"path":        c.path,
		"lang":        "hcl",
	})
}

func evalStringExpression(expr hclsyntax.Expression) (string, bool) {
	if expr == nil {
		return "", false
	}
	val, diags := expr.Value(nil)
	if diags.HasErrors() || !val.IsKnown() || val.IsNull() || !val.Type().Equals(cty.String) {
		return "", false
	}
	return strings.TrimSpace(val.AsString()), true
}

func objectKeyLiteral(expr hclsyntax.Expression) string {
	if keyExpr, ok := expr.(*hclsyntax.ObjectConsKeyExpr); ok {
		expr = keyExpr.Wrapped
	}
	if trav, ok := expr.(*hclsyntax.ScopeTraversalExpr); ok && len(trav.Traversal) == 1 {
		if root, ok := trav.Traversal[0].(hcl.TraverseRoot); ok {
			return root.Name
		}
	}
	if val, ok := evalStringExpression(expr); ok {
		return val
	}
	return ""
}

func reconstructTemplateForScan(expr hclsyntax.Expression) string {
	switch typed := expr.(type) {
	case *hclsyntax.LiteralValueExpr:
		if typed.Val.IsKnown() && !typed.Val.IsNull() && typed.Val.Type().Equals(cty.String) {
			return typed.Val.AsString()
		}
	case *hclsyntax.TemplateExpr:
		var b strings.Builder
		for _, part := range typed.Parts {
			if lit, ok := part.(*hclsyntax.LiteralValueExpr); ok && lit.Val.IsKnown() && !lit.Val.IsNull() && lit.Val.Type().Equals(cty.String) {
				b.WriteString(lit.Val.AsString())
			} else {
				b.WriteByte('*')
			}
		}
		return b.String()
	}
	return ""
}
