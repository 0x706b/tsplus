package tsplustest

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func TestTsPlusPipeableInvalidSelf(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, declaration string
		code              int32
	}{
		{"typedCallSignatureMultiple", `export declare const bad: { (n: number): (self: Box<number>, extra: number) => number };`, 50016},
		{"typedFunctionMultiple", `export declare function bad(n: number): (self: Box<number>, extra: number) => number;`, 50016},
		{"typedVariableMultiple", `export declare const bad: (n: number) => (self: Box<number>, extra: number) => number;`, 50016},
		{"inferredArrowMultiple", `export const bad = (n: number) => (self: Box<number>, extra: number) => self.value + n + extra;`, 50016},
		{"inferredBlockMultiple", `export function bad(n: number) { return (self: Box<number>, extra: number) => self.value + n + extra; }`, 50016},
		{"zero", `export declare function bad(n: number): () => number;`, 50016},
		{"nonCallableReturn", `export declare function bad(n: number): number;`, 50016},
		{"nonCallable", `export declare const bad: number;`, 50016},
		{"typedRest", `export declare const bad: { (n: number): (...self: Box<number>[]) => number };`, 50020},
		{"functionRest", `export declare function bad(n: number): (...self: Box<number>[]) => number;`, 50020},
		{"inferredRest", `export const bad = (n: number) => (...self: Box<number>[]) => n;`, 50020},
		{"innerOverloadMultiple", `export declare function bad(n: number): { (self: Box<number>): number; (self: Box<number>, extra: number): number };`, 50016},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{"/src/main.ts": pipeableBox + "/** @tsplus pipeable Box bad */\n" + test.declaration}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			ds := diagnostics(t.Context(), p)
			if len(ds) != 1 || !slices.ContainsFunc(ds, func(d *ast.Diagnostic) bool { return d.Code() == test.code }) {
				t.Fatalf("expected one TS%d for invalid self: %v", test.code, ds)
			}
		})
	}
}

func TestTsPlusPipeableInvalidSelfOtherLanes(t *testing.T) {
	t.Parallel()

	for _, annotation := range []string{"pipeable-operator Box +", "pipeable-index Box"} {
		t.Run(annotation, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{"/src/main.ts": pipeableBox + "/** @tsplus " + annotation + ` */
export declare const bad: { (n: number): (self: Box<number>, extra: number) => number };`}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			ds := diagnostics(t.Context(), p)
			if len(ds) != 1 || ds[0].Code() != 50016 {
				t.Fatalf("invalid other-lane pipeable diagnostics: %v", ds)
			}
		})
	}
}

func TestTsPlusPipeableAgreementAndPrecedence(t *testing.T) {
	t.Parallel()

	source := pipeableBox + `
/** @tsplus fluent Box choose 10 */
export declare function dataNumber(self: Box<number>, n: number): number;
/** @tsplus fluent Box choose 20 */
export declare function dataString(self: Box<string>, n: string): string;
/** @tsplus pipeable Box choose 0 */
export declare function good(n: string): (self: Box<string>) => string;
/** @tsplus pipeable Box choose */
export declare function wrongResult(n: number): (self: Box<number>) => string;
/** @tsplus fluent Box other */
export declare function other(self: Box<number>, n: number): number;
/** @tsplus pipeable Box choose
 * @tsplus pipeable Box other */
export declare function multipleTags(n: string): (self: Box<string>) => string;
/** @tsplus pipeable Box choose */
export declare function pipeableOnly(n: boolean): (self: Box<boolean>) => boolean;
/** @tsplus pipeable Box choose */
export declare function invalid(n: number): (self: Box<number>, extra: number) => number;
declare const n: Box<number>;
declare const s: Box<string>;
declare const b: Box<boolean>;
export const numberResult: number = n.choose(1);
export const stringResult: string = s.choose("one");
b.choose(true);
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	counts := make(map[int32]int)
	for _, d := range ds {
		counts[d.Code()]++
	}
	if counts[50018] != 3 || counts[50016] != 1 || len(ds) != 5 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("agreement/precedence diagnostic counts = %v", counts)
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	selected := 0
	for _, call := range fluentCalls(file) {
		if result, ok := c.TsPlusResult(call); ok {
			selected++
			op := result.Plan.Operations[0]
			if op.Kind != tsplus.AnnotationFluent || op.Pipeable != tsplus.PipeableNone || op.ExportName != "dataNumber" && op.ExportName != "dataString" {
				t.Fatalf("pipeable family replaced data-first family: %+v", op)
			}
		}
	}
	if selected != 2 {
		t.Fatalf("got %d data-first selections, want 2", selected)
	}
}

func TestTsPlusPipeableChecksUnusedSuppressedDeclarations(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/src/main.ts": pipeableBox + `
/** @tsplus fluent Box choose */
export function choose(self: Box<number>, n: number): number { return self.value + n; }
export const value = ({ value: 1 } as Box<number>).choose(2);`,
		"/src/other.ts": `import { Box } from "./main.js";
/** @tsplus pipeable Box choose */
export declare function mismatch(n: number): (self: Box<number>) => string;
/** @tsplus pipeable-operator Box + */
export declare function badOperator(n: number): () => number;
/** @tsplus pipeable-index Box */
export declare function badIndexer(n: number): () => number;`,
	}
	p := newProgram(t, files, []string{"/src/main.ts", "/src/other.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, p.GetSemanticDiagnostics(t.Context(), p.GetSourceFile("/src/main.ts")))
	ds := p.GetSemanticDiagnostics(t.Context(), p.GetSourceFile("/src/other.ts"))
	var codes []int32
	for _, d := range ds {
		codes = append(codes, d.Code())
	}
	if !slices.Equal(codes, []int32{50018, 50016, 50016}) {
		t.Fatalf("unused pipeable declaration diagnostics: %v", ds)
	}
}

func TestTsPlusPipeableAgreementIsOneWay(t *testing.T) {
	t.Parallel()

	// The source contract accepts any one contributing data-first function type
	// assignable to the flattened pipeable type, not pairwise overload equality.
	source := pipeableBox + `
/** @tsplus fluent Box read */
export declare function read(self: Box<unknown>, value: unknown): "narrow";
/** @tsplus pipeable Box read */
export declare function readP(value: string): (self: Box<number>) => string;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}
