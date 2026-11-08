package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func TestTsPlusMembersRejectReferencePositions(t *testing.T) {
	t.Parallel()

	for _, member := range []string{"box.content", "box.version", "Box.empty"} {
		for _, target := range []string{
			"%s = 1;", "%s += 1;", "%s ||= 1;", "%s &&= 1;", "%s ??= 1;", "++%s;", "%s--;", "delete %s;", "delete (%s);",
			"[%s] = [1];", "({ x: %s } = { x: 1 });", "[...%s] = [1];", "({ ...%s } = { x: 1 });",
			"for (%s of [1]) {}", "for (%s in {}) {}", "for ([%s] of [[1]]) {}", "for ({ x: %s } of [{ x: 1 }]) {}",
		} {
			statement := fmt.Sprintf(target, member)
			t.Run(statement, func(t *testing.T) {
				t.Parallel()

				p := newProgram(t, map[string]string{"/src/main.ts": membersBox + "\ndeclare let box: Box<number>;\n" + statement}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
				ds := diagnostics(t.Context(), p)
				found := false
				for _, d := range ds {
					if d.Code() == 2540 {
						found = true
					}
				}
				if !found {
					for _, d := range ds {
						t.Log(d.String())
					}
					t.Fatal("missing readonly extension diagnostic")
				}
				file := p.GetSourceFile("/src/main.ts")
				c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
				defer release()
				prepared, err := c.PrepareTsPlusEmit(t.Context(), file, tsplus.EmitJavaScript)
				if err != nil {
					t.Fatal(err)
				}
				for node := range prepared.Nodes() {
					if len(node.Plan.Operations) != 0 {
						t.Fatalf("reference target has lowering plan: %+v", node)
					}
				}
			})
		}
	}
}

func TestTsPlusMembersNativeReferencePositions(t *testing.T) {
	t.Parallel()

	source := membersBox + `
declare let box: Box<number> & { content: number; version?: number };
box.content = 1; box.content += 1; box.content ||= 1; box.content++; --box.content;
[box.content] = [1]; ({ x: box.content } = { x: 1 });
for (box.content of [1]) {} for (box.content in {}) {}
delete box.version;
`
	// for-in requires a string target; keep that native diagnostic independent of
	// extension readonly rejection.
	source = strings.Replace(source, "for (box.content in {}) {}", "", 1)
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestTsPlusMembersRejectOptionalChains(t *testing.T) {
	t.Parallel()

	for _, expression := range []string{
		"maybe?.content", "maybe?.version", "maybe?.identity(1)", "box.identity?.(1)", "(box.identity)?.(1)", "outer?.box.content", "outer?.box.version", "(outer?.box).content",
		"maybe?.((n: number) => n)", "box?.((n: number) => n)", "outer?.box((n: number) => n)",
	} {
		t.Run(expression, func(t *testing.T) {
			t.Parallel()

			source := membersBox + `
/** @tsplus fluent Box __call */
export declare function apply<A, B>(self: Box<A>, f: (a: A) => B): Box<B>;
declare const box: Box<number>;
declare const maybe: Box<number> | undefined;
declare const outer: { box: Box<number> } | undefined;
` + expression + ";"
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			if ds := diagnostics(t.Context(), p); len(ds) == 0 {
				t.Fatal("unsupported extension chain accepted")
			}
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			prepared, err := c.PrepareTsPlusEmit(t.Context(), file, tsplus.EmitJavaScript)
			if err != nil {
				t.Fatal(err)
			}
			for node := range prepared.Nodes() {
				if len(node.Plan.Operations) != 0 {
					t.Fatalf("chain has unconditional lowering plan: %+v", node)
				}
			}
		})
	}
}

func TestTsPlusMembersGetterArityAndTrace(t *testing.T) {
	t.Parallel()

	source := membersBox + `
/** @tsplus getter Box traced */
export declare const traced: <A>(self: Box<A>, __tsplusTrace: string) => A;
/** @tsplus getter Box optional */
export declare function optional<A>(self: Box<A>, n?: number): A;
/** @tsplus getter Box tuple */
export declare function tuple<A>(self: Box<A>, ...rest: []): A;
declare const box: Box<string>;
export const value: string = box.traced;
export const also: string = box.optional;
export const rest: string = box.tuple;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	traces := 0
	for _, node := range memberNodes(file, ast.KindPropertyAccessExpression) {
		result, ok := c.TsPlusResult(node)
		if !ok || len(result.Plan.Traces) == 0 {
			continue
		}
		trace := result.Plan.Traces[0]
		line, column := scanner.GetECMALineAndUTF16CharacterOfPosition(file, node.End())
		if node.Name().Text() != "traced" || len(result.Plan.Traces) != 1 || trace.Position != 1 || trace.Expression != nil || trace.File != "/src/main.ts" || trace.Line != line+1 || trace.Column != int(column)+1 {
			t.Fatalf("wrong getter trace: %+v", trace)
		}
		traces++
	}
	if traces != 1 {
		t.Fatalf("got %d traces", traces)
	}
}

func TestTsPlusMembersGetterInvalidDeclarations(t *testing.T) {
	t.Parallel()

	for _, signature := range []string{
		"(self: Box<number>, required: number): number",
		"(self: Box<number>, __tsplusTrace: string, extra: number): number",
		"(self: Box<number>, ___tsplusTrace: string): number",
		"(self: Box<number>, ...required: [number]): number",
		"(...self: Box<number>[]): number",
		"(): number",
	} {
		t.Run(signature, func(t *testing.T) {
			t.Parallel()

			source := membersBox + "\n/** @tsplus getter Box invalid */\nexport declare function invalid" + signature + ";"
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			ds := diagnostics(t.Context(), p)
			if len(ds) != 1 {
				for _, d := range ds {
					t.Log(d.String())
				}
				t.Fatalf("got %d diagnostics, want declaration arity error", len(ds))
			}
			if ds[0].Code() != 2554 {
				t.Fatalf("wrong diagnostic: %s", ds[0].String())
			}
		})
	}
}

func TestTsPlusMembersGetterChecksUnusedReplacedDeclarations(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/src/main.ts": membersBox + `
/** @tsplus getter Box unused */
export declare function bad(self: Box<number>, extra: number): number;`,
		"/src/other.ts": `import { Box } from "./main.js";
/** @tsplus getter Box unused */
export declare function replacement(self: Box<number>): number;
/** @tsplus getter Box missing */
export declare const notCallable: number;`,
	}
	p := newProgram(t, files, []string{"/src/main.ts", "/src/other.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	for path, code := range map[string]int32{"/src/main.ts": 2554, "/src/other.ts": 2349} {
		file := p.GetSourceFile(tspath.RootedFilePathFromNormalized(path))
		if ds := p.GetSemanticDiagnostics(t.Context(), file); len(ds) != 1 || ds[0].Code() != code {
			t.Fatalf("%s: expected one TS%d from its unused getter, got %v", path, code, ds)
		}
	}
}

func TestTsPlusMembersSyntheticAndRuntimeCompanions(t *testing.T) {
	t.Parallel()

	source := membersBox + `
/** @tsplus companion ClassOps */
export class Runtime { static make(value: number): "native" { return "native"; } }
/** @tsplus static ClassOps make */
export declare function ignored(value: number): "extension";
/** @tsplus static ClassOps extra */
export declare const extra: "extra";
/** @tsplus static ClassOps __call */
export declare function classCall(value: number): Runtime;
export const native: "native" = Runtime.make(1);
export const runtimeExtra: "extra" = Runtime.extra;
export const called: Runtime = Runtime(1);
export const invalid = Box.value;
/** @tsplus companion CollisionOps */
export interface Collision { value: number }
/** @tsplus static CollisionOps value */
export declare const collisionValue: "static";
export const collision: "static" = Collision.value;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) != 1 || ds[0].Code() != 2339 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("got %d diagnostics", len(ds))
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	counts := map[string]int{}
	for _, kind := range []ast.Kind{ast.KindCallExpression, ast.KindPropertyAccessExpression} {
		for _, node := range memberNodes(file, kind) {
			result, ok := c.TsPlusResult(node)
			if !ok {
				continue
			}
			op := result.Plan.Operations[0]
			counts[op.ExportName]++
			if op.ExportName == "collisionValue" {
				if op.Receiver != nil {
					t.Fatal("synthetic companion retained erased expression")
				}
			} else if op.Receiver == nil || op.Receiver.Text() != "Runtime" {
				t.Fatalf("runtime companion lost evaluation: %+v", op)
			}
		}
	}
	if counts["extra"] != 1 || counts["classCall"] != 1 || counts["collisionValue"] != 1 || len(counts) != 3 {
		t.Fatalf("wrong companion precedence: %v", counts)
	}
}

func TestTsPlusMembersNativeCallsKeepOrdinaryNarrowing(t *testing.T) {
	t.Parallel()

	for _, disabled := range []bool{false, true} {
		options := &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}}
		if disabled {
			options.TsPlusEnabled = core.TSFalse
		}
		p := newProgram(t, map[string]string{"/src/main.ts": `
export declare const guard: { (): boolean; value: unknown };
if (guard()) { const value: string = guard.value; }
export declare function isString(value: unknown): value is string;
export function check(value: unknown) { if (isString(value)) { const s: string = value; } }
`}, []string{"/src/main.ts"}, options)
		ds := diagnostics(t.Context(), p)
		if len(ds) != 1 || ds[0].Code() != 2322 {
			for _, d := range ds {
				t.Log(d.String())
			}
			t.Fatalf("native call narrowing changed (disabled=%v)", disabled)
		}
	}
}
