package tsplustest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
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

func TestTailRecSwitchFallthrough(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{"/src/main.ts": `/** @tsplus tailRec */
export function sum(state: "step" | "done", n: number, total: number): number {
    switch (state) {
        case "step": return sum(n === 1 ? "done" : "step", n - 1, total + n);
        case "done": return total;
    }
}`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if !strings.Contains(out["/out/main.js"], "continue tailRec") {
		t.Fatal("missing labeled tail loop")
	}
	if got := execute(t, out, core.ModuleKindCommonJS, `[m.sum("step", 100000, 0), m.sum("unexpected", 0, 0) === undefined]`); got != `[5000050000,true]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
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
		{"nonliteral-default", `function f(n = Math.random()): number { return f(n); }`, 50234},
		{"rest", `function f(...n: number[]): number { return f(1); }`, 50234},
		{"missing", `function f(n: number): number { return f(); }`, 50247},
		{"spread", `function f(n: number): number { return f(...[n] as [number]); }`, 50248},
		{"async", `async function f(n: number): Promise<number> { return f(n); }`, 50233},
		{"generator", `function* f(n: number): Generator { return f(n); }`, 50233},
		{"fallthrough", `function f(n: number) { if (n) return f(n - 1); }`, 50250},
		{"ternary", `function f(n: number): number { return n ? f(n - 1) : n; }`, 50000},
		{"try", `function f(n: number): number { try { return f(n); } finally { n++; } }`, 50240},
		{"catch", `function f(n: number): number { try { return f(n); } catch { return 1; } }`, 50240},
		{"eval", `function f(n: number): number { eval("n = 1"); return f(n); }`, 50243},
		{"arguments", `function f(n: number): number { const a = arguments[0]; return f(a); }`, 50245},
		{"shorthand-arguments", `function f(n: number): number { const frame = { arguments }; if (n) return f(n - 1); return frame.arguments[0]; }`, 50245},
		{"parenthesized-eval", `function f(n: number): number { const x: number = (eval)("n"); if (!n) return x; return f(n - 1); }`, 50243},
		{"asserted-eval", `function f(n: number): number { const x: number = (eval as typeof eval)("n"); if (!n) return x; return f(n - 1); }`, 50243},
		{"iterator-cleanup", `function f(n: number): number { if (!n) return n; for (const x of [1]) { return f(n - 1); } return -1; }`, 50240},
		{"this", `function f(n: number): number { this; return f(n); }`, 50238},
		{"new-target", `function f(n: number): number { new.target; return f(n); }`, 50239},
		{"arrow-new-target", `function f(n: number): unknown { const read = () => new.target; if (!n) return read(); return f(n - 1); }`, 50239},
		{"arrow-this", `function f(n: number): unknown { const read = () => this; if (!n) return read(); return f(n - 1); }`, 50238},
		{"var", `function f(n: number): number { var x; if (n) x = n; return f(n); }`, 50242},
		{"rebound", `function f(n: number): number { return f(n); } f = (n: number) => n;`, 50251},
		{"nested-rebound", `function f(n: number): number { return f(n); } function replace() { f = n => n; }`, 50251},
		{"array-assignment", `function f(n: number): number { return f(n); } function replace() { [f] = [(n: number) => n]; }`, 50251},
		{"shorthand-object-assignment", `function f(n: number): number { return f(n); } function replace() { ({ f } = { f: (n: number) => n }); }`, 50251},
		{"containing-file-eval", `function f(n: number): number { return f(n); } (eval)("f = n => n");`, 50252},
		{"self-alias", `function f(n: number): number { const g = f; return g(n); }`, 50000},
		{"break-fallthrough", `function f(n: number): number { label: { if (n) break label; return f(n); } }`, 50250},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/main.ts": "/** @tsplus tailRec */\n" + tc.source + "\nexport {};"}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			ds := diagnostics(t.Context(), p)
			if !slices.ContainsFunc(ds, func(d *ast.Diagnostic) bool {
				return d.Code() == tc.code
			}) {
				t.Fatalf("missing tail-recursion diagnostic: %v", ds)
			}
			out := emit(t, p)["/out/main.js"]
			if out == "" || strings.Contains(out, "continue tailRec") {
				t.Fatalf("checked emit did not preserve invalid function:\n%s", out)
			}
			unchecked := newProgram(t, map[string]string{"/src/main.ts": "/** @tsplus tailRec */\n" + tc.source + "\nexport {};"}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, NoCheck: core.TSTrue, OutDir: "/out", Types: []string{}})
			if out := emit(t, unchecked)["/out/main.js"]; out == "" || strings.Contains(out, "continue tailRec") {
				t.Fatalf("direct noCheck emit did not preserve invalid function:\n%s", out)
			}
		})
	}
}

type tailRecScanProgram struct {
	*compiler.Program
	sourceFilesCalls int
}

func (p *tailRecScanProgram) SourceFiles() []*ast.SourceFile {
	p.sourceFilesCalls++
	return p.Program.SourceFiles()
}

func TestTailRecSafetyScan(t *testing.T) {
	t.Parallel()
	p := &tailRecScanProgram{Program: newProgram(t, map[string]string{
		"/src/skipped.ts": `/** @tsplus tailRec */
export function rejected(n: number): number { eval("n"); if (n) return rejected(n - 1); return n; }
/** @tsplus tailRec */
export function noTailCall(n: number): number { return n; }
(eval)("void 0");`,
		"/src/eligible.ts": `/** @tsplus tailRec */
export function first(n: number): number { if (n) return first(n - 1); return n; }
/** @tsplus tailRec */
export function second(n: number): number { if (n) return second(n - 1); return n; }
function replaceShadow() { let first = (n: number) => n; ({ first } = { first: n => n + 1 }); }
eval?.("void 0");
const evaluate = eval;
evaluate("void 0");`,
		"/src/another.ts": `/** @tsplus tailRec */
export function third(n: number): number { if (n) return third(n - 1); return n; }`,
	}, []string{"/src/skipped.ts", "/src/eligible.ts", "/src/another.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, Types: []string{}})}
	c, _ := checker.NewChecker(p, nil)
	p.sourceFilesCalls = 0
	ds := c.GetDiagnostics(t.Context(), p.GetSourceFile("/src/skipped.ts"))
	if len(ds) != 1 || ds[0].Code() != 50243 {
		t.Fatalf("expected only the function-body eval diagnostic, got %v", ds)
	}
	if p.sourceFilesCalls != 0 {
		t.Fatalf("rejected and nonrecursive functions requested %d program scans", p.sourceFilesCalls)
	}
	for _, path := range []tspath.RootedFilePath{"/src/eligible.ts", "/src/another.ts"} {
		file := p.GetSourceFile(path)
		requireNoDiagnostics(t, c.GetDiagnostics(t.Context(), file))
		for _, declaration := range file.Statements.Nodes {
			if ast.IsFunctionDeclaration(declaration) && ast.HasSyntacticModifier(declaration, ast.ModifierFlagsExport) {
				if result, ok := c.TsPlusResult(declaration); !ok || result.Plan.TailRecursion == nil {
					t.Errorf("missing tail recursion plan for %s", declaration.Name().Text())
				}
			}
		}
		if p.sourceFilesCalls != 1 {
			t.Fatalf("after checking %s: got %d program scans, want 1", path, p.sourceFilesCalls)
		}
	}
}

func TestTailRecCrossFileWrite(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"/src/main.ts": `/** @tsplus tailRec */
const f = (n: number): number => { if (n) return f(n - 1); return n; };
/** @tsplus tailRec */
function scriptGlobal(n: number): number { if (n) return scriptGlobal(n - 1); return n; }`,
		"/src/write.ts": `function replace() { [f] = [(n: number) => n]; }`,
	}
	roots := []string{"/src/main.ts", "/src/write.ts"}
	opts := core.CompilerOptions{Target: core.ScriptTargetES2020, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
	p := newProgram(t, files, roots, &opts)
	c, _ := checker.NewChecker(p, nil)
	main, write := p.GetSourceFile("/src/main.ts"), p.GetSourceFile("/src/write.ts")
	mainDiagnostics := c.GetDiagnostics(t.Context(), main)
	if !slices.ContainsFunc(mainDiagnostics, func(d *ast.Diagnostic) bool { return d.Code() == 50236 }) {
		t.Fatalf("missing script-global diagnostic: %v", mainDiagnostics)
	}
	writeDiagnostics := c.GetDiagnostics(t.Context(), write)
	if !slices.ContainsFunc(writeDiagnostics, func(d *ast.Diagnostic) bool {
		return d.Code() == 50251 && d.File() == write && d.Pos() == strings.Index(write.Text(), "[f]")+1 && d.End() == d.Pos()+1
	}) {
		t.Fatalf("missing tail recursion diagnostic at the cross-file assignment: %v", writeDiagnostics)
	}
	unchecked := opts
	unchecked.NoCheck = core.TSTrue
	if out := emit(t, newProgram(t, files, roots, &unchecked))["/out/main.js"]; out == "" || strings.Contains(out, "continue tailRec") {
		t.Fatalf("direct noCheck emit did not preserve rejected functions:\n%s", out)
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
	if result == nil || !result.EmitSkipped || !slices.ContainsFunc(result.Diagnostics, func(d *ast.Diagnostic) bool { return d.Code() == 50242 }) {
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
