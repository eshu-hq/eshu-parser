// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package python

import (
	"sort"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

type pythonNodeKey struct {
	start uint
	end   uint
	kind  string
}

type pythonLineTypeBinding struct {
	line     int
	typeName string
}

type pythonScopeBindings struct {
	firstParam string
	byVar      map[string][]pythonLineTypeBinding
}

// pythonCallInferenceIndex lazily indexes scope-local variable bindings and
// enclosing class attribute bindings per parsed Python file so member-call
// receiver inference scans each scope and class body at most once.
type pythonCallInferenceIndex struct {
	scopes  map[pythonNodeKey]*pythonScopeBindings
	classes map[pythonNodeKey]*pythonClassAttrIndex
}

func newPythonCallInferenceIndex() *pythonCallInferenceIndex {
	return &pythonCallInferenceIndex{
		scopes:  make(map[pythonNodeKey]*pythonScopeBindings),
		classes: make(map[pythonNodeKey]*pythonClassAttrIndex),
	}
}

func pythonKeyForNode(node *tree_sitter.Node) pythonNodeKey {
	if node == nil {
		return pythonNodeKey{}
	}
	return pythonNodeKey{
		start: node.StartByte(),
		end:   node.EndByte(),
		kind:  node.Kind(),
	}
}

// inferObjectType tracks bounded receiver types for member calls:
//   - `self.<method>()` -> enclosing class name (walking past nested defs)
//   - `self.<attr>.<method>()` -> inferred from current method, __init__/__new__/__post_init__,
//     class-level annotations/assignments, and other direct methods of the enclosing class
//   - `<ident>.<method>()` -> inferred from local constructor assignments, typed
//     assignments, and parameter annotations in the enclosing scope
func (idx *pythonCallInferenceIndex) inferObjectType(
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
		return idx.inferSelfAttributeType(callNode, attrName, source)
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
	bindings := idx.scopeBindings(scope, source)
	if inferred, found := pythonLookupLineBindingBefore(bindings.byVar[receiver], nodeLine(callNode)); found {
		return inferred
	}
	if receiver == "cls" && bindings.firstParam == "cls" {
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

func (idx *pythonCallInferenceIndex) scopeBindings(
	scope *tree_sitter.Node,
	source []byte,
) *pythonScopeBindings {
	key := pythonKeyForNode(scope)
	if cached, ok := idx.scopes[key]; ok {
		return cached
	}

	bindings := &pythonScopeBindings{
		byVar: make(map[string][]pythonLineTypeBinding),
	}
	runningLocals := make(map[string]string)
	scanRoot := scope
	if scope.Kind() == "function_definition" {
		params := pythonParameterNames(scope.ChildByFieldName("parameters"), source)
		if len(params) > 0 {
			bindings.firstParam = params[0]
		}
		pythonCollectParameterTypes(scope, source, runningLocals)
		for name, typeName := range runningLocals {
			bindings.byVar[name] = append(bindings.byVar[name], pythonLineTypeBinding{
				line:     0,
				typeName: typeName,
			})
		}
		scanRoot = scope.ChildByFieldName("body")
	}

	pythonWalkScopeSubtree(scanRoot, func(node *tree_sitter.Node) {
		if node.Kind() != "assignment" {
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
		typeName := pythonInferredAssignmentType(node, source, runningLocals)
		runningLocals[variableName] = typeName
		bindings.byVar[variableName] = append(bindings.byVar[variableName], pythonLineTypeBinding{
			line:     nodeLine(node),
			typeName: typeName,
		})
	})

	idx.scopes[key] = bindings
	return bindings
}

func pythonLookupLineBindingBefore(bindings []pythonLineTypeBinding, beforeLine int) (string, bool) {
	pos := sort.Search(len(bindings), func(i int) bool {
		return bindings[i].line >= beforeLine
	})
	if pos == 0 {
		return "", false
	}
	return bindings[pos-1].typeName, true
}

func pythonCollectParameterTypes(fnNode *tree_sitter.Node, source []byte, out map[string]string) {
	parameters := fnNode.ChildByFieldName("parameters")
	if parameters == nil {
		return
	}
	pythonWalkDirectChildren(parameters, func(child *tree_sitter.Node) {
		switch child.Kind() {
		case "typed_parameter", "typed_default_parameter":
		default:
			return
		}
		name := pythonParameterIdentifier(pythonTypedParameterName(child), source)
		if name == "" {
			return
		}
		if typeName := pythonTypeFromAnnotation(child.ChildByFieldName("type"), source); typeName != "" {
			out[name] = typeName
		}
	})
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

// pythonWalkDirectChildren streams immediate named children of node through a
// single cursor without allocating a child slice.
func pythonWalkDirectChildren(node *tree_sitter.Node, visit func(*tree_sitter.Node)) {
	if node == nil {
		return
	}
	cursor := node.Walk()
	defer cursor.Close()
	if !cursor.GotoFirstChild() {
		return
	}
	for {
		child := cursor.Node()
		if child.IsNamed() {
			visit(child)
		}
		if !cursor.GotoNextSibling() {
			return
		}
	}
}

// pythonWalkScopeSubtree streams named descendants of root in source order
// through one cursor while pruning nested class_definition,
// function_definition, and lambda scopes.
func pythonWalkScopeSubtree(root *tree_sitter.Node, visit func(*tree_sitter.Node)) {
	if root == nil {
		return
	}
	cursor := root.Walk()
	defer cursor.Close()
	pythonWalkScopeChildren(cursor, visit)
}

func pythonWalkScopeChildren(cursor *tree_sitter.TreeCursor, visit func(*tree_sitter.Node)) {
	if !cursor.GotoFirstChild() {
		return
	}
	defer cursor.GotoParent()
	for {
		child := cursor.Node()
		if child.IsNamed() {
			switch child.Kind() {
			case "class_definition", "function_definition", "lambda":
			default:
				visit(child)
				pythonWalkScopeChildren(cursor, visit)
			}
		}
		if !cursor.GotoNextSibling() {
			return
		}
	}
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
