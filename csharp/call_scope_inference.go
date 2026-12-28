// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package csharp

import (
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

type csharpLocalBinding struct {
	visibleStart uint
	scopeEnd     uint
	typeName     string
}

type csharpCallableBindings struct {
	params map[string]string
	locals map[string][]csharpLocalBinding
}

// lookupInCallableScope resolves ident against lexically enclosing local
// declarations and parameters cached for one callable scope. Returns
// found=true even when an implicit `var` local has an unknown initializer so
// it shadows outer fields within its enclosing block without leaking past it.
func (idx *csharpCallInferenceIndex) lookupInCallableScope(
	scope *tree_sitter.Node,
	ident string,
	callNode *tree_sitter.Node,
	source []byte,
) (string, bool) {
	if idx == nil || scope == nil || callNode == nil || ident == "" {
		return "", false
	}
	bindings := idx.callableBindings(scope, source)
	callStart := callNode.StartByte()
	callEnd := callNode.EndByte()

	entries := bindings.locals[ident]
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].visibleStart <= callStart && callEnd <= entries[i].scopeEnd {
			return entries[i].typeName, true
		}
	}
	if typeName, exists := bindings.params[ident]; exists {
		return typeName, true
	}
	return "", false
}

func (idx *csharpCallInferenceIndex) callableBindings(
	scope *tree_sitter.Node,
	source []byte,
) *csharpCallableBindings {
	key := csharpKeyForNode(scope)
	if cached, ok := idx.callables[key]; ok {
		return cached
	}

	bindings := &csharpCallableBindings{
		params: make(map[string]string),
		locals: make(map[string][]csharpLocalBinding),
	}
	if paramList := scope.ChildByFieldName("parameters"); paramList != nil {
		csharpCollectParameterListTypes(paramList, source, bindings.params)
	} else {
		csharpWalkDirectChildren(scope, func(child *tree_sitter.Node) {
			if child.Kind() == "parameter_list" {
				csharpCollectParameterListTypes(child, source, bindings.params)
			}
		})
	}

	scanRoot := scope.ChildByFieldName("body")
	if scanRoot == nil {
		scanRoot = scope
	}
	csharpWalkCallableSubtree(scanRoot, scope, func(node *tree_sitter.Node) {
		switch node.Kind() {
		case "variable_declaration":
			scopeEnd := csharpVariableDeclarationScopeEnd(node, scope)
			csharpRecordLocalVariableDeclaration(node, node.EndByte(), scopeEnd, source, bindings.locals)
		case "foreach_statement":
			left := node.ChildByFieldName("left")
			if left != nil && left.Kind() == "identifier" {
				name := strings.TrimSpace(shared.NodeText(left, source))
				if name != "" {
					visibleStart := node.StartByte()
					scopeEnd := node.EndByte()
					if body := node.ChildByFieldName("body"); body != nil {
						visibleStart = body.StartByte()
						scopeEnd = body.EndByte()
					}
					bindings.locals[name] = append(bindings.locals[name], csharpLocalBinding{
						visibleStart: visibleStart,
						scopeEnd:     scopeEnd,
						typeName:     csharpNominalTypeName(node.ChildByFieldName("type"), source),
					})
				}
			}
		case "catch_declaration":
			name := strings.TrimSpace(shared.NodeText(node.ChildByFieldName("name"), source))
			if name != "" {
				scopeEnd := csharpCatchDeclarationScopeEnd(node, scope)
				bindings.locals[name] = append(bindings.locals[name], csharpLocalBinding{
					visibleStart: node.EndByte(),
					scopeEnd:     scopeEnd,
					typeName:     csharpNominalTypeName(node.ChildByFieldName("type"), source),
				})
			}
		case "declaration_expression":
			name := strings.TrimSpace(shared.NodeText(node.ChildByFieldName("name"), source))
			if name != "" {
				scopeEnd := csharpEnclosingBlockEndByte(node, scope, true)
				bindings.locals[name] = append(bindings.locals[name], csharpLocalBinding{
					visibleStart: node.EndByte(),
					scopeEnd:     scopeEnd,
					typeName:     csharpNominalTypeName(node.ChildByFieldName("type"), source),
				})
			}
		}
	})

	idx.callables[key] = bindings
	return bindings
}

func csharpRecordLocalVariableDeclaration(
	decl *tree_sitter.Node,
	visibleStart uint,
	scopeEnd uint,
	source []byte,
	out map[string][]csharpLocalBinding,
) {
	csharpVisitVariableDeclarators(decl, source, func(name string, resolved string) {
		out[name] = append(out[name], csharpLocalBinding{
			visibleStart: visibleStart,
			scopeEnd:     scopeEnd,
			typeName:     resolved,
		})
	})
}

func csharpVariableDeclarationScopeEnd(decl *tree_sitter.Node, callable *tree_sitter.Node) uint {
	if parent := decl.Parent(); parent != nil {
		switch parent.Kind() {
		case "using_statement", "for_statement", "fixed_statement":
			return parent.EndByte()
		}
	}
	return csharpEnclosingBlockEndByte(decl, callable, false)
}

func csharpCatchDeclarationScopeEnd(decl *tree_sitter.Node, callable *tree_sitter.Node) uint {
	if parent := decl.Parent(); parent != nil && parent.Kind() == "catch_clause" {
		return parent.EndByte()
	}
	return csharpEnclosingBlockEndByte(decl, callable, false)
}

func csharpEnclosingBlockEndByte(node *tree_sitter.Node, callable *tree_sitter.Node, includeControlStmt bool) uint {
	callableStart := callable.StartByte()
	callableEnd := callable.EndByte()
	for cur := node.Parent(); cur != nil; cur = cur.Parent() {
		if cur.StartByte() == callableStart && cur.EndByte() == callableEnd {
			return callableEnd
		}
		switch cur.Kind() {
		case "block", "switch_section":
			return cur.EndByte()
		case "for_statement", "using_statement", "foreach_statement", "catch_clause", "fixed_statement":
			if includeControlStmt {
				return cur.EndByte()
			}
		}
	}
	return callableEnd
}

func csharpIsNestedCallable(kind string) bool {
	switch kind {
	case "local_function_statement", "lambda_expression", "anonymous_method_expression",
		"class_declaration", "struct_declaration", "record_declaration", "interface_declaration":
		return true
	default:
		return false
	}
}

func csharpWalkDirectChildren(node *tree_sitter.Node, visit func(*tree_sitter.Node)) {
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

func csharpWalkCallableSubtree(root *tree_sitter.Node, scope *tree_sitter.Node, visit func(*tree_sitter.Node)) {
	if root == nil {
		return
	}
	if root != scope && !csharpIsNestedCallable(root.Kind()) {
		visit(root)
	}
	cursor := root.Walk()
	defer cursor.Close()
	csharpWalkCallableChildren(cursor, visit)
}

func csharpWalkCallableChildren(cursor *tree_sitter.TreeCursor, visit func(*tree_sitter.Node)) {
	if !cursor.GotoFirstChild() {
		return
	}
	defer cursor.GotoParent()
	for {
		child := cursor.Node()
		if child.IsNamed() && !csharpIsNestedCallable(child.Kind()) {
			visit(child)
			csharpWalkCallableChildren(cursor, visit)
		}
		if !cursor.GotoNextSibling() {
			return
		}
	}
}
