package neoscripttest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptPipeableMacroGenericPartition(t *testing.T) {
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
		if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, name))); got != want {
			t.Errorf("%s=%s, want %s", name, got, want)
		}
	}
}

const pipeableMacroLibrary = `/** @@ type Box */
export interface Box<A>{value:A}
/** @@ fluent Box pair
 * @@ location "./lib.js" */
export const pair=<A,B>(self:Box<A>,b:B):[A,B] => [self.value,b];
export const pairP=Pipeable(pair);
/** @@ macro pipeable */
export declare function renamed<F extends (self:any,...rest:any)=>any>(f:F):any;
/** @@ location "./lib.js" */
export const aliasP=renamed(pair);
`

func TestNeoscriptPipeableMacroRoundTrip(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "declarationOnly"} {
			for _, remove := range []bool{false, true} {
				t.Run(fmt.Sprintf("%v/%s/remove=%v", module, mode, remove), func(t *testing.T) {
					t.Parallel()

					options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, Declaration: core.TSTrue, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse), ConfigFilePath: "/src/tsconfig.json", NeoscriptConfig: "./maps.json"}
					if mode == "noCheck" {
						options.NoCheck = core.TSTrue
					}
					if mode == "declarationOnly" {
						options.EmitDeclarationOnly = core.TSTrue
					}
					main := `import {Box,pairP,aliasP} from "./lib.js";
export const result=[pairP("x")({value:1}),aliasP(true)({value:2}),({value:3} as Box<number>).pair("y")];`
					p := newProgram(t, pipeableMacroFiles(main), []string{"/src/main.ts"}, options)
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
					if strings.Count(declaration, "@@ pipeable Box pair") != 2 || strings.Count(declaration, `@@ location "./lib.js"`) != 3 {
						t.Fatalf("missing or repeated generated metadata:\n%s", declaration)
					}
					for _, name := range []string{"pairP", "aliasP"} {
						if !strings.Contains(declaration, "*/\nexport declare const "+name+": <B>(b: B) => <A>(self: Box<A>) => [A, B];") {
							t.Fatalf("missing comment or type for %s:\n%s", name, declaration)
						}
					}
					// Consumer sees only declarations. Remove the data-first fluent annotation
					// to force lookup and execution through the generated pipeable surface.
					declaration = strings.ReplaceAll(declaration, "@@ fluent Box pair", "ordinary documentation")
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

func TestNeoscriptPipeableMacroNegatives(t *testing.T) {
	t.Parallel()

	wantCodes := map[string]int32{
		"rest-self":             50231,
		"rest-extra":            50231,
		"multiple-declarations": 50227,
		"not-initializer":       50005,
		"destructured-variable": 50226,
		"optional-call":         50225,
		"no-self":               50230,
		"overloads":             50229,
		"this":                  50230,
	}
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
				if d.Code() == 50100 {
					t.Fatalf("semantic failure used the external-input diagnostic: %v", d)
				}
				if d.Code() == wantCodes[name] {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing Pipeable diagnostic %d: %v", wantCodes[name], ds)
			}
		})
	}
}

func TestNeoscriptPipeableMacroRuntimeOrderAndIdentity(t *testing.T) {
	t.Parallel()

	source := `const log:string[]=[];
/** @@ fluent Number combine */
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

func TestNeoscriptPipeableMacroDeclarationIdentity(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/src/macros.ts": `/** @@ macro pipeable */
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

func TestNeoscriptPipeableMacroInitializerCaptureAndForwarding(t *testing.T) {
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

func TestNeoscriptPipeableMacroSuperReceiver(t *testing.T) {
	t.Parallel()

	for _, access := range []string{"super.combine", `super["combine"]`} {
		t.Run(access, func(t *testing.T) {
			t.Parallel()

			source := fmt.Sprintf(`let captures = 0;
class Base {
    constructor(readonly offset: number) {}
    add(self: number, extra: number) { return this.offset + self + extra; }
    get combine() { captures++; return this.add; }
}
class Derived extends Base {
    capture() {
        const saved = Pipeable(%s);
        return saved;
    }
}
const saved = new Derived(7).capture();
const atCapture = captures;
export const result = [atCapture, saved(2)(3), saved(4)(5), captures];`, access)
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, OutDir: "/out"})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[1,12,16,1]` {
				t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
			}
		})
	}
}

func pipeableMacroFiles(main string) map[string]string {
	return map[string]string{
		"/src/lib.ts":    pipeableMacroLibrary,
		"/src/main.ts":   main,
		"/src/maps.json": `{"importMap":{"^/src/lib\\.ts$":"./lib.js"}}`,
	}
}

func TestNeoscriptPipeableMacroRepeatedDeclarationEmit(t *testing.T) {
	t.Parallel()

	p := newProgram(t, pipeableMacroFiles(""), []string{"/src/lib.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, OutDir: "/out", Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, RemoveComments: core.TSTrue, ConfigFilePath: "/src/tsconfig.json", NeoscriptConfig: "./maps.json"})
	first := emit(t, p)
	second := emit(t, p)
	if first["/out/lib.d.ts"] != second["/out/lib.d.ts"] {
		t.Fatal("repeated declaration output changed")
	}
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}
