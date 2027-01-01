// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"strings"

	yamlv3 "gopkg.in/yaml.v3"
)

func isCrossplanePackageKind(kind string) bool {
	switch strings.TrimSpace(kind) {
	case "Configuration", "Provider", "Function":
		return true
	default:
		return false
	}
}

func isCrossplanePackageInstall(apiVersion, kind string) bool {
	return strings.HasPrefix(strings.TrimSpace(apiVersion), "pkg.crossplane.io/") &&
		isCrossplanePackageKind(kind)
}

func isCrossplanePackageMeta(apiVersion, kind string) bool {
	return strings.HasPrefix(strings.TrimSpace(apiVersion), "meta.pkg.crossplane.io/") &&
		isCrossplanePackageKind(kind)
}

// extractCrossplanePackageRows extracts structured Crossplane package install
// (pkg.crossplane.io/*) and package metadata dependency
// (meta.pkg.crossplane.io/*) references with real YAML node line numbers.
func extractCrossplanePackageRows(
	document map[string]any,
	metadata map[string]any,
	apiVersion string,
	kind string,
	path string,
	lineNumber int,
	rootNode *yamlv3.Node,
) []map[string]any {
	if isCrossplanePackageInstall(apiVersion, kind) {
		return extractCrossplanePackageInstallRows(document, metadata, apiVersion, kind, path, lineNumber, rootNode)
	}
	if isCrossplanePackageMeta(apiVersion, kind) {
		return extractCrossplanePackageMetaRows(document, metadata, apiVersion, kind, path, lineNumber, rootNode)
	}
	return nil
}

func extractCrossplanePackageInstallRows(
	document map[string]any,
	metadata map[string]any,
	apiVersion string,
	kind string,
	path string,
	lineNumber int,
	rootNode *yamlv3.Node,
) []map[string]any {
	spec, _ := document["spec"].(map[string]any)
	pkgLine := lineNumber
	var pkgRef string
	if rootNode != nil {
		if specNode := yamlMappingChild(rootNode, "spec"); specNode != nil {
			if pkgNode := yamlMappingChild(specNode, "package"); pkgNode != nil {
				pkgRef = yamlNodeStringScalar(pkgNode)
				if pkgNode.Line > 0 {
					pkgLine = pkgNode.Line
				}
			}
		}
	} else {
		pkgRef = yamlStringScalar(spec["package"])
	}
	if pkgRef == "" {
		return nil
	}
	return []map[string]any{
		{
			"name":         pkgRef,
			"line_number":  pkgLine,
			"ref_kind":     "crossplane_package_install",
			"api_version":  apiVersion,
			"kind":         kind,
			"package_kind": kind,
			"object_name":  yamlStringScalar(metadata["name"]),
			"package":      pkgRef,
			"path":         path,
			"lang":         "yaml",
		},
	}
}

func extractCrossplanePackageMetaRows(
	document map[string]any,
	metadata map[string]any,
	apiVersion string,
	kind string,
	path string,
	lineNumber int,
	rootNode *yamlv3.Node,
) []map[string]any {
	spec, _ := document["spec"].(map[string]any)
	dependsOn, _ := spec["dependsOn"].([]any)
	if len(dependsOn) == 0 {
		return nil
	}

	var depNodes []*yamlv3.Node
	if specNode := yamlMappingChild(rootNode, "spec"); specNode != nil {
		if listNode := yamlMappingChild(specNode, "dependsOn"); listNode != nil && listNode.Kind == yamlv3.SequenceNode {
			depNodes = listNode.Content
		}
	}

	objectName := yamlStringScalar(metadata["name"])
	rows := make([]map[string]any, 0, len(dependsOn))
	for idx, rawDep := range dependsOn {
		dep, ok := rawDep.(map[string]any)
		if !ok {
			continue
		}
		var depNode *yamlv3.Node
		if idx < len(depNodes) {
			depNode = unwrapYAMLAlias(depNodes[idx])
		}
		depKind, depPkg, depKey := crossplaneDependsOnEntry(dep, depNode)
		if depPkg == "" {
			continue
		}
		depLine := lineNumber
		if depNode != nil {
			if depNode.Line > 0 {
				depLine = depNode.Line
			}
			if keyNode := yamlMappingChild(depNode, depKey); keyNode != nil && keyNode.Line > 0 {
				depLine = keyNode.Line
			}
		}
		row := map[string]any{
			"name":         depPkg,
			"line_number":  depLine,
			"ref_kind":     "crossplane_package_dependency",
			"api_version":  apiVersion,
			"kind":         kind,
			"package_kind": depKind,
			"object_name":  objectName,
			"package":      depPkg,
			"path":         path,
			"lang":         "yaml",
		}
		version := crossplaneFieldString(dep, depNode, "version")
		if version != "" {
			row["version"] = version
		}
		rows = append(rows, row)
	}
	return rows
}

func crossplaneFieldString(dep map[string]any, depNode *yamlv3.Node, key string) string {
	if depNode != nil {
		return yamlNodeStringScalar(yamlMappingChild(depNode, key))
	}
	return yamlStringScalar(dep[key])
}

func crossplaneDependsOnEntry(dep map[string]any, depNode *yamlv3.Node) (kind, pkg, key string) {
	if pkg := crossplaneFieldString(dep, depNode, "configuration"); pkg != "" {
		return "Configuration", pkg, "configuration"
	}
	if pkg := crossplaneFieldString(dep, depNode, "provider"); pkg != "" {
		return "Provider", pkg, "provider"
	}
	if pkg := crossplaneFieldString(dep, depNode, "function"); pkg != "" {
		return "Function", pkg, "function"
	}
	if pkg := crossplaneFieldString(dep, depNode, "package"); pkg != "" {
		return crossplaneFieldString(dep, depNode, "kind"), pkg, "package"
	}
	return "", "", ""
}

func yamlMappingChild(node *yamlv3.Node, key string) *yamlv3.Node {
	node = unwrapYAMLAlias(node)
	if node == nil || node.Kind != yamlv3.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return unwrapYAMLAlias(node.Content[i+1])
		}
	}
	return nil
}
