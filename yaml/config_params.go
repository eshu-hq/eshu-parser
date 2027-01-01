// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	yamlv3 "gopkg.in/yaml.v3"
)

func attachConfigParams(payload map[string]any, document map[string]any) {
	shared.AttachConfigParams(payload, document)
}

func unwrapYAMLAlias(node *yamlv3.Node) *yamlv3.Node {
	for depth := 0; node != nil && node.Kind == yamlv3.AliasNode && depth < 16; depth++ {
		node = node.Alias
	}
	return node
}

// yamlNodeStringScalar returns the trimmed value only when node resolves to an
// actual YAML string scalar (tag !!str), rejecting maps, sequences, integers,
// floats, booleans, nulls, and custom tags such as !vault.
func yamlNodeStringScalar(node *yamlv3.Node) string {
	node = unwrapYAMLAlias(node)
	if node == nil || node.Kind != yamlv3.ScalarNode {
		return ""
	}
	if node.ShortTag() != "!!str" {
		return ""
	}
	return strings.TrimSpace(node.Value)
}

// yamlStringScalar returns the trimmed value only when value is a Go string
// scalar (never stringifying maps, slices, numbers, booleans, or nil).
func yamlStringScalar(value any) string {
	str, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(str)
}
