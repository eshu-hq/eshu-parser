// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"sort"
	"strings"

	yamlv3 "gopkg.in/yaml.v3"
)

func isDockerComposeFile(filename string) bool {
	lower := strings.ToLower(strings.TrimSpace(filename))
	switch lower {
	case "compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml":
		return true
	}
	if (strings.HasPrefix(lower, "docker-compose.") || strings.HasPrefix(lower, "compose.")) &&
		(strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml")) {
		return true
	}
	return false
}

// extractDockerComposeServices extracts structured service definitions from a
// Docker Compose document with real per-service line numbers.
func extractDockerComposeServices(
	document map[string]any,
	path string,
	lineNumber int,
	rootNode *yamlv3.Node,
) []map[string]any {
	services, ok := document["services"].(map[string]any)
	if !ok || len(services) == 0 {
		return nil
	}

	serviceLines := map[string]int{}
	if servicesNode := yamlMappingChild(rootNode, "services"); servicesNode != nil && servicesNode.Kind == yamlv3.MappingNode {
		for i := 0; i+1 < len(servicesNode.Content); i += 2 {
			keyNode := servicesNode.Content[i]
			if keyNode != nil && keyNode.Line > 0 {
				serviceLines[keyNode.Value] = keyNode.Line
			}
		}
	}

	names := sortedMapKeysAny(services)
	rows := make([]map[string]any, 0, len(names))
	for _, name := range names {
		svc, _ := services[name].(map[string]any)
		svcLine := serviceLines[name]
		if svcLine <= 0 {
			svcLine = lineNumber
		}
		row := map[string]any{
			"name":        name,
			"line_number": svcLine,
			"path":        path,
			"lang":        "yaml",
		}
		if svc != nil {
			if image := cleanYAMLString(svc["image"]); image != "" {
				row["image"] = image
			}
			if buildContext := extractComposeBuildContext(svc["build"]); buildContext != "" {
				row["build_context"] = buildContext
			}
			if deps := extractComposeDependsOn(svc["depends_on"]); len(deps) > 0 {
				row["depends_on"] = deps
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func extractComposeBuildContext(raw any) string {
	switch typed := raw.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		return cleanYAMLString(typed["context"])
	default:
		return ""
	}
}

func extractComposeDependsOn(raw any) []string {
	var deps []string
	switch typed := raw.(type) {
	case []any:
		for _, item := range typed {
			if dep := cleanYAMLString(item); dep != "" {
				deps = append(deps, dep)
			}
		}
	case map[string]any:
		for key := range typed {
			if dep := strings.TrimSpace(key); dep != "" {
				deps = append(deps, dep)
			}
		}
	}
	if len(deps) == 0 {
		return nil
	}
	sort.Strings(deps)
	return deduplicateStrings(deps)
}
