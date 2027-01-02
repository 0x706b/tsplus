package neoscripttest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptMacroNamedCallableTypes(t *testing.T) {
	t.Parallel()

	library := `type Identity=<A>(a:A)=>A;
export let count=0;
/** @@ macro identity */
export const typed:Identity=a=>{throw Error("macro ran")};
export const ordinary:Identity=a=>{count++;return a};
type Evidence=<A>()=>A;
/** @@ macro Derive */
export declare const evidence:Evidence;
type Curry=<F extends (self:any,...extra:any[])=>any>(f:F)=>any;
/** @@ macro pipeable */
export declare const curry:Curry;
type Sequence=<A>(f:(_: {
 /** @@ macro Bind */
 <X>(a:X):X;
})=>A)=>A;
/** @@ macro Do */
export declare const sequence:Sequence;
`
	main := `import {typed as alias,ordinary,count,evidence,curry,sequence} from "./macros.js";
import {box} from "./lib.js";
const pair=curry(<A,B>(self:A,b:B):[A,B]=>[self,b]);
export const result=[alias(2),ordinary(3),count,evidence<{tag:"ok"}>().tag,pair("x")(1),sequence($=>{const n=$(box(4));return n+1}).run()];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/macros.ts": library, "/src/lib.ts": doLibrary, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "m.result"); got != `[2,3,1,"ok",[1,"x"],5]` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}
