package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusAmbientMacroImportElision(t *testing.T) {
	t.Parallel()

	library := `/** @tsplus macro identity */
export declare function same<A>(a:A):A;
/** @tsplus macro remove */
export declare function erase(...args:unknown[]):void;
/** @tsplus macro pipe */
export declare function flow<A,B>(a:A,f:(a:A)=>B):B;
export const kept=4;
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, variant := range []string{"named", "namespace", "mixed", "shadow", "exported", "verbatim"} {
			t.Run(fmt.Sprintf("%v/%s", module, variant), func(t *testing.T) {
				t.Parallel()

				if variant == "verbatim" && module == core.ModuleKindCommonJS {
					t.Skip("verbatim ESM test")
				}
				source := `import {same as renamed,erase,flow} from "./lib.js";
export const result=flow(renamed(2),n=>n+1);erase(renamed(9));`
				switch variant {
				case "namespace":
					source = `import * as M from "./lib.js"; export const result=M.flow(M.same(2),n=>n+1);M.erase(M.kept);`
				case "mixed":
					source = `import {same as renamed,kept,erase} from "./lib.js";export const result=renamed(kept);erase(renamed(9));`
				case "shadow":
					source = `import {same as renamed,erase} from "./lib.js";function f(renamed:number){return renamed};export const result=renamed(f(3));erase(2);`
				case "exported":
					source = `import {same as renamed,kept} from "./lib.js";export {kept as original};export const result=renamed(3);`
				}
				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if variant == "verbatim" {
					options.VerbatimModuleSyntax = core.TSTrue
				}
				p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": source}, []string{"/src/main.ts"}, options)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				want := "3"
				if variant == "mixed" {
					want = "4"
				}
				if got := execute(t, out, module, "m.result"); got != want {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
				if variant == "verbatim" && !strings.Contains(out["/out/main.js"], `import "./lib.js"`) {
					t.Fatalf("verbatim side-effect import missing\n%s", out["/out/main.js"])
				}
			})
		}
	}
}

func TestTsPlusMacroShapeAndDisabled(t *testing.T) {
	t.Parallel()

	for _, disabled := range []bool{false, true} {
		source := `/** @tsplus macro identity */
function same(...args:number[]){return args.length}
/** @tsplus macro remove */
function erase(n:number){return n+1}
export const result=[same(4),same(1,2),same(...[1,2]),erase(7)];`
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, TsPlusEnabled: core.IfElse(disabled, core.TSFalse, core.TSTrue)})
		ds := diagnostics(t.Context(), p)
		if disabled {
			requireNoDiagnostics(t, ds)
		} else if len(ds) != 1 || ds[0].Code() != 50015 {
			t.Fatalf("expected identity spread diagnostic: %v", ds)
		}
		out := emit(t, p)
		want := `[4,2,2,null]`
		if disabled {
			want = `[1,2,2,8]`
		}
		if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != want {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}

func TestTsPlusPipeSpreadDiagnostic(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus macro pipe */
declare function pipe(a:number,...steps:((a:number)=>number)[]):number;
export const result=pipe(1,...[(n:number)=>n+1]);`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) == 0 {
		t.Fatal("spread pipe was not diagnosed")
	}
}
