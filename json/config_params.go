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

// flattenSafeJSONConfigParams flattens a generic JSON configuration object
// into dotted scalar key->string parameters (omitting secret-named keys and
// bounding entry count) so downstream consumers such as Argo CD ApplicationSet
// git file generators can evaluate template parameters from structured parser
// payloads without re-parsing raw JSON content.
func flattenSafeJSONConfigParams(document map[string]any) map[string]string {
	if len(document) == 0 {
		return nil
	}
	params := make(map[string]string)
	flattenJSONConfigMap("", document, params)
	if len(params) == 0 {
		return nil
	}
	return params
}

func flattenJSONConfigMap(prefix string, values map[string]any, out map[string]string) {
	if len(out) >= maxJSONConfigParamEntries {
		return
	}
	for _, key := range sortedMapKeys(values) {
		if len(out) >= maxJSONConfigParamEntries {
			return
		}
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
			flattenJSONConfigMap(fullKey, typed, out)
		case string:
			trimmed := strings.TrimSpace(typed)
			if trimmed != "" && len(trimmed) <= maxJSONConfigParamValueSize {
				out[fullKey] = trimmed
			}
		case bool:
			out[fullKey] = strconv.FormatBool(typed)
		case float64:
			out[fullKey] = strconv.FormatFloat(typed, 'f', -1, 64)
		}
	}
}
