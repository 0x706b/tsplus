package tsplustest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTailRecFnctsRuntime(t *testing.T) {
	t.Parallel()
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()
				files := map[string]string{
					"/src/lib.ts": `type State = { _tag: "Done"; value: number } | { _tag: "Next"; remaining: number; total: number };
/** @tsplus tailRec */
export function exhaustive(state: State): number {
    switch (state._tag) {
        case "Done":
            return state.value >= 0 ? state.value : -state.value;
        case "Next":
            if (state.remaining === 0) return exhaustive({ _tag: "Done", value: state.total });
            return exhaustive({ _tag: "Next", remaining: state.remaining - 1, total: state.total + 1 });
    }
}
export let fallthroughs = 0;
/** @tsplus tailRec */
export function withDefault(n: number, total: number): number {
    switch (n % 4) {
        case 0:
            if (n === 0) return total;
            fallthroughs++;
        case 1:
        case 2:
            return withDefault(n - 1, total + 1);
        default:
            return withDefault(n - 1, total + 1);
    }
}
export const saved: (() => number)[] = [];
export const savedFunctions: (() => number)[] = [];
export const savedCells: (() => number)[] = [];
export const savedParameters: (() => number)[] = [];
export const savedShorthands: (() => { n: number })[] = [];
export const savedNested: (() => () => number)[] = [];
/** @tsplus tailRec */
export function capture(n: number): number {
    const snapshot = n;
    let cell = n;
    saved.push(() => snapshot);
    savedFunctions.push(function() { return n; });
    savedCells.push(() => cell);
    const readParameter = () => n;
    savedParameters.push(readParameter);
    savedShorthands.push(() => ({ n }));
    savedNested.push(() => () => n);
    cell++;
    n--;
    if (readParameter() !== snapshot - 1) throw new Error("parameter mutation");
    const shadowedParameter = [snapshot].map((n: number) => n + 1)[0];
    const shadowedSelf = [snapshot].map(function capture(n: number) { return n + 1; })[0];
    if (shadowedParameter !== snapshot + 1 || shadowedSelf !== snapshot + 1) throw new Error("shadowing");
    const ownThis = function(this: { value: number }): number { return this.value; };
    if (ownThis.call({ value: snapshot }) !== snapshot) throw new Error("callback this");
    if (snapshot === 0) return n;
    return capture(n);
}
/** @tsplus tailRec */
export function outer(n: number): number {
    /** @tsplus tailRec */
    function inner(m: number): number {
        if (m === 0) return n;
        return inner(m - 1);
    }
    if (n === 0) return inner(100000);
    return outer(n - 1);
}
export class Counter {
    constructor(readonly offset: number) {}
    run(n: number): number {
        /** @tsplus tailRec */
        const loop = (remaining: number, total: number): number => {
            if (remaining === 0) return total + this.offset;
            return loop(remaining - 1, total + this.offset);
        };
        return loop(n, 0);
    }
}
`,
					"/src/main.ts": `import { exhaustive, withDefault, fallthroughs, capture, saved, savedFunctions, savedCells, savedParameters, savedShorthands, savedNested, Counter, outer } from "./lib.js";
const captured = capture(100000);
export const result = [
    exhaustive({ _tag: "Next", remaining: 100000, total: 0 }),
    exhaustive({ _tag: "Done", value: -3 }),
    withDefault(100000, 0),
    fallthroughs,
    captured,
    saved.length,
    saved.every((read, i) => read() === 100000 - i),
    savedFunctions.every((read, i) => read() === 99999 - i),
    savedCells.every((read, i) => read() === 100001 - i),
    savedParameters.every((read, i) => read() === 99999 - i),
    savedShorthands.every((read, i) => read().n === 99999 - i),
    savedNested.every((read, i) => read()() === 99999 - i),
    new Counter(2).run(100000),
    outer(1)
];`,
				}
				opts := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					opts.NoCheck = core.TSTrue
				}
				p := newProgram(t, files, []string{"/src/lib.ts", "/src/main.ts"}, opts)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				outputs := emit(t, p)
				if got := execute(t, outputs, module, "m.result"); got != "[100000,3,100000,25000,-1,100001,true,true,true,true,true,true,200002,0]" {
					t.Fatalf("runtime = %s\n%s", got, outputs["/out/lib.js"])
				}
				if second := emit(t, p); second["/out/lib.js"] != outputs["/out/lib.js"] || second["/out/main.js"] != outputs["/out/main.js"] {
					t.Fatal("repeated emit changed output")
				}
			})
		}
	}
}

func TestTailRecFnctsLazyAndTraceRuntime(t *testing.T) {
	t.Parallel()
	source := `/** @tsplus type tsplus/LazyArgument */
export interface LazyArgument<A> { (): A; }
export const saved: LazyArgument<number>[] = [];
export const traces: (string | undefined)[] = [];
function save(value: LazyArgument<number>, __tsplusTrace?: string): void {
    saved.push(value);
    traces.push(__tsplusTrace);
}
/** @tsplus tailRec */
export function countdown(n: number): number {
    save(n);
    n--;
    if (n < 0) return n;
    return countdown(n);
}
`
	end := strings.Index(source, "save(n)") + len("save(n)")
	prefix := source[:end]
	trace := fmt.Sprintf("/src/lib.ts:%d:%d", strings.Count(prefix, "\n")+1, end-strings.LastIndex(prefix, "\n"))
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()
				files := map[string]string{
					"/src/lib.ts": source,
					"/src/main.ts": `import { countdown, saved, traces } from "./lib.js";
const value = countdown(100000);
export const result = [
    value,
    saved.length,
    saved.every((read, i) => read() === 99999 - i),
    traces.length,
    traces.every(trace => trace === traces[0]),
    traces[0]
];`,
				}
				opts := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					opts.NoCheck = core.TSTrue
				}
				p := newProgram(t, files, []string{"/src/lib.ts", "/src/main.ts"}, opts)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				outputs := emit(t, p)
				want := fmt.Sprintf(`[-1,100001,true,100001,true,%q]`, trace)
				if got := execute(t, outputs, module, "m.result"); got != want {
					t.Fatalf("runtime = %s, want %s\n%s", got, want, outputs["/out/lib.js"])
				}
			})
		}
	}
}

func TestTailRecFnctsDefaultsAndOptionalRuntime(t *testing.T) {
	t.Parallel()
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()
				files := map[string]string{
					"/src/lib.ts": `/** @tsplus tailRec */
export function resetDefault(n: number, omit: boolean, childModified = false): boolean {
    if (n === 0) return childModified;
    childModified = true;
    if (omit) return resetDefault(n - 1, omit);
    return resetDefault(n - 1, omit, undefined);
}
/** @tsplus tailRec */
export function primitiveDefaults(n: number, childModified = false, amount = 7, label = "default", marker: number | null = null, big = 5n): number {
    if (childModified || amount !== 7 || label !== "default" || marker !== null || big !== 5n) throw new Error("default reset");
    if (n === 0) return amount;
    childModified = true;
    amount = 99;
    label = "changed";
    marker = 1;
    big = 2n;
    return primitiveDefaults(n - 1, undefined, undefined, undefined, undefined, undefined);
}
/** @tsplus tailRec */
export function resetOptional(n: number, value?: number): number | undefined {
    if (n === 0) return value;
    return resetOptional(n - 1);
}
export const traces: (string | undefined)[] = [];
function record(__tsplusTrace?: string): void { traces.push(__tsplusTrace); }
/** @tsplus tailRec */
export function traced(n: number, __tsplusTrace?: string): string | undefined {
    record();
    if (n === 0) return __tsplusTrace;
    if (n === 2) return traced(n - 1, "changed");
    return traced(n - 1);
}
`,
					"/src/main.ts": `import { resetDefault, primitiveDefaults, resetOptional, traced, traces } from "./lib.js";
export const result = [
    resetDefault(1, true, true),
    resetDefault(1, false, true),
    resetDefault(100000, true),
    resetDefault(100000, false),
    primitiveDefaults(100000),
    resetOptional(0, 42),
    resetOptional(1, 42) === undefined,
    resetOptional(100000, 42) === undefined,
    traced(3, "initial"),
    traces
];`,
				}
				opts := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					opts.NoCheck = core.TSTrue
				}
				p := newProgram(t, files, []string{"/src/lib.ts", "/src/main.ts"}, opts)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				outputs := emit(t, p)
				want := `[false,false,false,false,7,42,true,true,"changed",["initial","initial","changed","changed"]]`
				if got := execute(t, outputs, module, "m.result"); got != want {
					t.Fatalf("runtime = %s, want %s\n%s", got, want, outputs["/out/lib.js"])
				}
			})
		}
	}
}

func TestTailRecFnctsRejectedForms(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, source string
	}{
		{"switch-nonexhaustive", `function f(n: number): number { switch (n) { case 0: return 0; case 1: return f(n - 1); } }`},
		{"switch-break", `function f(n: number): number { switch (n) { case 0: return 0; default: if (n < 0) break; return f(n - 1); } }`},
		{"switch-fallthrough-to-break", `function f(n: number): number { switch (n) { case 0: return f(n - 1); case 1: n--; default: break; } }`},
		{"dynamic-this-function", `function f(n: number): number { if (n === 0) return (this as any).value; return f(n - 1); }`},
		{"dynamic-this-function-expression", `const f = function(n: number): number { if (n === 0) return n; return f(n - 1); };`},
		{"nonliteral-default", `function f(n = Math.random()): number { if (n === 0) return n; return f(n - 1); }`},
		{"rest-parameter", `function f(n: number, ...values: number[]): number { if (n === 0) return values.length; return f(n - 1, 1); }`},
		{"self-ternary", `function f(n: number): number { return n === 0 ? 0 : f(n - 1); }`},
		{"non-tail-self-ternary", `function f(n: number): number { return n === 0 ? 0 : 1 + f(n - 1); }`},
		{"self-capturing-callback", `function f(n: number): number { const recur = (value: number) => f(value); if (n === 0) return 0; return f(n - 1); }`},
		{"self-alias-callback", `function f(n: number): number { const read = () => f; if (n === 0) return 0; return f(n - 1); }`},
		{"self-shorthand-callback", `function f(n: number): number { const read = () => ({ f }); if (n === 0) return 0; return f(n - 1); }`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, mode := range []string{"checked", "direct", "noCheck"} {
				t.Run(mode, func(t *testing.T) {
					t.Parallel()
					files := map[string]string{"/src/main.ts": "/** @tsplus tailRec */\n" + tc.source + "\nexport {};"}
					opts := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
					if mode == "noCheck" {
						opts.NoCheck = core.TSTrue
					}
					p := newProgram(t, files, []string{"/src/main.ts"}, opts)
					if mode == "checked" {
						ds := diagnostics(t.Context(), p)
						if !slices.ContainsFunc(ds, func(d *ast.Diagnostic) bool {
							return d.Code() >= 50000 && d.Code() <= 50003 || d.Code() >= 50233 && d.Code() <= 50252
						}) {
							t.Fatalf("missing tail-recursion diagnostic: %v", ds)
						}
					}
					if out := emit(t, p)["/out/main.js"]; strings.Contains(out, "continue tailRec") {
						t.Fatalf("invalid function was transformed:\n%s", out)
					}
				})
			}
		})
	}
}
