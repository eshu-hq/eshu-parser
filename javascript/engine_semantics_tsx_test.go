// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package javascript_test

import (
	"path/filepath"
	"reflect"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
)

func TestDefaultEngineParsePathJSXStatelessComponentSemantics(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "components", "HeroBanner.jsx")
	writeTestFile(
		t,
		filePath,
		`export function HeroBanner() {
  return <section className="hero">Catalog</section>;
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertNamedBucketContains(t, got, "components", "HeroBanner")
	assertFrameworksEqual(t, got, "react")
	assertNestedStringValue(t, got, "react", "boundary", "shared")
	assertNestedStringSliceEqual(t, got, "react", "component_exports", []string{"HeroBanner"})
	assertNestedStringSliceEqual(t, got, "react", "hooks_used", []string{})
}

func TestDefaultEngineParsePathTypeScriptDecoratorAndGenericParity(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src", "decorators.ts")
	writeTestFile(
		t,
		filePath,
		`@sealed
class Demo<T> {}

function identity<T>(value: T): T {
  return value;
}

type Box<T> = { value: T };
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertNamedBucketContains(t, got, "classes", "Demo")
	assertNamedBucketContains(t, got, "functions", "identity")
	assertNamedBucketContains(t, got, "type_aliases", "Box")

	demoClass := findNamedBucketItem(t, got, "classes", "Demo")
	classDecorators, ok := demoClass["decorators"].([]string)
	if !ok {
		t.Fatalf("classes.Demo.decorators = %T, want []string", demoClass["decorators"])
	}
	if !reflect.DeepEqual(classDecorators, []string{"@sealed"}) {
		t.Fatalf("classes.Demo.decorators = %#v, want []string{\"@sealed\"}", classDecorators)
	}
	assertStringSliceFieldValue(t, demoClass, "type_parameters", []string{"T"})

	identityFn := findNamedBucketItem(t, got, "functions", "identity")
	functionDecorators, ok := identityFn["decorators"].([]string)
	if !ok {
		t.Fatalf("functions.identity.decorators = %T, want []string", identityFn["decorators"])
	}
	if len(functionDecorators) != 0 {
		t.Fatalf("functions.identity.decorators = %#v, want []", functionDecorators)
	}
	assertStringSliceFieldValue(t, identityFn, "type_parameters", []string{"T"})

	boxAlias := findNamedBucketItem(t, got, "type_aliases", "Box")
	assertStringSliceFieldValue(t, boxAlias, "type_parameters", []string{"T"})
}

func TestDefaultEngineParsePathTSXJSXComponentUsageParity(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src", "Widget.tsx")
	writeTestFile(
		t,
		filePath,
		`type WidgetProps = {
  label: string;
};

function ToolbarButton({ label }: WidgetProps) {
  return <button>{label}</button>;
}

export function WidgetPage() {
  return <ToolbarButton label="hello" />;
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertNamedBucketContains(t, got, "type_aliases", "WidgetProps")
	assertNamedBucketContains(t, got, "function_calls", "ToolbarButton")
}

func TestDefaultEngineParsePathTSXClassComponentParity(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src", "LegacyWidget.tsx")
	writeTestFile(
		t,
		filePath,
		`import React from "react";

type LegacyWidgetProps = {
  title: string;
};

export class LegacyWidget extends React.Component<LegacyWidgetProps> {
  render() {
    return <section>{this.props.title}</section>;
  }
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertNamedBucketContains(t, got, "classes", "LegacyWidget")
	assertNamedBucketContains(t, got, "functions", "render")
	assertNamedBucketContains(t, got, "type_aliases", "LegacyWidgetProps")
}

func findNamedBucketItem(t *testing.T, payload map[string]any, key string, name string) map[string]any {
	t.Helper()

	items, ok := payload[key].([]map[string]any)
	if !ok {
		t.Fatalf("%s = %T, want []map[string]any", key, payload[key])
	}
	for _, item := range items {
		itemName, _ := item["name"].(string)
		if itemName == name {
			return item
		}
	}
	t.Fatalf("%s missing item with name %q", key, name)
	return nil
}

func findAllNamedBucketItems(t *testing.T, payload map[string]any, key string, name string) []map[string]any {
	t.Helper()

	items, ok := payload[key].([]map[string]any)
	if !ok {
		t.Fatalf("%s = %T, want []map[string]any", key, payload[key])
	}
	matches := make([]map[string]any, 0)
	for _, item := range items {
		itemName, _ := item["name"].(string)
		if itemName == name {
			matches = append(matches, item)
		}
	}
	return matches
}

func assertFrameworksEqual(t *testing.T, payload map[string]any, want ...string) {
	t.Helper()

	semantics := frameworkSemanticsMap(t, payload)
	got, ok := semantics["frameworks"].([]string)
	if !ok {
		t.Fatalf("framework_semantics.frameworks = %T, want []string", semantics["frameworks"])
	}
	if want == nil {
		want = []string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("frameworks = %#v, want %#v", got, want)
	}
}

func assertNestedStringValue(t *testing.T, payload map[string]any, section string, key string, want string) {
	t.Helper()

	nested := nestedSemanticsSection(t, payload, section)
	got, ok := nested[key].(string)
	if !ok {
		t.Fatalf("framework_semantics.%s.%s = %T, want string", section, key, nested[key])
	}
	if got != want {
		t.Fatalf("framework_semantics.%s.%s = %#v, want %#v", section, key, got, want)
	}
}

func assertNestedStringSliceEqual(
	t *testing.T,
	payload map[string]any,
	section string,
	key string,
	want []string,
) {
	t.Helper()

	nested := nestedSemanticsSection(t, payload, section)
	got, ok := nested[key].([]string)
	if !ok {
		t.Fatalf("framework_semantics.%s.%s = %T, want []string", section, key, nested[key])
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("framework_semantics.%s.%s = %#v, want %#v", section, key, got, want)
	}
}

func assertNestedRouteEntriesEqual(
	t *testing.T,
	payload map[string]any,
	section string,
	want []map[string]string,
) {
	t.Helper()

	nested := nestedSemanticsSection(t, payload, section)
	raw, ok := nested["route_entries"].([]map[string]string)
	if !ok {
		t.Fatalf("framework_semantics.%s.route_entries = %T, want []map[string]string", section, nested["route_entries"])
	}
	if !reflect.DeepEqual(raw, want) {
		t.Fatalf("framework_semantics.%s.route_entries = %#v, want %#v", section, raw, want)
	}
}

func TestDetectExpressSemanticRequiresImport(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src", "hooks", "useGraphFilters.js")
	writeTestFile(
		t,
		filePath,
		`import React, { useState, useMemo, useEffect } from "react";

const urlSearchParams = new URLSearchParams(window.location.search);
const searchParams = Object.fromEntries(urlSearchParams.entries());
const cookies = document.cookie;

function getFilters() {
  urlSearchParams.get("soldDateRange");
  searchParams.get("year");
  cookies.get("soldDate");
  searchParams.delete("year");
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	// Without an express import, no express framework should be detected.
	assertFrameworksEqual(t, got, "react")
	semantics := frameworkSemanticsMap(t, got)
	if _, ok := semantics["express"]; ok {
		t.Fatal("express section present without express import, want absent")
	}
}

func frameworkSemanticsMap(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()

	semantics, ok := payload["framework_semantics"].(map[string]any)
	if !ok {
		t.Fatalf("framework_semantics = %T, want map[string]any", payload["framework_semantics"])
	}
	return semantics
}

func nestedSemanticsSection(t *testing.T, payload map[string]any, section string) map[string]any {
	t.Helper()

	semantics := frameworkSemanticsMap(t, payload)
	nested, ok := semantics[section].(map[string]any)
	if !ok {
		t.Fatalf("framework_semantics.%s = %T, want map[string]any", section, semantics[section])
	}
	return nested
}
