// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Crossplane Compositions declare their composed resources in one of two
// shapes. The legacy Patch-and-Transform shape lists them under
// spec.resources[]. The Pipeline shape (spec.mode: Pipeline) lists function
// steps under spec.pipeline[], and each function declares the composed
// resource names in its own input. This file extracts those names statically.
//
// Extraction is deliberately fail-closed: only names that appear literally in
// the manifest are reported. A function whose source is an external reference
// (an OCI image, a Git URL, an HTTP URL) is not fetched or guessed at, and a
// name built from a template or interpolation expression is skipped because it
// has no static value.

const (
	kclResourceNameKey  = "krm.kcl.dev/composition-resource-name"
	goTemplatingNameKey = "gotemplating.fn.crossplane.io/composition-resource-name"
)

// templatedValuePlaceholder is the stand-in templating.go writes for a mapping
// value that is a bare template expression.
const templatedValuePlaceholder = "__ESHU_JINJA_EXPR__"

var (
	// kclResourceNamePattern matches a KCL dictionary entry or subscript
	// assignment for the resource-name annotation, with either quote style on
	// the key and the value: "key": "name", "key" = "name", ["key"] = "name".
	kclResourceNamePattern = regexp.MustCompile(
		`["']` + regexp.QuoteMeta(kclResourceNameKey) + `["']\s*\]?\s*[:=]\s*(?:"([^"\\\n]*)"|'([^'\\\n]*)')`,
	)
	// goTemplatingNamePattern matches a whole YAML line that sets the
	// resource-name annotation, with an optionally quoted key. Anchoring to the
	// line start keeps template comments such as {{/* ... */}} and YAML
	// comments from matching.
	goTemplatingNamePattern = regexp.MustCompile(
		`^\s*(?:-\s+)?["']?` + regexp.QuoteMeta(goTemplatingNameKey) + `["']?\s*:\s*(.*)$`,
	)
)

// collectCrossplaneCompositionResources returns the sorted composed-resource
// names, the sorted, deduplicated pipeline function names, and any sorted,
// deduplicated external function-kcl source references (oci://, git::,
// http(s)://, etc.) of a Composition spec.
//
// A legacy Composition (no spec.pipeline) keeps the original behavior exactly:
// the spec.resources[] names, sorted, with no deduplication. Once
// spec.pipeline is present, names from every source are deduplicated so a
// resource declared by two steps counts once.
func collectCrossplaneCompositionResources(spec map[string]any) ([]string, []string, []string) {
	names := legacyCompositionResourceNames(spec)
	steps, _ := spec["pipeline"].([]any)
	if len(steps) == 0 {
		sort.Strings(names)
		return names, nil, nil
	}

	functions := make([]string, 0, len(steps))
	kclSources := make([]string, 0)
	for _, item := range steps {
		step, ok := item.(map[string]any)
		if !ok {
			continue
		}
		functionName := pipelineStepFunctionName(step)
		if functionName != "" {
			functions = append(functions, functionName)
		}
		stepNames, externalSource := pipelineStepResourceNames(step, functionName)
		names = append(names, stepNames...)
		if externalSource != "" {
			kclSources = append(kclSources, externalSource)
		}
	}
	names = dedupeNonEmptyStrings(names)
	sort.Strings(names)
	functions = dedupeNonEmptyStrings(functions)
	sort.Strings(functions)
	kclSources = dedupeNonEmptyStrings(kclSources)
	sort.Strings(kclSources)
	return names, functions, kclSources
}

func legacyCompositionResourceNames(spec map[string]any) []string {
	names := make([]string, 0)
	resources, _ := spec["resources"].([]any)
	for _, item := range resources {
		resource, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if name := cleanYAMLString(resource["name"]); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func pipelineStepFunctionName(step map[string]any) string {
	functionRef, _ := step["functionRef"].(map[string]any)
	return cleanYAMLString(functionRef["name"])
}

// pipelineStepResourceNames extracts the statically declared composed-resource
// names from one pipeline step, along with an external KCL module reference
// (if any) when a function-kcl step points to a remote source instead of
// inline code. A step may match more than one extractor; the results are
// merged by the caller.
func pipelineStepResourceNames(step map[string]any, functionName string) ([]string, string) {
	input, _ := step["input"].(map[string]any)
	if len(input) == 0 {
		return nil, ""
	}
	inputKind := cleanYAMLString(input["kind"])
	lowerFunction := strings.ToLower(functionName)

	names := patchAndTransformInputNames(input)
	externalKCLSource := ""
	if strings.Contains(lowerFunction, "kcl") || inputKind == "KCLInput" {
		spec, _ := input["spec"].(map[string]any)
		if source, ok := spec["source"].(string); ok {
			trimmed := strings.TrimSpace(source)
			if isExternalKCLSource(trimmed) {
				if !strings.ContainsAny(trimmed, "\r\n") {
					externalKCLSource = sanitizeExternalKCLSource(trimmed)
				}
			} else {
				names = append(names, kclSourceResourceNames(source)...)
			}
		}
	}
	if strings.Contains(lowerFunction, "go-templating") || inputKind == "GoTemplate" {
		inline, _ := input["inline"].(map[string]any)
		if template, ok := inline["template"].(string); ok {
			names = append(names, goTemplateResourceNames(template)...)
		}
	}
	return names, externalKCLSource
}

// patchAndTransformInputNames reads input.resources[].name, the shape
// function-patch-and-transform uses for its Resources input.
func patchAndTransformInputNames(input map[string]any) []string {
	resources, _ := input["resources"].([]any)
	names := make([]string, 0, len(resources))
	for _, item := range resources {
		resource, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if name := cleanYAMLString(resource["name"]); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// ExtractCrossplaneKCLResourceNames returns the sorted, deduplicated literal
// Crossplane composition resource names (krm.kcl.dev/composition-resource-name)
// declared in KCL source text. Comments, triple-quoted docstrings, external
// source references (oci://, http://, https://, git::, git@, ssh://), dynamic
// expressions (+, %, method calls such as .format()/.join(), conditional if),
// and interpolation/format placeholders (${...}, {}, {0}, {name}) are ignored.
func ExtractCrossplaneKCLResourceNames(source string) []string {
	names := dedupeNonEmptyStrings(kclSourceResourceNames(source))
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return names
}

// kclSourceResourceNames returns the resource names declared inline in a
// function-kcl source. External references are never resolved, so they yield
// no names.
func kclSourceResourceNames(source string) []string {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" || isExternalKCLSource(trimmed) {
		return nil
	}
	code := stripKCLCommentsAndDocstrings(trimmed)
	indices := kclResourceNamePattern.FindAllStringSubmatchIndex(code, -1)
	names := make([]string, 0, len(indices))
	for _, loc := range indices {
		if hasDynamicKCLTrailingToken(code[loc[1]:]) {
			continue
		}
		var raw string
		if loc[2] >= 0 && loc[3] >= 0 {
			raw = code[loc[2]:loc[3]]
		} else if loc[4] >= 0 && loc[5] >= 0 {
			raw = code[loc[4]:loc[5]]
		}
		name := strings.TrimSpace(raw)
		if !isStaticResourceName(name, "${") || strings.ContainsAny(name, "{}") {
			continue
		}
		names = append(names, name)
	}
	return names
}

// hasDynamicKCLTrailingToken reports whether the text immediately following a
// closing quote on the same line continues the string as a dynamic KCL
// expression (concatenation +, %-formatting %, method call .format/.join,
// repetition *, subscript [, line continuation \, adjacent string literal, or
// inline if/or/and).
func hasDynamicKCLTrailingToken(rest string) bool {
	if nl := strings.IndexAny(rest, "\r\n"); nl >= 0 {
		rest = rest[:nl]
	}
	trimmed := strings.TrimLeft(rest, " \t")
	if trimmed == "" {
		return false
	}
	switch trimmed[0] {
	case '+', '%', '.', '*', '[', '\\', '"', '\'':
		return true
	}
	for _, kw := range []string{"if", "or", "and"} {
		if strings.HasPrefix(trimmed, kw) && len(trimmed) > len(kw) {
			switch trimmed[len(kw)] {
			case ' ', '\t', '(', '\\', '"', '\'':
				return true
			}
		}
	}
	return false
}

// sanitizeExternalKCLSource strips embedded credentials (userinfo), query
// parameters, and fragments from external KCL references so payload rows
// preserve only module coordinates. URL schemes are restricted to oci, http,
// https, and ssh (optionally prefixed once by git::), and SCP-style references
// must match git@<host>:<path>. Malformed, split-userinfo, or disallowed
// references fail closed to "".
func sanitizeExternalKCLSource(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t") {
		return ""
	}
	gitPrefix := ""
	if strings.HasPrefix(trimmed, "git::") {
		gitPrefix = "git::"
		trimmed = strings.TrimPrefix(trimmed, "git::")
	}
	if strings.HasPrefix(trimmed, "git@") && !strings.Contains(trimmed, "://") {
		scp := sanitizeSCPGitSource(trimmed)
		if scp == "" {
			return ""
		}
		return gitPrefix + scp
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Opaque != "" || parsed.Host == "" ||
		strings.HasSuffix(parsed.Host, ":") || parsed.Hostname() == "" {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	switch scheme {
	case "oci", "http", "https", "ssh":
	default:
		return ""
	}
	// Reject split-userinfo URLs (e.g. https://user:123/pw@host/...,
	// https://secret?x=@host/..., https://secret#frag@host/...) where
	// net/url.Parse places credentials inside Host and the real host inside
	// Path, RawQuery, or Fragment; allow '@' in Path only for a single trailing
	// OCI digest (@sha256:<hex> / @sha512:<hex>).
	if strings.Contains(parsed.RawQuery, "@") || strings.Contains(parsed.Fragment, "@") {
		return ""
	}
	if strings.Contains(parsed.Path, "@") &&
		(scheme != "oci" || !hasValidTrailingOCIDigest(parsed.Path)) {
		return ""
	}
	parsed.User = nil
	parsed.ForceQuery = false
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return gitPrefix + parsed.String()
}

// hasValidTrailingOCIDigest reports whether path contains a single '@'
// followed by a lowercase sha256 (64 hex chars) or sha512 (128 hex chars)
// OCI digest.
func hasValidTrailingOCIDigest(path string) bool {
	if strings.Count(path, "@") != 1 {
		return false
	}
	_, digest, ok := strings.Cut(path, "@")
	if !ok {
		return false
	}
	var hexPart string
	var wantLen int
	switch {
	case strings.HasPrefix(digest, "sha256:"):
		hexPart = strings.TrimPrefix(digest, "sha256:")
		wantLen = 64
	case strings.HasPrefix(digest, "sha512:"):
		hexPart = strings.TrimPrefix(digest, "sha512:")
		wantLen = 128
	default:
		return false
	}
	if len(hexPart) != wantLen {
		return false
	}
	for i := 0; i < len(hexPart); i++ {
		c := hexPart[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// sanitizeSCPGitSource validates SCP-style git@<host>:<path> references and
// strips any trailing query or fragment. Embedded credentials (additional '@'),
// ASCII control bytes, and malformed shapes fail closed to "".
func sanitizeSCPGitSource(raw string) string {
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return ""
		}
	}
	if strings.Count(raw, "@") != 1 {
		return ""
	}
	if idx := strings.IndexAny(raw, "?#"); idx >= 0 {
		raw = raw[:idx]
	}
	rest := strings.TrimPrefix(raw, "git@")
	host, path, ok := strings.Cut(rest, ":")
	if !ok || host == "" || path == "" {
		return ""
	}
	if strings.ContainsAny(host, " \t/:") || strings.ContainsAny(path, " \t") {
		return ""
	}
	return "git@" + host + ":" + path
}

// isExternalKCLSource reports whether a function-kcl source is a reference to
// remote KCL (an OCI artifact, Git repository, or HTTP URL) rather than
// inline code.
func isExternalKCLSource(source string) bool {
	for _, prefix := range []string{"oci://", "http://", "https://", "git::", "git@", "ssh://"} {
		if strings.HasPrefix(source, prefix) {
			return true
		}
	}
	return false
}

// stripKCLCommentsAndDocstrings removes "#" line comments and the bodies of
// triple-quoted strings from KCL source so annotation text inside them is
// never read as code. "#" inside an ordinary quoted string is kept.
func stripKCLCommentsAndDocstrings(source string) string {
	var out strings.Builder
	out.Grow(len(source))
	for i := 0; i < len(source); {
		c := source[i]
		switch c {
		case '#':
			for i < len(source) && source[i] != '\n' {
				i++
			}
		case '"', '\'':
			if strings.HasPrefix(source[i:], strings.Repeat(string(c), 3)) {
				i = skipKCLTripleQuoted(source, i, c)
				out.WriteByte(' ')
				continue
			}
			end := endOfKCLQuoted(source, i, c)
			out.WriteString(source[i:end])
			i = end
		default:
			out.WriteByte(c)
			i++
		}
	}
	return out.String()
}

// endOfKCLQuoted returns the index just past the single-line string that
// starts at start. An unterminated string ends at the line break.
func endOfKCLQuoted(source string, start int, quote byte) int {
	for i := start + 1; i < len(source); i++ {
		switch source[i] {
		case '\\':
			i++
		case quote:
			return i + 1
		case '\n':
			return i
		}
	}
	return len(source)
}

// skipKCLTripleQuoted returns the index just past the triple-quoted string
// that starts at start.
func skipKCLTripleQuoted(source string, start int, quote byte) int {
	closing := strings.Repeat(string(quote), 3)
	for i := start + 3; i < len(source); i++ {
		if source[i] == '\\' {
			i++
			continue
		}
		if strings.HasPrefix(source[i:], closing) {
			return i + 3
		}
	}
	return len(source)
}

// goTemplateResourceNames returns the resource names a function-go-templating
// inline template declares through the composition-resource-name annotation.
// Names that are template expressions are skipped because they have no static
// value.
func goTemplateResourceNames(template string) []string {
	names := make([]string, 0)
	for _, line := range strings.Split(template, "\n") {
		match := goTemplatingNamePattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		name := yamlScalarValue(match[1])
		if !isStaticResourceName(name, "{{") {
			continue
		}
		names = append(names, name)
	}
	return names
}

// isStaticResourceName reports whether name is a literal resource name rather
// than empty or built from the language's interpolation marker. The document
// reader replaces a templated mapping value that starts with "{{" by a
// placeholder before decoding (see templating.go), so the placeholder marks an
// expression too.
func isStaticResourceName(name string, interpolation string) bool {
	return name != "" &&
		!strings.Contains(name, interpolation) &&
		!strings.Contains(name, templatedValuePlaceholder)
}

// yamlScalarValue returns the plain or quoted scalar at the start of text,
// dropping any trailing YAML comment. An unterminated quote yields "".
func yamlScalarValue(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if quote := text[0]; quote == '"' || quote == '\'' {
		end := strings.IndexByte(text[1:], quote)
		if end < 0 {
			return ""
		}
		return strings.TrimSpace(text[1 : 1+end])
	}
	if idx := strings.Index(text, " #"); idx >= 0 {
		text = text[:idx]
	}
	return strings.TrimSpace(text)
}
