// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"path/filepath"
	"strings"

	yamlv3 "gopkg.in/yaml.v3"
)

var ghaWorkflowInputRepoKeys = []string{
	"workflow_input_repository",
	"workflow_input_repositories",
	"automation-repo",
	"automation_repo",
}

func isGitHubActionsWorkflowPath(path string) bool {
	slashed := strings.ToLower(filepath.ToSlash(strings.TrimSpace(path)))
	var rel string
	switch {
	case strings.HasPrefix(slashed, ".github/workflows/"):
		rel = strings.TrimPrefix(slashed, ".github/workflows/")
	default:
		idx := strings.LastIndex(slashed, "/.github/workflows/")
		if idx < 0 {
			return false
		}
		rel = slashed[idx+len("/.github/workflows/"):]
	}
	if rel == "" || strings.Contains(rel, "/") {
		return false
	}
	for _, ext := range []string{".yml", ".yaml"} {
		if strings.HasSuffix(rel, ext) && strings.TrimSuffix(rel, ext) != "" {
			return true
		}
	}
	return false
}

func isGitHubActionsActionFile(filename string, document map[string]any) bool {
	lower := strings.ToLower(strings.TrimSpace(filename))
	if lower != "action.yml" && lower != "action.yaml" {
		return false
	}
	_, hasRuns := document["runs"].(map[string]any)
	return hasRuns
}

// extractGitHubActionsReferences extracts structured workflow and composite
// action references (reusable workflows, actions/checkout repositories,
// workflow input repositories, and third-party actions) with real YAML node
// line numbers.
func extractGitHubActionsReferences(
	document map[string]any,
	path string,
	filename string,
	lineNumber int,
	rootNode *yamlv3.Node,
) []map[string]any {
	if isGitHubActionsWorkflowPath(path) {
		return extractGitHubWorkflowReferences(document, path, lineNumber, rootNode)
	}
	if isGitHubActionsActionFile(filename, document) {
		return extractGitHubCompositeActionReferences(document, path, lineNumber, rootNode)
	}
	return nil
}

func extractGitHubWorkflowReferences(
	document map[string]any,
	path string,
	lineNumber int,
	rootNode *yamlv3.Node,
) []map[string]any {
	jobs, ok := document["jobs"].(map[string]any)
	if !ok || len(jobs) == 0 {
		return nil
	}
	jobsNode := yamlMappingChild(rootNode, "jobs")
	rows := make([]map[string]any, 0)
	for _, jobName := range sortedMapKeysAny(jobs) {
		jobMap, ok := jobs[jobName].(map[string]any)
		if !ok {
			continue
		}
		jobNode := yamlMappingChild(jobsNode, jobName)
		jobLine := nodeLineOr(jobNode, lineNumber)

		if uses := yamlStringScalar(jobMap["uses"]); uses != "" {
			usesLine := nodeLineOr(yamlMappingChild(jobNode, "uses"), jobLine)
			if row := buildGHAReusableWorkflowRow(uses, jobName, path, usesLine); row != nil {
				rows = append(rows, row)
			}
		}

		if withMap, ok := jobMap["with"].(map[string]any); ok {
			withNode := yamlMappingChild(jobNode, "with")
			for _, inputKey := range ghaWorkflowInputRepoKeys {
				rawVal, exists := withMap[inputKey]
				if !exists {
					continue
				}
				keyNode := yamlMappingChild(withNode, inputKey)
				rows = append(rows, extractGHAInputRepoRows(rawVal, keyNode, inputKey, jobName, path, jobLine)...)
			}
		}

		if steps, ok := jobMap["steps"].([]any); ok {
			stepsNode := yamlMappingChild(jobNode, "steps")
			rows = append(rows, extractGHAStepRows(steps, stepsNode, jobName, path, jobLine)...)
		}
	}
	return rows
}

func extractGitHubCompositeActionReferences(
	document map[string]any,
	path string,
	lineNumber int,
	rootNode *yamlv3.Node,
) []map[string]any {
	runs, ok := document["runs"].(map[string]any)
	if !ok {
		return nil
	}
	steps, ok := runs["steps"].([]any)
	if !ok || len(steps) == 0 {
		return nil
	}
	runsNode := yamlMappingChild(rootNode, "runs")
	stepsNode := yamlMappingChild(runsNode, "steps")
	return extractGHAStepRows(steps, stepsNode, "", path, nodeLineOr(runsNode, lineNumber))
}

func extractGHAStepRows(
	steps []any,
	stepsNode *yamlv3.Node,
	jobName string,
	path string,
	fallbackLine int,
) []map[string]any {
	var stepNodes []*yamlv3.Node
	if stepsNode != nil && stepsNode.Kind == yamlv3.SequenceNode {
		stepNodes = stepsNode.Content
	}

	rows := make([]map[string]any, 0)
	for idx, rawStep := range steps {
		stepMap, ok := rawStep.(map[string]any)
		if !ok {
			continue
		}
		var stepNode *yamlv3.Node
		if idx < len(stepNodes) {
			stepNode = stepNodes[idx]
		}
		stepLine := nodeLineOr(stepNode, fallbackLine)
		uses := yamlStringScalar(stepMap["uses"])
		if uses == "" {
			continue
		}
		usesLine := nodeLineOr(yamlMappingChild(stepNode, "uses"), stepLine)

		if isGHACheckoutUses(uses) {
			if withMap, ok := stepMap["with"].(map[string]any); ok {
				if repo := yamlStringScalar(withMap["repository"]); repo != "" {
					withNode := yamlMappingChild(stepNode, "with")
					repoLine := nodeLineOr(yamlMappingChild(withNode, "repository"), usesLine)
					row := map[string]any{
						"name":        repo,
						"line_number": repoLine,
						"ref_kind":    "checkout_repository",
						"raw_ref":     repo,
						"step_uses":   uses,
						"path":        path,
						"lang":        "yaml",
					}
					if jobName != "" {
						row["job_name"] = jobName
					}
					rows = append(rows, row)
				}
			}
			continue
		}

		if actionRepo, repo, actionPath, refName, ok := parseGHAActionUses(uses); ok {
			row := map[string]any{
				"name":              uses,
				"line_number":       usesLine,
				"ref_kind":          "action",
				"raw_ref":           uses,
				"action_repository": actionRepo,
				"repo":              repo,
				"pinned":            isPinnedCommitSHA(refName),
				"path":              path,
				"lang":              "yaml",
			}
			if actionPath != "" {
				row["action_path"] = actionPath
			}
			if refName != "" {
				row["ref_name"] = refName
			}
			if jobName != "" {
				row["job_name"] = jobName
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func extractGHAInputRepoRows(
	rawVal any,
	valNode *yamlv3.Node,
	inputKey string,
	jobName string,
	path string,
	fallbackLine int,
) []map[string]any {
	valLine := nodeLineOr(valNode, fallbackLine)
	rows := make([]map[string]any, 0)
	add := func(value string, line int) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		row := map[string]any{
			"name":        value,
			"line_number": line,
			"ref_kind":    "workflow_input_repository",
			"raw_ref":     value,
			"input_key":   inputKey,
			"path":        path,
			"lang":        "yaml",
		}
		if jobName != "" {
			row["job_name"] = jobName
		}
		rows = append(rows, row)
	}

	switch typed := rawVal.(type) {
	case string:
		add(typed, valLine)
	case []any:
		var itemNodes []*yamlv3.Node
		if valNode != nil && valNode.Kind == yamlv3.SequenceNode {
			itemNodes = valNode.Content
		}
		for idx, item := range typed {
			itemLine := valLine
			if idx < len(itemNodes) {
				itemLine = nodeLineOr(itemNodes[idx], valLine)
			}
			add(yamlStringScalar(item), itemLine)
		}
	}
	return rows
}

func buildGHAReusableWorkflowRow(uses, jobName, path string, line int) map[string]any {
	trimmed := strings.TrimSpace(uses)
	if trimmed == "" {
		return nil
	}
	if localPath, ok := normalizeGHALocalReusableWorkflow(trimmed); ok {
		return map[string]any{
			"name":          localPath,
			"line_number":   line,
			"ref_kind":      "local_reusable_workflow",
			"raw_ref":       trimmed,
			"workflow_path": localPath,
			"job_name":      jobName,
			"path":          path,
			"lang":          "yaml",
		}
	}
	repo, workflowPath, refName, ok := parseGHARemoteReusableWorkflow(trimmed)
	if !ok {
		return nil
	}
	row := map[string]any{
		"name":          trimmed,
		"line_number":   line,
		"ref_kind":      "reusable_workflow",
		"raw_ref":       trimmed,
		"repo":          repo,
		"workflow_path": workflowPath,
		"pinned":        isPinnedCommitSHA(refName),
		"job_name":      jobName,
		"path":          path,
		"lang":          "yaml",
	}
	if refName != "" {
		row["ref_name"] = refName
	}
	return row
}

func normalizeGHALocalReusableWorkflow(uses string) (string, bool) {
	trimmed := strings.TrimSpace(uses)
	if trimmed == "" {
		return "", false
	}
	if idx := strings.Index(trimmed, "@"); idx >= 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	trimmed = strings.TrimPrefix(trimmed, "./")
	trimmed = strings.TrimPrefix(trimmed, "/")
	if !strings.HasPrefix(trimmed, ".github/workflows/") {
		return "", false
	}
	return trimmed, true
}

func parseGHARemoteReusableWorkflow(uses string) (repo, workflowPath, refName string, ok bool) {
	trimmed := strings.TrimSpace(uses)
	if trimmed == "" || strings.HasPrefix(trimmed, "./") || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, ".github/") || strings.HasPrefix(trimmed, "docker://") {
		return "", "", "", false
	}
	base := trimmed
	if at := strings.LastIndex(trimmed, "@"); at >= 0 {
		base = strings.TrimSpace(trimmed[:at])
		refName = strings.TrimSpace(trimmed[at+1:])
	}
	parts := strings.Split(base, "/")
	if len(parts) < 3 || parts[0] == "" || parts[0] == "." || parts[1] == "" {
		return "", "", "", false
	}
	if parts[2] != ".github" {
		return "", "", "", false
	}
	return parts[0] + "/" + parts[1], strings.Join(parts[2:], "/"), refName, true
}

func isGHACheckoutUses(uses string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(uses)), "actions/checkout@")
}

// parseGHAActionUses matches the contract of actions/ref.ActionRepo while also
// decomposing owner/repo, optional subpath, and @ref.
func parseGHAActionUses(uses string) (actionRepo, repo, actionPath, refName string, ok bool) {
	trimmed := strings.TrimSpace(uses)
	lower := strings.ToLower(trimmed)
	if trimmed == "" ||
		strings.HasPrefix(lower, "docker://") ||
		strings.HasPrefix(trimmed, "./") ||
		strings.HasPrefix(trimmed, "/") ||
		strings.HasPrefix(trimmed, ".github/") ||
		isGHACheckoutUses(trimmed) {
		return "", "", "", "", false
	}
	base := trimmed
	if at := strings.LastIndex(trimmed, "@"); at >= 0 {
		base = strings.TrimSpace(trimmed[:at])
		refName = strings.TrimSpace(trimmed[at+1:])
	}
	if base == "" || strings.Contains(base, "/.github/") {
		return "", "", "", "", false
	}
	parts := strings.Split(base, "/")
	if len(parts) < 2 || strings.TrimSpace(parts[0]) == "" || parts[0] == "." || strings.TrimSpace(parts[1]) == "" {
		return "", "", "", "", false
	}
	if len(parts) >= 3 && parts[2] == ".github" {
		return "", "", "", "", false
	}
	repo = parts[0] + "/" + parts[1]
	if len(parts) > 2 {
		actionPath = strings.Join(parts[2:], "/")
	}
	return base, repo, actionPath, refName, true
}

func isPinnedCommitSHA(ref string) bool {
	trimmed := strings.TrimSpace(ref)
	if len(trimmed) != 40 && len(trimmed) != 64 {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func nodeLineOr(node *yamlv3.Node, fallback int) int {
	if node != nil && node.Line > 0 {
		return node.Line
	}
	return fallback
}
