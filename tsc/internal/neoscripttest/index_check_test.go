package neoscripttest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

const indexBox = `/** @@ type Box */
export interface Box<A> { value: A; [key: number]: number }
/** @@ index Box */
export declare function lookup<A>(self: Box<A>, key: string): A;
declare const box: Box<boolean>;
`

func TestNeoscriptIndexerBeforeNativeAndFallback(t *testing.T) {
	t.Parallel()

	source := indexBox + `
export const custom: boolean = box["hello"];
export const native: number = box[0];
box[0] = 1;
delete box[0];
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	plans := 0
	for _, node := range neoscriptNodes(file, ast.KindElementAccessExpression) {
		result, ok := c.NeoscriptResult(node)
		if !ok {
			continue
		}
		plans++
		op := result.Plan.Operations[0]
		if op.Kind != neoscript.AnnotationIndexer || op.ExportName != "lookup" || op.Receiver != node.Expression() || len(result.Selections) != 1 {
			t.Fatalf("wrong index plan: %+v", result)
		}
	}
	if plans != 1 {
		t.Fatalf("got %d index plans, want 1", plans)
	}
}

func TestNeoscriptIndexerNativeWritesDespiteReadOverride(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Indexed */
export interface Indexed { [key: number]: number }
/** @@ index Indexed */
export declare function lookup(self: Indexed, key: number): string;
declare const value: Indexed;
const read: string = value[0];
value[0] = 1;
value[0] += 1;
value[0] ||= 1;
value[0]++;
delete value[0];
[value[0]] = [1];
for (value[0] of [1]) {}
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	plans := 0
	for _, node := range neoscriptNodes(file, ast.KindElementAccessExpression) {
		if _, ok := c.NeoscriptResult(node); ok {
			plans++
		}
	}
	if plans != 1 {
		t.Fatalf("got %d plans, only read should lower", plans)
	}
}

func TestNeoscriptIndexerFirstSlotFailureDoesNotSearchOthers(t *testing.T) {
	t.Parallel()

	source := `/** @@ type First */
export interface First { [key: string]: number }
/** @@ type Second */
export interface Second { second: boolean }
/** @@ index First */
export declare function first(self: First, index: boolean): "first";
/** @@ index Second */
export declare function second(self: Second, index: string): "second";
declare const value: First & Second;
export const native: number = value["key"];
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, node := range neoscriptNodes(file, ast.KindElementAccessExpression) {
		if _, ok := c.NeoscriptResult(node); ok {
			t.Fatal("later indexer selected after first slot failure")
		}
	}
}

func TestNeoscriptIndexerRejectsReferenceTargetsAndOptionalChains(t *testing.T) {
	t.Parallel()

	source := indexBox + `
box["a"] = true;
box["a"] += 1;
box["a"] ||= true;
box["a"]++;
delete box["a"];
[box["a"]] = [true];
({ a: box["a"] } = { a: true });
for (box["a"] of [true]) {}
for (box["a"] in {}) {}
box?.["a"];
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	targets, chains := 0, 0
	for _, d := range ds {
		switch d.Code() {
		case 50211:
			targets++
		case 50210:
			chains++
		case 50100:
			t.Fatalf("semantic failure used the external-input diagnostic: %v", d)
		default:
			t.Log(d.String())
		}
	}
	if targets != 9 || chains != 1 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("got %d target and %d chain diagnostics, want 9 and 1", targets, chains)
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, node := range neoscriptNodes(file, ast.KindElementAccessExpression) {
		if _, ok := c.NeoscriptResult(node); ok {
			t.Fatal("unsupported index target/chain has plan")
		}
	}
}
