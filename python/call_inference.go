// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package python

import (
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// pythonCallInferredObjectType tracks bounded receiver types for member calls:
//   - `self.<method>()` -> enclosing class name (walking past nested defs)
//   - `self.<attr>.<method>()` -> inferred from current method, __init__/__new__/__post_init__,
//     class-level annotations/assignments, and other direct methods of the enclosing class
//   - `<ident>.<method>()` -> inferred from local constructor assignments, typed
//     assignments, and parameter annotations in the enclosing scope
func pythonCallInferredObjectType(
	callNode *tree_sitter.Node,
	functionNode *tree_sitter.Node,
	source []byte,
) string {
	if callNode == nil || functionNode == nil || functionNode.Kind() != "attribute" {
		return ""
	}
	objectNode := functionNode.ChildByFieldName("object")
	if objectNode == nil {
		return ""
	}
	if attrName, ok := pythonSelfAttributeName(objectNode, source); ok {
		return pythonInferSelfAttributeType(callNode, attrName, source)
	}
	if objectNode.Kind() != "identifier" {
		return ""
	}
	receiver := strings.TrimSpace(nodeText(objectNode, source))
	if receiver == "" {
		return ""
	}
	if receiver == "self" {
		return pythonEnclosingClassName(callNode, source)
	}
	scope := pythonCallInferenceScope(callNode)
	if scope == nil {
		return ""
	}
	typesByVariable := pythonScopeVariableTypesBefore(scope, source, nodeLine(callNode))
	if inferred := typesByVariable[receiver]; inferred != "" {
		return inferred
	}
	if receiver == "cls" && pythonScopeFirstParamIs(scope, "cls", source) {
		return pythonEnclosingClassName(callNode, source)
	}
	return ""
}

func pythonSelfAttributeName(node *tree_sitter.Node, source []byte) (string, bool) {
	if node == nil || node.Kind() != "attribute" {
		return "", false
	}
	obj := node.ChildByFieldName("object")
	attr := node.ChildByFieldName("attribute")
	if obj == nil || attr == nil || obj.Kind() != "identifier" || attr.Kind() != "identifier" {
		return "", false
	}
	if strings.TrimSpace(nodeText(obj, source)) != "self" {
		return "", false
	}
	name := strings.TrimSpace(nodeText(attr, source))
	return name, name != ""
}

func pythonCallInferenceScope(node *tree_sitter.Node) *tree_sitter.Node {
	for current := node.Parent(); current != nil; current = current.Parent() {
		switch current.Kind() {
		case "function_definition", "module":
			return current
		}
	}
	return nil
}

func pythonScopeFirstParamIs(scope *tree_sitter.Node, want string, source []byte) bool {
	if scope == nil || scope.Kind() != "function_definition" {
		return false
	}
	params := pythonParameterNames(scope.ChildByFieldName("parameters"), source)
	return len(params) > 0 && params[0] == want
}

func pythonScopeVariableTypesBefore(
	scope *tree_sitter.Node,
	source []byte,
	beforeLine int,
) map[string]string {
	typesByVariable := make(map[string]string)
	if scope.Kind() == "function_definition" {
		pythonCollectParameterTypes(scope, source, typesByVariable)
	}
	walkNamed(scope, func(node *tree_sitter.Node) {
		if node.Kind() != "assignment" || nodeLine(node) >= beforeLine {
			return
		}
		left := node.ChildByFieldName("left")
		if left == nil || left.Kind() != "identifier" {
			return
		}
		variableName := strings.TrimSpace(nodeText(left, source))
		if variableName == "" {
			return
		}
		if typeName := pythonInferredAssignmentType(node, source, typesByVariable); typeName != "" {
			typesByVariable[variableName] = typeName
		}
	})
	return typesByVariable
}

func pythonCollectParameterTypes(fnNode *tree_sitter.Node, source []byte, out map[string]string) {
	parameters := fnNode.ChildByFieldName("parameters")
	if parameters == nil {
		return
	}
	cursor := parameters.Walk()
	defer cursor.Close()
	for _, child := range parameters.NamedChildren(cursor) {
		child := child
		switch child.Kind() {
		case "typed_parameter", "typed_default_parameter":
		default:
			continue
		}
		name := pythonParameterIdentifier(pythonTypedParameterName(&child), source)
		if name == "" {
			continue
		}
		if typeName := pythonTypeFromAnnotation(child.ChildByFieldName("type"), source); typeName != "" {
			out[name] = typeName
		}
	}
}

func pythonInferredAssignmentType(
	assignment *tree_sitter.Node,
	source []byte,
	knownLocals map[string]string,
) string {
	if assignment == nil {
		return ""
	}
	if typeName := pythonTypeFromAnnotation(assignment.ChildByFieldName("type"), source); typeName != "" {
		return typeName
	}
	right := assignment.ChildByFieldName("right")
	if right == nil {
		return ""
	}
	switch right.Kind() {
	case "call":
		constructorName := strings.TrimSpace(pythonCallFullName(right.ChildByFieldName("function"), source))
		if constructorName != "" && pythonLooksLikeConstructor(constructorName) {
			return pythonNormalizeInferredTypeName(constructorName)
		}
	case "identifier":
		if knownLocals != nil {
			ident := strings.TrimSpace(nodeText(right, source))
			if inferred := knownLocals[ident]; inferred != "" {
				return inferred
			}
		}
	}
	return ""
}

func pythonInferSelfAttributeType(callNode *tree_sitter.Node, attrName string, source []byte) string {
	classNode := pythonEnclosingClassNode(callNode)
	if classNode == nil || attrName == "" {
		return ""
	}
	body := classNode.ChildByFieldName("body")
	if body == nil {
		return ""
	}

	callLine := nodeLine(callNode)
	enclosingMethod := pythonEnclosingDirectMethodOfClass(callNode, classNode)
	if enclosingMethod != nil {
		if inferred := pythonSelfAttrTypeInMethod(enclosingMethod, attrName, source, callLine); inferred != "" {
			return inferred
		}
	}

	var initMethods []*tree_sitter.Node
	var otherMethods []*tree_sitter.Node
	classAttrType := ""

	for _, stmt := range pythonNamedChildren(body) {
		switch stmt.Kind() {
		case "expression_statement":
			assign := pythonClassBodyAssignment(stmt)
			if assign == nil {
				continue
			}
			left := assign.ChildByFieldName("left")
			if left != nil && left.Kind() == "identifier" && strings.TrimSpace(nodeText(left, source)) == attrName {
				if inferred := pythonInferredAssignmentType(assign, source, nil); inferred != "" {
					classAttrType = inferred
				}
			}
		case "function_definition":
			methodName := strings.TrimSpace(nodeText(stmt.ChildByFieldName("name"), source))
			if pythonIsInitMethodName(methodName) {
				initMethods = append(initMethods, stmt)
			} else if enclosingMethod == nil || stmt.StartByte() != enclosingMethod.StartByte() {
				otherMethods = append(otherMethods, stmt)
			}
		case "decorated_definition":
			if fn := pythonDecoratedFunction(stmt); fn != nil {
				methodName := strings.TrimSpace(nodeText(fn.ChildByFieldName("name"), source))
				if pythonIsInitMethodName(methodName) {
					initMethods = append(initMethods, fn)
				} else if enclosingMethod == nil || fn.StartByte() != enclosingMethod.StartByte() {
					otherMethods = append(otherMethods, fn)
				}
			}
		}
	}

	for _, fn := range initMethods {
		if inferred := pythonSelfAttrTypeInMethod(fn, attrName, source, 0); inferred != "" {
			return inferred
		}
	}
	if classAttrType != "" {
		return classAttrType
	}
	for _, fn := range otherMethods {
		if inferred := pythonSelfAttrTypeInMethod(fn, attrName, source, 0); inferred != "" {
			return inferred
		}
	}
	return ""
}

func pythonIsInitMethodName(name string) bool {
	switch name {
	case "__init__", "__new__", "__post_init__":
		return true
	default:
		return false
	}
}

func pythonDecoratedFunction(node *tree_sitter.Node) *tree_sitter.Node {
	if node == nil || node.Kind() != "decorated_definition" {
		return nil
	}
	if def := node.ChildByFieldName("definition"); def != nil && def.Kind() == "function_definition" {
		return def
	}
	for _, child := range pythonNamedChildren(node) {
		if child.Kind() == "function_definition" {
			return child
		}
	}
	return nil
}

func pythonEnclosingDirectMethodOfClass(node *tree_sitter.Node, classNode *tree_sitter.Node) *tree_sitter.Node {
	if node == nil || classNode == nil {
		return nil
	}
	var candidate *tree_sitter.Node
	for current := node.Parent(); current != nil; current = current.Parent() {
		if current.StartByte() == classNode.StartByte() && current.EndByte() == classNode.EndByte() && current.Kind() == "class_definition" {
			return candidate
		}
		if current.Kind() == "function_definition" {
			candidate = current
		}
	}
	return nil
}

// pythonSelfAttrTypeInMethod walks a method body without descending into nested
// class_definition or function_definition scopes and resolves assignments to
// `self.<attrName>`. When beforeLine > 0, only assignments strictly before that
// line are considered.
func pythonSelfAttrTypeInMethod(
	fnNode *tree_sitter.Node,
	attrName string,
	source []byte,
	beforeLine int,
) string {
	if fnNode == nil {
		return ""
	}
	body := fnNode.ChildByFieldName("body")
	if body == nil {
		return ""
	}
	locals := make(map[string]string)
	pythonCollectParameterTypes(fnNode, source, locals)

	resolved := ""
	var visit func(*tree_sitter.Node)
	visit = func(node *tree_sitter.Node) {
		if node == nil {
			return
		}
		switch node.Kind() {
		case "class_definition", "function_definition", "lambda":
			return
		case "assignment":
			if beforeLine > 0 && nodeLine(node) >= beforeLine {
				return
			}
			left := node.ChildByFieldName("left")
			if left == nil {
				return
			}
			if left.Kind() == "identifier" {
				varName := strings.TrimSpace(nodeText(left, source))
				if varName != "" {
					if inferred := pythonInferredAssignmentType(node, source, locals); inferred != "" {
						locals[varName] = inferred
					}
				}
				return
			}
			if targetAttr, ok := pythonSelfAttributeName(left, source); ok && targetAttr == attrName {
				if inferred := pythonInferredAssignmentType(node, source, locals); inferred != "" {
					resolved = inferred
				}
				return
			}
		}
		cursor := node.Walk()
		defer cursor.Close()
		for _, child := range node.NamedChildren(cursor) {
			child := child
			visit(&child)
		}
	}
	visit(body)
	return resolved
}

func pythonClassReferenceCallItem(
	functionNode *tree_sitter.Node,
	callNode *tree_sitter.Node,
	source []byte,
) map[string]any {
	if functionNode == nil || callNode == nil || functionNode.Kind() != "attribute" {
		return nil
	}
	receiver := strings.TrimSpace(nodeText(functionNode.ChildByFieldName("object"), source))
	if receiver == "" || !pythonLooksLikeConstructor(receiver) {
		return nil
	}
	return map[string]any{
		"name":        pythonTrailingName(receiver),
		"full_name":   receiver,
		"line_number": nodeLine(callNode),
		"lang":        "python",
		"call_kind":   "python.class_reference",
	}
}
