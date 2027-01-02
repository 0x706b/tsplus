package neoscripttest

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptOptionalAndIndirectEval(t *testing.T) {
	t.Parallel()

	for name, call := range map[string]string{"optional": `eval?.("0")`, "indirect": `(0, eval)("0")`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			source := strings.ReplaceAll(`import {box} from "./lib.js";
function derive(e: { n: number }) { CALL; return Derive<{n:number}>().n; }
const effect = Do($ => { const n = $(box(2)); CALL; return n; });
declare function traced(n: number, __neoscriptTrace?: string): number;
export function trace(__neoscriptTrace?: string) { CALL; return traced(1); }
/** @@ tailRec */
function recurse(n: number): number { CALL; if (!n) return 3; return recurse(n - 1); }
export const result = [derive({n:1}), effect.run(), recurse(2)];`, "CALL", call)
			p := newProgram(t, map[string]string{"/src/lib.ts": doLibrary, "/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{
				Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{},
			})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if !strings.Contains(out["/out/main.js"], "continue tailRec") {
				t.Fatalf("tail recursion was not rewritten:\n%s", out["/out/main.js"])
			}
			if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "[1,2,3]" {
				t.Fatalf("result = %s, want [1,2,3]", got)
			}
		})
	}
}

func TestNeoscriptDedicatedSemanticDiagnostics(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, source, message string
		code                  int32
	}{
		{
			"operator-arity",
			`/** @@ type Box */
export interface Box {value:number}
/** @@ operator Box + */
export function add(self:Box):Box{return self}
declare const box:Box;
export const result=box+box;`,
			"Operator extensions must accept both operands.", 50212,
		},
		{
			"optional-identity",
			`/** @@ macro identity */
declare function same<A>(a:A):A;
export const result=same?.(1);`,
			"Optional-chain identity macros are not supported.", 50213,
		},
		{
			"pipe-spread",
			`/** @@ macro pipe */
declare function pipe(...xs:any[]):any;
export const result=pipe(...[1]);`,
			"Pipe requires a starting value and non-spread stages without optional chaining.", 50214,
		},
		{
			"trace-eval",
			`declare function traced(n:number,__neoscriptTrace?:string):number;
export function f(__neoscriptTrace?:string){eval("__neoscriptTrace");return traced(1)}`,
			"Trace propagation cannot be hygienically renamed in a scope containing direct eval.", 50215,
		},
		{
			"trace-parenthesized-eval",
			`declare function traced(n:number,__neoscriptTrace?:string):number;
export function f(__neoscriptTrace?:string){(eval)("__neoscriptTrace");return traced(1)}`,
			"Trace propagation cannot be hygienically renamed in a scope containing direct eval.", 50215,
		},
		{
			"trace-asserted-eval",
			`declare function traced(n:number,__neoscriptTrace?:string):number;
export function f(__neoscriptTrace?:string){(eval as typeof eval)("__neoscriptTrace");return traced(1)}`,
			"Trace propagation cannot be hygienically renamed in a scope containing direct eval.", 50215,
		},
		{
			"trace-spread",
			`declare function traced(n?:number,__neoscriptTrace?:string):number;
const values:[number?]=[];
export const result=traced(...values);`,
			"Trace insertion after a spread requires a fixed-length tuple.", 50216,
		},
		{
			"pipeable-spread",
			`function f(self:number){return self}
export const result=Pipeable(...[f] as const);`,
			"Pipeable: requires one non-spread data-first function.", 50228,
		},
		{
			"pipeable-predicate",
			`function f(self:unknown):self is number{return typeof self==="number"}
export const result=Pipeable(f);`,
			"Pipeable: type predicates are not supported.", 50232,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/main.ts": test.source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			found := false
			for _, diagnostic := range diagnostics(t.Context(), p) {
				if diagnostic.Code() == 50100 {
					t.Fatalf("semantic failure used the external-input diagnostic: %v", diagnostic)
				}
				if diagnostic.Code() == test.code {
					found = true
					if !strings.Contains(diagnostic.String(), test.message) {
						t.Fatalf("diagnostic %d has the wrong message: %v", test.code, diagnostic)
					}
				}
			}
			if !found {
				t.Fatalf("missing diagnostic %d: %v", test.code, diagnostics(t.Context(), p))
			}
		})
	}
}
