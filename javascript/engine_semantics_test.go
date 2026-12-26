// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package javascript_test

import (
	"path/filepath"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
)

func TestDefaultEngineParsePathTypeScriptSemanticsAndTypes(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src", "app", "api", "health", "route.ts")
	writeTestFile(
		t,
		filePath,
		`import { NextRequest, NextResponse } from "next/server";
import express from "express";
import { SSMClient } from "@aws-sdk/client-ssm";

enum Direction {
  Up = "UP",
}

type Handler = (value: string) => string;

const app = express();
const client = new SSMClient({ region: "us-east-1" });

app.get("/health", (_req, _res) => {
  return null;
});

export async function GET(_request: NextRequest) {
  return NextResponse.json({ ok: true });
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

	assertNamedBucketContains(t, got, "enums", "Direction")
	assertNamedBucketContains(t, got, "type_aliases", "Handler")
	assertFrameworksEqual(t, got, "nextjs", "express", "aws")
	assertNestedStringSliceEqual(t, got, "nextjs", "route_verbs", []string{"GET"})
	assertNestedStringSliceEqual(t, got, "nextjs", "route_segments", []string{"api", "health"})
	assertNestedStringValue(t, got, "nextjs", "module_kind", "route")
	assertNestedStringValue(t, got, "nextjs", "runtime_boundary", "server")
	assertNestedStringSliceEqual(
		t,
		got,
		"nextjs",
		"request_response_apis",
		[]string{"NextRequest", "NextResponse"},
	)
	assertNestedStringSliceEqual(t, got, "express", "route_methods", []string{"GET"})
	assertNestedStringSliceEqual(t, got, "express", "route_paths", []string{"/health"})
	assertNestedStringSliceEqual(t, got, "express", "server_symbols", []string{"app"})
	assertNestedStringSliceEqual(t, got, "aws", "services", []string{"ssm"})
	assertNestedStringSliceEqual(t, got, "aws", "client_symbols", []string{"SSMClient"})
}

func TestDefaultEngineParsePathTSXSemanticsAndComponents(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src", "app", "[locale]", "catalog", "page.tsx")
	writeTestFile(
		t,
		filePath,
		`"use client";

import React, { useState } from "react";
import { useToolbarOverflow } from "./hooks/useToolbarOverflow";
import type { Metadata } from "next";

type User = {
  id: string;
};

export async function generateMetadata(): Promise<Metadata> {
  return { title: "Catalog" };
}

export default function CatalogPage() {
  const [open, setOpen] = useState(false);
  useToolbarOverflow();
  return <button onClick={() => setOpen(!open)}>{String(open)}</button>;
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{VariableScope: "all"})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	assertNamedBucketContains(t, got, "type_aliases", "User")
	assertNamedBucketContains(t, got, "components", "CatalogPage")
	assertFrameworksEqual(t, got, "nextjs", "react")
	assertNestedStringValue(t, got, "react", "boundary", "client")
	assertNestedStringSliceEqual(t, got, "react", "component_exports", []string{"CatalogPage"})
	assertNestedStringSliceEqual(t, got, "react", "hooks_used", []string{"useState", "useToolbarOverflow"})
	assertNestedStringValue(t, got, "nextjs", "module_kind", "page")
	assertNestedStringValue(t, got, "nextjs", "metadata_exports", "dynamic")
	assertNestedStringSliceEqual(t, got, "nextjs", "route_segments", []string{"[locale]", "catalog"})
	assertNestedStringValue(t, got, "nextjs", "runtime_boundary", "client")
}

func TestDefaultEngineParsePathJavaScriptFrameworkSemantics(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "server", "routes.jsx")
	writeTestFile(
		t,
		filePath,
		`"use client";

const express = require("express");
const vision = require("@google-cloud/vision");
const router = express.Router();

export function ToolbarButton() {
  const [open, setOpen] = useState(false);
  useToolbarOverflow();
  return open;
}

router.get("/auth/login", login);
router.post("/", createVideo);

const client = new vision.ImageAnnotatorClient();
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

	assertFrameworksEqual(t, got, "express", "gcp", "react")
	assertNestedStringSliceEqual(t, got, "express", "route_methods", []string{"GET", "POST"})
	assertNestedStringSliceEqual(t, got, "express", "route_paths", []string{"/auth/login", "/"})
	assertNestedRouteEntriesEqual(t, got, "express", []map[string]string{
		{"method": "GET", "path": "/auth/login", "handler": "login"},
		{"method": "POST", "path": "/", "handler": "createVideo"},
	})
	assertNestedStringSliceEqual(t, got, "express", "server_symbols", []string{"router"})
	assertNestedStringSliceEqual(t, got, "gcp", "services", []string{"vision"})
	assertNestedStringSliceEqual(t, got, "gcp", "client_symbols", []string{"ImageAnnotatorClient"})
	assertNestedStringValue(t, got, "react", "boundary", "client")
	assertNestedStringSliceEqual(t, got, "react", "component_exports", []string{"ToolbarButton"})
	assertNestedStringSliceEqual(t, got, "react", "hooks_used", []string{"useState", "useToolbarOverflow"})
}

func TestDefaultEngineParsePathJavaScriptHapiRouteEntriesPreserveMethodPathPairs(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "server", "routes.js")
	writeTestFile(
		t,
		filePath,
		`const Hapi = require("@hapi/hapi");

module.exports = function registerRoutes(server) {
  server.route([
    { method: "GET", path: "/health", handler: health },
    { path: "/orders/{id}", method: "POST", handler: createOrder },
    { method: "DELETE", path: "/orders/{id}", handler: deleteOrder },
    {
      method: "PUT",
      path: "/orders/{id}/metadata",
      config: {
        handler: updateMetadata,
        auth: "default"
      }
    },
  ]);
};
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

	assertFrameworksEqual(t, got, "hapi")
	assertNestedStringSliceEqual(t, got, "hapi", "route_methods", []string{"GET", "POST", "DELETE", "PUT"})
	assertNestedStringSliceEqual(t, got, "hapi", "route_paths", []string{"/health", "/orders/{id}", "/orders/{id}/metadata"})
	assertNestedRouteEntriesEqual(t, got, "hapi", []map[string]string{
		{"method": "GET", "path": "/health", "handler": "health"},
		{"method": "POST", "path": "/orders/{id}", "handler": "createOrder"},
		{"method": "DELETE", "path": "/orders/{id}", "handler": "deleteOrder"},
		{"method": "PUT", "path": "/orders/{id}/metadata", "handler": "updateMetadata"},
	})
}

func TestDefaultEngineParsePathJavaScriptDocstringsAndMethodKinds(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "runtime_surface.js")
	writeTestFile(
		t,
		filePath,
		`/** Documented utility. */
function documented(value) {
  return value;
}

class Counter {
  get count() {
    return 1;
  }

  set count(value) {
    this._count = value;
  }

  async load() {
    return Promise.resolve(this.count);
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

	documented := findNamedBucketItem(t, got, "functions", "documented")
	assertStringFieldValue(t, documented, "docstring", "Documented utility.")

	countItems := findAllNamedBucketItems(t, got, "functions", "count")
	if len(countItems) != 2 {
		t.Fatalf("functions.count entries = %#v, want 2 items", countItems)
	}
	assertStringFieldValue(t, countItems[0], "type", "getter")
	assertStringFieldValue(t, countItems[1], "type", "setter")

	load := findNamedBucketItem(t, got, "functions", "load")
	assertStringFieldValue(t, load, "type", "async")
}

func TestDefaultEngineParsePathJavaScriptGeneratorFunctions(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "generator.js")
	writeTestFile(
		t,
		filePath,
		`function* createIds() {
  yield 1;
}

const buildIds = function* buildIds() {
  yield 2;
};

class Registry {
  *iterate() {
    yield 3;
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

	createIDs := findNamedBucketItem(t, got, "functions", "createIds")
	assertStringFieldValue(t, createIDs, "type", "generator")
	assertStringFieldValue(t, createIDs, "semantic_kind", "generator")

	buildIDs := findNamedBucketItem(t, got, "functions", "buildIds")
	assertStringFieldValue(t, buildIDs, "type", "generator")
	assertStringFieldValue(t, buildIDs, "semantic_kind", "generator")

	iterate := findNamedBucketItem(t, got, "functions", "iterate")
	assertStringFieldValue(t, iterate, "type", "generator")
	assertStringFieldValue(t, iterate, "semantic_kind", "generator")
}
