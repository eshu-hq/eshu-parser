// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package java_test

import (
	"path/filepath"
	"testing"

	parser "github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathJavaEmitsDeadCodeRootKinds(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/CLI.java")
	writeJavaTestFile(t, filePath, `package example;

public class CLI implements AutoCloseable {
    public CLI(String url) {
        this.url = url;
    }

    public static void main(String[] args) {
        new CLI(args[0]).close();
    }

    @Override
    public void close() {
    }

    private void helper() {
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

	parsertest.AssertStringSliceContains(t, parsertest.AssertBucketItemByName(t, got, "functions", "CLI"), "dead_code_root_kinds", "java.constructor")
	parsertest.AssertStringSliceContains(t, parsertest.AssertBucketItemByName(t, got, "functions", "main"), "dead_code_root_kinds", "java.main_method")
	parsertest.AssertStringSliceContains(t, parsertest.AssertBucketItemByName(t, got, "functions", "close"), "dead_code_root_kinds", "java.override_method")
	if _, ok := parsertest.AssertBucketItemByName(t, got, "functions", "helper")["dead_code_root_kinds"]; ok {
		t.Fatalf("helper dead_code_root_kinds present, want absent")
	}
}

func TestDefaultEngineParsePathJavaMarksAntTaskSettersAsRoots(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/FindMainClass.java")
	writeJavaTestFile(t, filePath, `package example;

import java.io.File;

import org.apache.tools.ant.Task;

public class FindMainClass extends Task {
    private File classesRoot;

    public void setClassesRoot(File classesRoot) {
        this.classesRoot = classesRoot;
    }

    public void setup(File classesRoot) {
        this.classesRoot = classesRoot;
    }

    private void helper() {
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

	parsertest.AssertStringSliceContains(t, parsertest.AssertBucketItemByName(t, got, "functions", "setClassesRoot"), "dead_code_root_kinds", "java.ant_task_setter")
	if _, ok := parsertest.AssertBucketItemByName(t, got, "functions", "setup")["dead_code_root_kinds"]; ok {
		t.Fatalf("setup dead_code_root_kinds present, want absent")
	}
	if _, ok := parsertest.AssertBucketItemByName(t, got, "functions", "helper")["dead_code_root_kinds"]; ok {
		t.Fatalf("helper dead_code_root_kinds present, want absent")
	}
}

func TestDefaultEngineParsePathJavaMarksGradleRoots(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/BootPlugin.java")
	writeJavaTestFile(t, filePath, `package example;

import org.gradle.api.Action;
import org.gradle.api.DefaultTask;
import org.gradle.api.Plugin;
import org.gradle.api.Project;
import org.gradle.api.provider.Property;
import org.gradle.api.tasks.Input;
import org.gradle.api.tasks.Internal;
import org.gradle.api.tasks.TaskAction;

public class BootPlugin implements Plugin<Project> {
    public void apply(Project project) {
    }

    public void helper(Project project) {
    }
}

public class BootExtension {
    public void buildInfo() {
    }

    public void buildInfo(Action<BuildInfo> action) {
    }

    private void configureBuildInfoTask(BuildInfo task) {
    }
}

public class DockerSpec {
    public void publishRegistry(Action<RegistrySpec> action) {
    }

    private void normalize() {
    }
}

public class BootBuildImage extends DefaultTask {
    @TaskAction
    public void buildImage() {
    }

    public void docker(Action<DockerSpec> action) {
    }

    private void helper() {
    }
}

public class InternalHelper {
    public void unused() {
    }
}

public abstract class BuildInfoProperties {
    @Internal
    public abstract Property<String> getGroup();

    @Input
    String getGroupIfNotExcluded() {
        return null;
    }

    public void ordinaryPublicMethod() {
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

	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "apply", "BootPlugin"), "dead_code_root_kinds", "java.gradle_plugin_apply")
	if _, ok := parsertest.AssertFunctionByNameAndClass(t, got, "helper", "BootPlugin")["dead_code_root_kinds"]; ok {
		t.Fatalf("BootPlugin.helper dead_code_root_kinds present, want absent")
	}
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "buildInfo", "BootExtension"), "dead_code_root_kinds", "java.gradle_dsl_public_method")
	if _, ok := parsertest.AssertFunctionByNameAndClass(t, got, "configureBuildInfoTask", "BootExtension")["dead_code_root_kinds"]; ok {
		t.Fatalf("BootExtension.configureBuildInfoTask dead_code_root_kinds present, want absent")
	}
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "publishRegistry", "DockerSpec"), "dead_code_root_kinds", "java.gradle_dsl_public_method")
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "buildImage", "BootBuildImage"), "dead_code_root_kinds", "java.gradle_task_action")
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "docker", "BootBuildImage"), "dead_code_root_kinds", "java.gradle_dsl_public_method")
	if _, ok := parsertest.AssertFunctionByNameAndClass(t, got, "unused", "InternalHelper")["dead_code_root_kinds"]; ok {
		t.Fatalf("InternalHelper.unused dead_code_root_kinds present, want absent")
	}
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "getGroup", "BuildInfoProperties"), "dead_code_root_kinds", "java.gradle_task_property")
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "getGroupIfNotExcluded", "BuildInfoProperties"), "dead_code_root_kinds", "java.gradle_task_property")
	if _, ok := parsertest.AssertFunctionByNameAndClass(t, got, "ordinaryPublicMethod", "BuildInfoProperties")["dead_code_root_kinds"]; ok {
		t.Fatalf("BuildInfoProperties.ordinaryPublicMethod dead_code_root_kinds present, want absent")
	}
}

func TestDefaultEngineParsePathJavaEmitsMethodReferenceCalls(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/BootExtension.java")
	writeJavaTestFile(t, filePath, `package example;

public class BootExtension {
    public void buildInfo() {
        tasks.register("bootBuildInfo", BuildInfo.class, this::configureBuildInfoTask);
        project.provider(this::determineArtifactBaseName);
    }

    private void configureBuildInfoTask(BuildInfo task) {
    }

    private String determineArtifactBaseName() {
        return "demo";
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

	configure := parsertest.AssertBucketItemByName(t, got, "function_calls", "configureBuildInfoTask")
	parsertest.AssertStringFieldValue(t, configure, "call_kind", "java.method_reference")
	parsertest.AssertStringFieldValue(t, configure, "full_name", "this.configureBuildInfoTask")
	parsertest.AssertStringFieldValue(t, configure, "class_context", "BootExtension")

	determine := parsertest.AssertBucketItemByName(t, got, "function_calls", "determineArtifactBaseName")
	parsertest.AssertStringFieldValue(t, determine, "call_kind", "java.method_reference")
	parsertest.AssertStringFieldValue(t, determine, "full_name", "this.determineArtifactBaseName")
	parsertest.AssertStringFieldValue(t, determine, "class_context", "BootExtension")
}

func TestDefaultEngineParsePathJavaEmitsTypedMethodReferenceMetadata(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/BootZipCopyAction.java")
	writeJavaTestFile(t, filePath, `package example;

public class BootZipCopyAction {
    void run(CopyActionProcessingStream copyActions) {
        Processor processor = new Processor();
        copyActions.process(processor::process);
    }

    private static final class Processor {
        void process(FileCopyDetails details) {
        }

        void helper() {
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

	processCall := assertJavaFunctionCallByNameAndKind(t, got, "process", "java.method_reference")
	parsertest.AssertStringFieldValue(t, processCall, "call_kind", "java.method_reference")
	parsertest.AssertStringFieldValue(t, processCall, "full_name", "processor.process")
	parsertest.AssertStringFieldValue(t, processCall, "inferred_obj_type", "Processor")
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "process", "Processor"), "dead_code_root_kinds", "java.method_reference_target")
	if _, ok := parsertest.AssertFunctionByNameAndClass(t, got, "helper", "Processor")["dead_code_root_kinds"]; ok {
		t.Fatalf("helper dead_code_root_kinds present, want absent")
	}
}

func TestDefaultEngineParsePathJavaMarksDeclaredTypeMethodReferenceTargets(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "src/main/java/example/ProcessorPipeline.java")
	writeJavaTestFile(t, filePath, `package example;

import java.util.stream.Stream;

public class ProcessorPipeline {
    void run(Stream<Processor> processors) {
        processors.forEach(Processor::process);
        processors.forEach(MissingProcessor::process);
    }
}

final class Processor {
    void process() {
    }

    void helper() {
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

	processCall := assertJavaFunctionCallByNameAndKind(t, got, "process", "java.method_reference")
	parsertest.AssertStringFieldValue(t, processCall, "full_name", "Processor.process")
	parsertest.AssertStringSliceContains(t, parsertest.AssertFunctionByNameAndClass(t, got, "process", "Processor"), "dead_code_root_kinds", "java.method_reference_target")
	if _, ok := parsertest.AssertFunctionByNameAndClass(t, got, "helper", "Processor")["dead_code_root_kinds"]; ok {
		t.Fatalf("helper dead_code_root_kinds present, want absent")
	}
}
