// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package csharp

import (
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

type csharpNodeKey struct {
	start uint
	end   uint
	kind  string
}

// csharpCallInferenceIndex indexes declared member types (fields, properties,
// and primary-constructor parameters) per enclosing type declaration and
// lazily caches lexically scoped callable bindings so invocation extraction
// avoids O(M^2) body rescans and sibling-block leakage.
type csharpCallInferenceIndex struct {
	membersByTypeNode      map[csharpNodeKey]map[string]string
	membersByQualifiedType map[string]map[string]string
	callables              map[csharpNodeKey]*csharpCallableBindings
}

func csharpKeyForNode(node *tree_sitter.Node) csharpNodeKey {
	if node == nil {
		return csharpNodeKey{}
	}
	return csharpNodeKey{
		start: node.StartByte(),
		end:   node.EndByte(),
		kind:  node.Kind(),
	}
}

func buildCSharpCallInferenceIndex(root *tree_sitter.Node, source []byte) *csharpCallInferenceIndex {
	idx := &csharpCallInferenceIndex{
		membersByTypeNode:      make(map[csharpNodeKey]map[string]string),
		membersByQualifiedType: make(map[string]map[string]string),
		callables:              make(map[csharpNodeKey]*csharpCallableBindings),
	}
	if root == nil {
		return idx
	}
	shared.WalkNamed(root, func(node *tree_sitter.Node) {
		if csharpIsTypeDeclarationKind(node.Kind()) {
			idx.indexTypeDeclaration(node, source)
		}
	})
	return idx
}

func csharpIsTypeDeclarationKind(kind string) bool {
	switch kind {
	case "class_declaration", "struct_declaration", "record_declaration", "interface_declaration":
		return true
	default:
		return false
	}
}

func (idx *csharpCallInferenceIndex) indexTypeDeclaration(typeNode *tree_sitter.Node, source []byte) {
	key := csharpKeyForNode(typeNode)
	members := idx.membersByTypeNode[key]
	if members == nil {
		members = make(map[string]string)
		idx.membersByTypeNode[key] = members
	}

	// Primary constructor parameters (e.g. `class Service(Cache cache)` or `record Foo(Bar B)`).
	csharpWalkDirectChildren(typeNode, func(child *tree_sitter.Node) {
		if child.Kind() != "parameter_list" {
			return
		}
		csharpCollectParameterListTypes(child, source, members)
	})

	// Direct fields and properties in the type's declaration_list body.
	if body := typeNode.ChildByFieldName("body"); body != nil {
		csharpWalkDirectChildren(body, func(member *tree_sitter.Node) {
			switch member.Kind() {
			case "field_declaration":
				csharpWalkDirectChildren(member, func(decl *tree_sitter.Node) {
					if decl.Kind() == "variable_declaration" {
						csharpCollectFieldDeclarationTypes(decl, source, members)
					}
				})
			case "property_declaration":
				name := strings.TrimSpace(shared.NodeText(member.ChildByFieldName("name"), source))
				typeName := csharpNominalTypeName(member.ChildByFieldName("type"), source)
				if name != "" && typeName != "" {
					members[name] = typeName
				}
			}
		})
	}

	if qualified := csharpQualifiedTypeName(typeNode, source); qualified != "" && len(members) > 0 {
		sharedMembers := idx.membersByQualifiedType[qualified]
		if sharedMembers == nil {
			sharedMembers = make(map[string]string, len(members))
			idx.membersByQualifiedType[qualified] = sharedMembers
		}
		for k, v := range members {
			if _, exists := sharedMembers[k]; !exists {
				sharedMembers[k] = v
			}
		}
	}
}

func (idx *csharpCallInferenceIndex) lookupTypeMember(typeNode *tree_sitter.Node, name string, source []byte) string {
	if idx == nil || typeNode == nil || name == "" {
		return ""
	}
	if members := idx.membersByTypeNode[csharpKeyForNode(typeNode)]; members != nil {
		if typeName := members[name]; typeName != "" {
			return typeName
		}
	}
	if qualified := csharpQualifiedTypeName(typeNode, source); qualified != "" {
		if members := idx.membersByQualifiedType[qualified]; members != nil {
			if typeName := members[name]; typeName != "" {
				return typeName
			}
		}
	}
	return ""
}

func (idx *csharpCallInferenceIndex) inferReceiverType(
	callNode *tree_sitter.Node,
	receiverNode *tree_sitter.Node,
	source []byte,
) string {
	receiverNode = csharpUnwrapParens(receiverNode)
	if callNode == nil || receiverNode == nil {
		return ""
	}
	switch receiverNode.Kind() {
	case "base", "base_expression":
		// Never infer the enclosing subclass type for `base.<Method>()`.
		return ""
	case "this", "this_expression":
		return csharpEnclosingTypeName(callNode, source)
	case "object_creation_expression":
		return csharpNominalTypeName(receiverNode.ChildByFieldName("type"), source)
	case "identifier":
		ident := strings.TrimSpace(shared.NodeText(receiverNode, source))
		if ident == "" {
			return ""
		}
		return idx.resolveIdentifierType(callNode, ident, source)
	case "member_access_expression":
		expr := csharpUnwrapParens(receiverNode.ChildByFieldName("expression"))
		memberNode := receiverNode.ChildByFieldName("name")
		if expr == nil || memberNode == nil || memberNode.Kind() != "identifier" {
			return ""
		}
		if expr.Kind() == "this" || expr.Kind() == "this_expression" {
			memberName := strings.TrimSpace(shared.NodeText(memberNode, source))
			return idx.resolveEnclosingTypeMember(callNode, memberName, source)
		}
		return ""
	default:
		return ""
	}
}

func (idx *csharpCallInferenceIndex) resolveIdentifierType(
	callNode *tree_sitter.Node,
	ident string,
	source []byte,
) string {
	for current := callNode.Parent(); current != nil; current = current.Parent() {
		switch current.Kind() {
		case "local_function_statement", "lambda_expression", "anonymous_method_expression",
			"method_declaration", "constructor_declaration", "accessor_declaration", "operator_declaration":
			if typeName, found := idx.lookupInCallableScope(current, ident, callNode, source); found {
				return typeName
			}
		case "class_declaration", "struct_declaration", "record_declaration", "interface_declaration":
			if typeName := idx.lookupTypeMember(current, ident, source); typeName != "" {
				return typeName
			}
		}
	}
	return ""
}

func (idx *csharpCallInferenceIndex) resolveEnclosingTypeMember(
	callNode *tree_sitter.Node,
	memberName string,
	source []byte,
) string {
	if memberName == "" {
		return ""
	}
	for current := callNode.Parent(); current != nil; current = current.Parent() {
		if csharpIsTypeDeclarationKind(current.Kind()) {
			if typeName := idx.lookupTypeMember(current, memberName, source); typeName != "" {
				return typeName
			}
		}
	}
	return ""
}

func csharpEnclosingTypeName(node *tree_sitter.Node, source []byte) string {
	for current := node.Parent(); current != nil; current = current.Parent() {
		if csharpIsTypeDeclarationKind(current.Kind()) {
			if name := strings.TrimSpace(shared.NodeText(current.ChildByFieldName("name"), source)); name != "" {
				return name
			}
		}
	}
	return ""
}

func csharpCollectParameterListTypes(paramList *tree_sitter.Node, source []byte, out map[string]string) {
	if paramList == nil {
		return
	}
	csharpWalkDirectChildren(paramList, func(child *tree_sitter.Node) {
		if child.Kind() != "parameter" {
			return
		}
		name := csharpParameterName(child, source)
		if name == "" {
			return
		}
		out[name] = csharpNominalTypeName(child.ChildByFieldName("type"), source)
	})
}

func csharpCollectFieldDeclarationTypes(decl *tree_sitter.Node, source []byte, out map[string]string) {
	csharpVisitVariableDeclarators(decl, source, func(name string, resolved string) {
		if resolved != "" {
			out[name] = resolved
		}
	})
}

func csharpVisitVariableDeclarators(decl *tree_sitter.Node, source []byte, visit func(name, resolved string)) {
	if decl == nil {
		return
	}
	typeNode := decl.ChildByFieldName("type")
	explicitType := csharpNominalTypeName(typeNode, source)
	isImplicit := typeNode != nil && typeNode.Kind() == "implicit_type"

	csharpWalkDirectChildren(decl, func(child *tree_sitter.Node) {
		if child.Kind() != "variable_declarator" {
			return
		}
		name := strings.TrimSpace(shared.NodeText(child.ChildByFieldName("name"), source))
		if name == "" {
			return
		}
		resolved := explicitType
		if resolved == "" && isImplicit {
			resolved = csharpDeclaratorInitializerType(child, source)
		}
		visit(name, resolved)
	})
}

func csharpDeclaratorInitializerType(declarator *tree_sitter.Node, source []byte) string {
	initExpr := csharpUnwrapParens(csharpDeclaratorValue(declarator))
	if initExpr == nil || initExpr.Kind() != "object_creation_expression" {
		return ""
	}
	return csharpNominalTypeName(initExpr.ChildByFieldName("type"), source)
}

// csharpNominalTypeName extracts the simple nominal type name for inference,
// unwrapping nullable `?` and stripping namespace/generic arguments while
// rejecting built-in predefined types (`string`, `int`, `object`), `var`, and
// arrays/tuples.
func csharpNominalTypeName(typeNode *tree_sitter.Node, source []byte) string {
	if typeNode == nil {
		return ""
	}
	for typeNode != nil && typeNode.Kind() == "nullable_type" {
		typeNode = typeNode.ChildByFieldName("type")
	}
	if typeNode == nil {
		return ""
	}
	switch typeNode.Kind() {
	case "identifier":
		name := strings.TrimSpace(shared.NodeText(typeNode, source))
		if name == "" || name == "var" || name == "dynamic" {
			return ""
		}
		return name
	case "generic_name":
		if ident := csharpGenericNameIdentifier(typeNode); ident != nil {
			return strings.TrimSpace(shared.NodeText(ident, source))
		}
		return csharpLastTypeSegment(shared.NodeText(typeNode, source))
	case "qualified_name", "alias_qualified_name":
		if nameNode := typeNode.ChildByFieldName("name"); nameNode != nil {
			return csharpNominalTypeName(nameNode, source)
		}
		return csharpLastTypeSegment(shared.NodeText(typeNode, source))
	default:
		return ""
	}
}
