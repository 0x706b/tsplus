package neoscripttest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptOperatorDiscoveryForwardedContext(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ operand, parameter string }{
		{`flag && (n => n.toFixed())`, `false | ((n:number)=>string)`},
		{`flag ? (n => n.toFixed()) : false`, `false | ((n:number)=>string)`},
		{`callback ?? (n => n.toFixed())`, `(n:number)=>string`},
		{`callback || (n => n.toFixed())`, `(n:number)=>string`},
		{`{f: flag && (n => n.toFixed())}`, `{f: false | ((n:number)=>string)}`},
		{`[flag && (n => n.toFixed())]`, `(false | ((n:number)=>string))[]`},
		{`(sideEffect(), n => n.toFixed())`, `(n:number)=>string`},
		{`({f: n => n.toFixed()} as const)`, `{readonly f: (n:number)=>string}`},
	} {
		t.Run(test.operand, func(t *testing.T) {
			t.Parallel()

			source := `/** @@ type Box */
export interface Box { readonly box: unique symbol }
/** @@ operator Box + */
export declare function op(left: ` + test.parameter + `, right: Box): string;
declare function sideEffect(): void;
declare const flag: boolean;
declare const callback: undefined | ((n:number)=>string);
declare const box: Box;
export const result: string = (` + test.operand + `) + box;`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
		})
	}
}

func TestNeoscriptOperatorDiscoveryHigherOrderInference(t *testing.T) {
	t.Parallel()
	source := `/** @@ type Box */
export interface Box {value:number}
/** @@ operator Box || */
export declare function op(self:Box, other:Box):Box;
declare function id<A>(value:A):A;
declare function wrap<T,U>(f:(value:T)=>U):(value:T)=>U;
export const result: <A>(value:A)=>A = wrap(id || id);
export const inferred = wrap(id || id);`
	var want string
	for _, enabled := range []core.Tristate{core.TSFalse, core.TSTrue} {
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, NeoscriptEnabled: enabled})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		file := p.GetSourceFile("/src/main.ts")
		c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
		got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, "inferred")))
		release()
		if enabled == core.TSFalse {
			want = got
		} else if got != want {
			t.Fatalf("higher-order inferred type changed: got %s, want %s", got, want)
		}
	}
}

func TestNeoscriptOperatorDiscoveryMixedReplay(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"checked", "direct", "signatureHelp"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			source := `/** @@ type Box */
export interface Box { value: number }
/** @@ operator Box + */
export function op(self: Box, f: (n: number) => number): number { return f(self.value); }
function pick(value: number, flag: "a"): number;
function pick(value: number, flag: "b"): number;
function pick(value: number, flag: "a" | "b"): number { return value; }
const box: Box = {value: 3};
export const result = pick(1 + (box + (n => n * (2 + 3))) + 4, "b");`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Module: core.ModuleKindCommonJS, OutDir: "/out"})
			if mode == "checked" {
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
			} else if mode == "signatureHelp" {
				file := p.GetSourceFile("/src/main.ts")
				c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
				for _, node := range neoscriptNodes(file, ast.KindCallExpression) {
					if ast.IsIdentifier(node.Expression()) && node.Expression().Text() == "pick" {
						checker.GetResolvedSignatureForSignatureHelp(node, 2, c)
					}
				}
				release()
			}
			for range 2 {
				out := emit(t, p)
				if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "20" {
					t.Fatalf("runtime = %s, want 20", got)
				}
			}
		})
	}
}

// Keep the logical-prefix workload separate from arithmetic: its syntax
// classification must not repeatedly scan every preceding logical operand.
func BenchmarkNeoscriptNativeOperatorDiscovery(b *testing.B) {
	for _, operator := range []string{"+", "||", "&&", "??"} {
		for _, size := range []int{100, 1000, 4000} {
			for _, enabled := range []core.Tristate{core.TSFalse, core.TSTrue} {
				for _, contextual := range []bool{false, true} {
					b.Run(fmt.Sprintf("%s/%d/%v/contextual=%t", operator, size, enabled, contextual), func(b *testing.B) {
						source := `/** @@ type Box */
export interface Box {value:number}
/** @@ operator Box ` + operator + ` */
export declare function op(self:Box, other:Box):Box;
declare function value(): number;
declare function consume(n: number): number;
`
						expression := "value()" + strings.Repeat(" "+operator+" value()", size)
						if contextual {
							expression = "consume(" + expression + ")"
						}
						source += "export const result = " + expression + ";"
						files := map[string]string{"/src/main.ts": source}
						options := &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, NoLib: core.TSTrue, NeoscriptEnabled: enabled}
						b.ReportAllocs()
						b.ResetTimer()
						for range b.N {
							p := newProgram(b, files, []string{"/src/main.ts"}, options)
							if ds := p.GetSemanticDiagnostics(b.Context(), p.GetSourceFile("/src/main.ts")); len(ds) != 0 {
								b.Fatalf("unexpected diagnostics: %v", ds)
							}
						}
					})
				}
			}
		}
	}
}
