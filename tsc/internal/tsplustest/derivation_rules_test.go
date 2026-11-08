package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusRecursiveDerivation(t *testing.T) {
	t.Parallel()

	source := evidenceLibrary + `
/** @tsplus derive Show lazy */
export declare function earlierLazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):string;
/** @tsplus derive Show lazy */
export function lazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):Show<A> {
 const result=args[0]({show:a=>result.show(a)});return result;
}
/** @tsplus derive Show<_> 0 */
export function array<A extends readonly unknown[]>(...args:[element:Show<A[number]>]):Show<A> {
 return {show:values=>"["+values.map(args[0].show).join(";")+"]"};
}
interface Tree {value:number;children:Tree[]}
export const recursive=Derive<Show<Tree>>();
export const result=recursive.show({value:1,children:[{value:2,children:[]}]});`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "m.result"); got != `"n1,[n2,[]]"` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}

func TestTsPlusDerivationActionsAndPriority(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Evidence
 * @tsplus derive nominal
 */
export interface Evidence<A>{readonly value:A;readonly rule:string}
/** @tsplus derive Evidence<[]> 2 */
export function tuple<A extends unknown[]>(...args:[A]):Evidence<A>{return {value:args[0],rule:"tuple"}}
/** @tsplus derive Evidence<|> 2 */
export function union<A extends unknown[]>(...args:[A]):Evidence<A[number]>{return {value:args[0][0],rule:"union"}}
/** @tsplus derive Evidence<&> 2 */
export function intersection<A extends unknown[]>(...args:[A]):Evidence<any>{return {value:Object.assign({},...args[0]),rule:"intersection"}}
/** @tsplus derive Evidence[_]<_> 99 */
export function specializedTie<A>(...args:[A]):Evidence<A>{return {value:args[0],rule:"wrong-key-order"}}
/** @tsplus derive Evidence<_> 99 */
export function fallback<A>(...args:[A]):Evidence<A>{return {value:args[0],rule:"fallback"}}
/** @tsplus derive Evidence<_> 99
 * @tsplus derive Evidence[_]<_> -1 */
export function tied<A>(...args:[A]):Evidence<A>{return {value:args[0],rule:"wrong-tie"}}
export const result=[Derive<Evidence<["a",2]>>(),Derive<Evidence<"a"|"b">>(),Derive<Evidence<{a:"a"}&{b:"b"}>>(),Derive<Evidence<"z">>()];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[{"value":["a",2],"rule":"tuple"},{"value":"a","rule":"union"},{"value":{"a":"a","b":"b"},"rule":"intersection"},{"value":"z","rule":"fallback"}]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusDerivationFailures(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, source string
		code         int32
	}{
		{"primitive", `export const x=Derive<number>();`, 60000},
		{"dependency", `export const x=Derive<{a:number}>();`, 60001},
		{"symbol-property", `const key:unique symbol=Symbol();type T={[key]:"x"};export const x=Derive<T>();`, 60000},
		{"cycle", `interface Loop{next:Loop} export const x=Derive<Loop>();`, 60002},
		{"explain", `export const x=Derive<{a:"ok"}>("explain");`, 60004},
		{"wrong-result", `/** @tsplus type Evidence */
export interface Evidence<A>{value:A}
/** @tsplus derive Evidence<_> 0 */
export function bad<A>(...args:[]):string{return "bad"}
export const x=Derive<Evidence<"x">>();`, 50221},
		{"no-recursion", evidenceLibrary + `
/** @tsplus derive Show lazy */
export declare function lazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):Show<A>;
/** @tsplus derive Show<_> 0 no-recursion */
export declare function cycle<A>(...args:[Show<A>]):Show<A>;
export const x=Derive<Show<{a:number}>>();`, 60002},
		{"auto-failure-no-backtrack", `function f(a:"x",/** @tsplus auto */ n:number):string;
function f(a:string):string;
function f(a:string,n?:number){return a}
export const x=f("x");`, 60000},
		{"self-initialization", `/** @tsplus implicit */
export const x:{n:number}=Derive<{n:number}>();`, 60001},
		{"optional-spread-auto", `function f(a:number=0,/** @tsplus auto */ e:{n:7}){return [a,e.n]}
const args:[number?]=[];
export const x=f(...args);`, 50217},
		{"tagged-template-auto", "export function tag(strings:TemplateStringsArray,/** @tsplus auto */ e:{n:7}){return e.n}\nexport const x=tag`x`;", 50218},
		{"eval-local-evidence", `export function f(e:{n:number}){eval("e");return Derive<{n:number}>()}`, 50219},
		{"parenthesized-eval-local-evidence", `export function f(e:{n:number}){(eval)("e");return Derive<{n:number}>()}`, 50219},
		{"asserted-eval-local-evidence", `export function f(e:{n:number}){(eval as typeof eval)("e");return Derive<{n:number}>()}`, 50219},
		{"parameter-property-initializer", `export class C {constructor(public e:{n:number},public derived=Derive<{n:number}>()){}}`, 50220},
		{"wrong-lazy-result", evidenceLibrary + `
/** @tsplus derive Show lazy */
export declare function badLazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):string;
/** @tsplus derive Show<_> 0 */
export declare function cycle<A>(...args:[Show<A>]):Show<A>;
export const x=Derive<Show<{a:number}>>();`, 50222},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			for _, noEmit := range []bool{false, true} {
				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, NoEmitOnError: core.IfElse(noEmit, core.TSTrue, core.TSFalse)}
				p := newProgram(t, map[string]string{"/src/main.ts": test.source}, []string{"/src/main.ts"}, options)
				ds := diagnostics(t.Context(), p)
				found := false
				for _, diagnostic := range ds {
					if diagnostic.Code() == test.code {
						found = true
					}
				}
				if !found {
					for _, diagnostic := range ds {
						t.Log(diagnostic.Code(), diagnostic.String())
					}
					t.Fatalf("expected %d", test.code)
				}
				if noEmit {
					result := p.Emit(t.Context(), compiler.EmitOptions{})
					if result == nil || !result.EmitSkipped {
						t.Fatal("noEmitOnError emitted invalid derivation")
					}
				} else {
					out := emit(t, p)
					if test.name != "explain" && !strings.Contains(out["/out/main.js"], "Cannot derive ts-plus evidence") {
						t.Fatalf("unsafe failed derivation: %s", out["/out/main.js"])
					}
				}
			}
		})
	}
}

func TestTsPlusDerivationRuleSpecialization(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Evidence */
export interface Evidence<A>{value:A;kind:string}
/** @tsplus type Tagged */
export interface Tagged{tag:"tag"}
/** @tsplus derive Evidence[Tagged]<_> 0 */
export function specialized<A extends Tagged>(...args:[A]):Evidence<A>{return {value:args[0],kind:"special"}}
/** @tsplus derive Evidence<_> 1 */
export function generic<A>(...args:[A]):Evidence<A>{return {value:args[0],kind:"generic"}}
export const result=[Derive<Evidence<Tagged>>(),Derive<Evidence<"text">>()];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[{"value":{"tag":"tag"},"kind":"special"},{"value":"text","kind":"generic"}]` {
		t.Fatal(got)
	}
}

func TestTsPlusDeriveUsesDeclarationIdentity(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus macro Derive */
declare function construct<A>():A;
function Derive(){return "ordinary"}
const context:{a:"context"}=construct();
export const result=[construct<{a:"tagged"}>(),Derive(),context];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[{"a":"tagged"},"ordinary",{"a":"context"}]` {
		t.Fatal(got)
	}
}

// Ensure diagnosis is stable when the same checker prepares either emit path.
func TestTsPlusDerivationRepeatedResolution(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{"/src/main.ts": `export const x=Derive<{x:123}>();`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	first := emit(t, p)["/out/main.js"]
	if again := emit(t, p)["/out/main.js"]; again != first {
		t.Fatal(fmt.Sprintf("emit changed\n%s\n%s", first, again))
	}
}
