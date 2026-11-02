package tsplustest

import (
	"fmt"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusFluentPredicateRuntime(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */ export interface Box<A>{readonly value:A}
/** @tsplus fluent Box isString */
export function isString(self:Box<unknown>):self is Box<string>{return typeof self.value==="string"}
/** @tsplus fluent Box assertString */
export function assertString(self:Box<unknown>):asserts self is Box<string>{if(!isString(self))throw new Error("not a string")}
function check(box:Box<unknown>){if(box.isString())return box.value.toUpperCase();return "no"}
function assert(box:Box<unknown>){box.assertString();return box.value.toUpperCase()}
export const result=[check({value:"ok"}),check({value:1}),assert({value:"yes"})];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			if got := execute(t, emit(t, p), module, "m.result"); got != `["OK","no","YES"]` {
				t.Fatalf("predicate runtime=%s", got)
			}
		})
	}
}

func TestTsPlusFluentDownlevel(t *testing.T) {
	t.Parallel()

	files := map[string]string{"/src/main.ts": fluentLibrary + `export const result=({value:1} as Box<number>).map(n=>({n})?.n+1);`}
	p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2015, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	if got := execute(t, emit(t, p), core.ModuleKindCommonJS, "m.result.value"); got != "2" {
		t.Fatalf("runtime=%s", got)
	}
}

func TestTsPlusFluentLocalVariable(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/src/main.ts": `/** @tsplus type Box */ export interface Box<A> { value:A }
/** @tsplus fluent Box map */
export let transform = <A,B>(self:Box<A>, f:(a:A)=>B):Box<B>=>({value:f(self.value)});
function run(transform: boolean) { return ({value:1} as Box<number>).map(n=>n+1) }
export const first = run(false);
transform = (self, f) => ({value:f(self.value), extra:true});
export const second = run(true);
`}
			p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			outputs := emit(t, p)
			if got := execute(t, outputs, module, "[m.first.value,m.second.value,m.second.extra]"); got != "[2,2,true]" {
				t.Fatalf("runtime=%s\n%s", got, outputs["/out/main.js"])
			}
		})
	}
}
