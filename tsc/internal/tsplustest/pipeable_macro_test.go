package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusPipeableMacroGenericPartition(t *testing.T) {
	t.Parallel()

	source := `
export function pair<A,B>(self:A,b:B):[A,B] { return [self,b] }
export const paired=Pipeable(pair);
export const inferred=paired("x")(1);
export function dependent<A,B extends A>(self:A,b:B):[A,B] { return [self,b] }
export const dep=Pipeable(dependent);
export const constrained=dep<{x:number},{x:number;y:string}>({x:1,y:"y"})({x:2});
export function defaulted<A=number,B=A>(self:string,b?:B):B { return b! }
export const defaults=Pipeable(defaulted);
export const defaultResult=defaults()("self");
export function read<A>(self:A):A { return self }
export const readP=Pipeable(read);
export const inner=readP()<string>("x");
export const callback=Pipeable(<A,B>(self:A,f:(a:A)=>B):B=>f(self));
export const mapped=callback((n:number)=>n.toFixed())(1);
export function transitive<A,B extends A,C extends B>(self:A,c:C):C{return c}
export const transitiveP=Pipeable(transitive);
export const closed=transitiveP<{x:number},{x:number;y:string},{x:number;y:string;z:boolean}>({x:1,y:"y",z:true})({x:2});
export function innerConstraint<B,A extends B>(self:A,b:B):A{return self}
export const innerConstraintP=Pipeable(innerConstraint);
export const innerConstrained=innerConstraintP({x:0})({x:1,y:"y"});
export function shadow<A>(self:A,f:<A>(a:A)=>A):A{return self}
export const shadowP=Pipeable(shadow);
export const shadowed=shadowP(<X>(x:X)=>x)(1);

`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for name, want := range map[string]string{"inferred": "[number, string]", "constrained": "[{ x: number; }, { x: number; y: string; }]", "defaultResult": "number", "inner": "string", "mapped": "string", "closed": "{ x: number; y: string; z: boolean; }", "innerConstrained": "{ x: number; y: string; }", "shadowed": "1"} {
		if got := c.TypeToString(c.GetTypeAtLocation(tsPlusNamedNode(t, file, name))); got != want {
			t.Errorf("%s=%s, want %s", name, got, want)
		}
	}
}

const pipeableMacroLibrary = `/** @tsplus type Box */
export interface Box<A>{value:A}
/** @tsplus fluent Box pair
 * @tsplus location "./lib.js" */
export function pair<A,B>(self:Box<A>,b:B):[A,B]{return [self.value,b]}
/** @tsplus location "./lib.js" */
export const pairP=Pipeable(pair);
/** @tsplus macro pipeable */
export declare function renamed<F extends (self:any,...rest:any)=>any>(f:F):any;
/** @tsplus location "./lib.js" */
export const aliasP=renamed(pair);
`

func TestTsPlusPipeableMacroRoundTrip(t *testing.T) {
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
					main := `import {Box,pairP,aliasP} from "./lib.js";
export const result=[pairP("x")({value:1}),aliasP(true)({value:2}),({value:3} as Box<number>).pair("y")];`
					p := newProgram(t, map[string]string{"/src/lib.ts": pipeableMacroLibrary, "/src/main.ts": main}, []string{"/src/main.ts"}, options)
					if mode == "checked" {
						requireNoDiagnostics(t, diagnostics(t.Context(), p))
					}
					out := emit(t, p)
					if mode != "declarationOnly" {
						if got := execute(t, out, module, "m.result"); got != `[[1,"x"],[2,true],[3,"y"]]` {
							t.Fatalf("runtime=%s\n%s", got, out["/out/lib.js"])
						}
					}
					declaration := out["/out/lib.d.ts"]
					if !strings.Contains(declaration, "@tsplus pipeable Box pair") || !strings.Contains(declaration, "<B>(b: B) => <A>(self: Box<A>) => [A, B]") {
						t.Fatalf("missing generated metadata/type:\n%s", declaration)
					}
					// Consumer sees only declarations. Remove the data-first fluent annotation
					// to force lookup and execution through the generated pipeable surface.
					declaration = strings.ReplaceAll(declaration, "@tsplus fluent Box pair", "ordinary documentation")
					consumer := newProgram(t, map[string]string{"/src/lib.d.ts": declaration, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
					requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
					consumerOut := emit(t, consumer)
					if mode != "declarationOnly" {
						consumerOut["/out/lib.js"] = out["/out/lib.js"]
						if got := execute(t, consumerOut, module, "m.result"); got != `[[1,"x"],[2,true],[3,"y"]]` {
							t.Fatal(got)
						}
					}
				})
			}
		}
	}
}

func TestTsPlusPipeableMacroNegatives(t *testing.T) {
	t.Parallel()

	for name, source := range map[string]string{
		"rest-self":             `function f(...self:number[]){return self} const p=Pipeable(f);`,
		"rest-extra":            `function f(self:number,...extra:number[]){return extra} const p=Pipeable(f);`,
		"multiple-declarations": `function f(self:number,n:number){return self+n} const p=Pipeable(f),keep=1;`,
		"not-initializer":       `function f(self:number){return self} Pipeable(f);`,
		"destructured-variable": `function f(self:number){return self} const {p}=Pipeable(f);`,
		"optional-call":         `function f(self:number){return self} const p=Pipeable?.(f);`,
		"no-self":               `function f(){return 1} const p=Pipeable(f);`,
		"overloads":             `declare function f(self:number):number;declare function f(self:string):string;const p=Pipeable(f);`,
		"this":                  `function f(this:{x:number},self:number){return self} const p=Pipeable(f);`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			ds := diagnostics(t.Context(), p)
			found := false
			for _, d := range ds {
				if strings.Contains(d.String(), "Pipeable:") || d.Code() == 50005 {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing Pipeable diagnostic: %v", ds)
			}
		})
	}
}

func TestTsPlusPipeableMacroRuntimeOrderAndIdentity(t *testing.T) {
	t.Parallel()

	source := `const log:string[]=[];
/** @tsplus fluent Number combine */
export function combine(self:number,n:number){log.push("call");return self+n}
export const p=Pipeable(combine);
export const result=p((log.push("extra"),2))((log.push("self"),1));
function PipeableUnrelated(f:any){log.push("ordinary");return f}
export const ordinary=PipeableUnrelated(3);
export const events=log;
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: module, OutDir: "/out"})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "[m.result,m.ordinary,m.events]"); got != `[3,3,["extra","self","call","ordinary"]]` {
			t.Fatalf("%s\n%s", got, out["/out/main.js"])
		}
	}
}

func TestTsPlusPipeableMacroDeclarationIdentity(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/src/macros.ts": `/** @tsplus macro pipeable */
export declare function make<F extends (self:any,...rest:any)=>any>(f:F):any;`,
		"/src/main.ts": `import {make as renamed} from "./macros.js";
function Pipeable(f:number){return f+1}
function f<A,B>(self:A,n:B):[A,B]{return [self,n]}
const p=renamed(f);
export const result=[p("x")(1),Pipeable(2)];`,
	}
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: module, OutDir: "/out"})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if strings.Contains(out["/out/main.js"], "renamed(f)") {
			t.Fatal("renamed macro initializer was not lowered")
		}
		if got := execute(t, out, module, "m.result"); got != `[[1,"x"],3]` {
			t.Fatalf("%s\n%s", got, out["/out/main.js"])
		}
	}
}

func TestTsPlusPipeableMacroInitializerCaptureAndForwarding(t *testing.T) {
	t.Parallel()

	source := `export const log:string[]=[];
function factory(){log.push("factory");return function({value}: {value:number},n=4){log.push("call");return value+n}}
const p=Pipeable(factory());
export const result=[p()({value:1}),p(2)({value:3})];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: module, OutDir: "/out"})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "[m.result,m.log]"); got != `[[5,5],["factory","call","call"]]` {
			t.Fatalf("%s\n%s", got, out["/out/main.js"])
		}
	}
}

func TestTsPlusPipeableMacroRepeatedDeclarationEmit(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{"/src/lib.ts": pipeableMacroLibrary}, []string{"/src/lib.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, OutDir: "/out", Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, RemoveComments: core.TSTrue})
	first := emit(t, p)
	second := emit(t, p)
	if first["/out/lib.d.ts"] != second["/out/lib.d.ts"] {
		t.Fatal("repeated declaration output changed")
	}
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}
