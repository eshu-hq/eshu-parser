// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package csharp_test

import (
	"path/filepath"
	"testing"

	"github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathCSharpQualifiedGenericAndMixedConditionalChains(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	sourcePath := filepath.Join(repoRoot, "QualifiedAndMixed.cs")
	parsertest.WriteFile(
		t,
		sourcePath,
		`namespace Demo {
    public class Child { public void Leaf() {} public GrandChild Sub { get; } }
    public class GrandChild { public void Deep() {} }
    public class Worker { public Child Next { get; } public void Run() {} }

    public class JobService {
        private readonly Microsoft.Extensions.Logging.ILogger<Demo.JobService> _qualifiedLogger;
        private readonly global::Microsoft.Extensions.Logging.ILogger<Demo.JobService>? _aliasLogger;
        private readonly Worker _worker;

        public void Execute() {
            _qualifiedLogger.Info("qualified");
            _aliasLogger?.Info("alias");
            _worker?.Next.Leaf();
            _worker?.Next.Sub.Deep();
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

	assertCall("_qualifiedLogger.Info", "Info", "ILogger")
	assertCall("_aliasLogger.Info", "Info", "ILogger")
	assertCall("_worker.Next.Leaf", "Leaf", "")
	assertCall("_worker.Next.Sub.Deep", "Deep", "")
}

func TestDefaultEngineParsePathCSharpBlockScopingAndDeclarationForms(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	sourcePath := filepath.Join(repoRoot, "BlockScoping.cs")
	parsertest.WriteFile(
		t,
		sourcePath,
		`using System.Collections.Generic;
using System.IO;

namespace Demo {
    public class Worker {
        public void InsideIf() {}
        public void AfterIf() {}
        public void InForeach() {}
        public void AfterForeach() {}
        public void FromOut() {}
        public void FromCommentedVar() {}
    }

    public class FieldItem {
        public void AfterForeach() {}
    }

    public class ScopeService {
        private readonly Worker _worker;
        private readonly FieldItem item;

        public void Run(bool flag, List<Worker> workers) {
            if (flag) {
                var _worker = GetOpaque();
                _worker.InsideIf();
            }
            _worker.AfterIf();

            try {
            } catch (IOException ex) {
                ex.ToString();
            }
            ex.AfterCatch();

            foreach (Worker item in workers) {
                item.InForeach();
            }
            item.AfterForeach();

            if (TryGet(out Worker outWorker)) {
                outWorker.FromOut();
            }

            var commented = /* inline comment */ new Worker();
            commented.FromCommentedVar();
        }

        private object GetOpaque() => null;
        private bool TryGet(out Worker w) { w = null; return false; }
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

	// Opaque local inside `if` shadows `_worker` inside `if` only, NOT after `if`.
	assertCall("_worker.InsideIf", "InsideIf", "")
	assertCall("_worker.AfterIf", "AfterIf", "Worker")

	// `catch (IOException ex)` does not leak after the catch block.
	assertCall("ex.ToString", "ToString", "IOException")
	assertCall("ex.AfterCatch", "AfterCatch", "")

	// `foreach (Worker item in workers)` resolves inside loop and does not leak to field after loop.
	assertCall("item.InForeach", "InForeach", "Worker")
	assertCall("item.AfterForeach", "AfterForeach", "FieldItem")

	// `out Worker outWorker` declaration_expression resolves to Worker.
	assertCall("outWorker.FromOut", "FromOut", "Worker")

	// Commented initializer in `var commented = /* ... */ new Worker()` resolves to Worker.
	assertCall("commented.FromCommentedVar", "FromCommentedVar", "Worker")
}

func TestDefaultEngineParsePathCSharpMalformedASTCallInferenceSmoke(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	sourcePath := filepath.Join(repoRoot, "Malformed.cs")
	parsertest.WriteFile(
		t,
		sourcePath,
		`namespace Demo {
    public class Broken {
        private readonly Microsoft.Extensions.Logging.ILogger< _bad;
        public void Run( {
            _bad?.Next.Leaf(
            var x = ;
            x.Call();
            foreach (var in ) { }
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
	for _, call := range calls {
		if _, exists := call["class_context"]; exists {
			t.Fatalf("malformed csharp function_calls entry unexpectedly has class_context: %#v", call)
		}
		if _, exists := call["enclosing_class_contexts"]; exists {
			t.Fatalf("malformed csharp function_calls entry unexpectedly has enclosing_class_contexts: %#v", call)
		}
	}
}

func TestDefaultEngineParsePathCSharpChainedConditionalCallsAndNestedThis(t *testing.T) {
	t.Parallel()

	repoRoot := t.TempDir()
	sourcePath := filepath.Join(repoRoot, "Chained.cs")
	parsertest.WriteFile(
		t,
		sourcePath,
		`namespace Demo {
    public class Outer {
        private readonly OuterWorker _w;
        public class Inner : BaseWithWorker {
            private readonly Worker _worker;
            public void Execute() {
                _worker?.Run()?.Leaf();
                _worker?.Step().Finish();
                this._w.Touch();
            }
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

	// Chained conditional-access calls preserve _worker receiver and Worker inferred type.
	assertCall("_worker.Run", "Run", "Worker")
	assertCall("_worker.Step", "Step", "Worker")
	// Inner class this._w must not inherit Outer's private field _w type.
	assertCall("this._w.Touch", "Touch", "")
}
