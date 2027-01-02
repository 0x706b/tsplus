package neoscripttest

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func neoscriptNodes(file *ast.SourceFile, kind ast.Kind) []*ast.Node {
	var nodes []*ast.Node
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == kind {
			nodes = append(nodes, node)
		}
		node.ForEachChild(visit)
		return false
	}
	visit(file.AsNode())
	return nodes
}

func TestNeoscriptOperatorsGenericContextAndPlans(t *testing.T) {
	t.Parallel()

	source := fluentBox + `
/** @@ operator Box + */
export declare function mapOp<A, B>(self: Box<A>, f: (a: A) => B): Box<B>;
/** @@ operator Box - */
export declare function rightOp<A>(left: number, right: Box<A>): A;
declare const box: Box<number>;
export const mapped = box + (n => n.toFixed());
const check: Box<string> = mapped;
export const fromRight = 1 - box;
const rightCheck: number = fromRight;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	operations := 0
	for _, node := range neoscriptNodes(file, ast.KindBinaryExpression) {
		result, ok := c.NeoscriptResult(node)
		if !ok {
			continue
		}
		operations++
		op := result.Plan.Operations[0]
		if op.Kind != neoscript.AnnotationOperator || op.Receiver != node.AsBinaryExpression().Left || op.Declaration == nil || op.Annotation == (neoscript.AnnotationID{}) || len(result.Selections) != 1 {
			t.Fatalf("incomplete operation: %+v", result)
		}
	}
	if operations != 2 {
		t.Fatalf("got %d operations, want 2", operations)
	}
	if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, "mapped"))); got != "Box<string>" {
		t.Fatalf("mapped = %s", got)
	}
}

func TestNeoscriptOperatorContextualGenericCall(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box<T> { readonly value: T }
/** @@ operator Box >>> */
export declare function compose<T>(left: Box<T>, right: Box<T>): Box<T>;
declare function empty<T>(): Box<T>;
declare const left: Box<never>;
const direct: Box<never> = compose(left, empty());
export const result: Box<never> = left >>> empty();
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestNeoscriptOperatorsLocalPrioritiesAndNoSwap(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Left */
export interface Left { l: 1 }
/** @@ type Right */
export interface Right { r: 1 }
/** @@ operator Left + 10 */
export declare function first(left: Left, right: Right): "left";
/** @@ operator Left + 20 */
export declare function later(left: Left, right: Right): "later";
/** @@ operator Right + 0 */
export declare function right(left: Left, right: Right): "right";
/** @@ operator Left - 1 */
export declare function negative(left: number, right: Left): "ordered";
declare const l: Left;
declare const r: Right;
export const result: "left" = l + r;
export const ordered: "ordered" = 1 - l;
l - 1;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) != 1 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("got %d diagnostics", len(ds))
	}
	if ds[0].Code() != 2345 || ds[0].Pos() != strings.LastIndex(source, "l - 1") {
		t.Fatalf("wrong operand diagnostic: %s at %d", ds[0].String(), ds[0].Pos())
	}
}

func TestNeoscriptOperatorsAttemptSuppressesNativeFallback(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box { n: number }
/** @@ operator Box + */
export declare function wrong(left: Box, right: boolean): never;
declare const b: Box;
const bad = b + "native string concatenation";
const native = 1 + 2;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) != 1 || ds[0].Code() != 2345 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("expected custom applicability error, got %d", len(ds))
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, node := range neoscriptNodes(file, ast.KindBinaryExpression) {
		if result, ok := c.NeoscriptResult(node); ok {
			t.Fatalf("failed/native operator has plan: %+v", result)
		}
	}
}
