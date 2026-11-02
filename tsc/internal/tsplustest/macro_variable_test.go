package tsplustest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusVariableMacroDeclarations(t *testing.T) {
	t.Parallel()

	library := `/** @tsplus macro identity */
export const id=<A>(a:A):A=>{throw Error("macro called")};
/** @tsplus macro remove */
export declare const erased:{(...args:unknown[]):void};
/** @tsplus macro pipeable */
export declare const curry:<F extends (self:any,...extra:any[])=>any>(f:F)=>any;
/** @tsplus macro Do */
export declare const sequence:<A>(f:(_: {
 /** @tsplus macro Bind */
 <X>(a:X):X;
})=>A)=>A;
`
	main := `import {id as renamed,erased,curry,sequence} from "./macros.js";
import {box} from "./lib.js";
const pair=curry(<A,B>(self:A,b:B):[A,B]=>[self,b]);
let count=0;
erased(++count);
export const result=[renamed(3),pair("x")(2),sequence($=>{const a=$(box(2));return a+1}).run(),count];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/macros.ts": library, "/src/lib.ts": doLibrary, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "m.result"); got != `[3,[2,"x"],3,0]` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}
