// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package python

import (
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

var pythonIgnoredInferredTypeNames = map[string]struct{}{
	"Any":             {},
	"None":            {},
	"NoneType":        {},
	"Optional":        {},
	"Union":           {},
	"Callable":        {},
	"Final":           {},
	"ClassVar":        {},
	"Annotated":       {},
	"Literal":         {},
	"TypeVar":         {},
	"ParamSpec":       {},
	"TypeVarTuple":    {},
	"Generic":         {},
	"Protocol":        {},
	"Type":            {},
	"NoReturn":        {},
	"Never":           {},
	"Self":            {},
	"List":            {},
	"Dict":            {},
	"Set":             {},
	"FrozenSet":       {},
	"Tuple":           {},
	"Sequence":        {},
	"MutableSequence": {},
	"Mapping":         {},
	"MutableMapping":  {},
	"Iterable":        {},
	"Iterator":        {},
	"Collection":      {},
	"Container":       {},
	"Awaitable":       {},
	"Coroutine":       {},
	"AsyncIterable":   {},
	"AsyncIterator":   {},
	"Generator":       {},
	"AsyncGenerator":  {},
	"NamedTuple":      {},
	"TypedDict":       {},
}

func pythonTypeFromAnnotation(node *tree_sitter.Node, source []byte) string {
	if node == nil {
		return ""
	}
	switch node.Kind() {
	case "type", "parenthesized_expression":
		return pythonTypeFromAnnotation(pythonFirstNamedChild(node), source)
	case "identifier", "attribute":
		return pythonNormalizeInferredTypeName(nodeText(node, source))
	case "string":
		value := pythonStringLiteralValue(node, source)
		return pythonTypeFromAnnotationText(value)
	case "generic_type", "subscript":
		return pythonTypeFromGenericAnnotation(node, source)
	case "binary_operator", "union_type":
		return pythonTypeFromUnionAnnotation(node, source)
	default:
		return ""
	}
}

func pythonTypeFromGenericAnnotation(node *tree_sitter.Node, source []byte) string {
	children := pythonNamedChildren(node)
	if len(children) == 0 {
		return ""
	}
	baseName := pythonTrailingName(nodeText(children[0], source))
	var typeArgs []*tree_sitter.Node
	for _, child := range children[1:] {
		if child.Kind() == "type_parameter" {
			typeArgs = append(typeArgs, pythonNamedChildren(child)...)
		} else {
			typeArgs = append(typeArgs, child)
		}
	}
	switch baseName {
	case "Optional", "ClassVar", "Final", "Annotated":
		if len(typeArgs) > 0 {
			return pythonTypeFromAnnotation(typeArgs[0], source)
		}
		return ""
	case "Union":
		return pythonUniqueNonNoneType(typeArgs, source)
	default:
		return pythonNormalizeInferredTypeName(nodeText(children[0], source))
	}
}

func pythonTypeFromUnionAnnotation(node *tree_sitter.Node, source []byte) string {
	var branches []*tree_sitter.Node
	invalid := false
	var collect func(*tree_sitter.Node)
	collect = func(cur *tree_sitter.Node) {
		if cur == nil || invalid {
			return
		}
		switch cur.Kind() {
		case "type", "parenthesized_expression":
			collect(pythonFirstNamedChild(cur))
		case "binary_operator":
			op := cur.ChildByFieldName("operator")
			if op == nil || strings.TrimSpace(nodeText(op, source)) != "|" {
				invalid = true
				return
			}
			collect(cur.ChildByFieldName("left"))
			collect(cur.ChildByFieldName("right"))
		case "union_type":
			for _, child := range pythonNamedChildren(cur) {
				collect(child)
			}
		default:
			branches = append(branches, cur)
		}
	}
	collect(node)
	if invalid {
		return ""
	}
	return pythonUniqueNonNoneType(branches, source)
}

func pythonUniqueNonNoneType(nodes []*tree_sitter.Node, source []byte) string {
	found := ""
	for _, n := range nodes {
		if n == nil || n.Kind() == "none" {
			continue
		}
		if strings.TrimSpace(nodeText(n, source)) == "None" {
			continue
		}
		candidate := pythonTypeFromAnnotation(n, source)
		if candidate == "" {
			return ""
		}
		if found != "" && found != candidate {
			return ""
		}
		found = candidate
	}
	return found
}

func pythonTypeFromAnnotationText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "[]|,()") {
		return ""
	}
	return pythonNormalizeInferredTypeName(trimmed)
}

func pythonNormalizeInferredTypeName(raw string) string {
	leaf := pythonTrailingName(raw)
	if leaf == "" || !pythonLooksLikeConstructor(leaf) {
		return ""
	}
	if _, ignored := pythonIgnoredInferredTypeNames[leaf]; ignored {
		return ""
	}
	return leaf
}

func pythonLooksLikeConstructor(name string) bool {
	leaf := pythonTrailingName(name)
	if leaf == "" {
		return false
	}
	first := rune(leaf[0])
	return first >= 'A' && first <= 'Z'
}

func pythonTrailingName(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	parts := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == '.' || r == ':' || r == '/' || r == '\\'
	})
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}
