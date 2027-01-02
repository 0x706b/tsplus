package neoscripttest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

const fluentBox = `/** @@ type Box */
export interface Box<A> { readonly value: A }
/** @@ fluent Box map */
export declare function map<A, B>(self: Box<A>, f: (a: A) => B): Box<B>;
`

func fluentCalls(file *ast.SourceFile) []*ast.Node {
	var calls []*ast.Node
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsCallExpression(node) && ast.IsPropertyAccessExpression(node.Expression()) {
			calls = append(calls, node)
		}
		node.ForEachChild(visit)
		return false
	}
	visit(file.AsNode())
	return calls
}

func TestNeoscriptFluentGenericSelection(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"checked", "direct", "noCheck", "typeQuery"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			opts := &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}}
			if mode == "noCheck" {
				opts.NoCheck = core.TSTrue
			}
			p := newProgram(t, map[string]string{
				"/src/lib.ts": fluentBox,
				"/src/main.ts": `import { Box } from "./lib.js";
declare const box: Box<number>;
export const mapped = box.map(n => n.toFixed());
const value: string = mapped.value;
export const explicit = box.map<number, boolean>(n => n > 0);
`,
			}, []string{"/src/lib.ts", "/src/main.ts"}, opts)
			if mode == "checked" {
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
			}
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			if mode == "typeQuery" {
				c.GetTypeAtLocation(neoscriptNamedNode(t, file, "mapped"))
			}
			prepared, err := c.PrepareNeoscriptEmit(t.Context(), file, neoscript.EmitJavaScript)
			if err != nil {
				t.Fatal(err)
			}
			operations := 0
			for node := range prepared.Nodes() {
				operations += len(node.Plan.Operations)
			}
			if operations != 2 {
				t.Fatalf("prepared %d fluent operations, want 2", operations)
			}
			var selected []checker.NeoscriptSelection
			for _, call := range fluentCalls(file) {
				result, ok := c.NeoscriptResult(call)
				if !ok {
					continue
				}
				if len(result.Plan.Operations) != 1 || len(result.Selections) != 1 {
					t.Fatalf("incomplete selection: %+v", result)
				}
				op := result.Plan.Operations[0]
				selection := result.Selections[0]
				if op.Kind != neoscript.AnnotationFluent || op.ExportName != "map" || op.Name != "map" || op.Source != p.GetSourceFile("/src/lib.ts") || op.Declaration != selection.Original.Declaration() || op.Receiver != call.Expression().Expression() || op.Annotation == (neoscript.AnnotationID{}) {
					t.Fatalf("lost operation provenance: %+v", op)
				}
				if len(selection.Original.Parameters()) != 2 || len(selection.Editor.Parameters()) != 1 || selection.Editor.ThisParameter() == nil || selection.Original.ThisParameter() != nil || selection.Instantiated == selection.Original {
					t.Fatalf("incorrect adapted selection: %+v", selection)
				}
				selected = append(selected, selection)
			}
			if len(selected) != 2 {
				t.Fatalf("got %d selections", len(selected))
			}
			if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, "mapped"))); got != "Box<string>" {
				t.Fatalf("mapped type = %s", got)
			}
			if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, "explicit"))); got != "Box<boolean>" {
				t.Fatalf("explicit type = %s", got)
			}
		})
	}
}

func TestNeoscriptFluentPredicatesAndArity(t *testing.T) {
	t.Parallel()

	source := fluentBox + `
/** @@ fluent Box isString */
export declare function isString(self: Box<unknown>): self is Box<string>;
/** @@ fluent Box assertString */
export declare function assertString(self: Box<unknown>): asserts self is Box<string>;
/** @@ fluent Box isValue */
export declare function isValue(self: Box<unknown>, value: unknown): value is string;
/** @@ fluent Box optional */
export declare function optional<A>(self: Box<A>, value?: A): A;
/** @@ fluent Box rest */
export declare function rest<A>(self: Box<A>, ...values: A[]): A;
export function test(box: Box<unknown>, other: unknown) {
 if (box.isString()) { const s: string = box.value; }
 if (box.isValue(other)) { const s: string = other; }
 box.assertString();
 const s: string = box.value;
 box.optional(); box.optional("x"); box.rest(); box.rest("x", "y");
}
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestNeoscriptFluentPrecedenceAndRejectedCalls(t *testing.T) {
	t.Parallel()

	source := fluentBox + `
/** @@ fluent Box constrained */
export declare function constrained<A extends string>(self: Box<A>, f: (a: A) => A): Box<A>;
declare const box: Box<number>;
declare const real: Box<number> & { map(f: (n: number) => string): "native" };
export const native: "native" = real.map(n => n.toFixed());
export const extracted = box.map;
box.map();
box.map(n => n, "extra");
box.constrained(n => n);
box.map<string, string>(n => n);
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) != 5 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("got %d diagnostics, want 5", len(ds))
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, call := range fluentCalls(file) {
		if result, ok := c.NeoscriptResult(call); ok {
			t.Fatalf("native/rejected call has plan: %+v", result)
		}
	}
}

func TestNeoscriptFluentOverloadsAndPreparation(t *testing.T) {
	t.Parallel()

	source := fluentBox + `
/** @@ fluent Box choose 0 */
export declare function wrong<A>(self: Box<A>, f: (a: A) => number, tag: "wrong"): number;
/** @@ fluent Box choose 1 */
export declare function right<A, B>(self: Box<A>, f: (a: A) => B, tag: "right"): Box<B>;
/** @@ fluent Box defaults */
export declare function defaults<A extends number, B = string>(self: Box<A>, value?: B): Box<B>;
/** @@ fluent Box tuple */
export declare const tuple: <A>(self: Box<A>, ...values: [A, A?]) => A;
declare const box: Box<number>;
export const chosen = box.choose(n => n.toFixed(), "right");
const check: Box<string> = chosen;
const d: Box<string> = box.defaults();
box.tuple(1); box.tuple(1, 2);
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	calls := fluentCalls(file)
	probe, candidates := checker.GetResolvedSignatureForSignatureHelp(calls[0], 2, c)
	if probe == nil || len(candidates) != 2 {
		t.Fatal("missing normal overload candidates")
	}
	for _, call := range calls {
		if _, ok := c.NeoscriptResult(call); ok {
			t.Fatal("signature help published an operation")
		}
	}
	prepared, err := c.PrepareNeoscriptEmit(t.Context(), file, neoscript.EmitDeclaration)
	if err != nil {
		t.Fatal(err)
	}
	operations := 0
	for node := range prepared.Nodes() {
		operations += len(node.Plan.Operations)
	}
	if operations != 4 {
		t.Fatalf("declaration preparation selected %d operations, want 4", operations)
	}
	result, ok := c.NeoscriptResult(calls[0])
	if !ok || result.Plan.Operations[0].ExportName != "right" {
		t.Fatalf("wrong overload provenance: %+v", result)
	}
	// A later signature-help probe must not overwrite the winning emit selection.
	checker.GetResolvedSignatureForSignatureHelp(calls[0], 2, c)
	again, _ := c.NeoscriptResult(calls[0])
	if again.Selections[0].Instantiated != result.Selections[0].Instantiated {
		t.Fatal("probe replaced winning signature")
	}
	release()
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestNeoscriptFluentNestedSelection(t *testing.T) {
	t.Parallel()

	source := fluentBox + `
declare const box: Box<number>;
declare function use<T>(value: T): T;
declare function overload(f: (x: number) => Box<number>, tag: "wrong"): void;
declare function overload(f: (x: number) => Box<string>, tag: "right"): void;
export const nested = use(box.map(n => n.toFixed()));
overload(n => box.map(x => x.toFixed()), "right");
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, call := range fluentCalls(file) {
		if call.Expression().Name().Text() != "map" {
			continue
		}
		if _, ok := c.NeoscriptResult(call); !ok {
			t.Fatalf("nested fluent call at %d lost its winning plan", call.Pos())
		}
	}
}

func TestNeoscriptFluentOptionalChainsAreNotSelected(t *testing.T) {
	t.Parallel()

	source := fluentBox + `
declare const box: Box<number>;
declare const maybe: Box<number> | undefined;
declare const outer: { box: Box<number> } | undefined;
box.map?.((n: number) => n);
maybe?.map((n: number) => n);
outer?.box.map((n: number) => n);
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) != 3 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("got %d diagnostics, want 3", len(ds))
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, call := range fluentCalls(file) {
		if _, ok := c.NeoscriptResult(call); ok {
			t.Fatal("optional-chain fluent has an unconditional lowering plan")
		}
	}
}

func TestNeoscriptFluentCheckerIsolation(t *testing.T) {
	t.Parallel()

	count := 2
	p := newProgram(t, map[string]string{
		"/src/lib.ts": fluentBox,
		"/src/main.ts": `import { Box } from "./lib.js";
declare const box: Box<number>;
export const result = box.map(n => n.toFixed());`,
	}, []string{"/src/lib.ts", "/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Checkers: &count})
	file := p.GetSourceFile("/src/main.ts")
	call := fluentCalls(file)[0]
	originals := make(chan *checker.Signature, count)
	p.ForEachCheckerParallel(func(_ int, c *checker.Checker) {
		if _, err := c.PrepareNeoscriptEmit(t.Context(), file, neoscript.EmitJavaScript); err != nil {
			t.Error(err)
			return
		}
		result, ok := c.NeoscriptResult(call)
		if !ok || len(result.Selections) != 1 {
			t.Error("missing checker-local selection")
			return
		}
		originals <- result.Selections[0].Original
		result.Plan.Operations[0].ExportName = "mutated"
		again, _ := c.NeoscriptResult(call)
		if again.Plan.Operations[0].ExportName != "map" {
			t.Error("mutable service result aliases checker state")
		}
	})
	close(originals)
	var signatures []*checker.Signature
	for original := range originals {
		signatures = append(signatures, original)
	}
	if len(signatures) != count || signatures[0] == signatures[1] {
		t.Fatal("fluent signatures must belong to two distinct checkers")
	}
}
