// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package json

import (
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
)

const (
	maxJSONConfigParamEntries   = 256
	maxJSONConfigParamValueSize = 512
)

func attachJSONConfigParams(payload map[string]any, document map[string]any) {
	params, truncated := flattenSafeJSONConfigParams(document)
	if len(params) > 0 {
		payload["config_params"] = params
	}
	if truncated {
		payload["config_params_truncated"] = true
	}
}

// flattenSafeJSONConfigParams flattens a generic JSON configuration object
// into dotted scalar key->string parameters (omitting secret-named keys,
// secret-shaped scalar values, and bounding entry count and value size) so
// downstream consumers such as Argo CD ApplicationSet git file generators can
// evaluate template parameters from structured parser payloads without
// re-parsing raw JSON content. The boolean reports whether any eligible entry
// was dropped due to the entry cap or value-size limit.
func flattenSafeJSONConfigParams(document map[string]any) (map[string]string, bool) {
	if len(document) == 0 {
		return nil, false
	}
	params := make(map[string]string)
	truncated := false
	flattenJSONConfigMap("", document, params, &truncated)
	if len(params) == 0 {
		return nil, truncated
	}
	return params, truncated
}

func flattenJSONConfigMap(prefix string, values map[string]any, out map[string]string, truncated *bool) {
	for _, key := range sortedMapKeys(values) {
		if key == "" || shared.IsSecretKeyName(key) {
			continue
		}
		fullKey := key
		if prefix != "" {
			fullKey = prefix + "." + key
		}
		if shared.IsSecretKeyName(fullKey) {
			continue
		}
		switch typed := values[key].(type) {
		case map[string]any:
			flattenJSONConfigMap(fullKey, typed, out, truncated)
		case string:
			trimmed := strings.TrimSpace(typed)
			if trimmed == "" {
				continue
			}
			if strings.HasPrefix(strings.ToUpper(trimmed), "$ANSIBLE_VAULT") {
				continue
			}
			if len(trimmed) > maxJSONConfigParamValueSize {
				*truncated = true
				continue
			}
			if shared.IsSecretConfigValue(trimmed) {
				continue
			}
			if len(out) >= maxJSONConfigParamEntries {
				*truncated = true
				return
			}
			out[fullKey] = trimmed
		case bool:
			if len(out) >= maxJSONConfigParamEntries {
				*truncated = true
				return
			}
			out[fullKey] = strconv.FormatBool(typed)
		case float64:
			if len(out) >= maxJSONConfigParamEntries {
				*truncated = true
				return
			}
			out[fullKey] = strconv.FormatFloat(typed, 'f', -1, 64)
		}
	}
}
