// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package shared

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-parser/internal/secret/detect"
)

const (
	// MaxConfigParamEntries bounds the flattened config_params map size.
	MaxConfigParamEntries = 256
	// MaxConfigParamValueSize bounds each flattened config_params scalar value.
	MaxConfigParamValueSize = 512
)

// AttachConfigParams flattens a generic configuration document into bounded,
// secret-screened dotted scalar parameters under payload["config_params"] and
// sets payload["config_params_truncated"] = true when eligible entries are
// dropped due to entry count or value-size limits.
func AttachConfigParams(payload map[string]any, document map[string]any) {
	params, truncated := FlattenSafeConfigParams(document)
	if len(params) > 0 {
		payload["config_params"] = params
	}
	if truncated {
		payload["config_params_truncated"] = true
	}
}

// FlattenSafeConfigParams flattens a mapping (such as a YAML document or JSON
// object) into dotted scalar key->string parameters for downstream template
// resolution while omitting secret-named keys, secret-shaped scalar values,
// internal parser metadata keys, and bounding entry count and value size. The
// boolean reports whether any eligible entry was dropped due to the entry cap
// or value-size limit.
func FlattenSafeConfigParams(document map[string]any) (map[string]string, bool) {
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
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if key == "" || key == "__eshu_line_number" || IsSecretConfigKeyName(key) {
			continue
		}
		fullKey := key
		if prefix != "" {
			fullKey = prefix + "." + key
		}
		if IsSecretConfigKeyName(fullKey) {
			continue
		}
		switch typed := values[key].(type) {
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
			if math.IsNaN(typed) || math.IsInf(typed, 0) {
				continue
			}
			if !appendBoundedConfigScalar(fullKey, strconv.FormatFloat(typed, 'f', -1, 64), out, truncated) {
				return
			}
		case json.Number:
			if !appendSafeConfigString(fullKey, typed.String(), out, truncated) {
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
	if len(trimmed) > MaxConfigParamValueSize {
		*truncated = true
		return true
	}
	if IsSecretConfigValue(trimmed) || detect.Finding(key+" = "+trimmed) != "" {
		return true
	}
	return appendBoundedConfigScalar(key, trimmed, out, truncated)
}

func appendBoundedConfigScalar(key, value string, out map[string]string, truncated *bool) bool {
	if len(out) >= MaxConfigParamEntries {
		*truncated = true
		return false
	}
	out[key] = value
	return true
}
