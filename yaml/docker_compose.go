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
// Docker Compose document with real per-service line numbers, accepting only
// actual YAML string scalars for image, build context, and depends_on entries.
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
	serviceNodes := map[string]*yamlv3.Node{}
	if servicesNode := yamlMappingChild(rootNode, "services"); servicesNode != nil && servicesNode.Kind == yamlv3.MappingNode {
		for i := 0; i+1 < len(servicesNode.Content); i += 2 {
			keyNode := servicesNode.Content[i]
			if keyNode != nil {
				if keyNode.Line > 0 {
					serviceLines[keyNode.Value] = keyNode.Line
				}
				serviceNodes[keyNode.Value] = unwrapYAMLAlias(servicesNode.Content[i+1])
			}
		}
	}

	names := sortedMapKeysAny(services)
	rows := make([]map[string]any, 0, len(names))
	for _, name := range names {
		svc, _ := services[name].(map[string]any)
		svcNode := serviceNodes[name]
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
			if image := extractComposeImage(svc["image"], svcNode); image != "" {
				row["image"] = image
			}
			if buildContext := extractComposeBuildContext(svc["build"], svcNode); buildContext != "" {
				row["build_context"] = buildContext
			}
			if deps := extractComposeDependsOn(svc["depends_on"], svcNode); len(deps) > 0 {
				row["depends_on"] = deps
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func extractComposeImage(raw any, svcNode *yamlv3.Node) string {
	if svcNode != nil {
		return yamlNodeStringScalar(yamlMappingChild(svcNode, "image"))
	}
	return yamlStringScalar(raw)
}

func extractComposeBuildContext(raw any, svcNode *yamlv3.Node) string {
	if svcNode != nil {
		buildNode := yamlMappingChild(svcNode, "build")
		if buildNode == nil {
			return ""
		}
		switch buildNode.Kind {
		case yamlv3.ScalarNode:
			return yamlNodeStringScalar(buildNode)
		case yamlv3.MappingNode:
			return yamlNodeStringScalar(yamlMappingChild(buildNode, "context"))
		default:
			return ""
		}
	}
	switch typed := raw.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		return yamlStringScalar(typed["context"])
	default:
		return ""
	}
}

func extractComposeDependsOn(raw any, svcNode *yamlv3.Node) []string {
	var deps []string
	if svcNode != nil {
		depsNode := yamlMappingChild(svcNode, "depends_on")
		if depsNode == nil {
			return nil
		}
		switch depsNode.Kind {
		case yamlv3.SequenceNode:
			for _, item := range depsNode.Content {
				if dep := yamlNodeStringScalar(item); dep != "" {
					deps = append(deps, dep)
				}
			}
		case yamlv3.MappingNode:
			for i := 0; i+1 < len(depsNode.Content); i += 2 {
				if dep := yamlNodeStringScalar(depsNode.Content[i]); dep != "" {
					deps = append(deps, dep)
				}
			}
		}
	} else {
		switch typed := raw.(type) {
		case []any:
			for _, item := range typed {
				if dep := yamlStringScalar(item); dep != "" {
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
	}
	if len(deps) == 0 {
		return nil
	}
	sort.Strings(deps)
	return deduplicateStrings(deps)
}
