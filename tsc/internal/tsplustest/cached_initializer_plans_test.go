package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusCachedInitializerPlansAfterRejectedOverload(t *testing.T) {
	t.Parallel()
	const library = `/** @tsplus type SortedMap
 * @tsplus companion SortedMapOps */
export interface SortedMap<K,V> { readonly entries: ReadonlyArray<readonly [K,V]> }
/** @tsplus static SortedMapOps make
 * @tsplus location "./lib.js" */
export function make<K,V>(...entries: ReadonlyArray<readonly [K,V]>): SortedMap<K,V> { return {entries}; }
/** @tsplus pipeable SortedMap find
 * @tsplus location "./lib.js" */
export function find<K>(key:K, direction:0|1=0) {
 return <V>(self:SortedMap<K,V>):Iterable<readonly [K,V]> => self.entries.filter(([k])=>k===key);
}
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			for _, initializer := range []string{"map.find(2)", "[map.find(2)][0]", "({found: map.find(2)}).found"} {
				t.Run(fmt.Sprintf("%v/%s/%s", module, mode, initializer), func(t *testing.T) {
					t.Parallel()
					main := `import { SortedMap } from "./lib.js";
/** @tsplus type tsplus/LazyArgument */
export type Lazy<A>=()=>A;
function test<A>(body:Lazy<A>) { return body(); }
function accept(value: string): ReadonlyArray<readonly [number,string]>;
function accept(value: Iterable<readonly [number,string]>): ReadonlyArray<readonly [number,string]>;
function accept(value: string | Iterable<readonly [number,string]>): ReadonlyArray<readonly [number,string]> { return Array.from(value as Iterable<readonly [number,string]>); }
export const result=test(()=> {
 const map=SortedMap.make([1,"a"],[2,"b"],[3,"c"]);
 const found=` + initializer + `;
 const typed:Iterable<readonly [number,string]>=found;
 return accept(found);
});`
					options := &core.CompilerOptions{Strict: core.TSTrue, Target: core.ScriptTargetES2020, Module: module, Declaration: core.TSTrue, OutDir: "/out", Types: []string{}}
					producer := newProgram(t, map[string]string{"/src/lib.ts": library}, []string{"/src/lib.ts"}, options)
					requireNoDiagnostics(t, diagnostics(t.Context(), producer))
					produced := emit(t, producer)
					consumerOptions := &core.CompilerOptions{Strict: core.TSTrue, Target: core.ScriptTargetES2020, Module: module, OutDir: "/out", Types: []string{}}
					if mode == "noCheck" {
						consumerOptions.NoCheck = core.TSTrue
					}
					consumer := newProgram(t, map[string]string{"/src/lib.d.ts": produced["/out/lib.d.ts"], "/src/main.ts": main}, []string{"/src/main.ts"}, consumerOptions)
					if mode == "checked" {
						requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
					}
					out := emit(t, consumer)
					if strings.Contains(out["/out/main.js"], "map.find(") || strings.Contains(out["/out/main.js"], "SortedMap.make(") {
						t.Fatalf("initializer was not lowered:\n%s", out["/out/main.js"])
					}
					out["/out/lib.js"] = produced["/out/lib.js"]
					if got := execute(t, out, module, "m.result"); got != `[[2,"b"]]` {
						t.Fatalf("runtime=%s", got)
					}
					if second := emit(t, consumer); second["/out/main.js"] != out["/out/main.js"] {
						t.Fatal("repeated emit changed initializer plans")
					}
				})
			}
		}
	}
}
