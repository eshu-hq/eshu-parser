// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"slices"

	elixirparser "github.com/eshu-hq/eshu-parser/elixir"
	haskellparser "github.com/eshu-hq/eshu-parser/haskell"
	jsparser "github.com/eshu-hq/eshu-parser/javascript"
	perlparser "github.com/eshu-hq/eshu-parser/perl"
	phpparser "github.com/eshu-hq/eshu-parser/php"
	pythonparser "github.com/eshu-hq/eshu-parser/python"
	rubyparser "github.com/eshu-hq/eshu-parser/ruby"
	"github.com/eshu-hq/eshu-parser/shared"
)

func (e *Engine) parseElixir(path string, isDependency bool, options Options) (map[string]any, error) {
	parser, err := e.runtime.Parser("elixir")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("elixir", parser)

	return elixirparser.ParseWithParser(path, isDependency, sharedOptions(options), parser)
}

func (e *Engine) preScanElixir(path string) ([]string, error) {
	parser, err := e.runtime.Parser("elixir")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("elixir", parser)

	names, err := elixirparser.PreScanWithParser(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

func (e *Engine) parseJavaScriptLike(
	repoRoot string,
	path string,
	runtimeLanguage string,
	outputLanguage string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	return jsparser.Parse(e.runtime.Parser, e.runtime.PutParser, repoRoot, path, runtimeLanguage, outputLanguage, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
		RepositoryID:  options.RepositoryID,
		EmitDataflow:  options.EmitDataflow,
		Logger:        e.effectiveLogger(options),
	})
}

func (e *Engine) preScanJavaScriptLike(
	repoRoot string,
	path string,
	runtimeLanguage string,
	outputLanguage string,
) ([]string, error) {
	return jsparser.PreScanWithLogger(e.runtime.Parser, e.runtime.PutParser, repoRoot, path, runtimeLanguage, outputLanguage, e.Logger())
}

func (e *Engine) parsePerl(path string, isDependency bool, options Options) (map[string]any, error) {
	return perlparser.Parse(path, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
	})
}

func (e *Engine) preScanPerl(path string) ([]string, error) {
	return perlparser.PreScan(path)
}

func (e *Engine) parseHaskell(path string, isDependency bool, options Options) (map[string]any, error) {
	parser, err := e.runtime.Parser("haskell")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("haskell", parser)

	return haskellparser.ParseWithParser(path, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
	}, parser)
}

func (e *Engine) preScanHaskell(path string) ([]string, error) {
	parser, err := e.runtime.Parser("haskell")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("haskell", parser)

	return haskellparser.PreScanWithParser(path, parser)
}

func (e *Engine) parsePHP(repoRoot string, path string, isDependency bool, options Options) (map[string]any, error) {
	parser, err := e.runtime.Parser("php")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("php", parser)

	return phpparser.Parse(repoRoot, path, isDependency, sharedOptions(options), parser)
}

func (e *Engine) preScanPHP(path string) ([]string, error) {
	parser, err := e.runtime.Parser("php")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("php", parser)

	names, err := phpparser.PreScanWithLogger(path, parser, e.Logger())
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

func (e *Engine) parsePython(
	repoRoot string,
	path string,
	isDependency bool,
	options Options,
) (map[string]any, error) {
	parser, err := e.runtime.Parser("python")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("python", parser)

	return pythonparser.Parse(repoRoot, path, isDependency, sharedOptions(options), parser)
}

func (e *Engine) preScanPython(path string) ([]string, error) {
	parser, err := e.runtime.Parser("python")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("python", parser)

	names, err := pythonparser.PreScan(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

func (e *Engine) parseRuby(path string, isDependency bool, options Options) (map[string]any, error) {
	parser, err := e.runtime.Parser("ruby")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("ruby", parser)

	return rubyparser.ParseWithParser(path, isDependency, shared.Options{
		IndexSource:   options.IndexSource,
		VariableScope: options.VariableScope,
	}, parser)
}

func (e *Engine) preScanRuby(path string) ([]string, error) {
	parser, err := e.runtime.Parser("ruby")
	if err != nil {
		return nil, err
	}
	defer e.runtime.PutParser("ruby", parser)

	names, err := rubyparser.PreScanWithParser(path, parser)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}
