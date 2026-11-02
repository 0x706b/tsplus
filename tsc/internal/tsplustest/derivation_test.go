package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusStructuralDerivation(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()

				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				source := `export const result = Derive<{a:"hello"; n:42; tuple:["x",3]; both: {left:"L"}&{right:"R"}; empty:{}}>();`
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, options)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != `{"a":"hello","n":42,"tuple":["x",3],"both":{"left":"L","right":"R"},"empty":{}}` {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
			})
		}
	}
}

const evidenceLibrary = `/** @tsplus type Show
 * @tsplus derive nominal
 */
export interface Show<A> { show:(value:A)=>string }
/** @tsplus implicit
 * @tsplus location "./lib.js"
 */
export const showNumber:Show<number>={show:n=>"n"+n};
/** @tsplus implicit
 * @tsplus location "./lib.js"
 */
export const showString:Show<string>={show:s=>"s"+s};
/** @tsplus derive Show<_> 10
 * @tsplus location "./lib.js"
 */
export function showObject<A>(...args:[fields:A extends object ? {[K in keyof A]:Show<A[K]>}:never]):Show<A> {
 return {show:a=>Object.keys(args[0]).map(k=>(args[0] as any)[k].show((a as any)[k])).join(",")};
}
export function show<A>(a:A, /** @tsplus auto */ evidence:Show<A>):string { return evidence.show(a) }
`

func TestTsPlusEvidenceAutoRoundTrip(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "declarationOnly"} {
			for _, remove := range []bool{false, true} {
				t.Run(fmt.Sprintf("%v/%s/remove=%v", module, mode, remove), func(t *testing.T) {
					t.Parallel()

					options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, Declaration: core.TSTrue, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse)}
					if mode == "noCheck" {
						options.NoCheck = core.TSTrue
					}
					if mode == "declarationOnly" {
						options.EmitDeclarationOnly = core.TSTrue
					}
					main := `import {Show,show} from "./lib.js";
export const result=[Derive<Show<{a:number;b:string}>>().show({a:2,b:"!"}),show(4),show<string>("x"),show(2,{show:()=>"supplied"})];`
					p := newProgram(t, map[string]string{"/src/lib.ts": evidenceLibrary, "/src/main.ts": main}, []string{"/src/main.ts"}, options)
					if mode == "checked" {
						requireNoDiagnostics(t, diagnostics(t.Context(), p))
					}
					out := emit(t, p)
					if mode != "declarationOnly" {
						if got := execute(t, out, module, "m.result"); got != `["n2,s!","n4","sx","supplied"]` {
							t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
						}
					}
					declaration := out["/out/lib.d.ts"]
					for _, tag := range []string{"derive nominal", "implicit", "derive Show<_> 10", "auto"} {
						if !strings.Contains(declaration, "@tsplus "+tag) {
							t.Fatalf("missing %s\n%s", tag, declaration)
						}
					}
					consumer := newProgram(t, map[string]string{"/src/lib.d.ts": declaration, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
					requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
					consumerOut := emit(t, consumer)
					if mode != "declarationOnly" {
						consumerOut["/out/lib.js"] = out["/out/lib.js"]
						if got := execute(t, consumerOut, module, "m.result"); got != `["n2,s!","n4","sx","supplied"]` {
							t.Fatal(got)
						}
					}
				})
			}
		}
	}
}

func TestTsPlusRecursiveEvidenceDeclarationRoundTrip(t *testing.T) {
	t.Parallel()

	library := evidenceLibrary + `
/** @tsplus derive Show lazy
 * @tsplus location "./lib.js" */
export function lazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):Show<A>{const result=args[0]({show:a=>result.show(a)});return result}
/** @tsplus derive Show<_> 0
 * @tsplus location "./lib.js" */
export function array<A extends readonly unknown[]>(...args:[element:Show<A[number]>]):Show<A>{return {show:values=>"["+values.map(args[0].show).join(";")+"]"}}
`
	main := `import {Show} from "./lib.js";
interface Tree{value:number;children:Tree[]}
export const result=Derive<Show<Tree>>().show({value:1,children:[{value:2,children:[]}]});`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, Declaration: core.TSTrue, RemoveComments: core.TSTrue}
		p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": main}, []string{"/src/main.ts"}, options)
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		producer := emit(t, p)
		consumer := newProgram(t, map[string]string{"/src/lib.d.ts": producer["/out/lib.d.ts"], "/src/main.ts": main}, []string{"/src/main.ts"}, options)
		requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
		out := emit(t, consumer)
		out["/out/lib.js"] = producer["/out/lib.js"]
		if got := execute(t, out, module, "m.result"); got != `"n1,[n2,[]]"` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}

func TestTsPlusLocalEvidenceHygiene(t *testing.T) {
	t.Parallel()

	source := `export interface Evidence { value:number }
/** @tsplus implicit */
export const global:Evidence={value:1};
function parameter(e:Evidence) {
 const original=e;
 function nested() {
  const e="shadow";
  return [Derive<Evidence>().value,e];
 }
 return [nested(),original===e,{e}.e.value];
}
function locals() {
 /** @tsplus implicit local */
 const first:Evidence={value:2};
 /** @tsplus implicit local */
 const second:Evidence={value:3};
 const before=Derive<Evidence>().value;
 {
 /** @tsplus implicit local */
 const inner:Evidence={value:4};
 return [before,Derive<Evidence>().value,first.value,second.value,inner.value]; }
}
export const result=[parameter({value:9}),locals()];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[[9,"shadow"],true,9],[2,4,2,3,4]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusLazyConversion(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A>{():A}
let calls=0;
function value(){calls++;return 7}
function defer<A>(a:Lazy<A>):Lazy<A>{return a}
function pick(a:Lazy<number>,flag:"lazy"):string;
function pick(a:number,flag:"eager"):string;
function pick(a:any,flag:any):string{return typeof a}
const thunk=defer(value());
const already=defer(()=>3);
const before=calls;
export const result=[before,thunk(),thunk(),already(),calls,pick(1,"eager")];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "m.result"); got != `[0,7,7,3,2,"number"]` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}
