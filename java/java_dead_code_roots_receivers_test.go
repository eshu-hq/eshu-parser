// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package java_test

import (
	"path/filepath"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathJavaMarksInterfaceEnumAndRecordMethodReferenceTargets(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/DeclaredTypes.java")
	writeJavaTestFile(t, filePath, `package example;

import java.util.stream.Stream;

interface ProcessorContract {
    default void run(Stream<InterfaceProcessor> processors) {
        processors.forEach(InterfaceProcessor::process);
    }
}

interface InterfaceProcessor {
    void process();
}

enum EnumProcessor {
    INSTANCE;

    void process() {
    }
}

record RecordProcessor() {
    void process() {
    }
}

final class Pipeline {
    void run(Stream<EnumProcessor> enums, Stream<RecordProcessor> records) {
        enums.forEach(EnumProcessor::process);
        records.forEach(RecordProcessor::process);
    }
}
`)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "process", "InterfaceProcessor"), "dead_code_root_kinds", "java.method_reference_target")
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "process", "EnumProcessor"), "dead_code_root_kinds", "java.method_reference_target")
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "process", "RecordProcessor"), "dead_code_root_kinds", "java.method_reference_target")
}

func TestDefaultEngineParsePathJavaDoesNotMarkDuplicateDeclaredTypeMethodReferenceTargets(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/DuplicateTypes.java")
	writeJavaTestFile(t, filePath, `package example;

import java.util.stream.Stream;

final class First {
    static final class Processor {
        void process() {
        }
    }
}

final class Second {
    static final class Processor {
        void process() {
        }
    }
}

final class Pipeline {
    void run(Stream<Processor> processors) {
        processors.forEach(Processor::process);
    }
}
`)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	for _, item := range javaFunctionsByNameAndClass(t, got, "process", "Processor") {
		if item["dead_code_root_kinds"] != nil {
			t.Fatalf("duplicate Processor.process dead_code_root_kinds = %#v, want nil", item["dead_code_root_kinds"])
		}
	}
}

func assertJavaFunctionCallByNameAndKind(t *testing.T, payload map[string]any, name string, kind string) map[string]any {
	t.Helper()

	items, ok := payload["function_calls"].([]map[string]any)
	if !ok {
		t.Fatalf("function_calls = %T, want []map[string]any", payload["function_calls"])
	}
	for _, item := range items {
		itemName, _ := item["name"].(string)
		callKind, _ := item["call_kind"].(string)
		if itemName == name && callKind == kind {
			return item
		}
	}
	t.Fatalf("function_calls missing name %q with call_kind %q in %#v", name, kind, items)
	return nil
}

func javaFunctionsByNameAndClass(t *testing.T, payload map[string]any, name string, classContext string) []map[string]any {
	t.Helper()

	functions, ok := payload["functions"].([]map[string]any)
	if !ok {
		t.Fatalf("functions = %T, want []map[string]any", payload["functions"])
	}
	var matches []map[string]any
	for _, function := range functions {
		functionName, _ := function["name"].(string)
		functionClassContext, _ := function["class_context"].(string)
		if functionName == name && functionClassContext == classContext {
			matches = append(matches, function)
		}
	}
	if len(matches) == 0 {
		t.Fatalf("functions missing name %q with class_context %q in %#v", name, classContext, functions)
	}
	return matches
}

func TestDefaultEngineParsePathJavaInfersLocalReceiverTypes(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/CLI.java")
	writeJavaTestFile(t, filePath, `package example;

public class CLI {
    public static int run(String auth) {
        CLIConnectionFactory factory = new CLIConnectionFactory().noCertificateCheck(false);
        factory.basicAuth(auth);
        return 0;
    }
}

public class CLIConnectionFactory {
    public CLIConnectionFactory noCertificateCheck(boolean value) {
        return this;
    }

    public CLIConnectionFactory basicAuth(String userInfo) {
        return this;
    }
}
`)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	noCertificateCheck := parsertest.AssertBucketItemByName(t, got, "function_calls", "noCertificateCheck")
	parsertest.AssertStringFieldValue(t, noCertificateCheck, "inferred_obj_type", "CLIConnectionFactory")
	parsertest.AssertIntFieldValue(t, noCertificateCheck, "argument_count", 1)
	basicAuth := parsertest.AssertBucketItemByName(t, got, "function_calls", "basicAuth")
	parsertest.AssertStringFieldValue(t, basicAuth, "inferred_obj_type", "CLIConnectionFactory")
	parsertest.AssertIntFieldValue(t, basicAuth, "argument_count", 1)
	parsertest.AssertIntFieldValue(t, parsertest.AssertBucketItemByName(t, got, "functions", "basicAuth"), "parameter_count", 1)
}

func TestDefaultEngineParsePathJavaAddsClassContextToUnqualifiedMethodCalls(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/JavaPluginAction.java")
	writeJavaTestFile(t, filePath, `package example;

public class JavaPluginAction {
    private void configureAdditionalMetadataLocations(Project project) {
    }

    private static final class AdditionalMetadataLocationsConfigurer implements Action<Task> {
        public void execute(Task task) {
            configureAdditionalMetadataLocations((JavaCompile) task);
        }

        private void configureAdditionalMetadataLocations(JavaCompile compile) {
        }
    }
}
`)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("parser.DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	call := parsertest.AssertBucketItemByName(t, got, "function_calls", "configureAdditionalMetadataLocations")
	parsertest.AssertStringFieldValue(t, call, "class_context", "AdditionalMetadataLocationsConfigurer")
}
