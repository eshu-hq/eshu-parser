// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"fmt"
	"strings"
	"sync"

	"github.com/hashicorp/hcl/v2/hclsyntax"

	"github.com/eshu-hq/eshu-sdk/terraformschema"
)

// loadTerraformSchemaRegistry memoizes terraformschema.Default, including
// its error: a failed load must fail every redaction cleanly instead of
// silently falling back to unredacted output.
var loadTerraformSchemaRegistry = sync.OnceValues(terraformschema.Default)

// attributeRedactor classifies dot-path attribute names of one resource
// type as sensitive or write-only. Classification is fail-closed within
// its scope: the schema lookup uses major 0 (the union of every bundled
// major, so flags OR across majors), and any leaf segment ending in _wo
// is write-only whether or not a schema knows the type. The scope is
// schema-known types across the 29 bundled Terraform/OpenTofu providers
// plus any _wo-suffixed leaf attribute; arbitrary unbundled custom
// provider types get only the _wo rule, so redaction does not claim to
// eliminate secrets for those types.
type attributeRedactor struct {
	registry       *terraformschema.Registry
	providerSource string
	resourceType   string
	writeOnlyPaths map[string]struct{}
	mu             sync.Mutex
	sensitiveMemo  map[string]bool
}

// redactorCache reuses one redactor per (providerSource, resourceType) so
// schema resolution happens once per type, not once per resource block.
var redactorCache sync.Map // string -> *attributeRedactor

func newAttributeRedactor(providerSource, resourceType string) (*attributeRedactor, error) {
	return newAttributeRedactorWithLoader(providerSource, resourceType, loadTerraformSchemaRegistry)
}

// newAttributeRedactorWithLoader is newAttributeRedactor with an injectable
// registry loader so tests can prove a loader failure surfaces as an error
// instead of being swallowed into unredacted output.
func newAttributeRedactorWithLoader(
	providerSource, resourceType string,
	loadRegistry func() (*terraformschema.Registry, error),
) (*attributeRedactor, error) {
	providerSource = strings.TrimSpace(providerSource)
	resourceType = strings.TrimSpace(resourceType)
	cacheKey := providerSource + "\x00" + resourceType
	if cached, ok := redactorCache.Load(cacheKey); ok {
		if redactor, ok := cached.(*attributeRedactor); ok {
			return redactor, nil
		}
	}
	registry, err := loadRegistry()
	if err != nil {
		return nil, fmt.Errorf("load terraform schema registry: %w", err)
	}
	if registry == nil {
		return nil, fmt.Errorf("load terraform schema registry: nil registry")
	}
	redactor := &attributeRedactor{
		registry:       registry,
		providerSource: providerSource,
		resourceType:   resourceType,
		writeOnlyPaths: map[string]struct{}{},
		sensitiveMemo:  map[string]bool{},
	}
	resolved, resolveErr := registry.Resolve(redactor.providerSource, 0, redactor.resourceType)
	if resolveErr != nil && redactor.providerSource != "" {
		// An unusable named source still gets the unnamed union lookup;
		// _wo suffix redaction below applies either way.
		resolved, resolveErr = registry.Resolve("", 0, redactor.resourceType)
	}
	if resolveErr == nil {
		for _, path := range resolved.WriteOnlyPaths {
			redactor.writeOnlyPaths[path] = struct{}{}
		}
	}
	if actual, loaded := redactorCache.LoadOrStore(cacheKey, redactor); loaded {
		if existing, ok := actual.(*attributeRedactor); ok {
			return existing, nil
		}
	}
	return redactor, nil
}

// isWriteOnly reports whether path is write-only by schema or by _wo leaf.
func (r *attributeRedactor) isWriteOnly(path string) bool {
	leaf := path
	if idx := strings.LastIndex(path, "."); idx >= 0 {
		leaf = path[idx+1:]
	}
	if strings.HasSuffix(leaf, "_wo") {
		return true
	}
	// Exact path, or a write-only ancestor container.
	for candidate := path; ; {
		if _, ok := r.writeOnlyPaths[candidate]; ok {
			return true
		}
		idx := strings.LastIndex(candidate, ".")
		if idx < 0 {
			return false
		}
		candidate = candidate[:idx]
	}
}

// isSensitive reports whether a literal at path must be dropped:
// write-only, or sensitive/write-only by schema (including containers).
func (r *attributeRedactor) isSensitive(path string) bool {
	if r.isWriteOnly(path) {
		return true
	}
	r.mu.Lock()
	if memo, ok := r.sensitiveMemo[path]; ok {
		r.mu.Unlock()
		return memo
	}
	r.mu.Unlock()
	sensitive := r.registry.IsSensitiveAttribute(r.providerSource, 0, r.resourceType, path)
	if !sensitive && r.providerSource != "" {
		sensitive = r.registry.IsSensitiveAttribute("", 0, r.resourceType, path)
	}
	r.mu.Lock()
	r.sensitiveMemo[path] = sensitive
	r.mu.Unlock()
	return sensitive
}

// providerLocalName returns the local name of the provider = meta-argument
// (aws.west -> aws), or "" when it is not set or not a traversal-like value.
func providerLocalName(block *hclsyntax.Block, source []byte) string {
	attr := block.Body.Attributes["provider"]
	if attr == nil {
		return ""
	}
	text := strings.TrimSpace(sourceRange(source, attr.Expr.Range()))
	text = strings.Trim(text, `"`)
	text = strings.TrimPrefix(text, "${")
	text = strings.TrimSuffix(text, "}")
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if idx := strings.Index(text, "."); idx >= 0 {
		text = text[:idx]
	}
	if !isHCLIdentifier(text) {
		// JSON bodies quote provider strings; expressionText recovers the
		// literal form when the source form is unexpected.
		if lit := strings.TrimSpace(expressionText(attr.Expr, source)); lit != "" {
			lit = strings.TrimPrefix(lit, "${")
			lit = strings.TrimSuffix(lit, "}")
			if idx := strings.Index(lit, "."); idx >= 0 {
				lit = lit[:idx]
			}
			if isHCLIdentifier(lit) {
				return lit
			}
		}
		return ""
	}
	return text
}

// defaultProviderLocalName derives the implicit provider local name from a
// resource type (aws_db_instance -> aws).
func defaultProviderLocalName(resourceType string) string {
	local, _, _ := strings.Cut(strings.TrimSpace(resourceType), "_")
	return local
}

// providerSourceForResource resolves the provider source for schema lookup:
// the required_providers source registered under the effective local name
// when known, otherwise "" (unnamed union lookup).
func providerSourceForResource(
	block *hclsyntax.Block,
	source []byte,
	resourceType string,
	providerMetadata map[string]map[string]string,
) string {
	local := providerLocalName(block, source)
	if local == "" {
		local = defaultProviderLocalName(resourceType)
	}
	if metadata, ok := providerMetadata[local]; ok {
		return strings.TrimSpace(metadata["source"])
	}
	return ""
}
