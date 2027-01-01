// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package configmgmt

import (
	"regexp"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
)

var (
	puppetModDeclPattern = regexp.MustCompile(`^\s*mod\s+['"]([^'"]+)['"](.*)$`)
	puppetTopDirective   = regexp.MustCompile(`^\s*(?:mod|forge|moduledir)\b`)
	puppetVersionArg     = regexp.MustCompile(`^\s*,\s*['"]([^'"]+)['"]`)
	puppetOptionGit      = regexp.MustCompile(`(?:^|[,\s])(?::git\s*=>|\bgit\s*:)\s*['"]([^'"]+)['"]`)
	puppetOptionRef      = regexp.MustCompile(`(?:^|[,\s])(?::ref\s*=>|\bref\s*:)\s*['"]([^'"]+)['"]`)
	puppetOptionTag      = regexp.MustCompile(`(?:^|[,\s])(?::tag\s*=>|\btag\s*:)\s*['"]([^'"]+)['"]`)
	puppetOptionBranch   = regexp.MustCompile(`(?:^|[,\s])(?::branch\s*=>|\bbranch\s*:)\s*['"]([^'"]+)['"]`)
	puppetOptionCommit   = regexp.MustCompile(`(?:^|[,\s])(?::commit\s*=>|\bcommit\s*:)\s*['"]([^'"]+)['"]`)
)

// ParsePuppetfile extracts structured puppet_modules rows from one Puppetfile.
func ParsePuppetfile(path string, isDependency bool, options shared.Options) (map[string]any, error) {
	source, err := shared.ReadSource(path)
	if err != nil {
		return nil, err
	}

	payload := shared.BasePayload(path, "puppetfile", isDependency)
	modules := ExtractPuppetModules(string(source), path)
	payload["puppet_modules"] = modules
	if options.IndexSource {
		payload["source"] = string(source)
	}
	return payload, nil
}

// ExtractPuppetModules parses Puppetfile source text into deterministic
// puppet_modules rows.
func ExtractPuppetModules(source string, path string) []map[string]any {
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
		if match := puppetModDeclPattern.FindStringSubmatch(cleaned); match != nil {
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
		if puppetTopDirective.MatchString(cleaned) {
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
		gitSource := firstRegexGroup(puppetOptionGit, rest)
		version := ""
		if len(d.lines) > 0 {
			version = firstRegexGroup(puppetVersionArg, d.lines[0])
		}
		sourceKind := "forge"
		if gitSource != "" {
			sourceKind = "git"
		}
		row := map[string]any{
			"name":        d.name,
			"line_number": d.line,
			"source_kind": sourceKind,
			"git_source":  gitSource,
			"path":        path,
			"lang":        "puppetfile",
		}
		if version != "" {
			row["version"] = version
		}
		if ref := firstRegexGroup(puppetOptionRef, rest); ref != "" {
			row["ref"] = ref
		}
		if tag := firstRegexGroup(puppetOptionTag, rest); tag != "" {
			row["tag"] = tag
		}
		if branch := firstRegexGroup(puppetOptionBranch, rest); branch != "" {
			row["branch"] = branch
		}
		if commit := firstRegexGroup(puppetOptionCommit, rest); commit != "" {
			row["commit"] = commit
		}
		rows = append(rows, row)
	}

	sortConfigMgmtRows(rows)
	return rows
}

// stripRubyComment removes a trailing `# ...` comment outside single- or
// double-quoted Ruby string literals so `#` inside URLs or fragments is kept.
func stripRubyComment(line string) string {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && (inSingle || inDouble) {
			escaped = true
			continue
		}
		switch ch {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble {
				return line[:i]
			}
		}
	}
	return line
}

func hasTrailingContinuation(parts []string) bool {
	if len(parts) == 0 {
		return false
	}
	last := strings.TrimSpace(parts[len(parts)-1])
	return strings.HasSuffix(last, ",") || strings.HasSuffix(last, "\\")
}

func isOptionContinuationLine(trimmed string) bool {
	if strings.HasPrefix(trimmed, ":") {
		return true
	}
	for _, prefix := range []string{
		"git:", "github:", "path:", "rel:", "ref:", "tag:", "branch:", "commit:",
	} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func firstRegexGroup(pattern *regexp.Regexp, input string) string {
	match := pattern.FindStringSubmatch(input)
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(match[1])
}

func sortConfigMgmtRows(rows []map[string]any) {
	sort.SliceStable(rows, func(i, j int) bool {
		li := shared.IntValue(rows[i]["line_number"])
		lj := shared.IntValue(rows[j]["line_number"])
		if li != lj {
			return li < lj
		}
		ni, _ := rows[i]["name"].(string)
		nj, _ := rows[j]["name"].(string)
		return ni < nj
	})
}
