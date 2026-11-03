package tsplustest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTailRecRoundTrip(t *testing.T) {
	t.Parallel()
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "declarationOnly"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()
				files := map[string]string{
					"/src/lib.ts": `/** @tsplus tailRec */
export function bare(n: number): number {
    "use strict";
    const x = n;
    if (n) return bare(n - 1);
    return x;
}
/** @tsplus tailRec */
export function swap(n: number, a: number, b: number): number[] {
    if (n === 0) return [a, b];
    return swap(n - 1, b, a);
}
/** @tsplus tailRec */
export const arrow = (n: number, sum: number): number => {
    if (n === 0) return sum;
    return arrow(n - 1, sum + n);
};
/** @tsplus tailRec */
export function nested(n: number, acc: number): number {
    for (let i = 0; i < 2; i++) {
        if (n > 0) return nested(n - 1, acc + 1);
    }
    return acc;
}
/** @tsplus tailRec */
export function shadow(n: number): number {
    { const n = 100; if (n !== 100) throw new Error("shadow"); }
    const object = { n };
    if (n > 0) return shadow(n - 1);
    return object.n;
}
export const order: number[] = [];
function mark(n: number): number { order.push(n); return n; }
/** @tsplus tailRec */
export function ordered(n: number, a: number, b: number): number[] {
    if (n === 0) return [a, b];
    return ordered(n - 1, mark(b), mark(a));
}
/** @tsplus macro identity */
export function identity(n: number): number { return n; }
/** @tsplus tailRec */
export function lowered(n: number): number {
    const x = identity(n);
    if (n === 0) return x;
    return lowered(n - 1);
}
`,
					"/src/main.ts": `import { bare, swap, arrow, nested, shadow, order, ordered, lowered } from "./lib.js";
export const result = [bare(100000), swap(100001, 1, 2), arrow(100000, 0), nested(100000, 0), shadow(10), ordered(1, 1, 2), order, lowered(100000)];`,
				}
				opts := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Declaration: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					opts.NoCheck = core.TSTrue
				}
				if mode == "declarationOnly" {
					opts.EmitDeclarationOnly = core.TSTrue
				}
				p := newProgram(t, files, []string{"/src/lib.ts", "/src/main.ts"}, opts)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				first := emit(t, p)
				second := emit(t, p)
				for name, text := range first {
					if second[name] != text {
						t.Fatalf("repeated emit changed %s", name)
					}
				}
				if mode != "declarationOnly" {
					if got := execute(t, first, module, "m.result"); got != "[0,[2,1],5000050000,100000,0,[2,1],[2,1],0]" {
						t.Fatalf("runtime = %s\n%s", got, first["/out/lib.js"])
					}
					if !strings.Contains(first["/out/lib.js"], "continue tailRec") {
						t.Fatal("missing labeled tail loop")
					}
				}
				consumer := map[string]string{"/out/lib.d.ts": first["/out/lib.d.ts"], "/src/consumer.ts": `import { bare, arrow, swap } from "../out/lib.js";
const n: number = bare(1) + arrow(2, 0);
const ns: number[] = swap(1, 2, 3);
// @ts-expect-error
const s: string = bare(1);`}
				cp := newProgram(t, consumer, []string{"/src/consumer.ts"}, &core.CompilerOptions{Module: module, Strict: core.TSTrue, NoEmit: core.TSTrue, Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), cp))
			})
		}
	}
}

func TestTailRecRejectedForms(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, source string
		code         int32
	}{
		{"non-tail", `function f(n: number): number { if (!n) return n; return 1 + f(n - 1); }`, 50000},
		{"cross-function", `function f(n: number): number { function g(): number { return f(n); } return g(); }`, 50001},
		{"destructured", `function f({ n }: { n: number }): number { return f({n}); }`, 50002},
		{"function-expression", `const f = function(n: number): number { return f(n); };`, 50003},
		{"mutable-arrow", `let f = (n: number): number => { return f(n); };`, 50003},
		{"nonliteral-default", `function f(n = Math.random()): number { return f(n); }`, 0},
		{"rest", `function f(...n: number[]): number { return f(1); }`, 0},
		{"missing", `function f(n: number): number { return f(); }`, 0},
		{"spread", `function f(n: number): number { return f(...[n] as [number]); }`, 0},
		{"async", `async function f(n: number): Promise<number> { return f(n); }`, 0},
		{"generator", `function* f(n: number): Generator { return f(n); }`, 0},
		{"fallthrough", `function f(n: number) { if (n) return f(n - 1); }`, 0},
		{"ternary", `function f(n: number): number { return n ? f(n - 1) : n; }`, 0},
		{"try", `function f(n: number): number { try { return f(n); } finally { n++; } }`, 0},
		{"catch", `function f(n: number): number { try { return f(n); } catch { return 1; } }`, 0},
		{"eval", `function f(n: number): number { eval("n = 1"); return f(n); }`, 0},
		{"arguments", `function f(n: number): number { const a = arguments[0]; return f(a); }`, 0},
		{"shorthand-arguments", `function f(n: number): number { const frame = { arguments }; if (n) return f(n - 1); return frame.arguments[0]; }`, 0},
		{"parenthesized-eval", `function f(n: number): number { const x: number = (eval)("n"); if (!n) return x; return f(n - 1); }`, 0},
		{"asserted-eval", `function f(n: number): number { const x: number = (eval as typeof eval)("n"); if (!n) return x; return f(n - 1); }`, 0},
		{"iterator-cleanup", `function f(n: number): number { if (!n) return n; for (const x of [1]) { return f(n - 1); } return -1; }`, 0},
		{"this", `function f(n: number): number { this; return f(n); }`, 0},
		{"new-target", `function f(n: number): number { new.target; return f(n); }`, 0},
		{"arrow-new-target", `function f(n: number): unknown { const read = () => new.target; if (!n) return read(); return f(n - 1); }`, 0},
		{"arrow-this", `function f(n: number): unknown { const read = () => this; if (!n) return read(); return f(n - 1); }`, 0},
		{"var", `function f(n: number): number { var x; if (n) x = n; return f(n); }`, 0},
		{"rebound", `function f(n: number): number { return f(n); } f = (n: number) => n;`, 0},
		{"self-alias", `function f(n: number): number { const g = f; return g(n); }`, 50000},
		{"break-fallthrough", `function f(n: number): number { label: { if (n) break label; return f(n); } }`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/main.ts": "/** @tsplus tailRec */\n" + tc.source + "\nexport {};"}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			ds := diagnostics(t.Context(), p)
			if !slices.ContainsFunc(ds, func(d *ast.Diagnostic) bool {
				return tc.code != 0 && d.Code() == tc.code || tc.code == 0 && strings.Contains(d.String(), "tailRec")
			}) {
				t.Fatalf("missing tail-recursion diagnostic: %v", ds)
			}
			out := emit(t, p)["/out/main.js"]
			if strings.Contains(out, "continue tailRec") {
				t.Fatalf("invalid function was transformed:\n%s", out)
			}
			unchecked := newProgram(t, map[string]string{"/src/main.ts": "/** @tsplus tailRec */\n" + tc.source + "\nexport {};"}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, NoCheck: core.TSTrue, OutDir: "/out", Types: []string{}})
			if out := emit(t, unchecked)["/out/main.js"]; strings.Contains(out, "continue tailRec") {
				t.Fatalf("direct noCheck emit transformed invalid function:\n%s", out)
			}
		})
	}
}

func TestTailRecDownlevel(t *testing.T) {
	t.Parallel()
	p := newProgram(t, map[string]string{"/src/main.ts": `/** @tsplus tailRec */
export const f = (n: number, a: number, b: number): number[] => {
    tailRec_1: for (let i = 0; i < 2; i++) {
        if (n > 0) return f(n - 1, b, a);
        continue tailRec_1;
    }
    const state = {a, b};
    return [state?.a ?? 0, state?.b ?? 0];
};
export const result = f(100001, 1, 2);`}, []string{"/src/main.ts"}, &core.CompilerOptions{Module: core.ModuleKindCommonJS, Target: core.ScriptTargetES2015, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "[2,1]" {
		t.Fatalf("downlevel result = %s\n%s", got, out["/out/main.js"])
	}
}

func TestTailRecIteratorCleanup(t *testing.T) {
	t.Parallel()
	p := newProgram(t, map[string]string{"/src/main.ts": `let closes = 0;
const iterable: Iterable<number> = {
    [Symbol.iterator]() {
        return {
            next() { return { done: false as const, value: 0 }; },
            return() { closes++; return { done: true as const, value: 0 }; }
        };
    }
};
/** @tsplus tailRec */
export function f(n: number): number {
    if (!n) return closes;
    for (const x of iterable) return f(n - 1);
    return -1;
}
export const result = f(3);
export const count = closes;`}, []string{"/src/main.ts"}, &core.CompilerOptions{Module: core.ModuleKindCommonJS, Target: core.ScriptTargetES2020, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if !slices.ContainsFunc(ds, func(d *ast.Diagnostic) bool { return strings.Contains(d.String(), "iterator cleanup") }) {
		t.Fatalf("missing iterator-cleanup diagnostic: %v", ds)
	}
	if got := execute(t, emit(t, p), core.ModuleKindCommonJS, "[m.result, m.count]"); got != "[0,3]" {
		t.Fatalf("iterator cleanup order changed: %s", got)
	}
}

func TestTailRecNoEmitOnError(t *testing.T) {
	t.Parallel()
	p := newProgram(t, map[string]string{"/src/main.ts": `/** @tsplus tailRec */
export function f(n: number): number { var x = n; if (!n) return x; return f(n - 1); }`}, []string{"/src/main.ts"}, &core.CompilerOptions{NoEmitOnError: core.TSTrue, Module: core.ModuleKindCommonJS, OutDir: "/out", Types: []string{}})
	result := p.Emit(t.Context(), compiler.EmitOptions{})
	if result == nil || !result.EmitSkipped || !slices.ContainsFunc(result.Diagnostics, func(d *ast.Diagnostic) bool { return strings.Contains(d.String(), "tailRec") }) {
		t.Fatalf("noEmitOnError did not block invalid tail recursion: %+v", result)
	}
}

func TestTailRecGateAndExactAnnotation(t *testing.T) {
	t.Parallel()
	for _, disabled := range []bool{false, true} {
		t.Run(strconv.FormatBool(disabled), func(t *testing.T) {
			t.Parallel()

			annotation := "tailRec extra"
			enabled := core.TSTrue
			if disabled {
				annotation = "tailRec"
				enabled = core.TSFalse
			}
			p := newProgram(t, map[string]string{"/src/main.ts": `/** @tsplus ` + annotation + ` */
export function f(n: number): number { const g = () => n; if (n === 0) return g(); return f(n - 1); }
export const result = f(3);`}, []string{"/src/main.ts"}, &core.CompilerOptions{Module: core.ModuleKindCommonJS, Target: core.ScriptTargetES2020, Strict: core.TSTrue, TsPlusEnabled: enabled, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if strings.Contains(out["/out/main.js"], "continue tailRec") {
				t.Fatal("disabled or inexact annotation transformed")
			}
			if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "0" {
				t.Fatal(got)
			}
		})
	}
}
