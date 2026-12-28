// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package python

import (
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

type pythonMethodAttrType struct {
	methodKey pythonNodeKey
	typeName  string
}

type pythonClassAttrIndex struct {
	classAttrTypes  map[string]string
	initAttrTypes   map[string]string
	otherAttrTypes  map[string][]pythonMethodAttrType
	methodSelfAttrs map[pythonNodeKey]map[string][]pythonLineTypeBinding
}

func (idx *pythonCallInferenceIndex) inferSelfAttributeType(
	callNode *tree_sitter.Node,
	attrName string,
	source []byte,
) string {
	classNode := pythonEnclosingClassNode(callNode)
	if classNode == nil || attrName == "" {
		return ""
	}
	classInfo := idx.classIndex(classNode, source)
	enclosingMethod := pythonEnclosingDirectMethodOfClass(callNode, classNode)
	var enclosingKey pythonNodeKey
	if enclosingMethod != nil {
		enclosingKey = pythonKeyForNode(enclosingMethod)
		if methodAttrs := classInfo.methodSelfAttrs[enclosingKey]; methodAttrs != nil {
			if inferred, _ := pythonLookupLineBindingBefore(methodAttrs[attrName], nodeLine(callNode)); inferred != "" {
				return inferred
			}
		}
	}
	if inferred := classInfo.initAttrTypes[attrName]; inferred != "" {
		return inferred
	}
	if inferred := classInfo.classAttrTypes[attrName]; inferred != "" {
		return inferred
	}
	for _, entry := range classInfo.otherAttrTypes[attrName] {
		if enclosingMethod == nil || entry.methodKey != enclosingKey {
			return entry.typeName
		}
	}
	return ""
}

func (idx *pythonCallInferenceIndex) classIndex(
	classNode *tree_sitter.Node,
	source []byte,
) *pythonClassAttrIndex {
	key := pythonKeyForNode(classNode)
	if cached, ok := idx.classes[key]; ok {
		return cached
	}

	info := &pythonClassAttrIndex{
		classAttrTypes:  make(map[string]string),
		initAttrTypes:   make(map[string]string),
		otherAttrTypes:  make(map[string][]pythonMethodAttrType),
		methodSelfAttrs: make(map[pythonNodeKey]map[string][]pythonLineTypeBinding),
	}
	body := classNode.ChildByFieldName("body")
	if body != nil {
		pythonWalkDirectChildren(body, func(stmt *tree_sitter.Node) {
			switch stmt.Kind() {
			case "expression_statement":
				assign := pythonClassBodyAssignment(stmt)
				if assign == nil {
					return
				}
				left := assign.ChildByFieldName("left")
				if left == nil || left.Kind() != "identifier" {
					return
				}
				attrName := strings.TrimSpace(nodeText(left, source))
				if attrName == "" {
					return
				}
				if inferred := pythonInferredAssignmentType(assign, source, nil); inferred != "" {
					info.classAttrTypes[attrName] = inferred
				}
			case "function_definition":
				info.indexDirectMethod(stmt, source)
			case "decorated_definition":
				if fn := pythonDecoratedFunction(stmt); fn != nil {
					info.indexDirectMethod(fn, source)
				}
			}
		})
	}

	idx.classes[key] = info
	return info
}

func (info *pythonClassAttrIndex) indexDirectMethod(fnNode *tree_sitter.Node, source []byte) {
	if fnNode == nil {
		return
	}
	body := fnNode.ChildByFieldName("body")
	if body == nil {
		return
	}
	methodKey := pythonKeyForNode(fnNode)
	methodName := strings.TrimSpace(nodeText(fnNode.ChildByFieldName("name"), source))
	isInit := pythonIsInitMethodName(methodName)

	locals := make(map[string]string)
	pythonCollectParameterTypes(fnNode, source, locals)

	var methodBindings map[string][]pythonLineTypeBinding
	lastByAttr := make(map[string]string)

	pythonWalkScopeSubtree(body, func(node *tree_sitter.Node) {
		if node.Kind() != "assignment" {
			return
		}
		left := node.ChildByFieldName("left")
		if left == nil {
			return
		}
		if left.Kind() == "identifier" {
			varName := strings.TrimSpace(nodeText(left, source))
			if varName != "" {
				locals[varName] = pythonInferredAssignmentType(node, source, locals)
			}
			return
		}
		if targetAttr, ok := pythonSelfAttributeName(left, source); ok {
			if inferred := pythonInferredAssignmentType(node, source, locals); inferred != "" {
				if methodBindings == nil {
					methodBindings = make(map[string][]pythonLineTypeBinding)
				}
				methodBindings[targetAttr] = append(methodBindings[targetAttr], pythonLineTypeBinding{
					line:     nodeLine(node),
					typeName: inferred,
				})
				lastByAttr[targetAttr] = inferred
			}
		}
	})

	if len(methodBindings) > 0 {
		info.methodSelfAttrs[methodKey] = methodBindings
	}
	for attrName, inferred := range lastByAttr {
		if isInit {
			if _, exists := info.initAttrTypes[attrName]; !exists {
				info.initAttrTypes[attrName] = inferred
			}
			continue
		}
		// Keep at most two distinct non-init methods per attribute so
		// inferSelfAttributeType can skip the enclosing method in O(1).
		if len(info.otherAttrTypes[attrName]) < 2 {
			info.otherAttrTypes[attrName] = append(info.otherAttrTypes[attrName], pythonMethodAttrType{
				methodKey: methodKey,
				typeName:  inferred,
			})
		}
	}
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
	var found *tree_sitter.Node
	pythonWalkDirectChildren(node, func(child *tree_sitter.Node) {
		if found == nil && child.Kind() == "function_definition" {
			found = child
		}
	})
	return found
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
