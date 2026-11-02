package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusMacroDispatchAndOrder(t *testing.T) {
	t.Parallel()

	library := `/** @tsplus macro pipe */
export function flow<A,B,C>(a:A,f:(a:A)=>B,g:(b:B)=>C):C {throw new Error("macro ran")}
/** @tsplus macro identity */
export function same<A>(a:A):A {throw new Error("macro ran")}
/** @tsplus macro remove */
export function erase(...args:unknown[]):void {throw new Error("macro ran")}
`
	source := `import {flow as pipeline,same as id,erase as gone} from "./lib.js";
const log:string[]=[];
function value(){log.push("value");return 2}
function stage(name:string,n:number){log.push(name);return (x:number)=>{log.push("run"+name);return x+n}}
function identity(x:number){log.push("ordinary");return x*3}
const piped=pipeline(value(),stage("first",3),stage("second",4));
const kept=id(value());
gone(value(),stage("erased",10));
export const result=[piped,kept,identity(2),log];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()

				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": source}, []string{"/src/main.ts"}, options)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != `[9,2,6,["value","first","second","runfirst","runsecond","value","ordinary"]]` {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
			})
		}
	}
}

func TestTsPlusMacroExtensionForms(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */
export interface Box {value:number}
/** @tsplus fluent Box pipe
 * @tsplus macro pipe */
export function pipe<A>(self:Box,f:(self:Box)=>A):A {throw new Error("macro ran")}
/** @tsplus operator Box >>
 * @tsplus macro pipe */
export function apply<A>(self:Box,f:(self:Box)=>A):A {throw new Error("macro ran")}
/** @tsplus getter Box identity
 * @tsplus macro identity */
export function identity(self:Box):Box {throw new Error("macro ran")}
const log:string[]=[];
function box():Box {log.push("box");return {value:3}}
function stage(){log.push("stage");return (b:Box)=>{log.push("run");return b.value+1}}
export const result=[box().pipe(stage()),box() >> stage(),box().identity.value,log];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[4,4,3,["box","stage","run","box","stage","run","box"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusTraceInjectionAndPropagation(t *testing.T) {
	t.Parallel()

	source := `export function leaf(__tsplusTrace?:string){return __tsplusTrace}
function outer(__tsplusTrace?:string){
 const shadow=(__tsplusTrace:string)=>leaf();
 return [leaf(),shadow("shadow"),leaf("explicit")];
}
function arrowScope(){const f=(__tsplusTrace?:string)=>leaf();return f("not propagated")}
export function wrong(___tsplusTrace?:string){return ___tsplusTrace}
export const result=[leaf(),outer(),outer("provided"),arrowScope(),wrong()];`
	// Every injected literal uses the original call's one-based end coordinates.
	leafEnd := strings.Index(source, "export const result=[leaf()") + len("export const result=[leaf()")
	prefix := source[:leafEnd]
	line := strings.Count(prefix, "\n") + 1
	column := len(prefix) - strings.LastIndex(prefix, "\n")
	mapped := fmt.Sprintf("mapped/main.ts:%d:%d", line, column)
	outerEnd := strings.Index(source, "export const result=[leaf(),outer()") + len("export const result=[leaf(),outer()")
	prefix = source[:outerEnd]
	outerTrace := fmt.Sprintf("mapped/main.ts:%d:%d", strings.Count(prefix, "\n")+1, len(prefix)-strings.LastIndex(prefix, "\n"))
	arrowEnd := strings.Index(source, "=>leaf();return f") + len("=>leaf()")
	prefix = source[:arrowEnd]
	arrowTrace := fmt.Sprintf("mapped/main.ts:%d:%d", strings.Count(prefix, "\n")+1, len(prefix)-strings.LastIndex(prefix, "\n"))
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/main.ts": source, "/src/maps.json": `{"traceMap":{"^/src/":"mapped/"}}`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, TsPlusConfig: "./maps.json", ConfigFilePath: "/src/tsconfig.json"})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		want := fmt.Sprintf(`[%q,[%q,%q,"explicit"],["provided","provided","explicit"],%q,null]`, mapped, outerTrace, outerTrace, arrowTrace)
		if got := execute(t, out, module, "m.result"); got != want {
			t.Fatalf("runtime=%s\nwant=%s\n%s", got, want, out["/out/main.js"])
		}
	}
}

func TestTsPlusTraceAutoLazyAndExtensions(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */
export interface Box {value:number}
/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A>{():A}
/** @tsplus fluent Box inspect */
export function inspect(self:Box, f:Lazy<number>, e:{kind:"evidence"},__tsplusTrace?:string){return [self.value,f(),e.kind,__tsplusTrace]}
function evidence(/** @tsplus auto */ e:{kind:"evidence"}){return e}
/** @tsplus getter Box trace */
export function getTrace(self:Box,__tsplusTrace?:string){return __tsplusTrace}
/** @tsplus operator Box + */
export function plus(self:Box,n:number,__tsplusTrace?:string){return [self.value+n,__tsplusTrace]}
function use(__tsplusTrace?:string){const b:Box={value:2};return [b.inspect(3,evidence()),b.trace,b+4]}
export const result=use("trace");`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[2,3,"evidence","trace"],"trace",[6,"trace"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}
