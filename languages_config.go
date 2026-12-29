// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/eshu-hq/eshu-parser/dbtsql"
	dockerfileparser "github.com/eshu-hq/eshu-parser/dockerfile"
	gomodparser "github.com/eshu-hq/eshu-parser/gomod"
	hclparser "github.com/eshu-hq/eshu-parser/hcl"
	jsonparser "github.com/eshu-hq/eshu-parser/json"
	nodelockfile "github.com/eshu-hq/eshu-parser/nodelockfile"
	"github.com/eshu-hq/eshu-parser/npmrc"
	nugetparser "github.com/eshu-hq/eshu-parser/nuget"
	"github.com/eshu-hq/eshu-parser/phpconfig"
	"github.com/eshu-hq/eshu-parser/pythondep"
	"github.com/eshu-hq/eshu-parser/shared"
	sqlparser "github.com/eshu-hq/eshu-parser/sql"
	yamlparser "github.com/eshu-hq/eshu-parser/yaml"
)

// parsePHPConfig emits only guarded structured rows from metadata-only files.
func parsePHPConfig(path string, isDependency bool) (map[string]any, error) {
	source, err := shared.ReadSource(path)
	if err != nil {
		return nil, err
	}
	parsed := phpconfig.Parse(path, source)
	payload := shared.BasePayload(path, "php_config", isDependency)
	rows := make([]map[string]any, 0, len(parsed.Directives)+len(parsed.Modes))
	for _, directive := range parsed.Directives {
		rows = append(rows, map[string]any{
			"name":                  "php_directive:" + directive.Name,
			"value":                 directive.Value,
			"section":               directive.Section,
			"line_number":           directive.Line,
			"config_kind":           "php_directive",
			"source_cache_withheld": true,
		})
	}
	for _, mode := range parsed.Modes {
		rows = append(rows, map[string]any{
			"name":                  "php_server_mode:" + mode.Mode,
			"value":                 mode.Mode,
			"server_mode":           mode.Mode,
			"line_number":           mode.Line,
			"config_kind":           "php_server_mode",
			"source_cache_withheld": true,
		})
	}
	payload["variables"] = rows
	payload["php_config_dropped"] = parsed.Dropped
	payload["php_config_unparsed"] = parsed.Unparsed
	payload["php_config_skips"] = parsed.Skipped
	return payload, nil
}

func (e *Engine) parseDockerfile(
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	source, err := shared.ReadSource(path)
	if err != nil {
		return nil, err
	}

	payload := shared.BasePayload(path, "dockerfile", isDependency)
	for key, value := range buildDockerfilePayload(string(source)) {
		payload[key] = value
	}
	payload["variables"] = phpDockerfileModeRows(payload)
	if options.IndexSource {
		payload["source"] = string(source)
	}
	return payload, nil
}

// ExtractDockerfileRuntimeMetadata returns the parser-backed Dockerfile payload
// without repository-specific metadata so read-side query code can surface the
// same stage/runtime signals the parser already proves during ingestion.
func ExtractDockerfileRuntimeMetadata(sourceText string) map[string]any {
	return buildDockerfilePayload(sourceText)
}

func buildDockerfilePayload(sourceText string) map[string]any {
	return dockerfileparser.RuntimeMetadata(sourceText).Map()
}

// parseGoModule dispatches go.mod, go.sum, and go.work parsing through the gomod
// sub-package. The wrapper exists so the parent engine keeps the same
// per-language entrypoint shape used by every other parser and so the gomod
// package can stay free of parent-engine imports.
func (e *Engine) parseGoModule(
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	return gomodparser.Parse(path, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
	})
}

func (e *Engine) parseHCL(
	repoRoot string,
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	return hclparser.Parse(path, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
		RepoRoot:      repoRoot,
		Logger:        e.effectiveLogger(options),
	})
}

func (e *Engine) parseJSON(
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	return jsonparser.Parse(path, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
	}, jsonparser.Config{
		LineageExtractor: jsonLineageExtractor,
	})
}

func jsonLineageExtractor(
	compiledSQL string,
	modelName string,
	relationColumnNames map[string][]string,
) jsonparser.CompiledModelLineage {
	lineage := dbtsql.ExtractCompiledModelLineage(compiledSQL, modelName, relationColumnNames)
	columnLineage := make([]jsonparser.ColumnLineage, 0, len(lineage.ColumnLineage))
	for _, item := range lineage.ColumnLineage {
		columnLineage = append(columnLineage, jsonparser.ColumnLineage{
			OutputColumn:        item.OutputColumn,
			SourceColumns:       item.SourceColumns,
			TransformKind:       item.TransformKind,
			TransformExpression: item.TransformExpression,
		})
	}
	return jsonparser.CompiledModelLineage{
		ColumnLineage:        columnLineage,
		UnresolvedReferences: lineage.UnresolvedReferences,
		ProjectionCount:      lineage.ProjectionCount,
	}
}

// parseNodeLockfile dispatches yarn.lock and pnpm-lock.yaml files to the
// nodelockfile adapter so the parent engine never imports lockfile-specific
// helpers.
func (e *Engine) parseNodeLockfile(
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	return nodelockfile.Parse(path, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
	})
}

// parseNpmrc adapts the npmrc package into the engine contract. It lives with
// the other npm-ecosystem adapter. The package emits credential-free
// registry-URL rows only and ignores IndexSource, so the engine never echoes
// an .npmrc body into parser output.
func parseNpmrc(path string, isDependency bool, options Options) (map[string]any, error) {
	return npmrc.Parse(path, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
	})
}

// parseNuGetProject adapts the nuget package's MSBuild project-file parser
// into the engine dispatch contract. It stays a plain function rather than an
// *Engine method because .csproj parsing needs no engine state; the wrapper
// exists so the nuget package can keep the parent parser package out of its
// import graph.
func parseNuGetProject(path string, isDependency bool, options Options) (map[string]any, error) {
	return nugetparser.Parse(path, isDependency, sharedOptions(options))
}

// parsePythonRequirements adapts the pythondep package's pip-requirements
// parser into the engine contract. The is_dependency flag is preserved so
// downstream pipelines can distinguish primary repo evidence from vendored
// dependency tree files.
func parsePythonRequirements(path string, isDependency bool) (map[string]any, error) {
	payload, err := pythondep.ParseRequirements(path)
	if err != nil {
		return nil, err
	}
	payload["is_dependency"] = isDependency
	return payload, nil
}

// parsePythonTOML dispatches one Python TOML manifest (pyproject.toml,
// Pipfile, poetry.lock, or uv.lock) to the right pythondep entrypoint based on its
// filename. The registry only routes these four exact names to the
// `python_toml` language, so an unknown filename here means the registry has
// drifted from the dispatch table and the engine surfaces an error rather
// than silently emitting an empty payload.
func parsePythonTOML(path string, isDependency bool) (map[string]any, error) {
	name := strings.ToLower(filepath.Base(path))
	var payload map[string]any
	var err error
	switch name {
	case "pyproject.toml":
		payload, err = pythondep.ParsePyProject(path)
	case "pipfile":
		payload, err = pythondep.ParsePipfile(path)
	case "poetry.lock":
		payload, err = pythondep.ParsePoetryLock(path)
	case "uv.lock":
		payload, err = pythondep.ParseUVLock(path)
	default:
		return nil, fmt.Errorf("python_toml dispatch received unexpected filename %q; update the registry or this dispatcher to keep them in sync", name)
	}
	if err != nil {
		return nil, err
	}
	payload["is_dependency"] = isDependency
	return payload, nil
}

func (e *Engine) parseSQL(
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	parser, err := e.runtime.Parser("sql")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("sql", parser)

	return sqlparser.Parse(path, isDependency, sqlparser.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
		Logger:        e.effectiveLogger(options),
	}, parser)
}

func (e *Engine) parseYAML(
	repoRoot string,
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	return yamlparser.Parse(path, isDependency, yamlparser.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
		RepoRoot:      repoRoot,
	})
}
