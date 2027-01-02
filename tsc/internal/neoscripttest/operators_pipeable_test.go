package neoscripttest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func TestNeoscriptPipeableOperatorAndIndexerPlans(t *testing.T) {
	t.Parallel()

	source := fluentBox + `
/** @@ pipeable-operator Box + */
export declare function mapOp<A, B>(f: (a: A) => B): (self: Box<A>) => Box<B>;
/** @@ pipeable-index Box */
export declare function lookup(key: string): <A>(self: Box<A>) => A;
declare const box: Box<number>;
export const mapped: Box<string> = box + (n => n.toFixed());
export const indexed: number = box["key"];
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, kind := range []ast.Kind{ast.KindBinaryExpression, ast.KindElementAccessExpression} {
		nodes := neoscriptNodes(file, kind)
		if len(nodes) != 1 {
			t.Fatalf("got %d nodes of kind %v", len(nodes), kind)
		}
		result, ok := c.NeoscriptResult(nodes[0])
		if !ok || len(result.Plan.Operations) != 1 {
			t.Fatalf("missing pipeable plan for %v", kind)
		}
		op := result.Plan.Operations[0]
		want := neoscript.AnnotationPipeableOperator
		if kind == ast.KindElementAccessExpression {
			want = neoscript.AnnotationPipeableIndexer
		}
		if op.Kind != want || op.Pipeable != neoscript.PipeableCurried || op.Receiver == nil {
			t.Fatalf("lost original pipeable kind: %+v", op)
		}
	}
}
