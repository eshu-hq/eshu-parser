// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package json

import "github.com/eshu-hq/eshu-parser/shared"

func attachJSONConfigParams(payload map[string]any, document map[string]any) {
	shared.AttachConfigParams(payload, document)
}
