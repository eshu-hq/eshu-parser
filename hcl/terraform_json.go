// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// isTerraformJSONPath reports whether path is a JSON-syntax Terraform or
// OpenTofu file (*.tf.json / *.tofu.json), matched case-insensitively like
// the registry dispatch. *.tfvars.json is handled separately.
func isTerraformJSONPath(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(base, ".tf.json") || strings.HasSuffix(base, ".tofu.json")
}

// isTerraformFilePath reports whether path is any Terraform/OpenTofu source
// file the runtime-evidence walk applies to.
func isTerraformFilePath(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(base, ".tf") || strings.HasSuffix(base, ".tofu") ||
		strings.HasSuffix(base, ".tf.json") || strings.HasSuffix(base, ".tofu.json")
}

// parseTerraformJSONBody parses a *.tf.json / *.tofu.json body. It first
// validates the document with HCL's JSON syntax parser, then renders an
// equivalent native-syntax document and parses that, so every downstream
// walk (blocks, backends, resource attributes, declarations) sees the same
// hclsyntax shapes, ranges, and expression kinds as the native twin. The
// returned source is the generated document, which sourceRange reads
// against; callers keep the original bytes for source indexing.
func parseTerraformJSONBody(parser *hclparse.Parser, source []byte, path string) (*hclsyntax.Body, []byte, error) {
	if _, diags := parser.ParseJSON(source, path); diags.HasErrors() {
		return nil, nil, fmt.Errorf("parse hcl file %q: %s", path, diags.Error())
	}
	decoder := json.NewDecoder(bytes.NewReader(source))
	decoder.UseNumber()
	var root any
	if err := decoder.Decode(&root); err != nil {
		return nil, nil, fmt.Errorf("parse hcl file %q: %w", path, err)
	}
	object, ok := root.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("parse hcl file %q: JSON syntax root must be an object", path)
	}
	gen := &tfJSONGen{}
	gen.topLevel(object)
	generated := []byte(gen.sb.String())
	file, diags := hclparse.NewParser().ParseHCL(generated, path)
	if diags.HasErrors() {
		return nil, nil, fmt.Errorf("parse hcl file %q: %s", path, diags.Error())
	}
	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil, nil, fmt.Errorf("parse hcl file %q: unsupported body type %T", path, file.Body)
	}
	return body, generated, nil
}

// tfJSONGen renders decoded Terraform JSON as native HCL. Block-versus-
// attribute placement follows Terraform's JSON syntax conventions: labeled
// top-level blocks nest by label, repeated nested blocks are arrays of
// objects, and singleton nested blocks may be a single object. Known map
// attributes stay attributes even though they are objects.
type tfJSONGen struct {
	sb     strings.Builder
	indent int
}

var tfJSONObjectAttributes = map[string]struct{}{
	"annotations": {}, "config": {}, "default_tags": {}, "deploy_conf": {},
	"headers": {}, "labels": {}, "providers": {}, "tags": {},
	"triggers": {}, "variables": {},
}

func jsonSortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func jsonObject(value any) (map[string]any, bool) {
	object, ok := value.(map[string]any)
	return object, ok
}

func jsonObjects(value any) []map[string]any {
	switch typed := value.(type) {
	case map[string]any:
		return []map[string]any{typed}
	case []any:
		objects := make([]map[string]any, 0, len(typed))
		for _, element := range typed {
			if object, ok := element.(map[string]any); ok {
				objects = append(objects, object)
			}
		}
		return objects
	default:
		return nil
	}
}

func isHCLIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

func (g *tfJSONGen) line(text string) {
	for range g.indent {
		g.sb.WriteString("  ")
	}
	g.sb.WriteString(text)
	g.sb.WriteByte('\n')
}

func (g *tfJSONGen) openBlock(blockType string, labels ...string) {
	var sb strings.Builder
	sb.WriteString(blockType)
	for _, label := range labels {
		sb.WriteByte(' ')
		sb.WriteString(strconv.Quote(label))
	}
	sb.WriteString(" {")
	g.line(sb.String())
	g.indent++
}

func (g *tfJSONGen) closeBlock() {
	g.indent--
	g.line("}")
}

func (g *tfJSONGen) attr(name string, value any) {
	if !isHCLIdentifier(name) {
		return
	}
	g.line(name + " = " + tfJSONValue(value))
}

// tfJSONValue renders one decoded JSON value as an HCL expression.
func tfJSONValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case json.Number:
		return typed.String()
	case string:
		return strconv.Quote(typed)
	case []any:
		parts := make([]string, 0, len(typed))
		for _, element := range typed {
			parts = append(parts, tfJSONValue(element))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		parts := make([]string, 0, len(typed))
		for _, key := range jsonSortedKeys(typed) {
			rendered := strconv.Quote(key)
			if isHCLIdentifier(key) {
				rendered = key
			}
			parts = append(parts, rendered+" = "+tfJSONValue(typed[key]))
		}
		if len(parts) == 0 {
			return "{}"
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	default:
		return "null"
	}
}

// attrsBody writes every entry as an attribute.
func (g *tfJSONGen) attrsBody(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		g.attr(key, object[key])
	}
}

func jsonArrayOfObjects(value any) ([]map[string]any, bool) {
	array, ok := value.([]any)
	if !ok || len(array) == 0 {
		return nil, false
	}
	objects := make([]map[string]any, 0, len(array))
	for _, element := range array {
		object, ok := element.(map[string]any)
		if !ok {
			return nil, false
		}
		objects = append(objects, object)
	}
	return objects, true
}

// resourceLikeBody writes a resource, data-source, or ephemeral body:
// objects and arrays of objects become nested blocks unless the name is a
// known map-style attribute.
func (g *tfJSONGen) resourceLikeBody(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		value := object[key]
		if _, isAttr := tfJSONObjectAttributes[key]; isAttr {
			g.attr(key, value)
			continue
		}
		if objects, ok := jsonArrayOfObjects(value); ok {
			for _, nested := range objects {
				g.openBlock(key)
				g.resourceLikeBody(nested)
				g.closeBlock()
			}
			continue
		}
		if nested, ok := jsonObject(value); ok {
			g.openBlock(key)
			g.resourceLikeBody(nested)
			g.closeBlock()
			continue
		}
		g.attr(key, value)
	}
}

func (g *tfJSONGen) labeledBlocks(blockType string, value any, labels int, writeBody func(map[string]any)) {
	object, ok := jsonObject(value)
	if !ok {
		return
	}
	if labels == 1 {
		for _, name := range jsonSortedKeys(object) {
			for _, body := range jsonObjects(object[name]) {
				g.openBlock(blockType, name)
				writeBody(body)
				g.closeBlock()
			}
		}
		return
	}
	for _, typeName := range jsonSortedKeys(object) {
		byName, ok := jsonObject(object[typeName])
		if !ok {
			continue
		}
		for _, name := range jsonSortedKeys(byName) {
			for _, body := range jsonObjects(byName[name]) {
				g.openBlock(blockType, typeName, name)
				writeBody(body)
				g.closeBlock()
			}
		}
	}
}

func (g *tfJSONGen) topLevel(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		value := object[key]
		switch key {
		case "resource", "data", "ephemeral":
			g.labeledBlocks(key, value, 2, g.resourceLikeBody)
		case "variable":
			g.labeledBlocks(key, value, 1, g.variableBody)
		case "output":
			g.labeledBlocks(key, value, 1, g.outputBody)
		case "module":
			g.labeledBlocks(key, value, 1, g.attrsBody)
		case "provider":
			g.labeledBlocks(key, value, 1, g.resourceLikeBody)
		case "check":
			g.labeledBlocks(key, value, 1, g.checkBody)
		case "terraform":
			for _, body := range jsonObjects(value) {
				g.openBlock("terraform")
				g.terraformBody(body)
				g.closeBlock()
			}
		case "locals":
			for _, body := range jsonObjects(value) {
				g.openBlock("locals")
				g.attrsBody(body)
				g.closeBlock()
			}
		case "import", "moved":
			for _, body := range jsonObjects(value) {
				g.openBlock(key)
				g.attrsBody(body)
				g.closeBlock()
			}
		case "removed":
			for _, body := range jsonObjects(value) {
				g.openBlock("removed")
				g.removedBody(body)
				g.closeBlock()
			}
		}
	}
}

func (g *tfJSONGen) variableBody(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		if key == "validation" {
			for _, nested := range jsonObjects(object[key]) {
				g.openBlock("validation")
				g.attrsBody(nested)
				g.closeBlock()
			}
			continue
		}
		g.attr(key, object[key])
	}
}

func (g *tfJSONGen) outputBody(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		if key == "precondition" {
			for _, nested := range jsonObjects(object[key]) {
				g.openBlock("precondition")
				g.attrsBody(nested)
				g.closeBlock()
			}
			continue
		}
		g.attr(key, object[key])
	}
}

func (g *tfJSONGen) removedBody(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		if key == "lifecycle" {
			for _, nested := range jsonObjects(object[key]) {
				g.openBlock("lifecycle")
				g.attrsBody(nested)
				g.closeBlock()
			}
			continue
		}
		g.attr(key, object[key])
	}
}

func (g *tfJSONGen) checkBody(object map[string]any) {
	for _, key := range jsonSortedKeys(object) {
		switch key {
		case "assert":
			for _, nested := range jsonObjects(object[key]) {
				g.openBlock("assert")
				g.attrsBody(nested)
				g.closeBlock()
			}
		case "data":
			g.labeledBlocks("data", object[key], 2, g.resourceLikeBody)
		default:
			g.attr(key, object[key])
		}
	}
}
