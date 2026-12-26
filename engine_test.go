// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"path/filepath"
	"testing"
)

func TestDefaultEngineParsePathPython(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "service.py")
	writeTestFile(
		t,
		filePath,
		`import os

class Greeter:
    pass

def hello(name):
    value = os.path.join(name, "child")
    return value

hello("world")
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{VariableScope: "all"})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	if got["path"] != filePath {
		t.Fatalf("path = %#v, want %#v", got["path"], filePath)
	}
	if got["repo_path"] != repoRoot {
		t.Fatalf("repo_path = %#v, want %#v", got["repo_path"], repoRoot)
	}
	if got["lang"] != "python" {
		t.Fatalf("lang = %#v, want %#v", got["lang"], "python")
	}
	if got["is_dependency"] != false {
		t.Fatalf("is_dependency = %#v, want %#v", got["is_dependency"], false)
	}

	assertNamedBucketContains(t, got, "functions", "hello")
	assertNamedBucketContains(t, got, "classes", "Greeter")
	assertNamedBucketContains(t, got, "variables", "value")
	assertNamedBucketContains(t, got, "imports", "os")
	assertNamedBucketContains(t, got, "function_calls", "join")
}

func TestDefaultEngineParsePathPythonNotebook(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "analysis.ipynb")
	writeTestFile(
		t,
		filePath,
		`{
  "cells": [
    {
      "cell_type": "markdown",
      "metadata": {},
      "source": [
        "# Notebook title"
      ]
    },
    {
      "cell_type": "code",
      "execution_count": 1,
      "metadata": {},
      "outputs": [],
      "source": [
        "import os\n",
        "\n",
        "class NotebookGreeter:\n",
        "    pass\n",
        "\n",
        "def hello(name):\n",
        "    return os.path.join(name, \"child\")\n",
        "\n",
        "hello(\"world\")\n"
      ]
    }
  ],
  "metadata": {},
  "nbformat": 4,
  "nbformat_minor": 5
}
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{VariableScope: "all"})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	if got["lang"] != "python" {
		t.Fatalf("lang = %#v, want %#v", got["lang"], "python")
	}
	assertNamedBucketContains(t, got, "functions", "hello")
	assertNamedBucketContains(t, got, "classes", "NotebookGreeter")
	assertNamedBucketContains(t, got, "imports", "os")
	assertNamedBucketContains(t, got, "function_calls", "join")
}

func TestDefaultEngineParsePathGo(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "main.go")
	writeTestFile(
		t,
		filePath,
		`package main

import "fmt"

type Reader interface {
	Read(p []byte) (n int, err error)
}

type Point struct {
	X int
}

var Version = "1.0.0"

func Greet(name string) string {
	fmt.Println(name)
	return name
}
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	if got["lang"] != "go" {
		t.Fatalf("lang = %#v, want %#v", got["lang"], "go")
	}

	assertNamedBucketContains(t, got, "functions", "Greet")
	assertNamedBucketContains(t, got, "interfaces", "Reader")
	assertNamedBucketContains(t, got, "structs", "Point")
	assertNamedBucketContains(t, got, "variables", "Version")
	assertNamedBucketContains(t, got, "imports", "fmt")
	assertNamedBucketContains(t, got, "function_calls", "Println")
}

func TestDefaultEngineParsePathJavaScript(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "sample.js")
	writeTestFile(
		t,
		filePath,
		`import fs from "node:fs";

class Greeter {
  greet(name) {
    return name;
  }
}

const version = "1.0.0";

function hello(value) {
  return fs.readFileSync(value);
}
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	if got["lang"] != "javascript" {
		t.Fatalf("lang = %#v, want %#v", got["lang"], "javascript")
	}

	assertNamedBucketContains(t, got, "functions", "hello")
	assertNamedBucketContains(t, got, "classes", "Greeter")
	assertNamedBucketContains(t, got, "variables", "version")
	assertBucketContainsFieldValue(t, got, "imports", "source", "node:fs")
	assertNamedBucketContains(t, got, "function_calls", "readFileSync")
}

func TestDefaultEngineParsePathTypeScript(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "sample.ts")
	writeTestFile(
		t,
		filePath,
		`import { readFileSync } from "fs";

interface Reader {
  read(path: string): string;
}

class ConfigReader implements Reader {
  read(path: string): string {
    return readFileSync(path, "utf-8");
  }
}

const version = "1.0.0";

function hello(value: string): string {
  return value;
}
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	if got["lang"] != "typescript" {
		t.Fatalf("lang = %#v, want %#v", got["lang"], "typescript")
	}

	assertNamedBucketContains(t, got, "functions", "hello")
	assertNamedBucketContains(t, got, "classes", "ConfigReader")
	assertNamedBucketContains(t, got, "variables", "version")
	assertBucketContainsFieldValue(t, got, "imports", "name", "readFileSync")
	assertBucketContainsFieldValue(t, got, "imports", "source", "fs")
	assertNamedBucketContains(t, got, "function_calls", "readFileSync")
	assertNamedBucketContains(t, got, "interfaces", "Reader")
}

func TestDefaultEngineParsePathRawText(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "templates", "config.cfg.j2")
	writeTestFile(
		t,
		filePath,
		`apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ .Values.name }}
`,
	)

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	if got["lang"] != "config_template" {
		t.Fatalf("lang = %#v, want %#v", got["lang"], "config_template")
	}
	assertEmptyNamedBucket(t, got, "functions")
	assertEmptyNamedBucket(t, got, "classes")
	assertEmptyNamedBucket(t, got, "variables")
	assertEmptyNamedBucket(t, got, "imports")
	assertEmptyNamedBucket(t, got, "function_calls")
	if got["artifact_type"] != "generic_config_template" {
		t.Fatalf("artifact_type = %#v, want %#v", got["artifact_type"], "generic_config_template")
	}
	if got["template_dialect"] != "jinja" {
		t.Fatalf("template_dialect = %#v, want %#v", got["template_dialect"], "jinja")
	}
	iacRelevant, ok := got["iac_relevant"].(bool)
	if !ok {
		t.Fatalf("iac_relevant = %T, want bool", got["iac_relevant"])
	}
	if !iacRelevant {
		t.Fatalf("iac_relevant = %#v, want true", got["iac_relevant"])
	}
}
