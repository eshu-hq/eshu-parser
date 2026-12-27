// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package hcl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// isTerraformJSONPath reports whether path is a JSON-syntax Terraform or
// OpenTofu file (*.tf.json / *.tofu.json), matched case-insensitively like
// the registry dispatch. *.tfvars.json is handled separately.
func isTerraformJSONPath(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(base, ".tf.json") || strings.HasSuffix(base, ".tofu.json")
}

// isTerraformFilePath reports whether path is any Terraform/OpenTofu source
// file the runtime-evidence walk applies to.
func isTerraformFilePath(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(base, ".tf") || strings.HasSuffix(base, ".tofu") ||
		strings.HasSuffix(base, ".tf.json") || strings.HasSuffix(base, ".tofu.json")
}

// parseTerraformJSONBody parses a *.tf.json / *.tofu.json body by walking the
// real hcl.Body returned by ParseJSON directly. It never renders the
// document to synthetic native HCL, so array block forms, duplicate JSON
// keys, and "//" comment keys keep the semantics HCL's JSON syntax defines,
// control-character escapes stay valid, and every range (hence every
// line_number, including iac_runtime_evidence) points into the original
// JSON file. The walk projects each block and attribute onto the
// hclsyntax shapes the downstream walks consume; block-versus-attribute
// placement inside resource-like bodies comes from the bundled provider
// schemas (terraform_json_schema.go), so a map attribute such as
// app_settings or tags_all stays an attribute exactly as in native syntax
// and is never rewritten as a nested block.
func parseTerraformJSONBody(parser *hclparse.Parser, source []byte, path string) (*hclsyntax.Body, error) {
	file, diags := parser.ParseJSON(source, path)
	if diags.HasErrors() {
		return nil, fmt.Errorf("parse hcl file %q: %s", path, diags.Error())
	}
	projector := &jsonBodyProjector{path: path, source: source}
	body, err := projector.projectBody(file.Body, topLevelJSONSpecs())
	if err != nil {
		return nil, err
	}
	return body, nil
}

// jsonBlockSpec describes one block type a JSON body may carry at some
// level: its header for hcl.Body.PartialContent and the specs that apply
// inside it. A nil children func means the body is attributes only.
type jsonBlockSpec struct {
	header   hcl.BlockHeaderSchema
	children func(block *hcl.Block) ([]jsonBlockSpec, error)
}

func jsonSpec(blockType string, labels []string, children func(block *hcl.Block) ([]jsonBlockSpec, error)) jsonBlockSpec {
	return jsonBlockSpec{header: hcl.BlockHeaderSchema{Type: blockType, LabelNames: labels}, children: children}
}

// jsonAttrsSpec is a block whose JSON body is attributes only.
func jsonAttrsSpec(blockType string, labels []string) jsonBlockSpec {
	return jsonSpec(blockType, labels, nil)
}

// jsonFixedSpecs returns a children func that always yields the same specs.
func jsonFixedSpecs(specs ...jsonBlockSpec) func(block *hcl.Block) ([]jsonBlockSpec, error) {
	return func(_ *hcl.Block) ([]jsonBlockSpec, error) { return specs, nil }
}

// jsonBodyProjector projects ParseJSON bodies onto hclsyntax bodies.
type jsonBodyProjector struct {
	path   string
	source []byte

	commentRangesComputed bool
	commentRanges         []commentValueRange
}

// commentValueRange is a byte-offset span [start, end) covering one JSON
// object value whose decoded key is exactly "//".
type commentValueRange struct {
	start int64
	end   int64
}

// projectBody walks one JSON body: PartialContent with the given block
// specs separates known nested blocks from the remaining attributes, and
// JustAttributes on the remainder yields every attribute (HCL's JSON
// syntax already drops "//" comment keys at this layer).
func (p *jsonBodyProjector) projectBody(body hcl.Body, specs []jsonBlockSpec) (*hclsyntax.Body, error) {
	out := &hclsyntax.Body{Attributes: hclsyntax.Attributes{}}
	attrsBody := body
	var blocks hcl.Blocks
	specByType := make(map[string]jsonBlockSpec, len(specs))
	if len(specs) > 0 {
		headers := make([]hcl.BlockHeaderSchema, 0, len(specs))
		for _, spec := range specs {
			headers = append(headers, spec.header)
			specByType[spec.header.Type] = spec
		}
		content, remain, diags := body.PartialContent(&hcl.BodySchema{Blocks: headers})
		if diags = p.filterCommentDiagnostics(diags); diags.HasErrors() {
			return nil, fmt.Errorf("parse hcl file %q: %s", p.path, diags.Error())
		}
		blocks = content.Blocks
		attrsBody = remain
	}
	attrs, diags := attrsBody.JustAttributes()
	if diags.HasErrors() {
		return nil, fmt.Errorf("parse hcl file %q: %s", p.path, diags.Error())
	}
	names := make([]string, 0, len(attrs))
	for name := range attrs {
		// ParseJSON already ignores "//" comment keys; skip defensively so
		// a comment can never become an attribute row either.
		if name == "//" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out.Attributes[name] = projectJSONAttribute(attrs[name])
	}
	for _, block := range blocks {
		// A "//" key at a label-nesting level unpacks as a phantom block
		// labeled "//"; it is a comment, never a real block.
		if slices.Contains(block.Labels, "//") {
			continue
		}
		spec := specByType[block.Type]
		var childSpecs []jsonBlockSpec
		if spec.children != nil {
			var err error
			childSpecs, err = spec.children(block)
			if err != nil {
				return nil, err
			}
		}
		childBody, err := p.projectBody(block.Body, childSpecs)
		if err != nil {
			return nil, err
		}
		out.Blocks = append(out.Blocks, &hclsyntax.Block{
			Type:            block.Type,
			Labels:          append([]string(nil), block.Labels...),
			Body:            childBody,
			TypeRange:       jsonBlockRange(block),
			LabelRanges:     append([]hcl.Range(nil), block.LabelRanges...),
			OpenBraceRange:  block.DefRange,
			CloseBraceRange: block.DefRange,
		})
	}
	return out, nil
}

// filterCommentDiagnostics drops PartialContent diagnostics caused solely
// by a "//" comment key sitting at a block-label nesting level. HCL's JSON
// body ignores "//" inside body objects but unpacks label levels by key,
// so a comment there ("aws_s3_bucket": {"//": "note", "b": {...}}) reads
// as a label whose string value is not a block body. A diagnostic counts
// as comment-caused only when its subject or context byte offset falls
// inside the exact value range of a decoded "//" key (see
// commentValueRanges); every other diagnostic is kept, so a real block
// with a mistyped body — or a key that merely ends in "//", such as
// "x\"//" — still fails the parse.
func (p *jsonBodyProjector) filterCommentDiagnostics(diags hcl.Diagnostics) hcl.Diagnostics {
	if !diags.HasErrors() {
		return diags
	}
	kept := make(hcl.Diagnostics, 0, len(diags))
	for _, diag := range diags {
		if p.isCommentDiagnostic(diag) {
			continue
		}
		kept = append(kept, diag)
	}
	return kept
}

func (p *jsonBodyProjector) isCommentDiagnostic(diag *hcl.Diagnostic) bool {
	if diag == nil {
		return false
	}
	for _, rng := range []*hcl.Range{diag.Subject, diag.Context} {
		if rng == nil {
			continue
		}
		offset := int64(rng.Start.Byte)
		for _, valueRange := range p.commentValueRanges() {
			if offset >= valueRange.start && offset < valueRange.end {
				return true
			}
		}
	}
	return false
}

// commentValueRanges token-scans the JSON source with encoding/json and
// returns the byte-offset range of every object value whose decoded key
// is exactly "//". Token scanning (unlike unmarshalling into a map) sees
// duplicate keys, and decoded keys mean an escaped key such as "x\"//"
// never matches. Each range starts just after the key token (covering
// the colon and the value) and ends just after the value, per
// Decoder.InputOffset, so a diagnostic pointing at the value itself
// falls inside while neighbouring keys and values stay outside.
func (p *jsonBodyProjector) commentValueRanges() []commentValueRange {
	if p.commentRangesComputed {
		return p.commentRanges
	}
	p.commentRangesComputed = true
	dec := json.NewDecoder(bytes.NewReader(p.source))
	scanJSONValue(dec, &p.commentRanges)
	return p.commentRanges
}

// scanJSONValue consumes one JSON value from dec, appending the value
// range of every nested "//" object key to ranges. A token error stops
// the scan; ranges collected so far are kept, and the HCL parse remains
// responsible for reporting the malformed document.
func scanJSONValue(dec *json.Decoder, ranges *[]commentValueRange) {
	tok, err := dec.Token()
	if err != nil {
		return
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return
	}
	switch delim {
	case '{':
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return
			}
			key, _ := keyTok.(string)
			valueStart := dec.InputOffset()
			scanJSONValue(dec, ranges)
			if key == "//" {
				*ranges = append(*ranges, commentValueRange{start: valueStart, end: dec.InputOffset()})
			}
		}
		_, _ = dec.Token()
	case '[':
		for dec.More() {
			scanJSONValue(dec, ranges)
		}
		_, _ = dec.Token()
	}
}

// jsonBlockRange is the range downstream line_number reads as the block's
// start: the JSON block's definition range in the original file.
func jsonBlockRange(block *hcl.Block) hcl.Range {
	if block.DefRange.Start.Line != 0 {
		return block.DefRange
	}
	return block.TypeRange
}

// projectJSONAttribute converts one JSON attribute, preserving its original
// ranges so NameRange/Range line numbers stay faithful to the source file.
func projectJSONAttribute(attr *hcl.Attribute) *hclsyntax.Attribute {
	nameRange := attr.NameRange
	if nameRange.Start.Line == 0 {
		nameRange = attr.Range
	}
	return &hclsyntax.Attribute{
		Name:        attr.Name,
		Expr:        projectJSONExpr(attr.Expr),
		SrcRange:    attr.Range,
		NameRange:   nameRange,
		EqualsRange: nameRange,
	}
}

// projectJSONExpr converts one JSON expression onto the hclsyntax shape the
// native parser would have produced for the equivalent value: objects and
// maps become object constructors (so they read as unknown, non-scalar
// attributes exactly like native syntax), tuples become tuple
// constructors, interpolated strings become templates carrying their
// traversals (so they never read as literals), and plain scalars become
// literal values evaluated through cty.
func projectJSONExpr(expr hcl.Expression) hclsyntax.Expression {
	rng := expr.Range()
	val, diags := expr.Value(nil)
	if !diags.HasErrors() && val.IsKnown() {
		switch typ := val.Type(); {
		case typ.IsObjectType() || typ.IsMapType():
			if pairs, mapDiags := hcl.ExprMap(expr); !mapDiags.HasErrors() {
				items := make([]hclsyntax.ObjectConsItem, 0, len(pairs))
				for _, pair := range pairs {
					items = append(items, hclsyntax.ObjectConsItem{
						KeyExpr:   projectJSONKeyExpr(pair.Key),
						ValueExpr: projectJSONExpr(pair.Value),
					})
				}
				return &hclsyntax.ObjectConsExpr{Items: items, SrcRange: rng, OpenRange: rng}
			}
		case typ.IsTupleType() || typ.IsListType() || typ.IsSetType():
			if elems, listDiags := hcl.ExprList(expr); !listDiags.HasErrors() {
				exprs := make([]hclsyntax.Expression, 0, len(elems))
				for _, elem := range elems {
					exprs = append(exprs, projectJSONExpr(elem))
				}
				return &hclsyntax.TupleConsExpr{Exprs: exprs, SrcRange: rng, OpenRange: rng}
			}
		case typ.Equals(cty.String) && !val.IsNull():
			return projectJSONStringExpr(val.AsString(), rng)
		}
		return &hclsyntax.LiteralValueExpr{Val: val, SrcRange: rng}
	}
	if len(expr.Variables()) > 0 {
		return jsonTemplateExpr(expr, rng)
	}
	return &hclsyntax.LiteralValueExpr{Val: cty.NullVal(cty.DynamicPseudoType), SrcRange: rng}
}

// projectJSONKeyExpr renders an object-constructor key as a string literal
// at its original range, including non-identifier keys such as
// "app.properties" that native identifier syntax could not spell.
func projectJSONKeyExpr(expr hcl.Expression) hclsyntax.Expression {
	if keyVal, diags := expr.Value(nil); !diags.HasErrors() && keyVal.IsKnown() && !keyVal.IsNull() && keyVal.Type().Equals(cty.String) {
		return &hclsyntax.LiteralValueExpr{Val: keyVal, SrcRange: expr.Range()}
	}
	return projectJSONExpr(expr)
}

// projectJSONStringExpr projects one JSON string value onto the shape
// native syntax would produce for the same quoted string. Evaluating a
// JSON expression with a nil context skips template parsing, so a raw
// "${jsonencode(...)}" or "$${x}" would otherwise read as a plain
// literal; running the decoded string through ParseTemplate restores
// native semantics. A pure literal template (plain text, or escaped
// "$${x}" which unescapes to "${x}") becomes a literal value; anything
// else (interpolations, function calls, directives) keeps the parsed
// template — a TemplateWrapExpr for a single "${...}", otherwise a
// TemplateExpr — so literal readers route it to unknown_attributes
// exactly like the native twin. The projected range stays the original
// JSON range so source reads keep pointing into the authored file.
func projectJSONStringExpr(value string, rng hcl.Range) hclsyntax.Expression {
	parsed, diags := hclsyntax.ParseTemplate([]byte(value), rng.Filename, rng.Start)
	if diags.HasErrors() {
		return &hclsyntax.LiteralValueExpr{Val: cty.StringVal(value), SrcRange: rng}
	}
	switch tmpl := parsed.(type) {
	case *hclsyntax.TemplateExpr:
		if isPureLiteralTemplate(tmpl) {
			if val, valDiags := tmpl.Value(nil); !valDiags.HasErrors() && val.IsKnown() && !val.IsNull() {
				return &hclsyntax.LiteralValueExpr{Val: val, SrcRange: rng}
			}
			return &hclsyntax.LiteralValueExpr{Val: cty.StringVal(value), SrcRange: rng}
		}
		tmpl.SrcRange = rng
		return tmpl
	case *hclsyntax.TemplateWrapExpr:
		tmpl.SrcRange = rng
		return tmpl
	default:
		return &hclsyntax.LiteralValueExpr{Val: cty.StringVal(value), SrcRange: rng}
	}
}

// isPureLiteralTemplate reports whether every part of tmpl is a literal
// value, meaning the template carries no interpolation or directive.
func isPureLiteralTemplate(tmpl *hclsyntax.TemplateExpr) bool {
	for _, part := range tmpl.Parts {
		if _, ok := part.(*hclsyntax.LiteralValueExpr); !ok {
			return false
		}
	}
	return true
}

// jsonTemplateExpr builds a template whose parts are the expression's
// traversals, so Variables() reports them and literal readers reject it,
// while sourceRange against the original JSON bytes still yields the
// authored "${...}" text.
func jsonTemplateExpr(expr hcl.Expression, rng hcl.Range) hclsyntax.Expression {
	vars := expr.Variables()
	parts := make([]hclsyntax.Expression, 0, len(vars))
	for _, traversal := range vars {
		parts = append(parts, &hclsyntax.ScopeTraversalExpr{Traversal: traversal, SrcRange: rng})
	}
	if len(parts) == 0 {
		parts = append(parts, &hclsyntax.LiteralValueExpr{Val: cty.StringVal(""), SrcRange: rng})
	}
	return &hclsyntax.TemplateExpr{Parts: parts, SrcRange: rng}
}

func isHCLIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}
