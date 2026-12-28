// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package sql

import (
	"strings"
	"unicode"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// sqlStatementKinds maps the tree-sitter grammar node kinds that introduce a
// top-level SQL statement the extractor understands. The DerekStride SQL
// grammar wraps each statement in a `statement` node whose first named child is
// one of these construct nodes.
var sqlStatementKinds = map[string]struct{}{
	"create_table":             {},
	"create_view":              {},
	"create_materialized_view": {},
	"create_function":          {},
	"create_index":             {},
	"create_trigger":           {},
	"alter_table":              {},
}

// namedChildren returns the named children of a node in source order. Anonymous
// tokens (keywords, punctuation) are skipped so callers reason about structural
// nodes only.
func namedChildren(node *tree_sitter.Node) []*tree_sitter.Node {
	count := node.NamedChildCount()
	children := make([]*tree_sitter.Node, 0, count)
	for index := uint(0); index < count; index++ {
		children = append(children, node.NamedChild(index))
	}
	return children
}

// firstChildByKind returns the first named descendant of node whose grammar
// name matches kind, preferring direct children before recursing. Returns nil
// when no match exists.
func firstChildByKind(node *tree_sitter.Node, kind string) *tree_sitter.Node {
	for _, child := range namedChildren(node) {
		if child.GrammarName() == kind {
			return child
		}
	}
	for _, child := range namedChildren(node) {
		if found := firstChildByKind(child, kind); found != nil {
			return found
		}
	}
	return nil
}

// nodeText returns the source slice covered by node.
func nodeText(node *tree_sitter.Node, source []byte) string {
	if node == nil {
		return ""
	}
	return string(source[node.StartByte():node.EndByte()])
}

// objectReferenceName normalizes an `object_reference` node into a dotted,
// dialect-quote-stripped name. When node is not an object_reference the first
// descendant object_reference is used. Because go-sitter-forest/sql's
// object_reference production only accepts 1- or 2-part names, 3-part
// DB.SCHEMA.OBJECT references (and hyphenated/bracketed/single-backtick
// variants) are expanded across contiguous dot-separated SQL identifier
// segments in source.
func objectReferenceName(node *tree_sitter.Node, source []byte) string {
	name, _ := objectReferenceNameAndStart(node, source)
	return name
}

// objectReferenceNameAndStart returns the normalized dotted object name and the
// starting byte offset of its full expanded span in source.
func objectReferenceNameAndStart(node *tree_sitter.Node, source []byte) (string, int) {
	ref := node
	if node != nil && node.GrammarName() != "object_reference" {
		ref = firstChildByKind(node, "object_reference")
	}
	if ref == nil {
		return "", 0
	}
	parts := make([]string, 0, 3)
	for _, child := range namedChildren(ref) {
		if child.GrammarName() == "identifier" {
			if cleaned := normalizeSQLName(nodeText(child, source)); cleaned != "" {
				parts = append(parts, cleaned)
			}
		}
	}
	if len(parts) == 0 {
		if cleaned := normalizeSQLName(nodeText(ref, source)); cleaned != "" {
			parts = append(parts, cleaned)
		}
	}
	start := int(ref.StartByte())
	end := int(ref.EndByte())
	if parent := ref.Parent(); parent != nil && parent.GrammarName() == "_qualified_field" {
		return strings.Join(parts, "."), start
	}
	return expandDottedIdentifier(source, start, end, parts)
}

// expandDottedIdentifierNode normalizes an identifier node (such as an index
// name in create_index) and expands any contiguous dot-separated qualifier
// segments split out by tree-sitter error recovery.
func expandDottedIdentifierNode(node *tree_sitter.Node, source []byte) (string, int) {
	if node == nil {
		return "", 0
	}
	var parts []string
	if cleaned := normalizeSQLName(nodeText(node, source)); cleaned != "" {
		parts = []string{cleaned}
	}
	return expandDottedIdentifier(source, int(node.StartByte()), int(node.EndByte()), parts)
}

// expandDottedIdentifier expands a parsed SQL identifier span [start:end] in
// source both backward and forward across contiguous dot-separated SQL
// identifier segments. It stops at any non-dot token (aliases, column lists,
// clauses, operators, semicolons, wildcards like `.*`) so trailing tokens are
// never swallowed.
func expandDottedIdentifier(source []byte, start, end int, baseParts []string) (string, int) {
	if start < 0 || end < start || end > len(source) {
		return strings.Join(baseParts, "."), start
	}
	src := string(source)

	// BigQuery single-backtick qualified names (e.g. `proj-1.dataset_1.table`)
	// parse with the trailing backtick immediately after ref and the leading
	// `proj-1. segment in a preceding ERROR node.
	if end < len(src) && src[end] == '`' && (start == end || src[start] != '`') {
		if name, openPos, ok := expandEnclosingBacktickName(src, start, end); ok {
			return name, openPos
		}
	}

	// Bracket-quoted identifiers ([MyDB].[dbo].[Orders]) split the outer `[`
	// and `]` into adjacent ERROR nodes around object_reference / identifier.
	spanStart, spanEnd := start, end
	if spanStart > 0 && src[spanStart-1] == '[' {
		spanStart--
	}
	if spanEnd < len(src) && src[spanEnd] == ']' {
		spanEnd++
	}

	var prefixRev []string
	for {
		pos := skipSQLSpaceAndCommentsBackward(src, spanStart)
		if pos <= 0 || src[pos-1] != '.' {
			break
		}
		segEnd := skipSQLSpaceAndCommentsBackward(src, pos-1)
		part, segStart, ok := scanSQLIdentifierBackward(src, segEnd)
		if !ok {
			break
		}
		cleaned := normalizeSQLName(part)
		if cleaned == "" {
			break
		}
		prefixRev = append(prefixRev, cleaned)
		spanStart = segStart
	}

	var suffix []string
	for {
		pos := skipDropTargetSpaceAndComments(src, spanEnd)
		if pos >= len(src) || src[pos] != '.' {
			break
		}
		segStart := skipDropTargetSpaceAndComments(src, pos+1)
		part, segEnd, ok := scanDropTargetIdentifier(src, segStart)
		if !ok {
			break
		}
		cleaned := normalizeSQLName(part)
		if cleaned == "" {
			break
		}
		suffix = append(suffix, cleaned)
		spanEnd = segEnd
	}

	if len(prefixRev) == 0 && len(suffix) == 0 {
		return strings.Join(baseParts, "."), spanStart
	}

	combined := make([]string, 0, len(prefixRev)+len(baseParts)+len(suffix))
	for i := len(prefixRev) - 1; i >= 0; i-- {
		combined = append(combined, prefixRev[i])
	}
	combined = append(combined, baseParts...)
	combined = append(combined, suffix...)
	return strings.Join(combined, "."), spanStart
}

// expandEnclosingBacktickName recovers a single-backtick qualified identifier
// such as `proj-1.dataset_1.my_view` when tree-sitter parsed only the trailing
// segments inside the backticks and left the opening backtick and prefix in a
// preceding ERROR node.
func expandEnclosingBacktickName(src string, start, end int) (string, int, bool) {
	openPos := -1
	for pos := start - 1; pos >= 0; pos-- {
		ch := src[pos]
		if ch == '`' {
			openPos = pos
			break
		}
		if ch == '\n' || ch == '\r' || ch == ';' || ch == ',' || ch == '(' || ch == ')' || ch == '"' || ch == '\'' || ch == ' ' || ch == '\t' {
			return "", 0, false
		}
	}
	if openPos < 0 {
		return "", 0, false
	}
	if openPos+1 < start && src[start-1] != '.' {
		return "", 0, false
	}
	name := normalizeSQLName(src[openPos+1 : end])
	if name == "" {
		return "", 0, false
	}
	return name, openPos, true
}

// scanSQLIdentifierBackward scans one SQL identifier ending at end (exclusive)
// and returns the raw token, its start offset, and whether a valid identifier
// was matched. Supports unquoted, double-quoted, backtick-quoted, and
// bracket-quoted identifiers.
func scanSQLIdentifierBackward(source string, end int) (string, int, bool) {
	if end <= 0 || end > len(source) {
		return "", 0, false
	}
	last := source[end-1]
	switch last {
	case '"', '`':
		for pos := end - 2; pos >= 0; pos-- {
			if source[pos] != last {
				continue
			}
			if pos > 0 && source[pos-1] == last {
				pos--
				continue
			}
			return source[pos:end], pos, true
		}
		return "", 0, false
	case ']':
		for pos := end - 2; pos >= 0; pos-- {
			if source[pos] == ']' && pos > 0 && source[pos-1] == ']' {
				pos--
				continue
			}
			if source[pos] == '[' {
				return source[pos:end], pos, true
			}
		}
		return "", 0, false
	}
	if !isDropTargetIdentifierPart(last) {
		return "", 0, false
	}
	pos := end - 1
	for pos > 0 && isDropTargetIdentifierPart(source[pos-1]) {
		pos--
	}
	if !isDropTargetIdentifierStart(source[pos]) {
		return "", 0, false
	}
	return source[pos:end], pos, true
}

// skipSQLSpaceAndCommentsBackward skips whitespace, block comments, and
// trailing line comments immediately preceding index.
func skipSQLSpaceAndCommentsBackward(source string, index int) int {
	for index > 0 {
		sawNewline := false
	wsLoop:
		for index > 0 {
			switch source[index-1] {
			case ' ', '\t':
				index--
			case '\n', '\r':
				index--
				sawNewline = true
			default:
				break wsLoop
			}
		}
		if sawNewline {
			if trimmed := stripTrailingLineComment(source, index); trimmed < index {
				index = trimmed
				continue
			}
		}
		if index >= 2 && source[index-2:index] == "*/" {
			open := strings.LastIndex(source[:index-2], "/*")
			if open >= 0 {
				index = open
				continue
			}
		}
		return index
	}
	return index
}

// stripTrailingLineComment returns the start offset of a `--` line comment
// ending at index on the current line, or index when no unquoted `--` comment
// exists on that line.
func stripTrailingLineComment(source string, index int) int {
	lineStart := index
	for lineStart > 0 && source[lineStart-1] != '\n' && source[lineStart-1] != '\r' {
		lineStart--
	}
	pos := lineStart
	for pos < index {
		switch {
		case source[pos] == '\'' || source[pos] == '"' || source[pos] == '`':
			pos += skipQuoted(source[pos:index], source[pos])
		case source[pos] == '[':
			closePos := strings.IndexByte(source[pos+1:index], ']')
			if closePos < 0 {
				return index
			}
			pos += closePos + 2
		case strings.HasPrefix(source[pos:index], "/*"):
			end := strings.Index(source[pos+2:index], "*/")
			if end < 0 {
				return index
			}
			pos += end + 4
		case strings.HasPrefix(source[pos:index], "--"):
			return pos
		default:
			pos++
		}
	}
	return index
}

// childObjectReferences returns the direct object_reference children of node in
// source order. Trigger extraction relies on the header reference ordering
// (trigger, table, function).
func childObjectReferences(node *tree_sitter.Node) []*tree_sitter.Node {
	refs := make([]*tree_sitter.Node, 0, 3)
	for _, child := range namedChildren(node) {
		if child.GrammarName() == "object_reference" {
			refs = append(refs, child)
		}
	}
	return refs
}

// sqlDollarQuoteTagAt returns the dollar-quote tag that begins at the start of
// source ("$$" or "$tag$"), or "" when source does not open a dollar-quoted
// string. Used by the statement segmenter to skip routine bodies.
func sqlDollarQuoteTagAt(source string) string {
	if !strings.HasPrefix(source, "$") {
		return ""
	}
	closing := strings.IndexByte(source[1:], '$')
	if closing < 0 {
		return ""
	}
	tag := source[:closing+2]
	if tag == "$$" {
		return tag
	}
	inner := tag[1 : len(tag)-1]
	for index, r := range inner {
		switch {
		case index == 0 && (unicode.IsLetter(r) || r == '_'):
		case index > 0 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$'):
		default:
			return ""
		}
	}
	return tag
}
