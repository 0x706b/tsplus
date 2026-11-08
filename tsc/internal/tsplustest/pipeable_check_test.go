package tsplustest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

const pipeableBox = `/** @tsplus type Box */
export interface Box<A> { readonly value: A }
`

func TestTsPlusPipeableGenericSelection(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"checked", "direct", "noCheck", "signatureHelp"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			opts := &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}}
			if mode == "noCheck" {
				opts.NoCheck = core.TSTrue
			}
			p := newProgram(t, map[string]string{
				"/src/lib.ts": pipeableBox + `
/** @tsplus pipeable Box map */
export declare function map<A, B>(f: (a: A) => B): (self: Box<A>) => Box<B>;
/** @tsplus pipeable Box choose */
export declare function choose<B extends { label: string }>(seed: B): <A extends B>(self: Box<A>) => A;
/** @tsplus pipeable Box optional */
export declare const optional: <B = string>(fallback?: B) => <A>(self: Box<A>) => B;
/** @tsplus pipeable Box rest */
export declare const rest: <A>(...values: [A, A?]) => (self: Box<A>) => A;
`,
				"/src/main.ts": `import { Box } from "./lib.js";
declare const box: Box<number>;
declare const rich: Box<{ label: string; extra: number }>;
export const mapped = box.map(n => n.toFixed());
export const chosen = rich.choose<{ label: string; extra: number }, { label: string }>({ label: "seed" });
export const inferred = rich.choose({ label: "seed" });
export const defaulted = box.optional();
export const explicit = box.optional<number, boolean>(true);
export const rested = box.rest(1, 2);
const value: string = mapped.value;
const extra: number = chosen.extra;
`,
			}, []string{"/src/lib.ts", "/src/main.ts"}, opts)
			if mode == "checked" {
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
			}
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			calls := fluentCalls(file)
			if mode == "signatureHelp" {
				probe, candidates := checker.GetResolvedSignatureForSignatureHelp(calls[0], 1, c)
				if probe == nil || len(candidates) != 1 {
					t.Fatal("missing pipeable signature-help candidate")
				}
				if _, ok := c.TsPlusResult(calls[0]); ok {
					t.Fatal("signature help published a pipeable operation")
				}
			}
			if _, err := c.PrepareTsPlusEmit(t.Context(), file, tsplus.EmitDeclaration); err != nil {
				t.Fatal(err)
			}
			selected := 0
			for _, call := range calls {
				result, ok := c.TsPlusResult(call)
				if !ok {
					continue
				}
				selected++
				op, selection := result.Plan.Operations[0], result.Selections[0]
				if op.Kind != tsplus.AnnotationPipeable || op.Pipeable != tsplus.PipeableCurried || op.Receiver != call.Expression().Expression() || op.Source != p.GetSourceFile("/src/lib.ts") || op.Declaration != selection.Symbol.ValueDeclaration() || selection.Editor.ThisParameter() == nil || selection.Original.ThisParameter() != nil {
					t.Fatalf("lost pipeable selection provenance: %+v", result)
				}
			}
			if selected != 6 {
				t.Fatalf("got %d pipeable selections, want 6", selected)
			}
			for name, want := range map[string]string{"mapped": "Box<string>", "chosen": "{ label: string; extra: number; }", "inferred": "{ label: string; extra: number; }", "defaulted": "string", "explicit": "boolean", "rested": "number"} {
				if got := c.TypeToString(c.GetTypeAtLocation(tsPlusNamedNode(t, file, name))); got != want {
					t.Errorf("%s type = %s, want %s", name, got, want)
				}
			}
		})
	}
}

func TestTsPlusPipeableBackingThroughImportAlias(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/src/lib.ts": `/** @tsplus fluent Number first
 * @tsplus location "./lib.js" */
export function first(self: number, n: number): string { return "first:" + (self + n); }
/** @tsplus fluent Number second
 * @tsplus location "./lib.js" */
export function second(self: number, n: number): string { return "second:" + (self + n); }
/** @tsplus pipeable Number noBacking
 * @tsplus pipeable Number first 10
 * @tsplus pipeable Number second 0 */
export function curried(n: number): (self: number) => string { return self => "curried:" + (self + n); }`,
		"/src/main.ts": `import { curried as alias } from "./lib.js";
export const result = alias(2)(1);`,
	}
	p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `"first:3"` {
		t.Fatalf("wrong pipeable backing for alias: %s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusPipeableDeclarationForms(t *testing.T) {
	t.Parallel()

	source := pipeableBox + `
/** @tsplus pipeable Box arrow */
export const arrow = (n: number) => <A>(self: Box<A>): A => self.value;
/** @tsplus pipeable Box block */
export function block(n: number) { return <A>(self: Box<A>): A => self.value; }
/** @tsplus pipeable Box expression */
export const expression = function(n: number) { return function<A>(self: Box<A>): A { return self.value; }; };
/** @tsplus pipeable Box typed */
export declare const typed: { (n: number): <A>(self: Box<A>) => A };
/** @tsplus pipeable Box overloaded */
export declare const overloaded: { (n: number): (self: Box<number>) => number; (s: string): (self: Box<string>) => string };
/** @tsplus pipeable Box innerOverloaded */
export declare function innerOverloaded(n: number): { (self: Box<number>): number; (self: Box<string>): string };
/** @tsplus pipeable Box predicate */
export declare function predicate(): (self: Box<unknown>) => self is Box<string>;
/** @tsplus pipeable Box assertion */
export declare function assertion(): (self: Box<unknown>) => asserts self is Box<string>;
/** @tsplus pipeable Box isValue */
export declare function isValue(value: unknown): (self: Box<unknown>) => boolean;
declare const n: Box<number>;
declare const s: Box<string>;
const a: number = n.arrow(1);
const b: number = n.block(1);
const c: number = n.expression(1);
const d: number = n.typed(1);
const e: number = n.overloaded(1);
const f: string = s.overloaded("one");
const g: number = n.innerOverloaded(1);
const h: string = s.innerOverloaded(1);
export function narrow(box: Box<unknown>) {
 if (box.predicate()) { const value: string = box.value; }
 box.assertion();
 const value: string = box.value;
}
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestTsPlusPipeableConstraintsAndRejectedCalls(t *testing.T) {
	t.Parallel()

	source := pipeableBox + `
/** @tsplus pipeable Box choose */
export declare function choose<B extends { label: string }>(seed: B): <A extends B>(self: Box<A>) => A;
declare const n: Box<number>;
declare const rich: Box<{ label: string; extra: number }>;
rich.choose<{ label: number }, { label: string }>({ label: "seed" });
rich.choose<{ label: string }, number>(1);
n.choose({ label: "seed" });
rich.choose();
rich.choose({ label: "seed" }, 1);
export const extracted = rich.choose;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) != 6 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("got %d diagnostics, want 6", len(ds))
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, call := range fluentCalls(file) {
		if result, ok := c.TsPlusResult(call); ok {
			t.Fatalf("rejected pipeable call has a plan: %+v", result)
		}
	}
}

func TestTsPlusPipeableCheckerIsolation(t *testing.T) {
	t.Parallel()

	count := 2
	p := newProgram(t, map[string]string{
		"/src/lib.ts": pipeableBox + `/** @tsplus pipeable Box unwrap */
export declare function unwrap(): <A>(self: Box<A>) => A;`,
		"/src/main.ts": `import { Box } from "./lib.js";
declare const box: Box<number>;
export const result = box.unwrap();`,
	}, []string{"/src/lib.ts", "/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Checkers: &count})
	file := p.GetSourceFile("/src/main.ts")
	var call *ast.Node
	for _, node := range fluentCalls(file) {
		call = node
	}
	originals := make(chan *checker.Signature, count)
	p.ForEachCheckerParallel(func(_ int, c *checker.Checker) {
		if _, err := c.PrepareTsPlusEmit(t.Context(), file, tsplus.EmitJavaScript); err != nil {
			t.Error(err)
			return
		}
		result, ok := c.TsPlusResult(call)
		if !ok {
			t.Error("missing checker-local pipeable selection")
			return
		}
		originals <- result.Selections[0].Original
	})
	close(originals)
	var signatures []*checker.Signature
	for original := range originals {
		signatures = append(signatures, original)
	}
	if len(signatures) != count || signatures[0] == signatures[1] {
		t.Fatal("pipeable signatures must belong to distinct checkers")
	}
}
