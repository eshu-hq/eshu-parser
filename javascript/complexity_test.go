// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package javascript

import (
	"testing"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_javascript "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
)

func TestCyclomaticComplexityMethodDefinitionSkipsComputedKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   int
	}{
		{
			name:   "computed_key_ternary_excluded",
			source: "class C { [cond ? 'a' : 'b']() { return 1; } }\n",
			want:   1,
		},
		{
			name:   "computed_key_excluded_parameter_default_counted",
			source: "class C { [cond ? 'a' : 'b'](x = flag ? 1 : 2) { return x; } }\n",
			want:   2,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parser := tree_sitter.NewParser()
			defer parser.Close()
			if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_javascript.Language())); err != nil {
				t.Fatalf("SetLanguage() error = %v", err)
			}

			src := []byte(tc.source)
			tree := parser.Parse(src, nil)
			if tree == nil {
				t.Fatal("Parse() returned nil tree")
			}
			defer tree.Close()

			var methodNode *tree_sitter.Node
			var findMethod func(*tree_sitter.Node)
			findMethod = func(n *tree_sitter.Node) {
				if n == nil || methodNode != nil {
					return
				}
				if n.Kind() == "method_definition" {
					nodeCopy := *n
					methodNode = &nodeCopy
					return
				}
				cursor := n.Walk()
				defer cursor.Close()
				for _, child := range n.Children(cursor) {
					child := child
					findMethod(&child)
				}
			}
			findMethod(tree.RootNode())
			if methodNode == nil {
				t.Fatal("failed to locate method_definition node")
			}

			if got := cyclomaticComplexity(methodNode, src); got != tc.want {
				t.Fatalf("cyclomaticComplexity() = %d, want %d", got, tc.want)
			}
		})
	}
}
