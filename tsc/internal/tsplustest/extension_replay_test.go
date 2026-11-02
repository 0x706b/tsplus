package tsplustest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func TestTsPlusOperationBlockedInferencePreparation(t *testing.T) {
	t.Parallel()

	for _, expression := range []string{"(box + 1)", "(box[0])"} {
		t.Run(expression, func(t *testing.T) {
			t.Parallel()

			source := fluentBox + `
/** @tsplus operator Box + */
export declare function add(self:Box<number>,n:number):number;
/** @tsplus index Box */
export declare function at(self:Box<number>,n:number):number;
declare const box:Box<number>;
declare function use<A>(a:A,label:string):A;
export const result=use(` + expression + `,"label");`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			var outer, inner *ast.Node
			var visit func(*ast.Node) bool
			visit = func(node *ast.Node) bool {
				if ast.IsCallExpression(node) && ast.IsIdentifier(node.Expression()) && node.Expression().Text() == "use" {
					outer = node
				}
				if ast.IsBinaryExpression(node) || ast.IsElementAccessExpression(node) {
					inner = node
				}
				node.ForEachChild(visit)
				return false
			}
			visit(file.AsNode())
			c.GetContextualType(outer.Arguments()[1], checker.ContextFlagsIgnoreNodeInferences)
			if _, ok := c.TsPlusResult(inner); ok {
				t.Fatal("blocked inference published a lowering plan")
			}
			if _, err := c.PrepareTsPlusEmit(t.Context(), file, tsplus.EmitJavaScript); err != nil {
				t.Fatal(err)
			}
			if result, ok := c.TsPlusResult(inner); !ok || len(result.Plan.Operations) != 1 {
				t.Fatal("normal preparation lost selected operation")
			}
		})
	}
}

func TestTsPlusOperationCachedWrapperReplay(t *testing.T) {
	t.Parallel()

	for _, operation := range []string{"box+box", "box[\"key\"]", "box.content", "box.current", "box.f(1)", "box(1)"} {
		for _, mode := range []string{"checked", "direct", "noCheck", "signatureHelp"} {
			t.Run(operation+"/"+mode, func(t *testing.T) {
				t.Parallel()

				source := `/** @tsplus type Box */
export interface Box {n:number}
/** @tsplus operator Box + */
export function add(left:Box,right:Box):number { return left.n+right.n }
/** @tsplus index Box */
export function lookup(self:Box,key:string):number { return self.n }
/** @tsplus getter Box content */
export function content(self:Box):number { return self.n }
/** @tsplus static Box current */
export const current=2;
/** @tsplus fluent Box f
 * @tsplus fluent Box __call
 */
export function f(self:Box,n:number):number { return self.n+n }
function wrap<T>(value:T):T {return value}
function pick(value:number,flag:"a"):number;
function pick(value:number,flag:"b"):number;
function pick(value:number,flag:"a"|"b"):number {return value}
const box:Box={n:1};
export const result=pick(wrap(` + operation + `),"b");`
				options := &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, OutDir: "/out"}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, options)
				if mode == "signatureHelp" {
					file := p.GetSourceFile("/src/main.ts")
					c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
					var call *ast.Node
					for _, node := range tsPlusNodes(file, ast.KindCallExpression) {
						if ast.IsIdentifier(node.Expression()) && node.Expression().Text() == "pick" {
							call = node
						}
					}
					checker.GetResolvedSignatureForSignatureHelp(call, 2, c)
					for _, kind := range []ast.Kind{ast.KindBinaryExpression, ast.KindElementAccessExpression, ast.KindPropertyAccessExpression} {
						for _, node := range tsPlusNodes(file, kind) {
							if _, ok := c.TsPlusResult(node); ok {
								t.Fatal("signature help published a selection")
							}
						}
					}
					if _, err := c.PrepareTsPlusEmit(t.Context(), file, tsplus.EmitJavaScript); err != nil {
						t.Fatal(err)
					}
					release()
				}
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				want := "2"
				if operation == "box[\"key\"]" || operation == "box.content" {
					want = "1"
				}
				if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != want {
					t.Fatalf("runtime=%s want=%s\n%s", got, want, out["/out/main.js"])
				}
			})
		}
	}
}

func TestTsPlusUnionUnifierResolvedBeforeUnion(t *testing.T) {
	t.Parallel()

	source := unificationTypes + `export type Named=A|B; export const first=unify(a); export const inferred=Math.random()?a:b; const check:Unified<Named>=inferred;`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	if got := c.TypeToString(c.GetTypeAtLocation(tsPlusNamedNode(t, file, "inferred"))); got != "Unified<A | B>" {
		t.Fatalf("unified = %s", got)
	}
}
