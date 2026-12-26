// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package php_test

import (
	"path/filepath"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathPHPEmitsStaticMethodReceiverMetadata(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "static_calls.php")
	parsertest.WriteFile(
		t,
		filePath,
		`<?php
namespace Demo;

class Logger {
    public static function warn(string $message): void {}
}

class Config {
    public function run(): void {
        Logger::warn("warn");
        \Demo\Logger::warn("namespaced");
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

	warnCall := parsertest.AssertBucketItemByName(t, got, "function_calls", "warn")
	parsertest.AssertStringFieldValue(t, warnCall, "full_name", "Logger.warn")
	parsertest.AssertStringFieldValue(t, warnCall, "inferred_obj_type", "Logger")

	namespacedCall := parsertest.AssertBucketItemByFieldValue(t, got, "function_calls", "full_name", "Demo\\Logger.warn")
	parsertest.AssertStringFieldValue(t, namespacedCall, "name", "warn")
	parsertest.AssertStringFieldValue(t, namespacedCall, "inferred_obj_type", "Demo\\Logger")
}

func TestDefaultEngineParsePathPHPEmitsNullsafeReceiverMetadata(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "nullsafe_calls.php")
	parsertest.WriteFile(
		t,
		filePath,
		`<?php
class Service {
    public function info(string $message): void {}
}

class Session {
    public Service $service;
}

class Config {
    public function run(string $message): void {
        $session = new Session();
        $session?->service?->info($message);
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

	sessionItem := parsertest.AssertBucketItemByName(t, got, "variables", "$session")
	parsertest.AssertStringFieldValue(t, sessionItem, "type", "Session")

	infoCall := parsertest.AssertBucketItemByFieldValue(t, got, "function_calls", "full_name", "$session->service.info")
	parsertest.AssertStringFieldValue(t, infoCall, "name", "info")
	parsertest.AssertStringFieldValue(t, infoCall, "inferred_obj_type", "Service")
}

func TestDefaultEngineParsePathPHPInfersTypedThisPropertyReceiverCalls(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "typed_property_calls.php")
	parsertest.WriteFile(
		t,
		filePath,
		`<?php
class Service {
    public function info(string $message): void {}
}

class Config {
    private Service $service;

    public function run(string $message): void {
        $this->service->info($message);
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

	infoCall := parsertest.AssertBucketItemByFieldValue(t, got, "function_calls", "full_name", "$this->service.info")
	parsertest.AssertStringFieldValue(t, infoCall, "name", "info")
	parsertest.AssertStringFieldValue(t, infoCall, "inferred_obj_type", "Service")
}

func TestDefaultEngineParsePathPHPEmitsPropertyTypeInferenceFromDeclaration(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "typed_properties.php")
	parsertest.WriteFile(
		t,
		filePath,
		`<?php
class Config {
    private string $env;
    private ?Service $service = null;
    private bool $debug = false;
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

	envItem := parsertest.AssertBucketItemByName(t, got, "variables", "$env")
	parsertest.AssertStringFieldValue(t, envItem, "type", "string")

	serviceItem := parsertest.AssertBucketItemByName(t, got, "variables", "$service")
	parsertest.AssertStringFieldValue(t, serviceItem, "type", "Service")

	debugItem := parsertest.AssertBucketItemByName(t, got, "variables", "$debug")
	parsertest.AssertStringFieldValue(t, debugItem, "type", "bool")
}

func TestDefaultEngineParsePathPHPEmitsCallContextLineMetadata(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "context.php")
	parsertest.WriteFile(
		t,
		filePath,
		`<?php
class Demo {
    public function run(string $message): void {
        greet($message);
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

	greetCall := parsertest.AssertBucketItemByName(t, got, "function_calls", "greet")
	assertCallContextTuple(t, greetCall, "run", "method_declaration", 3)
}

func TestDefaultEngineParsePathPHPMultilineArgumentsAndContextLineMetadata(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "multiline.php")
	parsertest.WriteFile(
		t,
		filePath,
		`<?php

class Demo {
    public function build(
        string $name,
        array $options = [
            'flags' => ['cache' => true, 'retry' => false],
        ],
    ): void {
        render(
            title: "Hello",
            options: [
                'greeting' => greet($name),
                'service' => $this->service,
            ],
        );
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

	functionItem := parsertest.AssertBucketItemByName(t, got, "functions", "build")
	parsertest.AssertStringSliceEquals(t, functionItem, "parameters", []string{"$name", "$options"})

	renderCall := parsertest.AssertBucketItemByName(t, got, "function_calls", "render")
	parsertest.AssertStringSliceEquals(
		t,
		renderCall,
		"args",
		[]string{
			`title: "Hello"`,
			`options: [
                'greeting' => greet($name),
                'service' => $this->service,
            ]`,
		},
	)
	assertCallContextTuple(t, renderCall, "build", "method_declaration", 4)
}

// TestDefaultEngineParsePathPHPEndLineSpansDeclarations pins that PHP
// declarations record their full span: end_line is the declaration's last
// line, not a copy of line_number (#7641). The reducer uses the span to find
// the function containing a call, so a single-line span drops every in-function
// call's caller.
func TestDefaultEngineParsePathPHPEndLineSpansDeclarations(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "end_line.php")
	parsertest.WriteFile(
		t,
		filePath,
		`<?php
function topLevel() {
    $x = 1;
    return $x;
}

class Service {
    public function run() {
        return 1;
    }
}

interface HasRun {
    public function run();
}

trait Helper {
    public function help() {
        return 2;
    }
}

$obj = new class {
    public function init() {
        return 3;
    }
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

	topLevel := parsertest.AssertFunctionByNameAndClass(t, got, "topLevel", "")
	parsertest.AssertIntFieldValue(t, topLevel, "line_number", 2)
	parsertest.AssertIntFieldValue(t, topLevel, "end_line", 5)

	service := parsertest.AssertBucketItemByName(t, got, "classes", "Service")
	parsertest.AssertIntFieldValue(t, service, "line_number", 7)
	parsertest.AssertIntFieldValue(t, service, "end_line", 11)

	run := parsertest.AssertFunctionByNameAndClass(t, got, "run", "Service")
	parsertest.AssertIntFieldValue(t, run, "line_number", 8)
	parsertest.AssertIntFieldValue(t, run, "end_line", 10)

	iface := parsertest.AssertBucketItemByName(t, got, "interfaces", "HasRun")
	parsertest.AssertIntFieldValue(t, iface, "line_number", 13)
	parsertest.AssertIntFieldValue(t, iface, "end_line", 15)

	helper := parsertest.AssertBucketItemByName(t, got, "traits", "Helper")
	parsertest.AssertIntFieldValue(t, helper, "line_number", 17)
	parsertest.AssertIntFieldValue(t, helper, "end_line", 21)

	help := parsertest.AssertFunctionByNameAndClass(t, got, "help", "Helper")
	parsertest.AssertIntFieldValue(t, help, "line_number", 18)
	parsertest.AssertIntFieldValue(t, help, "end_line", 20)

	anon := parsertest.AssertBucketItemByName(t, got, "classes", "anonymous_class_23")
	parsertest.AssertIntFieldValue(t, anon, "line_number", 23)
	parsertest.AssertIntFieldValue(t, anon, "end_line", 27)
}
