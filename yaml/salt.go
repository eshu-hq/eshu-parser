// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	yamlv3 "gopkg.in/yaml.v3"
)

// extractSaltGitFSRemotes extracts top-level Salt `gitfs_remotes` entries
// (both plain scalar URL entries and single-key mapping entries with nested
// options) with real YAML node line numbers.
func extractSaltGitFSRemotes(
	document map[string]any,
	path string,
	lineNumber int,
	rootNode *yamlv3.Node,
) []map[string]any {
	rawRemotes, ok := document["gitfs_remotes"].([]any)
	if !ok || len(rawRemotes) == 0 {
		return nil
	}

	var itemNodes []*yamlv3.Node
	if remotesNode := yamlMappingChild(rootNode, "gitfs_remotes"); remotesNode != nil && remotesNode.Kind == yamlv3.SequenceNode {
		itemNodes = remotesNode.Content
	}

	rows := make([]map[string]any, 0, len(rawRemotes))
	for idx, rawEntry := range rawRemotes {
		var itemNode *yamlv3.Node
		if idx < len(itemNodes) {
			itemNode = itemNodes[idx]
		}
		switch entry := rawEntry.(type) {
		case string:
			url := strings.TrimSpace(entry)
			if url == "" {
				continue
			}
			rows = append(rows, map[string]any{
				"name":        url,
				"line_number": nodeLineOr(itemNode, lineNumber),
				"git_source":  url,
				"path":        path,
				"lang":        "yaml",
			})
		case map[string]any:
			if len(entry) != 1 {
				continue
			}
			for key, rawOpts := range entry {
				url := strings.TrimSpace(key)
				if url == "" {
					continue
				}
				entryLine := nodeLineOr(itemNode, lineNumber)
				if itemNode != nil && itemNode.Kind == yamlv3.MappingNode && len(itemNode.Content) >= 2 && itemNode.Content[0].Line > 0 {
					entryLine = itemNode.Content[0].Line
				}
				row := map[string]any{
					"name":        url,
					"line_number": entryLine,
					"git_source":  url,
					"path":        path,
					"lang":        "yaml",
				}
				if opts := extractSaltRemoteOptions(rawOpts); len(opts) > 0 {
					row["options"] = opts
				}
				rows = append(rows, row)
			}
		}
	}
	return rows
}

func extractSaltRemoteOptions(raw any) map[string]string {
	opts := map[string]string{}
	addPair := func(key string, val any) {
		key = strings.TrimSpace(key)
		if key == "" || shared.IsSecretKeyName(key) {
			return
		}
		strVal := cleanYAMLString(val)
		if strVal == "" {
			return
		}
		opts[key] = strVal
	}
	switch typed := raw.(type) {
	case map[string]any:
		for _, key := range sortedMapKeysAny(typed) {
			addPair(key, typed[key])
		}
	case []any:
		for _, item := range typed {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			for _, key := range sortedMapKeysAny(m) {
				addPair(key, m[key])
			}
		}
	}
	if len(opts) == 0 {
		return nil
	}
	return opts
}
