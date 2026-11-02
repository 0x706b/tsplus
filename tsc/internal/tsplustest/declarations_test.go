package tsplustest

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusDeclarationGlobals(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "declarationOnly"} {
			for _, remove := range []bool{false, true} {
				t.Run(fmt.Sprintf("%v/%s/remove=%v", module, mode, remove), func(t *testing.T) {
					t.Parallel()
					files := map[string]string{
						"/src/node_modules/model/index.d.ts": `export interface Model { value:number }
declare const factory: (value:number)=>Model;
export { factory as "make-model" };
export namespace API { interface Nested { text:string } }
`,
						"/src/globals.ts": `/** @tsplus global */
import { Model as GlobalModel, "make-model" as createModel, API as GlobalAPI } from "model";
export {};
`,
						"/src/lib.ts": `/** Library documentation. */
export interface Public { model:GlobalModel; factory:typeof createModel; nested:GlobalAPI.Nested }
export type Alias=GlobalModel;
export function consume(value:GlobalModel):GlobalModel { return value }
export const inferred=consume({value:1});
function hidden(value:GlobalModel) { return value }
export const shadow = <GlobalModel>(value:GlobalModel):GlobalModel=>value;
`,
					}
					opts := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Declaration: core.TSTrue, DeclarationMap: core.TSTrue, OutDir: "/out", Types: []string{}, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse)}
					if mode == "noCheck" {
						opts.NoCheck = core.TSTrue
					}
					if mode == "declarationOnly" {
						opts.EmitDeclarationOnly = core.TSTrue
					}
					p := newProgram(t, files, []string{"/src/globals.ts", "/src/lib.ts"}, opts)
					if mode == "checked" {
						requireNoDiagnostics(t, diagnostics(t.Context(), p))
					}
					out := emit(t, p)
					declaration := out["/out/lib.d.ts"]
					consumer := newProgram(t, map[string]string{
						"/src/node_modules/model/index.d.ts": files["/src/node_modules/model/index.d.ts"],
						"/src/lib.d.ts":                      declaration,
						"/src/main.ts": `import { Public, Alias, consume, inferred } from "./lib.js";
const model:Alias=consume({value:2});
const value:number=inferred.value;
const p:Public={model,factory:n=>({value:n}),nested:{text:"x"}};
// @ts-expect-error preserved model type
const bad:string=model.value;
`,
					}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Types: []string{}, TsPlusEnabled: core.TSFalse})
					requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
					if again := emit(t, p)["/out/lib.d.ts"]; declaration != again {
						t.Fatalf("repeated declaration emit changed:\n%s\nAGAIN:\n%s", declaration, again)
					}
					if remove && strings.Contains(declaration, "Library documentation") {
						t.Fatal("ordinary documentation survived")
					}
				})
			}
		}
	}
}

func TestTsPlusDeclarationNestedMetadata(t *testing.T) {
	t.Parallel()

	for _, remove := range []bool{false, true} {
		t.Run(strconv.FormatBool(remove), func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/src/lib.ts": `/** First documentation block. */
/** Second documentation block.
 * @tsplus type Evidence */
export interface Evidence { value:1 }
export function explicit(x:number, /** @tsplus auto */ e:Evidence):number { return x+e.value }
export const inferred=(x:number, /** @tsplus auto */ e:Evidence)=>x+e.value;
export const bind: {
 /** @tsplus macro identity */
 <T>(value:T):T
} = value=>value;
export const nested = (f: {
 /** @tsplus macro identity */
 <T>(value:T):T
})=>f;
`}
			opts := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, OutDir: "/out", Types: []string{}, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse)}
			p := newProgram(t, files, []string{"/src/lib.ts"}, opts)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			declaration := out["/out/lib.d.ts"]
			consumer := newProgram(t, map[string]string{"/src/lib.d.ts": declaration, "/src/main.ts": `import { explicit, inferred, bind, nested } from "./lib.js";
export const result=[explicit(1),inferred(2),bind(3),nested(bind)(4)];
`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
			js := emit(t, consumer)["/out/main.js"]
			if strings.Contains(js, "bind(") || strings.Contains(js, ")(4)") {
				t.Fatalf("nested macros lost:\n%s\n%s", declaration, js)
			}
			if !remove && (!strings.Contains(declaration, "First documentation") || !strings.Contains(declaration, "Second documentation")) {
				t.Fatalf("JSDoc blocks lost:\n%s", declaration)
			}
			if remove && (strings.Contains(declaration, "First documentation") || strings.Contains(declaration, "Second documentation")) {
				t.Fatalf("documentation survived:\n%s", declaration)
			}
		})
	}
}
