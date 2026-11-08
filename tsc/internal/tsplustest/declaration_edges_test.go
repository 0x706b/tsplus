package tsplustest

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusDeclarationExternalRoundTrip(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, remove := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/remove=%v", module, remove), func(t *testing.T) {
				t.Parallel()

				files := map[string]string{
					"/src/lib.ts": `/** Ordinary documentation. */
export interface Box<A> {value:A}
export function __map<A,B>(self:Box<A>,f:(a:A)=>B):Box<B>{return {value:f(self.value)}}
export const untouched=1;
`,
					"/src/annotations.json": `{"./lib.js":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"external/Box"}]},{"definitionName":"__map","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"external/Box","name":"map"}]}]}`,
				}
				p := newProgram(t, files, []string{"/src/lib.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Declaration: core.TSTrue, DeclarationMap: core.TSTrue, OutDir: "/out", Types: []string{}, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse), ConfigFilePath: "/src/tsconfig.json", TsPlusTypes: []string{"./annotations.json"}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				producer := emit(t, p)
				declaration := producer["/out/lib.d.ts"]
				for _, tag := range []string{"@tsplus type external/Box", "@tsplus fluent external/Box map", `@tsplus location "./lib.js"`} {
					if !strings.Contains(declaration, tag) {
						t.Fatalf("missing %s:\n%s", tag, declaration)
					}
				}
				// Eligible unmatched external declarations retain location metadata too.
				if count := strings.Count(declaration, `@tsplus location "./lib.js"`); count != 3 {
					t.Fatalf("locations=%d:\n%s", count, declaration)
				}
				consumer := newProgram(t, map[string]string{"/src/lib.d.ts": declaration, "/src/main.ts": `import {Box} from "./lib.js";
export const result=({value:2} as Box<number>).map(n=>n+3);
const value:number=result.value;
// @ts-expect-error result remains generic
const bad:string=result.value;
`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
				out := emit(t, consumer)
				out["/out/lib.js"] = producer["/out/lib.js"]
				if got := execute(t, out, module, "m.result.value"); got != "5" {
					t.Fatal(got)
				}
			})
		}
	}
}

func TestTsPlusDeclarationPublicExportAliases(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, importFrom := range []string{"./lib.js", "./impl.js"} {
			t.Run(fmt.Sprintf("%v/%s", module, importFrom), func(t *testing.T) {
				t.Parallel()

				files := map[string]string{
					"/src/impl.ts": `/** @tsplus type Box */
export interface Box {value:number}
/** @tsplus fluent Box add
 * @tsplus location "./lib.js" */
export function addImpl(self:Box,n:number):Box {return {value:self.value+n}}
/** @tsplus type Evidence
 * @tsplus derive nominal */
export interface Evidence<A> {value:A}
/** @tsplus implicit
 * @tsplus location "./lib.js" */
export const numberImpl:Evidence<number>={value:5};
/** @tsplus derive Evidence<_> 0
 * @tsplus location "./lib.js" */
export function ruleImpl<A>(...args:[fields:A extends object?{[K in keyof A]:Evidence<A[K]>}:never]):Evidence<A>{const value:any={};for(const k in args[0])value[k]=args[0][k].value;return {value}}
export function use<A>(value:A,/** @tsplus auto */ evidence:Evidence<A>){return evidence.value}
`,
					"/src/lib.ts": `export {Box,Evidence,use,addImpl as "public-add",numberImpl as "public-number",ruleImpl as "public-rule"} from "./impl.js";`,
					"/src/main.ts": `import {Box,Evidence,use} from "./lib.js";
export const result=[({value:1} as Box).add(2).value,use<number>(0),Derive<Evidence<{a:number}>>().value.a];`,
				}
				files["/src/main.ts"] = strings.ReplaceAll(files["/src/main.ts"], "./lib.js", importFrom)
				p := newProgram(t, files, []string{"/src/main.ts", "/src/lib.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Declaration: core.TSTrue, OutDir: "/out", Types: []string{}, RemoveComments: core.TSTrue})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				producer := emit(t, p)
				if got := execute(t, producer, module, "m.result"); got != "[3,5,5]" {
					t.Fatal(got)
				}
				consumer := newProgram(t, map[string]string{"/src/main.ts": files["/src/main.ts"], "/src/impl.d.ts": producer["/out/impl.d.ts"], "/src/lib.d.ts": producer["/out/lib.d.ts"]}, []string{"/src/main.ts", "/src/lib.d.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
				out := emit(t, consumer)
				out["/out/lib.js"] = producer["/out/lib.js"]
				out["/out/impl.js"] = producer["/out/impl.js"]
				if got := execute(t, out, module, "m.result"); got != "[3,5,5]" {
					t.Fatal(got)
				}
			})
		}
	}
}

func TestTsPlusDeclarationGlobalRegistrationAndScript(t *testing.T) {
	t.Parallel()

	for _, remove := range []bool{false, true} {
		t.Run(strconv.FormatBool(remove), func(t *testing.T) {
			t.Parallel()

			files := map[string]string{
				"/src/node_modules/model/index.d.ts": `export interface Model {value:number} export const factory:(n:number)=>Model;`,
				"/src/globals.ts": `/** Documentation.
 * @tsplus global */
/** @tsplus global */
import {Model as GlobalModel,factory as createModel} from "model";
export interface Local {model:GlobalModel}
`,
				"/src/lib.ts": `interface ScriptPublic {model:GlobalModel;factory:typeof createModel}
declare const scriptValue:ScriptPublic;`,
			}
			p := newProgram(t, files, []string{"/src/globals.ts", "/src/lib.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, OutDir: "/out", Types: []string{}, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse)})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if strings.Count(out["/out/globals.d.ts"], `from "model"`) != 1 || !strings.Contains(out["/out/globals.d.ts"], "@tsplus global") {
				t.Fatal(out["/out/globals.d.ts"])
			}
			consumer := newProgram(t, map[string]string{"/src/node_modules/model/index.d.ts": files["/src/node_modules/model/index.d.ts"], "/src/lib.d.ts": out["/out/lib.d.ts"], "/src/main.ts": `const model:number=scriptValue.factory(1).value; const p:ScriptPublic=scriptValue;`}, []string{"/src/lib.d.ts", "/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, TsPlusEnabled: core.TSFalse})
			requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
			// The retained global registration must itself work without the source.
			registered := newProgram(t, map[string]string{"/src/node_modules/model/index.d.ts": files["/src/node_modules/model/index.d.ts"], "/src/globals.d.ts": out["/out/globals.d.ts"], "/src/main.ts": `const model:GlobalModel={value:1}; const make:typeof createModel=n=>({value:n}); export {};`}, []string{"/src/globals.d.ts", "/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), registered))
		})
	}
}

func TestTsPlusDeclarationGlobalReferences(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/src/node_modules/world/index.d.ts": `export interface World { value: number }
export function useWorld(): World;`,
		"/src/globals.ts": `/** @tsplus global */
import {World as GlobalWorld, useWorld} from "world";`,
		"/src/body.ts": `export function publicFunction(): number { return useWorld().value }
export function unrelated(useWorld: string): string { return useWorld }`,
		"/src/explicit.ts": `export function explicit(value: GlobalWorld): GlobalWorld { return value }
export function makeInferred() { return { validate: (value: GlobalWorld) => value }; }`,
		"/src/inferred.ts": `import {explicit, makeInferred} from "./explicit.js";
export const inferred = explicit({value: 1});
export const inferredObject = makeInferred();`,
	}
	options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, OutDir: "/out", Types: []string{}}
	p := newProgram(t, files, []string{"/src/globals.ts", "/src/body.ts", "/src/inferred.ts"}, options)
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if declaration := out["/out/body.d.ts"]; strings.Contains(declaration, `"world"`) {
		t.Errorf("body-only use imported a global:\n%s", declaration)
	}
	if declaration := out["/out/explicit.d.ts"]; !strings.Contains(declaration, `import { World as GlobalWorld } from "world";`) {
		t.Errorf("explicit reference lost its import:\n%s", declaration)
	}
	if declaration := out["/out/inferred.d.ts"]; !strings.Contains(declaration, `import("world").World`) {
		t.Errorf("inferred type lost its module and export:\n%s", declaration)
	}
	consumer := newProgram(t, map[string]string{
		"/src/node_modules/world/index.d.ts": files["/src/node_modules/world/index.d.ts"],
		"/src/body.d.ts":                     out["/out/body.d.ts"], "/src/explicit.d.ts": out["/out/explicit.d.ts"], "/src/inferred.d.ts": out["/out/inferred.d.ts"],
		"/src/main.ts": `import {publicFunction, unrelated} from "./body.js";
import {explicit} from "./explicit.js";
import {inferred, inferredObject} from "./inferred.js";
const value: number = explicit(inferred).value + publicFunction();
const text: string = unrelated("value");
const validated: number = inferredObject.validate(inferred).value;
// @ts-expect-error inferred parameter remains World
inferredObject.validate({value: "wrong"});`,
	}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, TsPlusEnabled: core.TSFalse})
	requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
}

func TestTsPlusDeclarationParallelEmit(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{"/src/lib.ts": evidenceLibrary, "/src/main.ts": `import {show} from "./lib.js"; export const result=show(2);`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, OutDir: "/out", Types: []string{}, RemoveComments: core.TSTrue})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	expected := emit(t, p)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			out := emit(t, p)
			for file, text := range expected {
				if out[file] != text {
					t.Errorf("parallel declaration changed: %s", file)
				}
			}
		})
	}
	wg.Wait()
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestTsPlusDeclarationCrossFileSignatures(t *testing.T) {
	t.Parallel()

	for _, remove := range []bool{false, true} {
		t.Run(strconv.FormatBool(remove), func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{
				"/src/library.ts": `export function factory(): {
 /** @tsplus macro identity */
 <T>(value:T):T
} {return value=>value}
export function autoFactory(){return (x:number,/** @tsplus auto */ e:{value:1})=>x+e.value}
export function localFactory(){
 /** @tsplus macro identity */
 const identity=<T>(value:T)=>value;
 return identity;
}
`,
				"/src/bridge.ts": `import {factory,autoFactory,localFactory} from "./library.js";
export const identity=factory();
export const automatic=autoFactory();
export const local=localFactory();
`,
			}, []string{"/src/bridge.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, OutDir: "/out", Types: []string{}, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse)})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			declaration := out["/out/bridge.d.ts"]
			if strings.Count(declaration, "@tsplus auto") != 1 || strings.Count(declaration, "@tsplus macro identity") != 2 {
				t.Fatalf("lost or duplicated metadata:\n%s", declaration)
			}
			cp := newProgram(t, map[string]string{"/src/bridge.d.ts": declaration, "/src/library.d.ts": out["/out/library.d.ts"], "/src/main.ts": `import {identity,automatic,local} from "./bridge.js"; export const result=[identity(3),automatic(2),local(4)];`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), cp))
			js := emit(t, cp)["/out/main.js"]
			if strings.Contains(js, "identity(3)") || strings.Contains(js, "local(4)") || !strings.Contains(js, `"value": 1`) {
				t.Fatalf("semantic metadata was not consumed:\n%s\n%s", declaration, js)
			}
		})
	}
}

func TestTsPlusDeclarationUnsupportedScriptHeritage(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{"/src/node_modules/model/index.d.ts": `export interface Model {value:number}`, "/src/globals.ts": `/** @tsplus global */
import {Model as GlobalModel} from "model";`, "/src/lib.ts": `interface Public extends GlobalModel {}`}, []string{"/src/globals.ts", "/src/lib.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, Types: []string{}, OutDir: "/out"})
	result := p.Emit(t.Context(), compiler.EmitOptions{})
	if result == nil || !result.EmitSkipped || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code() != 50255 {
		t.Fatalf("expected safe script-scope diagnostic 50255: %v", result)
	}
}
