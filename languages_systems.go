// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"os"
	"path/filepath"
	"slices"

	cparser "github.com/eshu-hq/eshu-parser/c"
	cppparser "github.com/eshu-hq/eshu-parser/cpp"
	csharpparser "github.com/eshu-hq/eshu-parser/csharp"
	dartparser "github.com/eshu-hq/eshu-parser/dart"
	golangparser "github.com/eshu-hq/eshu-parser/golang"
	rustparser "github.com/eshu-hq/eshu-parser/rust"
	"github.com/eshu-hq/eshu-parser/shared"
	swiftparser "github.com/eshu-hq/eshu-parser/swift"
)

func (e *Engine) parseC(
	repoRoot string,
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	parser, err := e.runtime.Parser("c")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("c", parser)

	payload, err := cparser.Parse(path, isDependency, sharedOptions(options), parser)
	if err != nil {
		return nil, err
	}
	cparser.AnnotatePublicHeaderRoots(payload, repoRoot, path)
	return payload, nil
}

func (e *Engine) preScanC(path string) ([]string, error) {
	parser, err := e.runtime.Parser("c")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("c", parser)

	names, err := cparser.PreScan(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

func (e *Engine) parseCPP(
	repoRoot string,
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	parser, err := e.runtime.Parser("cpp")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("cpp", parser)

	payload, err := cppparser.Parse(path, isDependency, sharedOptions(options), parser)
	if err != nil {
		return nil, err
	}
	cppparser.AnnotatePublicHeaderRoots(payload, repoRoot, path)
	return payload, nil
}

func (e *Engine) preScanCPP(path string) ([]string, error) {
	parser, err := e.runtime.Parser("cpp")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("cpp", parser)

	names, err := cppparser.PreScan(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

func (e *Engine) parseCSharp(
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	parser, err := e.runtime.Parser("c_sharp")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("c_sharp", parser)

	return csharpparser.Parse(path, isDependency, sharedOptions(options), parser)
}

func (e *Engine) preScanCSharp(path string) ([]string, error) {
	parser, err := e.runtime.Parser("c_sharp")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("c_sharp", parser)

	names, err := csharpparser.PreScan(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

func (e *Engine) parseDart(path string, isDependency bool, options Options) (map[string]any, error) {
	parser, err := e.runtime.Parser("dart")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("dart", parser)

	return dartparser.ParseWithParser(path, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
	}, parser)
}

func (e *Engine) preScanDart(path string) ([]string, error) {
	parser, err := e.runtime.Parser("dart")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("dart", parser)

	return dartparser.PreScanWithParser(path, parser)
}

func (e *Engine) parseGo(
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	parser, err := e.runtime.Parser("go")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("go", parser)

	return golangparser.Parse(parser, path, isDependency, sharedOptions(options))
}

func (e *Engine) preScanGo(path string) ([]string, error) {
	parser, err := e.runtime.Parser("go")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("go", parser)

	return golangparser.PreScan(parser, path)
}

func (e *Engine) parseRust(
	repoRoot string,
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	if rustparser.IsCargoDependencyFile(path) {
		return rustparser.ParseCargoDependencyFile(repoRoot, path, isDependency)
	}

	parser, err := e.runtime.Parser("rust")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("rust", parser)

	payload, err := rustparser.Parse(path, isDependency, sharedOptions(options), parser)
	if err != nil {
		return nil, err
	}
	enrichRustModuleResolution(payload, repoRoot, path)
	return payload, nil
}

func (e *Engine) preScanRust(path string) ([]string, error) {
	parser, err := e.runtime.Parser("rust")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("rust", parser)

	names, err := rustparser.PreScan(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

// enrichRustModuleResolution annotates direct Rust module rows with bounded
// filesystem evidence when ParsePath has a repo root and current file path.
func enrichRustModuleResolution(payload map[string]any, repoRoot string, currentFile string) {
	modules, ok := payload["modules"].([]map[string]any)
	if !ok {
		return
	}
	for _, module := range modules {
		resolution := rustparser.ResolveModuleRowFileCandidates(currentFile, module)
		if len(resolution.Blockers) > 0 {
			module["module_resolution_status"] = "blocked"
			continue
		}
		if len(resolution.CandidatePaths) == 0 {
			continue
		}
		boundedPaths := rustRepoBoundedPaths(repoRoot, resolution.CandidatePaths)
		module["resolved_path_candidates"] = rustRepoRelativePaths(repoRoot, boundedPaths)
		resolvedPath := rustFirstExistingPath(boundedPaths)
		if resolvedPath == "" {
			module["module_resolution_status"] = "unresolved"
			continue
		}
		if rel := rustRepoRelativePath(repoRoot, resolvedPath); rel != "" {
			module["resolved_path"] = rel
		}
		module["module_resolution_status"] = "resolved"
	}
}

// rustRepoBoundedPaths keeps only candidates under the repo root.
func rustRepoBoundedPaths(repoRoot string, paths []string) []string {
	values := make([]string, 0, len(paths))
	for _, path := range paths {
		if rel := rustRepoRelativePath(repoRoot, path); rel != "" {
			values = append(values, path)
		}
	}
	return values
}

// rustFirstExistingPath returns the first candidate present on disk.
func rustFirstExistingPath(paths []string) string {
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

// rustRepoRelativePaths converts module candidates to repo-relative slash paths.
func rustRepoRelativePaths(repoRoot string, paths []string) []string {
	values := make([]string, 0, len(paths))
	for _, path := range paths {
		if rel := rustRepoRelativePath(repoRoot, path); rel != "" {
			values = append(values, rel)
		}
	}
	return values
}

// rustRepoRelativePath returns a slash path only when path stays under repoRoot.
func rustRepoRelativePath(repoRoot string, path string) string {
	rel, err := filepath.Rel(repoRoot, path)
	if err != nil || rel == "." || rel == "" || rel == ".." || filepath.IsAbs(rel) {
		return ""
	}
	if len(rel) >= 3 && rel[:3] == "../" {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (e *Engine) parseSwift(path string, isDependency bool, options Options) (map[string]any, error) {
	parser, err := e.runtime.Parser("swift")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("swift", parser)

	return swiftparser.Parse(path, isDependency, sharedOptions(options), parser)
}

func (e *Engine) preScanSwift(path string) ([]string, error) {
	parser, err := e.runtime.Parser("swift")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("swift", parser)

	names, err := swiftparser.PreScan(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}
