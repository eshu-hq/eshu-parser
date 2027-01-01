// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
)

const (
	maxConfigParamEntries   = 256
	maxConfigParamValueSize = 512
)

// flattenSafeConfigParams flattens a YAML mapping into dotted scalar
// key->string parameters for downstream template resolution (such as Argo CD
// ApplicationSet git file generators) while omitting secret-named keys and
// bounding output size so large files stay cheap.
func flattenSafeConfigParams(document map[string]any) map[string]string {
	if len(document) == 0 {
		return nil
	}
	params := make(map[string]string)
	flattenConfigMap("", document, params)
	if len(params) == 0 {
		return nil
	}
	return params
}

func flattenConfigMap(prefix string, values map[string]any, out map[string]string) {
	if len(out) >= maxConfigParamEntries {
		return
	}
	for _, key := range sortedMapKeysAny(values) {
		if len(out) >= maxConfigParamEntries {
			return
		}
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
			flattenConfigMap(fullKey, typed, out)
		case string:
			trimmed := strings.TrimSpace(typed)
			if trimmed != "" && len(trimmed) <= maxConfigParamValueSize {
				out[fullKey] = trimmed
			}
		case bool:
			out[fullKey] = strconv.FormatBool(typed)
		case int:
			out[fullKey] = strconv.Itoa(typed)
		case int64:
			out[fullKey] = strconv.FormatInt(typed, 10)
		case uint64:
			out[fullKey] = strconv.FormatUint(typed, 10)
		case float64:
			out[fullKey] = strconv.FormatFloat(typed, 'f', -1, 64)
		case fmt.Stringer:
			trimmed := strings.TrimSpace(typed.String())
			if trimmed != "" && len(trimmed) <= maxConfigParamValueSize {
				out[fullKey] = trimmed
			}
		}
	}
}
