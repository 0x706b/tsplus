package neoscripttest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptLoopPredicateQueryAndEmit(t *testing.T) {
	t.Parallel()
	source := `/** @@ type Box */
export interface Box { value: string | number }
/** @@ fluent Box isString */
export function isString(self: Box, tag: "string"): self is Box & {value:string};
export function isString(self: Box, tag: "number"): self is Box & {value:number};
export function isString(self: Box, tag: "string" | "number"): boolean { return typeof self.value === tag }
export function run(input: Box): string {
 let box: Box = input;
 let result = "";
 for (let i = 0; i < 2; i++) {
  if (box.isString("string")) result += box.value.toUpperCase();
  box = input;
 }
 return result;
}
export const result = run({value:"ok"});`
	for _, query := range []bool{false, true} {
		t.Run(map[bool]string{false: "checked", true: "queryFirst"}[query], func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, OutDir: "/out"})
			file := p.GetSourceFile("/src/main.ts")
			if query {
				c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
				var node *ast.Node
				for _, n := range neoscriptNodes(file, ast.KindPropertyAccessExpression) {
					if n.Name().Text() == "value" && n.Parent != nil && ast.IsPropertyAccessExpression(n.Parent) && n.Parent.Name().Text() == "toUpperCase" {
						node = n
					}
				}
				if node == nil {
					t.Fatal("missing narrowed value")
				}
				if got := c.TypeToString(c.GetTypeAtLocation(node)); got != "string" {
					t.Fatalf("narrowed value: %s", got)
				}
				release()
			}
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			var predicate *ast.Node
			for _, call := range fluentCalls(file) {
				if call.Expression().Name().Text() == "isString" {
					predicate = call
				}
			}
			if predicate == nil {
				t.Fatal("missing predicate call")
			}
			selected, ok := c.NeoscriptResult(predicate)
			if !ok || len(selected.Plan.Operations) != 1 || len(selected.Selections) != 1 || selected.Plan.Operations[0].ExportName != "isString" {
				t.Fatalf("incorrect predicate selection: %+v", selected)
			}
			release()
			out := emit(t, p)
			if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `"OKOK"` {
				t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
			}
		})
	}
}
