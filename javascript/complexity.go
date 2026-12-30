// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package javascript

import (
	"github.com/eshu-hq/eshu-parser/shared"
	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// jsComplexitySet declares the JavaScript, JSX, TypeScript, and TSX tree-sitter
// node kinds and short-circuit boolean operator tokens that count as McCabe
// decision points.
//
// In the JavaScript and TypeScript grammars, `else if` nests an `if_statement`
// inside `else_clause` (plain `else` has no `if_statement`), `for_in_statement`
// covers `for..in`, `for..of`, and `for await..of`, `switch_default` is a
// distinct node kind from `switch_case` (so the implicit-else `default:` arm is
// excluded without a default-case override), and TypeScript's type-level
// `conditional_type` is distinct from runtime `ternary_expression`. Nested
// function, method, and class definitions stop the walk so inner branches do
// not inflate the enclosing function's complexity.
var jsComplexitySet = shared.NewBranchNodeSet(
	[]string{
		"if_statement",
		"for_statement",
		"for_in_statement",
		"while_statement",
		"do_statement",
		"switch_case",
		"catch_clause",
		"ternary_expression",
	},
	[]string{
		"function_declaration",
		"generator_function_declaration",
		"function_expression",
		"generator_function",
		"arrow_function",
		"method_definition",
		"class_declaration",
		"abstract_class_declaration",
		"class",
	},
	[]string{"binary_expression"},
	[]string{"&&", "||", "??"},
	nil,
)

// cyclomaticComplexity returns the McCabe cyclomatic complexity for the
// JavaScript-family function, method, or arrow-function subtree rooted at node.
func cyclomaticComplexity(node *tree_sitter.Node, source []byte) int {
	return shared.CyclomaticComplexity(node, source, jsComplexitySet)
}
