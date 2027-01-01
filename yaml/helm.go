// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	yamlv3 "gopkg.in/yaml.v3"
)

func isHelmChartFile(filename string) bool {
	lower := strings.ToLower(filename)
	return lower == "chart.yaml" || lower == "chart.yml"
}

func isHelmValuesFile(filename string) bool {
	lower := strings.ToLower(filename)
	if !strings.HasSuffix(lower, ".yaml") && !strings.HasSuffix(lower, ".yml") {
		return false
	}
	return lower == "values.yaml" ||
		lower == "values.yml" ||
		strings.HasPrefix(lower, "values.") ||
		strings.HasPrefix(lower, "values-")
}

// isHelmBaseValuesFile reports whether the filename is a chart's base values
// file (values.yaml/values.yml), excluding environment overrides such as
// values-prod.yaml. Only the base file defines the chart's canonical values, so
// HelmValueDefinition nodes (and the HELM_TEMPLATE_VALUE_REFERENCE template
// usage -> definition edge) are derived from it alone; an override file's
// definitions would otherwise overwrite the base in the chart-keyed resolution
// index, letting a usage link to an environment override instead of the chart
// definition.
func isHelmBaseValuesFile(filename string) bool {
	lower := strings.ToLower(filename)
	return lower == "values.yaml" || lower == "values.yml"
}

func isHelmTemplateManifest(path string) bool {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for index, part := range parts {
		if part != "templates" || index == 0 {
			continue
		}
		// Resolve the chart root from the matched `templates` segment, not from
		// the file's immediate parent, so nested manifests
		// (templates/tests/*.yaml, templates/config/*.yaml) resolve to the chart
		// root (the directory holding Chart.yaml), not an intermediate dir.
		// strings.Join (not filepath.Join) preserves a leading slash for absolute
		// paths, where parts[0] is the empty segment before the root.
		chartDir := strings.Join(parts[:index], "/")
		if fileExists(filepath.Join(chartDir, "Chart.yaml")) ||
			fileExists(filepath.Join(chartDir, "Chart.yml")) {
			return true
		}
	}
	return false
}

func parseHelmChart(path string, source []byte) map[string]any {
	documents, nodes, err := decodeDocumentsWithNodes(string(source))
	if err != nil || len(documents) == 0 {
		return nil
	}
	document, ok := documents[0].(map[string]any)
	if !ok {
		return nil
	}
	var rootNode *yamlv3.Node
	if len(nodes) > 0 {
		rootNode = nodes[0]
	}
	dependencies := make([]string, 0)
	dependencyRepositories := make([]string, 0)
	if items, ok := document["dependencies"].([]any); ok {
		for _, item := range items {
			dependency, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name := strings.TrimSpace(fmt.Sprint(dependency["name"]))
			if name != "" && name != "<nil>" {
				dependencies = append(dependencies, name)
			}
			if repository := normalizeHelmRepositoryRef(fmt.Sprint(dependency["repository"])); repository != "" {
				dependencyRepositories = append(dependencyRepositories, repository)
			}
		}
	}
	sort.Strings(dependencies)
	sort.Strings(dependencyRepositories)
	home := extractHelmChartHome(document["home"], rootNode)
	sources := extractHelmChartSources(document["sources"], rootNode)
	return map[string]any{
		"name":                    strings.TrimSpace(fmt.Sprint(document["name"])),
		"line_number":             1,
		"version":                 strings.TrimSpace(fmt.Sprint(document["version"])),
		"app_version":             strings.TrimSpace(fmt.Sprint(document["appVersion"])),
		"chart_type":              fallbackString(document["type"], "application"),
		"description":             strings.TrimSpace(fmt.Sprint(document["description"])),
		"home":                    home,
		"sources":                 sources,
		"dependencies":            strings.Join(dependencies, ","),
		"dependency_repositories": strings.Join(deduplicateStrings(dependencyRepositories), ","),
		"path":                    path,
		"lang":                    "yaml",
	}
}

func extractHelmChartHome(raw any, rootNode *yamlv3.Node) string {
	if rootNode != nil {
		if homeNode := yamlMappingChild(rootNode, "home"); homeNode != nil {
			return shared.StripURLUserinfo(yamlNodeStringScalar(homeNode))
		}
		return ""
	}
	return shared.StripURLUserinfo(yamlStringScalar(raw))
}

func extractHelmChartSources(raw any, rootNode *yamlv3.Node) []string {
	sources := make([]string, 0)
	if rootNode != nil {
		sourcesNode := yamlMappingChild(rootNode, "sources")
		if sourcesNode == nil {
			return sources
		}
		switch sourcesNode.Kind {
		case yamlv3.ScalarNode:
			if v := shared.StripURLUserinfo(yamlNodeStringScalar(sourcesNode)); v != "" {
				sources = append(sources, v)
			}
		case yamlv3.SequenceNode:
			for _, item := range sourcesNode.Content {
				if v := shared.StripURLUserinfo(yamlNodeStringScalar(item)); v != "" {
					sources = append(sources, v)
				}
			}
		}
		return sources
	}
	switch typed := raw.(type) {
	case string:
		if trimmed := shared.StripURLUserinfo(strings.TrimSpace(typed)); trimmed != "" {
			sources = append(sources, trimmed)
		}
	case []any:
		for _, item := range typed {
			if value := shared.StripURLUserinfo(yamlStringScalar(item)); value != "" {
				sources = append(sources, value)
			}
		}
	}
	return sources
}

// parseHelmValues builds the base HelmValue row for one Helm values file.
// documents is the caller's already-decoded DecodeDocuments result for the
// file source; callers share one decode between this and
// appendHelmGrafanaObservability rather than each decoding the source
// independently. An empty documents slice — whether from a
// decode error or an empty file — yields a nil row, matching the prior
// per-call swallow-and-return-nil behavior.
func parseHelmValues(path string, documents []any) map[string]any {
	if len(documents) == 0 {
		return nil
	}
	document, ok := documents[0].(map[string]any)
	if !ok {
		return nil
	}
	delete(document, "__eshu_line_number")
	return map[string]any{
		"name":               strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		"line_number":        1,
		"top_level_keys":     strings.Join(sortedMapKeysAny(document), ","),
		"image_repositories": strings.Join(collectHelmImageRepositories(document), ","),
		"path":               path,
		"lang":               "yaml",
	}
}

func fallbackString(value any, fallback string) string {
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "" || text == "<nil>" {
		return fallback
	}
	return text
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func normalizeHelmRepositoryRef(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.Trim(trimmed, `"`)
	if trimmed == "" || trimmed == "<nil>" {
		return ""
	}
	return shared.StripURLUserinfo(strings.TrimPrefix(trimmed, "file://"))
}

func collectHelmImageRepositories(document map[string]any) []string {
	var repositories []string

	var walk func(parentKey string, value any)
	walk = func(parentKey string, value any) {
		switch typed := value.(type) {
		case map[string]any:
			if strings.EqualFold(parentKey, "image") {
				if repository := normalizeContainerImageRepository(fmt.Sprint(typed["repository"])); repository != "" {
					repositories = append(repositories, repository)
				}
			}
			for key, item := range typed {
				walk(key, item)
			}
		case []any:
			for _, item := range typed {
				walk(parentKey, item)
			}
		}
	}

	walk("", document)
	return deduplicateStrings(repositories)
}

func normalizeContainerImageRepository(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.Trim(trimmed, `"`)
	if trimmed == "" || trimmed == "<nil>" {
		return ""
	}
	if at := strings.Index(trimmed, "@"); at >= 0 {
		trimmed = trimmed[:at]
	}
	lastSlash := strings.LastIndex(trimmed, "/")
	lastColon := strings.LastIndex(trimmed, ":")
	if lastColon > lastSlash {
		trimmed = trimmed[:lastColon]
	}
	return trimmed
}

func deduplicateStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
