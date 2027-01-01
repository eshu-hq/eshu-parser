// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	yamlv3 "gopkg.in/yaml.v3"
)

const (
	maxConfigParamEntries   = 256
	maxConfigParamValueSize = 512
)

func attachConfigParams(payload map[string]any, document map[string]any) {
	params, truncated := flattenSafeConfigParams(document)
	if len(params) > 0 {
		payload["config_params"] = params
	}
	if truncated {
		payload["config_params_truncated"] = true
	}
}

// flattenSafeConfigParams flattens a YAML mapping into dotted scalar
// key->string parameters for downstream template resolution (such as Argo CD
// ApplicationSet git file generators) while omitting secret-named keys,
// secret-shaped scalar values, and bounding entry count and value size. The
// boolean reports whether any eligible entry was dropped due to the entry cap
// or value-size limit.
func flattenSafeConfigParams(document map[string]any) (map[string]string, bool) {
	if len(document) == 0 {
		return nil, false
	}
	params := make(map[string]string)
	truncated := false
	flattenConfigMap("", document, params, &truncated)
	if len(params) == 0 {
		return nil, truncated
	}
	return params, truncated
}

func flattenConfigMap(prefix string, values map[string]any, out map[string]string, truncated *bool) {
	for _, key := range sortedMapKeysAny(values) {
		if key == "" || key == "__eshu_line_number" || shared.IsSecretKeyName(key) {
			continue
		}
		fullKey := key
		if prefix != "" {
			fullKey = prefix + "." + key
		}
		if shared.IsSecretKeyName(fullKey) {
			continue
		}
		val := values[key]
		switch typed := val.(type) {
		case map[string]any:
			flattenConfigMap(fullKey, typed, out, truncated)
		case string:
			if !appendSafeConfigString(fullKey, typed, out, truncated) {
				return
			}
		case bool:
			if !appendBoundedConfigScalar(fullKey, strconv.FormatBool(typed), out, truncated) {
				return
			}
		case int:
			if !appendBoundedConfigScalar(fullKey, strconv.Itoa(typed), out, truncated) {
				return
			}
		case int64:
			if !appendBoundedConfigScalar(fullKey, strconv.FormatInt(typed, 10), out, truncated) {
				return
			}
		case uint64:
			if !appendBoundedConfigScalar(fullKey, strconv.FormatUint(typed, 10), out, truncated) {
				return
			}
		case float64:
			if !appendBoundedConfigScalar(fullKey, strconv.FormatFloat(typed, 'f', -1, 64), out, truncated) {
				return
			}
		case fmt.Stringer:
			if !appendSafeConfigString(fullKey, typed.String(), out, truncated) {
				return
			}
		}
	}
}

func appendSafeConfigString(key, raw string, out map[string]string, truncated *bool) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	if strings.HasPrefix(strings.ToUpper(trimmed), "$ANSIBLE_VAULT") {
		return true
	}
	if len(trimmed) > maxConfigParamValueSize {
		*truncated = true
		return true
	}
	if shared.IsSecretConfigValue(trimmed) {
		return true
	}
	return appendBoundedConfigScalar(key, trimmed, out, truncated)
}

func appendBoundedConfigScalar(key, value string, out map[string]string, truncated *bool) bool {
	if len(out) >= maxConfigParamEntries {
		*truncated = true
		return false
	}
	out[key] = value
	return true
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
