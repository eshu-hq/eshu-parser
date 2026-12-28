// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package python

import (
	"slices"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// pythonEnclosingClassName returns the nearest enclosing class_definition name,
// walking past nested function_definition scopes. Use this for lexical `self`
// receiver resolution, not for method ownership (`class_context`).
func pythonEnclosingClassName(node *tree_sitter.Node, source []byte) string {
	classNode := pythonEnclosingClassNode(node)
	if classNode == nil {
		return ""
	}
	return strings.TrimSpace(nodeText(classNode.ChildByFieldName("name"), source))
}

func pythonEnclosingClassNode(node *tree_sitter.Node) *tree_sitter.Node {
	if node == nil {
		return nil
	}
	for current := node.Parent(); current != nil; current = current.Parent() {
		if current.Kind() == "class_definition" {
			return current
		}
	}
	return nil
}

// pythonDirectEnclosingClassName returns the enclosing class_definition name
// only when the node is directly owned by that class (not nested inside an
// enclosing function_definition or lambda).
func pythonDirectEnclosingClassName(node *tree_sitter.Node, source []byte) string {
	if node == nil {
		return ""
	}
	for current := node.Parent(); current != nil; current = current.Parent() {
		switch current.Kind() {
		case "function_definition", "lambda":
			return ""
		case "class_definition":
			name := strings.TrimSpace(nodeText(current.ChildByFieldName("name"), source))
			if name != "" {
				return name
			}
		}
	}
	return ""
}

// pythonEnclosingFunctionName returns the nearest enclosing function_definition
// name for a nested function, stopping at a class_definition boundary so a
// method of a class defined inside a function is owned by that class rather
// than treated as a nested function of the outer function.
func pythonEnclosingFunctionName(node *tree_sitter.Node, source []byte) string {
	if node == nil {
		return ""
	}
	for current := node.Parent(); current != nil; current = current.Parent() {
		switch current.Kind() {
		case "class_definition":
			return ""
		case "function_definition":
			name := strings.TrimSpace(nodeText(current.ChildByFieldName("name"), source))
			if name != "" {
				return name
			}
		}
	}
	return ""
}

// pythonClassBaseNames reads positional superclass references straight from the
// tree-sitter `superclasses` argument list. Keyword arguments (for example
// metaclass=) and comments are skipped; each remaining argument contributes its
// trailing dotted name, deduplicated and sorted for a stable payload. Reading
// the AST node instead of the class header text means multi-line base lists are
// captured the same as single-line ones.
func pythonClassBaseNames(node *tree_sitter.Node, source []byte) []string {
	superclasses := node.ChildByFieldName("superclasses")
	if superclasses == nil {
		return nil
	}
	bases := make([]string, 0)
	cursor := superclasses.Walk()
	defer cursor.Close()
	for _, child := range superclasses.NamedChildren(cursor) {
		child := child
		switch child.Kind() {
		case "keyword_argument", "comment":
			continue
		}
		base := pythonTrailingName(strings.TrimSpace(nodeText(&child, source)))
		if base == "" {
			continue
		}
		bases = appendUniqueString(bases, base)
	}
	slices.Sort(bases)
	return bases
}
