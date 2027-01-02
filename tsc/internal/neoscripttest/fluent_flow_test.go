package neoscripttest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func TestNeoscriptFluentBlockedInferencePreparation(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{"/src/main.ts": fluentBox + `
declare const box: Box<number>;
declare function use<A>(a: A, label: string): A;
export const result = use(box.map(n => n.toFixed()), "label");
`}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	var outer, inner *ast.Node
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsCallExpression(node) && ast.IsIdentifier(node.Expression()) && node.Expression().Text() == "use" {
			outer = node
		}
		if ast.IsCallExpression(node) && ast.IsPropertyAccessExpression(node.Expression()) && node.Expression().Name().Text() == "map" {
			inner = node
		}
		node.ForEachChild(visit)
		return false
	}
	visit(file.AsNode())
	if outer == nil || inner == nil {
		t.Fatal("missing calls")
	}
	c.GetContextualType(outer.Arguments()[1], checker.ContextFlagsIgnoreNodeInferences)
	if _, ok := c.NeoscriptResult(inner); ok {
		t.Fatal("blocked inference published a lowering decision")
	}
	if _, err := c.PrepareNeoscriptEmit(t.Context(), file, neoscript.EmitJavaScript); err != nil {
		t.Fatal(err)
	}
	if result, ok := c.NeoscriptResult(inner); !ok || len(result.Plan.Operations) != 1 {
		t.Fatal("normal preparation lost the cached successful fluent")
	}
	release()
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestNeoscriptFluentAssertionNativePrecedence(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box { kind: "plain" | "native"; value: unknown }
/** @@ fluent Box assertString */
export declare function assertString(self: Box): asserts self is Box & {value:string};
interface PlainBox extends Box {kind:"plain"}
interface NativeBox extends Box {kind:"native"; assertString():void}
export function test(box:PlainBox|NativeBox) {
 if (box.kind === "native") {
  box.assertString();
  const value:string=box.value;
 }
}
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) != 1 || ds[0].Code() != 2322 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("native assertion-free method must leave value unknown, got %d diagnostics", len(ds))
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, call := range fluentCalls(file) {
		if _, ok := c.NeoscriptResult(call); ok {
			t.Fatal("native method selected a fluent")
		}
	}
}
