// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package configmgmt

import (
	"regexp"
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
)

var (
	chefCookbookDeclPattern = regexp.MustCompile(`^\s*cookbook\s+['"]([^'"]+)['"](.*)$`)
	chefTopDirective        = regexp.MustCompile(`^\s*(?:cookbook|source|metadata|group|end|solver)\b`)
	chefVersionArg          = regexp.MustCompile(`^\s*,\s*['"]([^'"]+)['"]`)
	chefOptionGit           = regexp.MustCompile(`(?:^|[,\s])(?::git\s*=>|\bgit\s*:)\s*['"]([^'"]+)['"]`)
	chefOptionGitHub        = regexp.MustCompile(`(?:^|[,\s])(?::github\s*=>|\bgithub\s*:)\s*['"]([^'"]+)['"]`)
	chefOptionPath          = regexp.MustCompile(`(?:^|[,\s])(?::path\s*=>|\bpath\s*:)\s*['"]([^'"]+)['"]`)
	chefOptionRel           = regexp.MustCompile(`(?:^|[,\s])(?::rel\s*=>|\brel\s*:)\s*['"]([^'"]+)['"]`)
	chefOptionTag           = regexp.MustCompile(`(?:^|[,\s])(?::tag\s*=>|\btag\s*:)\s*['"]([^'"]+)['"]`)
	chefOptionBranch        = regexp.MustCompile(`(?:^|[,\s])(?::branch\s*=>|\bbranch\s*:)\s*['"]([^'"]+)['"]`)
	chefOptionRef           = regexp.MustCompile(`(?:^|[,\s])(?::ref\s*=>|\bref\s*:)\s*['"]([^'"]+)['"]`)
)

// ParseBerksfile extracts structured chef_cookbooks rows from one Berksfile.
func ParseBerksfile(path string, isDependency bool, options shared.Options) (map[string]any, error) {
	source, err := shared.ReadSource(path)
	if err != nil {
		return nil, err
	}

	payload := shared.BasePayload(path, "berksfile", isDependency)
	cookbooks := ExtractChefCookbooks(string(source), path)
	payload["chef_cookbooks"] = cookbooks
	if options.IndexSource {
		payload["source"] = string(source)
	}
	return payload, nil
}

// ExtractChefCookbooks parses Berksfile source text into deterministic
// chef_cookbooks rows.
func ExtractChefCookbooks(source string, path string) []map[string]any {
	lines := strings.Split(source, "\n")
	type decl struct {
		name  string
		line  int
		lines []string
	}

	decls := make([]decl, 0)
	var current *decl
	flush := func() {
		if current != nil {
			decls = append(decls, *current)
			current = nil
		}
	}

	for index, rawLine := range lines {
		cleaned := stripRubyComment(rawLine)
		trimmed := strings.TrimSpace(cleaned)
		if trimmed == "" {
			if current != nil && !hasTrailingContinuation(current.lines) {
				flush()
			}
			continue
		}
		if match := chefCookbookDeclPattern.FindStringSubmatch(cleaned); match != nil {
			flush()
			name := strings.TrimSpace(match[1])
			if name == "" {
				continue
			}
			current = &decl{
				name:  name,
				line:  index + 1,
				lines: []string{match[2]},
			}
			continue
		}
		if chefTopDirective.MatchString(cleaned) {
			flush()
			continue
		}
		if current != nil {
			if hasTrailingContinuation(current.lines) || isOptionContinuationLine(trimmed) {
				current.lines = append(current.lines, trimmed)
			} else {
				flush()
			}
		}
	}
	flush()

	rows := make([]map[string]any, 0, len(decls))
	for _, d := range decls {
		rest := strings.Join(d.lines, " ")
		gitSource := firstRegexGroup(chefOptionGit, rest)
		githubSlug := firstRegexGroup(chefOptionGitHub, rest)
		localPath := firstRegexGroup(chefOptionPath, rest)
		version := ""
		if len(d.lines) > 0 {
			version = firstRegexGroup(chefVersionArg, d.lines[0])
		}
		sourceKind := "supermarket"
		switch {
		case gitSource != "":
			sourceKind = "git"
		case githubSlug != "":
			sourceKind = "github"
		case localPath != "":
			sourceKind = "path"
		}
		row := map[string]any{
			"name":        d.name,
			"line_number": d.line,
			"source_kind": sourceKind,
			"git_source":  gitSource,
			"path":        path,
			"lang":        "berksfile",
		}
		if githubSlug != "" {
			row["github"] = githubSlug
		}
		if localPath != "" {
			row["local_path"] = localPath
		}
		if rel := firstRegexGroup(chefOptionRel, rest); rel != "" {
			row["rel"] = rel
		}
		if version != "" {
			row["version"] = version
		}
		if tag := firstRegexGroup(chefOptionTag, rest); tag != "" {
			row["tag"] = tag
		}
		if branch := firstRegexGroup(chefOptionBranch, rest); branch != "" {
			row["branch"] = branch
		}
		if ref := firstRegexGroup(chefOptionRef, rest); ref != "" {
			row["ref"] = ref
		}
		rows = append(rows, row)
	}

	sortConfigMgmtRows(rows)
	return rows
}
