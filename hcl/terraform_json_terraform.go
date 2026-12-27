// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

// terraformBody renders the inside of a JSON-syntax terraform {} block.
func (g *tfJSONGen) terraformBody(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		value := object[key]
		switch key {
		case "backend":
			byKind, ok := jsonObject(value)
			if !ok {
				continue
			}
			for _, kind := range jsonSortedKeys(byKind) {
				for _, body := range jsonObjects(byKind[kind]) {
					g.openBlock("backend", kind)
					g.backendBody(body)
					g.closeBlock()
				}
			}
		case "cloud":
			for _, body := range jsonObjects(value) {
				g.openBlock("cloud")
				g.backendBody(body)
				g.closeBlock()
			}
		case "encryption":
			for _, body := range jsonObjects(value) {
				g.openBlock("encryption")
				g.encryptionBody(body)
				g.closeBlock()
			}
		case "required_providers":
			providers, ok := jsonObject(value)
			if !ok {
				continue
			}
			g.openBlock("required_providers")
			for _, name := range jsonSortedKeys(providers) {
				entry := providers[name]
				if version, ok := entry.(string); ok {
					entry = map[string]any{"version": version}
				}
				g.attr(name, entry)
			}
			g.closeBlock()
		default:
			g.attr(key, value)
		}
	}
}

// backendBody renders backend {} and cloud {} bodies; workspaces is the
// one nested block both shapes share.
func (g *tfJSONGen) backendBody(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		if key == "workspaces" {
			for _, nested := range jsonObjects(object[key]) {
				g.openBlock("workspaces")
				g.attrsBody(nested)
				g.closeBlock()
			}
			continue
		}
		g.attr(key, object[key])
	}
}

// encryptionBody renders an OpenTofu encryption {} body. key_provider and
// method carry two labels; state, plan and friends are unlabeled blocks.
// Secret-bearing attributes are rendered so the generated document stays
// faithful, but encryption extraction only ever reads block labels.
func (g *tfJSONGen) encryptionBody(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		value := object[key]
		switch key {
		case "key_provider", "method":
			g.labeledBlocks(key, value, 2, g.attrsBody)
		case "state", "plan":
			for _, body := range jsonObjects(value) {
				g.openBlock(key)
				g.attrsBody(body)
				g.closeBlock()
			}
		default:
			if nested, ok := jsonObject(value); ok {
				g.openBlock(key)
				g.attrsBody(nested)
				g.closeBlock()
				continue
			}
			g.attr(key, value)
		}
	}
}
