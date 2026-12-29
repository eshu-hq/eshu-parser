// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import "log/slog"

// GoImportedInterfaceParamMethods maps lower-case function names to the
// imported interface methods required by each parameter index.
type GoImportedInterfaceParamMethods map[string]map[int][]string

// GoDirectMethodCallRoots maps qualified lower-case Go method declarations to
// root kinds observed from imported-package selector calls.
type GoDirectMethodCallRoots map[string][]string

// GoPackageSemanticRoots maps absolute Go package directories to package-level
// semantic contracts discovered before per-file parsing.
type GoPackageSemanticRoots map[string]GoPackageSemanticRootOptions

// GoPackageSemanticRootOptions carries Go reachability facts that require a
// repository or package pre-scan before parsing individual files.
type GoPackageSemanticRootOptions struct {
	ImportedInterfaceParamMethods GoImportedInterfaceParamMethods
	DirectMethodCallRoots         GoDirectMethodCallRoots
	ImportPath                    string
}

// Options configures one parser execution.
type Options struct {
	IndexSource                     bool
	VariableScope                   string
	GoImportedInterfaceParamMethods GoImportedInterfaceParamMethods
	GoDirectMethodCallRoots         GoDirectMethodCallRoots
	GoPackageImportPath             string
	// RepositoryID is the stable, generation-independent repository identity used
	// by value-flow FunctionIDs when EmitDataflow is enabled. It must not contain
	// commit SHAs, local checkout paths, hostnames, IPs, or credentials.
	RepositoryID string
	// EmitDataflow opts the parser into emitting per-function control-flow and
	// reaching-definition facts (the "dataflow_functions" bucket), intraprocedural
	// taint findings ("taint_findings"), interprocedural findings
	// ("interproc_findings"), and durable summary effects ("dataflow_summaries")
	// for languages that support each value-flow bucket. It is off by default;
	// when off the parser payload is byte-identical to before this feature,
	// mirroring GitNexus's byte-identical-when-off --pdg gate.
	EmitDataflow bool
	// Logger receives structured diagnostic events for this parse call. When
	// nil, Engine.ParsePath falls back to the Engine's configured logger (set
	// via Engine.WithLogger) and otherwise discards events via
	// slog.DiscardHandler without writing to slog.Default().
	Logger *slog.Logger
}
