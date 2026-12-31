// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package kotlin owns Kotlin parser extraction for the parent parser engine.
//
// Parse reads one Kotlin source file and returns the payload buckets consumed by
// collector and projector code: declarations, imports, variables, function
// calls, inferred receiver metadata, and parser-backed dead-code root metadata
// for bounded Kotlin entrypoint and framework callbacks. PreScan uses the same
// extraction path so import-map discovery sees the same function, class, and
// interface names as normal parsing.
//
// Extraction walks the tree-sitter Kotlin AST end to end. Declarations,
// imports, variables, qualified and bare (receiver-less) calls, receiver/type
// inference, smart-cast flow, scope functions, cast receivers, and
// package-bounded sibling return-type lookups are all derived from node kinds,
// ranges, and child relationships. Imported bare calls emit a call edge because
// Kotlin imports do not distinguish a function from a type; only file-local type
// declarations are treated as constructor targets. The parser holds no regular
// expressions and performs no line-scan symbol extraction; lexical scope is the
// AST nesting itself, so nested classes, companion objects, lambdas, and guarded
// blocks resolve receivers without brace-depth bookkeeping.
//
// Compatibility: payload map[string]any keys and value shapes stay stable
// across the tree-sitter AST extraction path, verified by package unit tests
// and the `goldenaudit` suite. The AST walk performs one bounded tree traversal
// per file plus the bounded sibling-file parse for return types.
//
// Telemetry: this package emits no metric, span, log, status field, or runtime
// knob of its own. Parse timing remains owned by the caller.
package kotlin
