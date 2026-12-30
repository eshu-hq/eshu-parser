// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package javascript_test

import (
	"path/filepath"
	"testing"

	"github.com/eshu-hq/eshu-parser"
	"github.com/eshu-hq/eshu-parser/parsertest"
)

func TestDefaultEngineParsePathJavaScriptFamilyCyclomaticComplexity(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		fileName     string
		source       string
		functionName string
		want         int
	}{
		{
			name:         "js_straight_line_function_declaration",
			fileName:     "straight.js",
			source:       "function straight(x) {\n  const y = x + 1;\n  return y;\n}\n",
			functionName: "straight",
			want:         1,
		},
		{
			name:     "js_if_else_if_else",
			fileName: "if_else.js",
			// base 1 + if 1 + else if 1 (plain else adds 0) = 3
			source:       "function classify(x) {\n  if (x > 10) {\n    return 'high';\n  } else if (x > 0) {\n    return 'low';\n  } else {\n    return 'zero';\n  }\n}\n",
			functionName: "classify",
			want:         3,
		},
		{
			name:     "js_loops_all_forms",
			fileName: "loops.js",
			// base 1 + for 1 + for..in 1 + for..of 1 + for await..of 1 + while 1 + do..while 1 = 7
			source:       "async function loops(obj, arr, iter, n) {\n  for (let i = 0; i < n; i++) {}\n  for (const k in obj) {}\n  for (const v of arr) {}\n  for await (const item of iter) {}\n  while (n > 0) { n--; }\n  do { n++; } while (n < 1);\n}\n",
			functionName: "loops",
			want:         7,
		},
		{
			name:     "js_switch_cases_and_default",
			fileName: "switch.js",
			// base 1 + case 1 + case 2 = 3; default is the implicit else and adds 0.
			source:       "function route(code) {\n  switch (code) {\n    case 200:\n      return 'ok';\n    case 404:\n      return 'missing';\n    default:\n      return 'other';\n  }\n}\n",
			functionName: "route",
			want:         3,
		},
		{
			name:     "js_switch_only_default",
			fileName: "switch_default.js",
			// default-only switch stays at base 1.
			source:       "function fallback(code) {\n  switch (code) {\n    default:\n      return 'other';\n  }\n}\n",
			functionName: "fallback",
			want:         1,
		},
		{
			name:     "js_try_catch_and_try_finally",
			fileName: "catch.js",
			// base 1 + catch 1 = 2; finally adds 0.
			source:       "function safeRun(work) {\n  try {\n    return work();\n  } catch (err) {\n    return null;\n  } finally {\n    cleanup();\n  }\n}\n",
			functionName: "safeRun",
			want:         2,
		},
		{
			name:     "js_try_finally_without_catch",
			fileName: "finally.js",
			// finally without catch stays at base 1.
			source:       "function withCleanup(work) {\n  try {\n    return work();\n  } finally {\n    cleanup();\n  }\n}\n",
			functionName: "withCleanup",
			want:         1,
		},
		{
			name:     "js_ternary_and_logical_operators",
			fileName: "ops.js",
			// base 1 + && 1 + || 1 + ?? 1 + ternary 1 = 5.
			// Arithmetic/comparison/bitwise operators (+, ===, &, |) add 0.
			source:       "function decide(a, b, c, d) {\n  const mask = (a & 1) | (b + 2);\n  const flag = (mask === 3 && a > 0) || b > 0;\n  const fallback = c ?? d;\n  return flag ? fallback : 0;\n}\n",
			functionName: "decide",
			want:         5,
		},
		{
			name:     "js_generator_function_declaration",
			fileName: "gen.js",
			// base 1 + for..of 1 + if 1 = 3
			source:       "function* filterPositive(items) {\n  for (const item of items) {\n    if (item > 0) {\n      yield item;\n    }\n  }\n}\n",
			functionName: "filterPositive",
			want:         3,
		},
		{
			name:     "js_arrow_variable_declarator",
			fileName: "arrow.js",
			// base 1 + ternary 1 + ?? 1 = 3
			source:       "const format = (value, fallback) => (value ? value : fallback ?? 'none');\n",
			functionName: "format",
			want:         3,
		},
		{
			name:     "js_function_expression_variable_declarator",
			fileName: "fnexpr.js",
			// base 1 + if 1 + || 1 = 3
			source:       "const check = function(a, b) {\n  if (a || b) {\n    return true;\n  }\n  return false;\n};\n",
			functionName: "check",
			want:         3,
		},
		{
			name:     "js_object_pair_arrow",
			fileName: "pair.js",
			// base 1 + if 1 + && 1 = 3
			source:       "const handlers = {\n  onClick: (a, b) => {\n    if (a && b) {\n      return 1;\n    }\n    return 0;\n  },\n};\n",
			functionName: "onClick",
			want:         3,
		},
		{
			name:     "js_commonjs_export_assignment",
			fileName: "cjs.js",
			// base 1 + if 1 + catch 1 = 3
			source:       "exports.run = (x) => {\n  if (x) {\n    try { return work(); } catch (e) { return 0; }\n  }\n  return 1;\n};\n",
			functionName: "run",
			want:         3,
		},
		{
			name:     "jsx_component_and_ternary",
			fileName: "Badge.jsx",
			// base 1 + && 1 + ternary 1 + ?? 1 = 4
			source:       "export function Badge({ visible, active, label }) {\n  return <div>{visible && <span>{active ? (label ?? 'on') : 'off'}</span>}</div>;\n}\n",
			functionName: "Badge",
			want:         4,
		},
		{
			name:     "ts_class_method_and_branches",
			fileName: "service.ts",
			// base 1 + if 1 + && 1 + catch 1 + ?? 1 = 5
			source:       "export class Service {\n  async fetch(id: string | null, retry: boolean): Promise<string> {\n    if (id && retry) {\n      try {\n        return await load(id);\n      } catch {\n        return id ?? 'fallback';\n      }\n    }\n    return 'empty';\n  }\n}\n",
			functionName: "fetch",
			want:         5,
		},
		{
			name:     "ts_conditional_type_does_not_inflate_complexity",
			fileName: "cond_type.ts",
			// Type-level conditional type (`T extends string ? ... : ...`) is not runtime control flow.
			source:       "export function identity<T>(x: T): T {\n  type Unwrap<U> = U extends Array<infer Item> ? Item : U;\n  const v: Unwrap<T> = x as Unwrap<T>;\n  return v as unknown as T;\n}\n",
			functionName: "identity",
			want:         1,
		},
		{
			name:     "tsx_arrow_component",
			fileName: "Card.tsx",
			// base 1 + if 1 + || 1 + ternary 1 = 4
			source:       "type Props = { title?: string; subtitle?: string; compact: boolean };\nexport const Card = ({ title, subtitle, compact }: Props) => {\n  if (!title || !subtitle) {\n    return null;\n  }\n  return <section>{compact ? title : subtitle}</section>;\n};\n",
			functionName: "Card",
			want:         4,
		},
		{
			name:     "js_logical_assignment_operators_and_arithmetic_assignment",
			fileName: "logical_assign.js",
			// base 1 + &&= 1 + ||= 1 + ??= 1 = 4 (+= does not branch)
			source:       "export function normalize(a, b, c, fallback) {\n  a &&= fallback;\n  b ||= fallback;\n  c ??= fallback;\n  a += 1;\n  return [a, b, c];\n}\n",
			functionName: "normalize",
			want:         4,
		},
		{
			name:     "ts_logical_assignment_operators",
			fileName: "logical_assign.ts",
			// base 1 + &&= 1 + ||= 1 + ??= 1 = 4
			source:       "export function applyDefaults(a: number, b: number, c: number | null): number {\n  a &&= 10;\n  b ||= 20;\n  c ??= 30;\n  a += b;\n  return a + c;\n}\n",
			functionName: "applyDefaults",
			want:         4,
		},
		{
			name:     "js_computed_method_key_counts_parameter_default",
			fileName: "computed_method.js",
			// base 1 + parameter default ternary 1 = 2
			source:       "export class Registry {\n  ['say' + 'Hello'](x = flag ? 1 : 2) {\n    return x;\n  }\n}\n",
			functionName: "sayHello",
			want:         2,
		},
	}

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			repoRoot := t.TempDir()
			filePath := filepath.Join(repoRoot, testCase.fileName)
			writeTestFile(t, filePath, testCase.source)

			got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
			if err != nil {
				t.Fatalf("ParsePath() error = %v, want nil", err)
			}

			fn := assertFunctionByName(t, got, testCase.functionName)
			parsertest.AssertIntFieldValue(t, fn, "cyclomatic_complexity", testCase.want)
		})
	}
}

func TestDefaultEngineParsePathJavaScriptFamilyNestedFunctionBoundaries(t *testing.T) {
	t.Parallel()

	engine, err := parser.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v, want nil", err)
	}

	source := `export function outer(items: number[]): number[] {
  function innerDecl(x: number): number {
    if (x > 0 && x < 10) {
      return x;
    }
    return 0;
  }

  function* innerGen(xs: number[]) {
    for (const x of xs) {
      if (x > 0) {
        yield x;
      }
    }
  }

  const innerArrow = (x: number): boolean => (x > 0 || x < -5) ? true : false;
  const innerExpr = function(x: number): number {
    while (x > 0) {
      x--;
    }
    return x;
  };
  const innerGenExpr = function*(x: number) {
    if (x > 0) {
      yield x;
    }
  };

  class LocalHelper {
    compute(v: number): number {
      return v > 0 ? v : 0;
    }
  }

  abstract class LocalAbstractHelper {
    abstract run(): void;
    evaluate(v: number): number {
      return v > 0 ? 1 : 0;
    }
  }

  const LocalExprClass = class {
    check(v: number): boolean {
      if (v > 0) {
        return true;
      }
      return false;
    }
  };

  const obj = {
    shorthand(v: number): number {
      return v ?? 0;
    },
  };

  return items
    .filter((n) => n > 0 && n < 100)
    .map((n) => innerDecl(n) + innerExpr(n) + new LocalHelper().compute(n) + (new LocalExprClass().check(n) ? 1 : 0) + obj.shorthand(n));
}
`

	// Note: outer's final return has a ternary `(new LocalExprClass().check(n) ? 1 : 0)` inside the anonymous `.map` arrow callback,
	// so outer itself has ZERO direct branches -> complexity 1!
	repoRoot := t.TempDir()
	filePath := filepath.Join(repoRoot, "nested.ts")
	writeTestFile(t, filePath, source)

	got, err := engine.ParsePath(repoRoot, filePath, false, parser.Options{})
	if err != nil {
		t.Fatalf("ParsePath() error = %v, want nil", err)
	}

	wantComplexities := map[string]int{
		"outer":        1, // all branches live inside nested functions/classes/arrows
		"innerDecl":    3, // base 1 + if 1 + && 1
		"innerGen":     3, // base 1 + for..of 1 + if 1
		"innerArrow":   3, // base 1 + || 1 + ternary 1
		"innerExpr":    2, // base 1 + while 1
		"innerGenExpr": 2, // base 1 + if 1
		"compute":      2, // base 1 + ternary 1
		"evaluate":     2, // base 1 + ternary 1 inside nested abstract_class_declaration
		"check":        2, // base 1 + if 1
		"shorthand":    2, // base 1 + ?? 1
	}

	for name, want := range wantComplexities {
		fn := assertFunctionByName(t, got, name)
		parsertest.AssertIntFieldValue(t, fn, "cyclomatic_complexity", want)
	}
}
