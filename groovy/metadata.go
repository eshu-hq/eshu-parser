// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package groovy

import (
	"regexp"
	"strings"
)

var (
	groovyLibraryPattern      = regexp.MustCompile(`@Library\(['"]([^'"]+)['"]\)`)
	groovyLibraryListPattern  = regexp.MustCompile(`@Library\(\s*\[([^\]]+)\]\s*\)`)
	groovyQuotedStringPattern = regexp.MustCompile(`['"]([^'"]+)['"]`)
	groovyLibraryStepPattern  = regexp.MustCompile(`(?is)\blibrary\s*(?:\(\s*)?(?:identifier\s*:\s*)?['"]([^'"]+)['"]`)
	groovyPipelineCallPattern = regexp.MustCompile(`\b(pipeline[A-Za-z0-9_]*)\s*\(`)
	groovyShellCommandPattern = regexp.MustCompile(`\bsh\s+['"]([^'"]+)['"]`)
	groovyAnsiblePattern      = regexp.MustCompile(`ansible-playbook\s+([^\s]+)(?:.*?-i\s+([^\s]+))?`)
	groovyEntryPointPattern   = regexp.MustCompile(`entry_point\s*:\s*['"]([^'"]+)['"]`)
	groovyUseConfigdPattern   = regexp.MustCompile(`use_configd\s*:\s*(true|false)`)
	groovyPreDeployPattern    = regexp.MustCompile(`pre_deploy\s*:`)
	groovyGitHubURLPattern    = regexp.MustCompile(`(?i)((?:https?://|ssh://git@|git@)?github\.com[:/]([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)(?:\.git)?)`)
)

// Metadata is the Jenkins/Groovy delivery evidence extracted from source text.
type Metadata struct {
	SharedLibraries         []string
	SharedLibraryReferences []SharedLibraryReference
	GitHubRepositories      []GitHubRepoReference
	PipelineCalls           []string
	ShellCommands           []string
	AnsiblePlaybookHints    []AnsiblePlaybookHint
	EntryPoints             []string
	UseConfigd              *bool
	HasPreDeploy            bool
}

// SharedLibraryReference records one Jenkins @Library or library(...) step
// reference with its raw value, normalized library name, optional version pin,
// and 1-based source line number.
type SharedLibraryReference struct {
	Name       string
	Raw        string
	VersionPin string
	LineNumber int
}

// GitHubRepoReference records one GitHub repository reference extracted from a
// Jenkinsfile or shared-library vars script with its 1-based source line number.
type GitHubRepoReference struct {
	Name       string
	RepoName   string
	RepoRef    string
	URL        string
	LineNumber int
}

// AnsiblePlaybookHint records an ansible-playbook invocation found in a Groovy
// shell command.
type AnsiblePlaybookHint struct {
	Playbook  string
	Command   string
	Inventory any
}

// PipelineMetadata returns the explicit Jenkins/Groovy signals that the parser
// can safely prove from source text.
func PipelineMetadata(sourceText string) Metadata {
	stripped := stripGroovyCommentsPreserveLines(sourceText)
	sharedLibraryRefs := extractGroovySharedLibraryReferences(stripped)
	sharedLibraries := make([]string, 0, len(sharedLibraryRefs))
	seenLibs := make(map[string]struct{}, len(sharedLibraryRefs))
	for _, ref := range sharedLibraryRefs {
		if _, exists := seenLibs[ref.Name]; exists {
			continue
		}
		seenLibs[ref.Name] = struct{}{}
		sharedLibraries = append(sharedLibraries, ref.Name)
	}
	githubRepos := extractGroovyGitHubRepoReferences(stripped)
	pipelineCalls := orderedUniqueStrings(groovyPipelineCallPattern.FindAllStringSubmatch(sourceText, -1), 1)
	shellCommands := orderedUniqueStrings(groovyShellCommandPattern.FindAllStringSubmatch(sourceText, -1), 1)

	ansibleHints := make([]AnsiblePlaybookHint, 0)
	for _, command := range shellCommands {
		// groovyAnsiblePattern requires the literal "ansible-playbook" to
		// match at all, so this substring check is a provable superset of
		// the regex: any command it skips could not have matched. Shared
		// library "vars" files can carry many short, discrete sh-step
		// calls; regexp.FindStringSubmatch's fixed per-call overhead
		// dominates over that shape, and this cheap precondition avoids it
		// for the (common) commands that mention no Ansible playbook at
		// all. Measured win recorded; see
		// docs/public/languages/groovy.md#parser-performance.
		if !strings.Contains(command, "ansible-playbook") {
			continue
		}
		matches := groovyAnsiblePattern.FindStringSubmatch(command)
		if matches == nil {
			continue
		}

		var inventory any
		if strings.TrimSpace(matches[2]) != "" {
			inventory = matches[2]
		}
		ansibleHints = append(ansibleHints, AnsiblePlaybookHint{
			Playbook:  matches[1],
			Command:   command,
			Inventory: inventory,
		})
	}

	entryPoints := orderedUniqueStrings(groovyEntryPointPattern.FindAllStringSubmatch(sourceText, -1), 1)
	var useConfigd *bool
	if matches := groovyUseConfigdPattern.FindStringSubmatch(sourceText); matches != nil {
		value := matches[1] == "true"
		useConfigd = &value
	}

	return Metadata{
		SharedLibraries:         sharedLibraries,
		SharedLibraryReferences: sharedLibraryRefs,
		GitHubRepositories:      githubRepos,
		PipelineCalls:           pipelineCalls,
		ShellCommands:           shellCommands,
		AnsiblePlaybookHints:    ansibleHints,
		EntryPoints:             entryPoints,
		UseConfigd:              useConfigd,
		HasPreDeploy:            groovyPreDeployPattern.MatchString(sourceText),
	}
}

// Map returns the parent parser payload shape used by existing query and
// relationship callers.
func (m Metadata) Map() map[string]any {
	ansibleHints := make([]map[string]any, 0, len(m.AnsiblePlaybookHints))
	for _, hint := range m.AnsiblePlaybookHints {
		ansibleHints = append(ansibleHints, map[string]any{
			"playbook":  hint.Playbook,
			"command":   hint.Command,
			"inventory": hint.Inventory,
		})
	}
	sharedLibRefs := make([]map[string]any, 0, len(m.SharedLibraryReferences))
	for _, ref := range m.SharedLibraryReferences {
		row := map[string]any{
			"name":        ref.Name,
			"raw":         ref.Raw,
			"line_number": ref.LineNumber,
		}
		if ref.VersionPin != "" {
			row["version_pin"] = ref.VersionPin
		}
		sharedLibRefs = append(sharedLibRefs, row)
	}
	githubRepos := make([]map[string]any, 0, len(m.GitHubRepositories))
	for _, repo := range m.GitHubRepositories {
		githubRepos = append(githubRepos, map[string]any{
			"name":        repo.Name,
			"repo_name":   repo.RepoName,
			"repo_ref":    repo.RepoRef,
			"url":         repo.URL,
			"line_number": repo.LineNumber,
		})
	}
	var useConfigd any
	if m.UseConfigd != nil {
		useConfigd = *m.UseConfigd
	}
	return map[string]any{
		"shared_libraries":          m.SharedLibraries,
		"shared_library_references": sharedLibRefs,
		"github_repositories":       githubRepos,
		"pipeline_calls":            m.PipelineCalls,
		"shell_commands":            m.ShellCommands,
		"ansible_playbook_hints":    ansibleHints,
		"entry_points":              m.EntryPoints,
		"use_configd":               useConfigd,
		"has_pre_deploy":            m.HasPreDeploy,
	}
}

func extractGroovySharedLibraryReferences(sourceText string) []SharedLibraryReference {
	refs := make([]SharedLibraryReference, 0)
	seen := make(map[string]struct{})
	add := func(raw string, line int) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		name, pin := splitGroovyLibraryNameAndPin(raw)
		if name == "" {
			return
		}
		dedupeKey := raw + "|" + name
		if _, exists := seen[dedupeKey]; exists {
			return
		}
		seen[dedupeKey] = struct{}{}
		refs = append(refs, SharedLibraryReference{
			Name:       name,
			Raw:        raw,
			VersionPin: pin,
			LineNumber: line,
		})
	}

	for _, idx := range groovyLibraryPattern.FindAllStringSubmatchIndex(sourceText, -1) {
		if len(idx) >= 4 {
			add(sourceText[idx[2]:idx[3]], lineNumberAtOffset(sourceText, idx[0]))
		}
	}
	for _, idx := range groovyLibraryListPattern.FindAllStringSubmatchIndex(sourceText, -1) {
		if len(idx) >= 4 {
			listStart := idx[2]
			listBody := sourceText[idx[2]:idx[3]]
			for _, itemIdx := range groovyQuotedStringPattern.FindAllStringSubmatchIndex(listBody, -1) {
				if len(itemIdx) >= 4 {
					add(listBody[itemIdx[2]:itemIdx[3]], lineNumberAtOffset(sourceText, listStart+itemIdx[0]))
				}
			}
		}
	}
	for _, idx := range groovyLibraryStepPattern.FindAllStringSubmatchIndex(sourceText, -1) {
		if len(idx) >= 4 {
			add(sourceText[idx[2]:idx[3]], lineNumberAtOffset(sourceText, idx[0]))
		}
	}
	return refs
}

func splitGroovyLibraryNameAndPin(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if at := strings.Index(raw, "@"); at >= 0 {
		return strings.TrimSpace(raw[:at]), strings.TrimSpace(raw[at+1:])
	}
	return raw, ""
}

func extractGroovyGitHubRepoReferences(sourceText string) []GitHubRepoReference {
	matches := groovyGitHubURLPattern.FindAllStringSubmatchIndex(sourceText, -1)
	if len(matches) == 0 {
		return []GitHubRepoReference{}
	}
	seen := make(map[string]struct{}, len(matches))
	refs := make([]GitHubRepoReference, 0, len(matches))
	for _, idx := range matches {
		if len(idx) < 8 {
			continue
		}
		rawURL := strings.TrimSpace(sourceText[idx[2]:idx[3]])
		owner := strings.TrimSpace(sourceText[idx[4]:idx[5]])
		repo := strings.TrimSuffix(strings.TrimSpace(sourceText[idx[6]:idx[7]]), ".git")
		if owner == "" || repo == "" {
			continue
		}
		repoRef := owner + "/" + repo
		key := strings.ToLower(repoRef)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		refs = append(refs, GitHubRepoReference{
			Name:       repo,
			RepoName:   repo,
			RepoRef:    repoRef,
			URL:        rawURL,
			LineNumber: lineNumberAtOffset(sourceText, idx[0]),
		})
	}
	return refs
}

func lineNumberAtOffset(source string, offset int) int {
	if offset <= 0 {
		return 1
	}
	if offset > len(source) {
		offset = len(source)
	}
	return 1 + strings.Count(source[:offset], "\n")
}

// stripGroovyCommentsPreserveLines blanks out // and /* ... */ comments while
// preserving string literals (including https:// URLs) and newline counts so
// byte offsets map back to exact 1-based line numbers.
func stripGroovyCommentsPreserveLines(source string) string {
	var b strings.Builder
	b.Grow(len(source))
	n := len(source)
	i := 0
	var quote byte
	triple := false
	for i < n {
		ch := source[i]
		if quote != 0 {
			b.WriteByte(ch)
			if ch == '\\' && i+1 < n {
				i++
				b.WriteByte(source[i])
				i++
				continue
			}
			if triple {
				if ch == quote && i+2 < n && source[i+1] == quote && source[i+2] == quote {
					b.WriteByte(source[i+1])
					b.WriteByte(source[i+2])
					i += 3
					quote = 0
					triple = false
					continue
				}
			} else if ch == quote || ch == '\n' {
				quote = 0
			}
			i++
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			if i+2 < n && source[i+1] == ch && source[i+2] == ch {
				triple = true
				b.WriteByte(ch)
				b.WriteByte(ch)
				b.WriteByte(ch)
				i += 3
				continue
			}
			b.WriteByte(ch)
			i++
			continue
		}
		if ch == '/' && i+1 < n && source[i+1] == '/' {
			for i < n && source[i] != '\n' {
				b.WriteByte(' ')
				i++
			}
			continue
		}
		if ch == '/' && i+1 < n && source[i+1] == '*' {
			b.WriteString("  ")
			i += 2
			for i < n {
				if source[i] == '*' && i+1 < n && source[i+1] == '/' {
					b.WriteString("  ")
					i += 2
					break
				}
				if source[i] == '\n' {
					b.WriteByte('\n')
				} else {
					b.WriteByte(' ')
				}
				i++
			}
			continue
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}

func orderedUniqueStrings(matches [][]string, group int) []string {
	seen := make(map[string]struct{})
	ordered := make([]string, 0, len(matches))
	for _, match := range matches {
		if group >= len(match) {
			continue
		}
		value := strings.TrimSpace(match[group])
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		ordered = append(ordered, value)
	}
	return ordered
}
