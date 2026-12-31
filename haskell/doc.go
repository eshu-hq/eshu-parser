// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package haskell parses Haskell source evidence for the parent parser engine.
//
// Parse reads one Haskell source file and emits the parser payload buckets for
// modules, imports, data/newtype/type and class declarations, functions,
// where-block variables, and bounded function-call evidence. Every source symbol
// is extracted from the tree-sitter AST: module headers, export lists, imports
// with aliases, type-level declarations, typeclass and instance methods,
// top-level binds, and type signatures are keyed by parse-tree node spans rather
// than a line-by-line regex scan. Where-block local bindings stay in the
// variables bucket rather than becoming top-level functions. Parse annotates
// explicit module exports, main functions, typeclass methods, and instance
// methods with dead-code root metadata.
//
// Function-call rows remain bounded lexical evidence read from the right-hand
// side of each binding, the documented permanent exception this package keeps:
// they report observed call tokens, not compiler-resolved Haskell name binding.
//
// ParseWithParser and PreScanWithParser let the parent engine reuse a
// caller-owned runtime parser without importing parser dispatcher internals.
// PreScan returns declaration names from the same payload path.
//
// Performance and parity: AST extraction walks the tree-sitter parse tree once
// per file instead of scanning lines with regexps, so work scales with AST node
// count rather than line count times pattern count. The package stays
// single-threaded under the caller-owned parser and is verified by the package
// unit and characterization tests (`go test ./haskell -count=1`).
//
// Telemetry: this package emits no metrics, spans, logs, or status fields.
// Parse timing remains owned by the caller.
package haskell
