// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/hashicorp/hcl/v2"

	"github.com/eshu-hq/eshu-sdk/terraformschema"
)

// topLevelJSONSpecs lists every top-level Terraform/OpenTofu block the
// JSON walk recognizes, with the label counts HCL's JSON syntax nests by.
func topLevelJSONSpecs() []jsonBlockSpec {
	return []jsonBlockSpec{
		jsonSpec("resource", []string{"type", "name"}, resourceJSONChildren(terraformschema.KindResource)),
		jsonSpec("data", []string{"type", "name"}, resourceJSONChildren(terraformschema.KindDataSource)),
		jsonSpec("ephemeral", []string{"type", "name"}, ephemeralJSONChildren),
		jsonSpec("variable", []string{"name"}, jsonFixedSpecs(jsonAttrsSpec("validation", nil))),
		jsonSpec("output", []string{"name"}, jsonFixedSpecs(jsonAttrsSpec("precondition", nil))),
		jsonSpec("module", []string{"name"}, jsonFixedSpecs(jsonAttrsSpec("lifecycle", nil))),
		jsonAttrsSpec("provider", []string{"name"}),
		jsonAttrsSpec("locals", nil),
		jsonSpec("terraform", nil, jsonFixedSpecs(terraformJSONSpecs()...)),
		jsonAttrsSpec("import", nil),
		jsonAttrsSpec("moved", nil),
		jsonSpec("removed", nil, jsonFixedSpecs(jsonAttrsSpec("lifecycle", nil))),
		jsonSpec("check", []string{"name"}, jsonFixedSpecs(
			jsonAttrsSpec("assert", nil),
			jsonSpec("data", []string{"type", "name"}, resourceJSONChildren(terraformschema.KindDataSource)),
		)),
	}
}

// terraformJSONSpecs lists the nested blocks of a JSON terraform {} body.
func terraformJSONSpecs() []jsonBlockSpec {
	workspaces := jsonFixedSpecs(jsonAttrsSpec("workspaces", nil))
	return []jsonBlockSpec{
		jsonSpec("backend", []string{"kind"}, workspaces),
		jsonSpec("cloud", nil, workspaces),
		jsonAttrsSpec("required_providers", nil),
		jsonSpec("encryption", nil, jsonFixedSpecs(
			jsonAttrsSpec("key_provider", []string{"type", "name"}),
			jsonAttrsSpec("method", []string{"type", "name"}),
			jsonAttrsSpec("state", nil),
			jsonAttrsSpec("plan", nil),
		)),
	}
}

// resourceJSONChildren builds the inner specs of a resource-like block from
// the bundled provider schema for its type label.
func resourceJSONChildren(kind terraformschema.Kind) func(block *hcl.Block) ([]jsonBlockSpec, error) {
	return func(block *hcl.Block) ([]jsonBlockSpec, error) {
		if len(block.Labels) == 0 {
			return jsonMetaSpecs(nil, true), nil
		}
		schemaBlock, err := lookupJSONBlockSchema(kind, block.Labels[0])
		if err != nil {
			return nil, err
		}
		return specsFromSchemaBlock(schemaBlock, true), nil
	}
}

// ephemeralJSONChildren resolves an ephemeral type against resource
// schemas first, then data-source schemas; ephemeral types are not a
// separate family in the bundled schemas.
func ephemeralJSONChildren(block *hcl.Block) ([]jsonBlockSpec, error) {
	if len(block.Labels) == 0 {
		return jsonMetaSpecs(nil, true), nil
	}
	schemaBlock, err := lookupJSONBlockSchema(terraformschema.KindResource, block.Labels[0])
	if err != nil {
		return nil, err
	}
	if schemaBlock == nil {
		schemaBlock, err = lookupJSONBlockSchema(terraformschema.KindDataSource, block.Labels[0])
		if err != nil {
			return nil, err
		}
	}
	return specsFromSchemaBlock(schemaBlock, true), nil
}

// specsFromSchemaBlock turns one provider-schema block into JSON block
// specs: BlockTypes become nested blocks (recursively), while Attributes
// — including object/map attributes like app_settings, tags, tags_all, and
// data — are left to JustAttributes and never become blocks. At a
// resource-like root the Terraform meta-blocks join the schema blocks.
func specsFromSchemaBlock(block *terraformschema.BlockSchema, root bool) []jsonBlockSpec {
	var specs []jsonBlockSpec
	seen := map[string]struct{}{}
	if block != nil {
		for _, name := range slices.Sorted(maps.Keys(block.BlockTypes)) {
			child := block.BlockTypes[name].Block
			specs = append(specs, jsonSpec(name, nil, func(_ *hcl.Block) ([]jsonBlockSpec, error) {
				return specsFromSchemaBlock(&child, false), nil
			}))
			seen[name] = struct{}{}
		}
	}
	if root {
		specs = append(specs, jsonMetaSpecs(seen, block == nil)...)
	}
	return specs
}

// jsonMetaSpecs returns the reserved Terraform meta-blocks (lifecycle,
// provisioner, connection, dynamic) not already in seen. For a type with
// no bundled schema it also admits a metadata block, the one nested block
// unbundled Kubernetes-style types conventionally carry; everything else
// unbundled stays an attribute.
func jsonMetaSpecs(seen map[string]struct{}, unbundled bool) []jsonBlockSpec {
	candidates := []jsonBlockSpec{
		jsonAttrsSpec("lifecycle", nil),
		jsonAttrsSpec("provisioner", []string{"type"}),
		jsonAttrsSpec("connection", nil),
		jsonSpec("dynamic", []string{"label"}, jsonFixedSpecs(jsonAttrsSpec("content", nil))),
	}
	if unbundled {
		candidates = append(candidates, jsonAttrsSpec("metadata", nil))
	}
	var specs []jsonBlockSpec
	for _, candidate := range candidates {
		if _, dup := seen[candidate.header.Type]; dup {
			continue
		}
		specs = append(specs, candidate)
	}
	return specs
}

// jsonSchemaCache memoizes resolved provider-schema blocks per
// (kind, type); a nil block records an unbundled type.
var jsonSchemaCache sync.Map // string -> cachedJSONSchema

type cachedJSONSchema struct {
	block *terraformschema.BlockSchema
}

// lookupJSONBlockSchema resolves the union (major 0) schema block for one
// type, returning (nil, nil) for a type no bundled provider defines. A
// registry load failure is an error: guessing block placement without a
// schema is exactly what leaked map secrets before this walk existed.
func lookupJSONBlockSchema(kind terraformschema.Kind, typeName string) (*terraformschema.BlockSchema, error) {
	key := string(kind) + "\x00" + typeName
	if cached, ok := jsonSchemaCache.Load(key); ok {
		if entry, ok := cached.(cachedJSONSchema); ok {
			return entry.block, nil
		}
	}
	registry, err := loadTerraformSchemaRegistry()
	if err != nil {
		return nil, fmt.Errorf("load terraform schema registry: %w", err)
	}
	if registry == nil {
		return nil, fmt.Errorf("load terraform schema registry: nil registry")
	}
	resolved, err := registry.ResolveEntity("", 0, kind, typeName)
	if err != nil {
		return nil, fmt.Errorf("resolve terraform schema for %q: %w", typeName, err)
	}
	var block *terraformschema.BlockSchema
	if resolved.Mode != terraformschema.ResolutionNotFound {
		resolvedBlock := resolved.Block
		block = &resolvedBlock
	}
	if actual, loaded := jsonSchemaCache.LoadOrStore(key, cachedJSONSchema{block: block}); loaded {
		if entry, ok := actual.(cachedJSONSchema); ok {
			return entry.block, nil
		}
	}
	return block, nil
}
