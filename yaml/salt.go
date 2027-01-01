// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"github.com/eshu-hq/eshu-parser/shared"
	yamlv3 "gopkg.in/yaml.v3"
)

// extractSaltGitFSRemotes extracts top-level Salt `gitfs_remotes` entries
// (both plain string scalar URL entries and mapping entries whose first key is
// the URL, including multi-key mappings with sibling options) with real YAML
// node line numbers, userinfo stripping, and URL deduplication.
func extractSaltGitFSRemotes(
	document map[string]any,
	path string,
	lineNumber int,
	rootNode *yamlv3.Node,
) []map[string]any {
	if _, ok := document["gitfs_remotes"].([]any); !ok {
		return nil
	}
	remotesNode := yamlMappingChild(rootNode, "gitfs_remotes")
	if remotesNode == nil || remotesNode.Kind != yamlv3.SequenceNode || len(remotesNode.Content) == 0 {
		return nil
	}

	seen := map[string]struct{}{}
	rows := make([]map[string]any, 0, len(remotesNode.Content))
	for _, rawNode := range remotesNode.Content {
		itemNode := unwrapYAMLAlias(rawNode)
		if itemNode == nil {
			continue
		}
		switch itemNode.Kind {
		case yamlv3.ScalarNode:
			url := shared.StripURLUserinfo(yamlNodeStringScalar(itemNode))
			if url == "" {
				continue
			}
			if _, exists := seen[url]; exists {
				continue
			}
			seen[url] = struct{}{}
			rows = append(rows, map[string]any{
				"name":        url,
				"line_number": nodeLineOr(itemNode, lineNumber),
				"git_source":  url,
				"path":        path,
				"lang":        "yaml",
			})
		case yamlv3.MappingNode:
			if len(itemNode.Content) < 2 {
				continue
			}
			keyNode := itemNode.Content[0]
			url := shared.StripURLUserinfo(yamlNodeStringScalar(keyNode))
			if url == "" {
				continue
			}
			if _, exists := seen[url]; exists {
				continue
			}
			seen[url] = struct{}{}
			entryLine := nodeLineOr(keyNode, nodeLineOr(itemNode, lineNumber))
			row := map[string]any{
				"name":        url,
				"line_number": entryLine,
				"git_source":  url,
				"path":        path,
				"lang":        "yaml",
			}
			if opts := extractSaltRemoteNodeOptions(itemNode); len(opts) > 0 {
				row["options"] = opts
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func extractSaltRemoteNodeOptions(mappingNode *yamlv3.Node) map[string]string {
	opts := map[string]string{}
	addPair := func(keyNode, valNode *yamlv3.Node) {
		key := yamlNodeStringScalar(keyNode)
		if key == "" || shared.IsSecretKeyName(key) {
			return
		}
		val := yamlNodeStringScalar(valNode)
		if val == "" || shared.IsSecretConfigValue(val) {
			return
		}
		opts[key] = shared.StripURLUserinfo(val)
	}
	collectMapping := func(m *yamlv3.Node) {
		m = unwrapYAMLAlias(m)
		if m == nil || m.Kind != yamlv3.MappingNode {
			return
		}
		for i := 0; i+1 < len(m.Content); i += 2 {
			addPair(m.Content[i], m.Content[i+1])
		}
	}

	if len(mappingNode.Content) >= 2 {
		valNode := unwrapYAMLAlias(mappingNode.Content[1])
		if valNode != nil {
			switch valNode.Kind {
			case yamlv3.MappingNode:
				collectMapping(valNode)
			case yamlv3.SequenceNode:
				for _, item := range valNode.Content {
					collectMapping(item)
				}
			}
		}
	}
	// Multi-key mapping items (e.g. `- https://host/repo:\n  root: salt`) place
	// option keys as siblings after the first URL key.
	for i := 2; i+1 < len(mappingNode.Content); i += 2 {
		addPair(mappingNode.Content[i], mappingNode.Content[i+1])
	}
	if len(opts) == 0 {
		return nil
	}
	return opts
}
