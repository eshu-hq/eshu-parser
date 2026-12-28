// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package csharp_test

import (
	"path/filepath"
	"testing"

	"github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathCSharpPreservesFullNameAndInfersReceiverTypes(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	sourcePath := filepath.Join(repoRoot, "Service1.cs")
	parsertest.WriteFile(
		t,
		sourcePath,
		`using System;
using System.ComponentModel;
using System.ServiceProcess;

namespace Demo {
    public class WorkerService {
        public void Run() {}
        public void RunGeneric<T>(T item) {}
    }

    public class Service1 : ServiceBase {
        private System.ComponentModel.IContainer components = null;
        private readonly WorkerService _svc;
        public WorkerService PropSvc { get; }

        public Service1(WorkerService svc) {
            _svc = svc;
            PropSvc = svc;
        }

        protected override void Dispose(bool disposing) {
            if (disposing && (components != null)) {
                components.Dispose();
            }
            components?.Dispose();
            this.Helper();
            Helper();
            base.Dispose(disposing);
        }

        public void Execute(WorkerService paramSvc) {
            WorkerService localSvc = new WorkerService();
            var varSvc = new WorkerService();
            var unknownSvc = GetUnknown();
            _svc.Run();
            this._svc.Run();
            this._svc?.Run();
            PropSvc.Run();
            paramSvc.Run();
            localSvc.Run();
            varSvc.Run();
            unknownSvc.Run();
            _svc.RunGeneric<int>(1);
        }

        private void Helper() {}
        private object GetUnknown() => null;
    }
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, sourcePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	calls, ok := got["function_calls"].([]map[string]any)
	if !ok {
		t.Fatalf("function_calls type = %T, want []map[string]any", got["function_calls"])
	}

	findCallsByFullName := func(fullName string) []map[string]any {
		var matches []map[string]any
		for _, call := range calls {
			if call["full_name"] == fullName {
				matches = append(matches, call)
			}
		}
		return matches
	}

	// Both components.Dispose() and components?.Dispose() preserve full_name
	// and infer IContainer.
	componentsDispose := findCallsByFullName("components.Dispose")
	if len(componentsDispose) != 2 {
		t.Fatalf("components.Dispose call count = %d, want 2; calls=%#v", len(componentsDispose), calls)
	}
	for _, call := range componentsDispose {
		parsertest.AssertStringFieldValue(t, call, "name", "Dispose")
		parsertest.AssertStringFieldValue(t, call, "inferred_obj_type", "IContainer")
	}

	// base.Dispose(disposing) preserves full_name and MUST NOT infer Service1.
	baseDispose := findCallsByFullName("base.Dispose")
	if len(baseDispose) != 1 {
		t.Fatalf("base.Dispose call count = %d, want 1; calls=%#v", len(baseDispose), calls)
	}
	parsertest.AssertStringFieldValue(t, baseDispose[0], "name", "Dispose")
	if _, exists := baseDispose[0]["inferred_obj_type"]; exists {
		t.Fatalf("base.Dispose inferred_obj_type = %#v, want absent", baseDispose[0]["inferred_obj_type"])
	}

	// this.Helper() preserves full_name and infers enclosing class Service1.
	thisHelper := findCallsByFullName("this.Helper")
	if len(thisHelper) != 1 {
		t.Fatalf("this.Helper call count = %d, want 1; calls=%#v", len(thisHelper), calls)
	}
	parsertest.AssertStringFieldValue(t, thisHelper[0], "name", "Helper")
	parsertest.AssertStringFieldValue(t, thisHelper[0], "inferred_obj_type", "Service1")

	// Unqualified Helper() preserves full_name "Helper" without inferred_obj_type.
	bareHelper := findCallsByFullName("Helper")
	if len(bareHelper) != 1 {
		t.Fatalf("Helper call count = %d, want 1; calls=%#v", len(bareHelper), calls)
	}
	parsertest.AssertStringFieldValue(t, bareHelper[0], "name", "Helper")
	if _, exists := bareHelper[0]["inferred_obj_type"]; exists {
		t.Fatalf("bare Helper inferred_obj_type = %#v, want absent", bareHelper[0]["inferred_obj_type"])
	}

	// Both this._svc.Run() and this._svc?.Run() preserve full_name and infer WorkerService.
	thisSvcRun := findCallsByFullName("this._svc.Run")
	if len(thisSvcRun) != 2 {
		t.Fatalf("this._svc.Run call count = %d, want 2; calls=%#v", len(thisSvcRun), calls)
	}
	for _, call := range thisSvcRun {
		parsertest.AssertStringFieldValue(t, call, "name", "Run")
		parsertest.AssertStringFieldValue(t, call, "inferred_obj_type", "WorkerService")
	}

	expectedTyped := []struct {
		fullName string
		name     string
		wantType string
	}{
		{fullName: "_svc.Run", name: "Run", wantType: "WorkerService"},
		{fullName: "_svc.RunGeneric", name: "RunGeneric", wantType: "WorkerService"},
		{fullName: "PropSvc.Run", name: "Run", wantType: "WorkerService"},
		{fullName: "paramSvc.Run", name: "Run", wantType: "WorkerService"},
		{fullName: "localSvc.Run", name: "Run", wantType: "WorkerService"},
		{fullName: "varSvc.Run", name: "Run", wantType: "WorkerService"},
	}
	for _, tc := range expectedTyped {
		matches := findCallsByFullName(tc.fullName)
		if len(matches) != 1 {
			t.Fatalf("%s call count = %d, want 1; calls=%#v", tc.fullName, len(matches), calls)
		}
		parsertest.AssertStringFieldValue(t, matches[0], "name", tc.name)
		parsertest.AssertStringFieldValue(t, matches[0], "inferred_obj_type", tc.wantType)
	}

	unknownRun := findCallsByFullName("unknownSvc.Run")
	if len(unknownRun) != 1 {
		t.Fatalf("unknownSvc.Run call count = %d, want 1; calls=%#v", len(unknownRun), calls)
	}
	if _, exists := unknownRun[0]["inferred_obj_type"]; exists {
		t.Fatalf("unknownSvc.Run inferred_obj_type = %#v, want absent", unknownRun[0]["inferred_obj_type"])
	}
}

func TestDefaultEngineParsePathCSharpCallEdgeCases(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	sourcePath := filepath.Join(repoRoot, "EdgeCases.cs")
	parsertest.WriteFile(
		t,
		sourcePath,
		`namespace Demo {
    public class Cache { public void Set() {} }
    public class Audit { public void Log() {} }
    public class BaseService { public virtual void Stop() {} }

    public class PrimaryService(Cache cache) : BaseService {
        private readonly Audit? _audit;

        public void Run() {
            cache.Set();
            _audit?.Log();
            new Cache().Set();
            base.Stop();

            void LocalHelper(Audit localAudit) {
                localAudit.Log();
            }
            LocalHelper(_audit);
        }
    }
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, sourcePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	calls, ok := got["function_calls"].([]map[string]any)
	if !ok {
		t.Fatalf("function_calls type = %T, want []map[string]any", got["function_calls"])
	}

	assertCall := func(fullName, name, wantType string) {
		t.Helper()
		for _, call := range calls {
			if call["full_name"] == fullName {
				parsertest.AssertStringFieldValue(t, call, "name", name)
				if wantType == "" {
					if _, exists := call["inferred_obj_type"]; exists {
						t.Fatalf("%s inferred_obj_type = %#v, want absent", fullName, call["inferred_obj_type"])
					}
				} else {
					parsertest.AssertStringFieldValue(t, call, "inferred_obj_type", wantType)
				}
				return
			}
		}
		t.Fatalf("missing call with full_name %q in %#v", fullName, calls)
	}

	assertCall("cache.Set", "Set", "Cache")
	assertCall("_audit.Log", "Log", "Audit")
	assertCall("localAudit.Log", "Log", "Audit")
	assertCall("base.Stop", "Stop", "")

	// Inline new Cache().Set() infers Cache.
	foundInline := false
	for _, call := range calls {
		if call["name"] == "Set" && call["inferred_obj_type"] == "Cache" && call["full_name"] != "cache.Set" {
			foundInline = true
			break
		}
	}
	if !foundInline {
		t.Fatalf("missing inline new Cache().Set() with inferred_obj_type=Cache in %#v", calls)
	}
}

func TestDefaultEngineParsePathCSharpPartialShadowingAndNoClassContextOnCalls(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	sourcePath := filepath.Join(repoRoot, "PartialAndShadow.cs")
	parsertest.WriteFile(
		t,
		sourcePath,
		`using System;
using System.IO;

namespace Demo {
    public class Worker { public void Run() {} public Child Next { get; } }
    public class Child { public void Leaf() {} }
    public interface ILogger<T> { void Info(string msg); }

    public partial class JobService : BaseJob {
        public void Execute(string label) {
            label.Trim();
            components.Dispose();
            _logger.Info(label);
            _worker?.Next?.Leaf();
            base.Dispose(true);

            using (var mem = new MemoryStream()) {
                mem.Flush();
            }
            try {
            } catch (IOException ex) {
                ex.ToString();
            }
        }

        public void Shadowed() {
            var _worker = GetOpaque();
            _worker.Run();
        }

        private object GetOpaque() => null;
    }

    public partial class JobService {
        private System.ComponentModel.IContainer components = null;
        private readonly ILogger<JobService> _logger;
        private readonly Worker _worker;
    }
}
`,
	)

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	got, err := engine.ParsePath(repoRoot, sourcePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	calls, ok := got["function_calls"].([]map[string]any)
	if !ok {
		t.Fatalf("function_calls type = %T, want []map[string]any", got["function_calls"])
	}

	// C# function_calls MUST NEVER stamp class_context or enclosing_class_contexts,
	// so qualified full_name calls do not fall back to enclosing class methods.
	for _, call := range calls {
		if _, exists := call["class_context"]; exists {
			t.Fatalf("function_calls item unexpectedly has class_context: %#v", call)
		}
		if _, exists := call["enclosing_class_contexts"]; exists {
			t.Fatalf("function_calls item unexpectedly has enclosing_class_contexts: %#v", call)
		}
	}

	assertCall := func(fullName, name, wantType string) {
		t.Helper()
		for _, call := range calls {
			if call["full_name"] == fullName {
				parsertest.AssertStringFieldValue(t, call, "name", name)
				if wantType == "" {
					if _, exists := call["inferred_obj_type"]; exists {
						t.Fatalf("%s inferred_obj_type = %#v, want absent", fullName, call["inferred_obj_type"])
					}
				} else {
					parsertest.AssertStringFieldValue(t, call, "inferred_obj_type", wantType)
				}
				return
			}
		}
		t.Fatalf("missing call with full_name %q in %#v", fullName, calls)
	}

	assertCall("components.Dispose", "Dispose", "IContainer")
	assertCall("_logger.Info", "Info", "ILogger")
	assertCall("mem.Flush", "Flush", "MemoryStream")
	assertCall("ex.ToString", "ToString", "IOException")
	assertCall("label.Trim", "Trim", "")
	assertCall("_worker.Next.Leaf", "Leaf", "")
	assertCall("base.Dispose", "Dispose", "")
	assertCall("_worker.Run", "Run", "")
}
