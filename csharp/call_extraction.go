// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package csharp

import (
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

func appendCSharpInvocationCall(
	payload map[string]any,
	node *tree_sitter.Node,
	source []byte,
	callIndex *csharpCallInferenceIndex,
) {
	name, fullName, lineNode, receiverNode := csharpInvocationCallParts(node, source)
	if strings.TrimSpace(name) == "" {
		return
	}
	if lineNode == nil {
		lineNode = node
	}
	item := map[string]any{
		"name":        name,
		"line_number": shared.NodeLine(lineNode),
		"lang":        "c_sharp",
	}
	if strings.TrimSpace(fullName) != "" {
		item["full_name"] = fullName
	}
	if inferredType := callIndex.inferReceiverType(node, receiverNode, source); inferredType != "" {
		item["inferred_obj_type"] = inferredType
	}
	shared.AppendBucket(payload, "function_calls", item)
}

func appendCSharpObjectCreationCall(
	payload map[string]any,
	node *tree_sitter.Node,
	source []byte,
) {
	nameNode := csharpObjectCreationNameNode(node)
	name := strings.TrimSpace(shared.NodeText(nameNode, source))
	if name == "" {
		return
	}
	shared.AppendBucket(payload, "function_calls", map[string]any{
		"name":        name,
		"full_name":   name,
		"line_number": shared.NodeLine(nameNode),
		"lang":        "c_sharp",
	})
}

func csharpInvocationCallParts(
	node *tree_sitter.Node,
	source []byte,
) (name string, fullName string, lineNode *tree_sitter.Node, receiverNode *tree_sitter.Node) {
	if node == nil {
		return "", "", nil, nil
	}
	functionNode := node.ChildByFieldName("function")
	if functionNode == nil {
		return "", "", nil, nil
	}
	switch functionNode.Kind() {
	case "identifier":
		name = strings.TrimSpace(shared.NodeText(functionNode, source))
		return name, name, functionNode, nil
	case "generic_name":
		ident := csharpGenericNameIdentifier(functionNode)
		if ident == nil {
			ident = functionNode
		}
		name = strings.TrimSpace(shared.NodeText(ident, source))
		return name, name, ident, nil
	case "member_access_expression":
		receiverNode = functionNode.ChildByFieldName("expression")
		name, lineNode = csharpMemberLeafName(functionNode.ChildByFieldName("name"), source)
		fullName = csharpQualifiedCallName(receiverNode, name, source)
		return name, fullName, lineNode, receiverNode
	case "conditional_access_expression":
		receiverNode = functionNode.ChildByFieldName("condition")
		binding := csharpMemberBindingChild(functionNode)
		if binding == nil {
			return "", "", nil, nil
		}
		name, lineNode = csharpMemberLeafName(binding.ChildByFieldName("name"), source)
		fullName = csharpQualifiedCallName(receiverNode, name, source)
		return name, fullName, lineNode, receiverNode
	case "member_binding_expression":
		name, lineNode = csharpMemberLeafName(functionNode.ChildByFieldName("name"), source)
		if parent := node.Parent(); parent != nil && parent.Kind() == "conditional_access_expression" {
			receiverNode = parent.ChildByFieldName("condition")
		}
		fullName = csharpQualifiedCallName(receiverNode, name, source)
		return name, fullName, lineNode, receiverNode
	default:
		lineNode = csharpFirstIdentifier(functionNode)
		if lineNode == nil {
			return "", "", nil, nil
		}
		name = strings.TrimSpace(shared.NodeText(lineNode, source))
		return name, name, lineNode, nil
	}
}

func csharpMemberLeafName(node *tree_sitter.Node, source []byte) (string, *tree_sitter.Node) {
	if node == nil {
		return "", nil
	}
	if node.Kind() == "generic_name" {
		if ident := csharpGenericNameIdentifier(node); ident != nil {
			return strings.TrimSpace(shared.NodeText(ident, source)), ident
		}
	}
	return strings.TrimSpace(shared.NodeText(node, source)), node
}

func csharpGenericNameIdentifier(node *tree_sitter.Node) *tree_sitter.Node {
	if node == nil {
		return nil
	}
	var ident *tree_sitter.Node
	walkDirectNamed(node, func(child *tree_sitter.Node) {
		if ident == nil && child.Kind() == "identifier" {
			ident = shared.CloneNode(child)
		}
	})
	return ident
}

func csharpMemberBindingChild(node *tree_sitter.Node) *tree_sitter.Node {
	if node == nil {
		return nil
	}
	var binding *tree_sitter.Node
	walkDirectNamed(node, func(child *tree_sitter.Node) {
		if binding == nil && child.Kind() == "member_binding_expression" {
			binding = shared.CloneNode(child)
		}
	})
	return binding
}

func csharpQualifiedCallName(receiverNode *tree_sitter.Node, memberName string, source []byte) string {
	memberName = strings.TrimSpace(memberName)
	if memberName == "" {
		return ""
	}
	receiverText := csharpNormalizedExprName(receiverNode, source)
	if receiverText == "" {
		return memberName
	}
	return receiverText + "." + memberName
}

// csharpNormalizedExprName renders a receiver expression into dotted form,
// normalizing conditional-access operators (`?.`) to plain dots so downstream
// qualified-call resolution matches member-access calls.
func csharpNormalizedExprName(node *tree_sitter.Node, source []byte) string {
	node = csharpUnwrapParens(node)
	if node == nil {
		return ""
	}
	switch node.Kind() {
	case "identifier":
		return strings.TrimSpace(shared.NodeText(node, source))
	case "this", "this_expression":
		return "this"
	case "base", "base_expression":
		return "base"
	case "generic_name":
		if ident := csharpGenericNameIdentifier(node); ident != nil {
			return strings.TrimSpace(shared.NodeText(ident, source))
		}
		return strings.TrimSpace(shared.NodeText(node, source))
	case "member_access_expression":
		expr := csharpNormalizedExprName(node.ChildByFieldName("expression"), source)
		name, _ := csharpMemberLeafName(node.ChildByFieldName("name"), source)
		if expr == "" {
			return name
		}
		if name == "" {
			return expr
		}
		return expr + "." + name
	case "conditional_access_expression":
		cond := csharpNormalizedExprName(node.ChildByFieldName("condition"), source)
		binding := csharpMemberBindingChild(node)
		if binding == nil {
			return cond
		}
		name, _ := csharpMemberLeafName(binding.ChildByFieldName("name"), source)
		if cond == "" {
			return name
		}
		if name == "" {
			return cond
		}
		return cond + "." + name
	case "member_binding_expression":
		name, _ := csharpMemberLeafName(node.ChildByFieldName("name"), source)
		cond := ""
		if owner := csharpOwningConditionalAccess(node); owner != nil {
			cond = csharpNormalizedExprName(owner.ChildByFieldName("condition"), source)
		}
		if cond == "" {
			return name
		}
		if name == "" {
			return cond
		}
		return cond + "." + name
	default:
		return strings.TrimSpace(shared.NodeText(node, source))
	}
}

// csharpOwningConditionalAccess finds the nearest enclosing
// conditional_access_expression whose non-condition branch owns node, walking
// only through postfix/member chain nodes so malformed code cannot capture an
// unrelated outer conditional access.
func csharpOwningConditionalAccess(node *tree_sitter.Node) *tree_sitter.Node {
	for cur := node; cur != nil; cur = cur.Parent() {
		parent := cur.Parent()
		if parent == nil {
			return nil
		}
		if parent.Kind() == "conditional_access_expression" {
			cond := parent.ChildByFieldName("condition")
			if cond != nil && cond.StartByte() == cur.StartByte() && cond.EndByte() == cur.EndByte() {
				continue
			}
			return parent
		}
		switch parent.Kind() {
		case "member_access_expression", "invocation_expression", "element_access_expression",
			"parenthesized_expression", "postfix_unary_expression", "member_binding_expression":
			continue
		default:
			return nil
		}
	}
	return nil
}

func csharpUnwrapParens(node *tree_sitter.Node) *tree_sitter.Node {
	for node != nil && node.Kind() == "parenthesized_expression" {
		inner := csharpFirstNamedChild(node)
		if inner == nil {
			return node
		}
		node = inner
	}
	return node
}
