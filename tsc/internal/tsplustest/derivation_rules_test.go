package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusNominalAliasDeclarations(t *testing.T) {
	t.Parallel()
	const library = `
/** @@ derive nominal */
export type Option<A> = { some: A } | { none: true };
/** @@ derive nominal */
export type Maybe<A> = { some: A } | { none: true };
/** @@ derive nominal */
export type Box<A> = { value: A };
/** @@ derive nominal */
export type User = { value: number };
/** @@ derive nominal */
export type UserId = string;`
	options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, Declaration: core.TSTrue, RemoveComments: core.TSTrue, ConfigFilePath: "/src/tsconfig.json", TsPlusConfig: "./maps.json"}
	p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/maps.json": `{"importMap":{"^/src/lib\\.ts$":"./lib.js"}}`}, []string{"/src/lib.ts"}, options)
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	declarations := emit(t, p)["/out/lib.d.ts"]
	if strings.Count(declarations, "@@ derive nominal") != 5 {
		t.Fatalf("missing nominal annotations:\n%s", declarations)
	}
	const source = `import type { Option, Maybe, Box, User, UserId } from "./lib";
/** @@ derive nominal */
interface Eq<A> { value: A; name: string }
type Plain<A> = { some: A } | { none: true };
type Other<A> = { some: A } | { none: true };
function select(o: Eq<Option<number>>, m: Eq<Maybe<number>>, b: Eq<Box<number>>, u: Eq<User>, p: Eq<Plain<number>>, id: Eq<UserId>) {
 return [Derive<Eq<Maybe<number>>>().name, Derive<Eq<User>>().name,
         Derive<Eq<Other<number>>>().name, Derive<Eq<UserId>>().name];
}
export const result = select({value:{some:1},name:"o"}, {value:{some:2},name:"m"},
 {value:{value:3},name:"b"}, {value:{value:4},name:"u"}, {value:{none:true},name:"p"}, {value:"id",name:"id"});`
	consumerOptions := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
	consumer := newProgram(t, map[string]string{"/src/lib.d.ts": declarations, "/src/main.ts": source}, []string{"/src/main.ts"}, consumerOptions)
	requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
	if got := execute(t, emit(t, consumer), consumerOptions.Module, "m.result"); got != `["m","u","p","id"]` {
		t.Fatal(got)
	}
}

func TestTsPlusAliasRules(t *testing.T) {
	t.Parallel()
	const prelude = `/** @@ type Option */
export type Option<A> = {some:A} | {none:true};
type Either<E,A> = {left:E} | {right:A};
/** @@ type Eq
 * @@ derive nominal */
export interface Eq<A> { value:A }
/** @@ implicit */
export const num:Eq<number> = {value:42};
/** @@ implicit */
export const str:Eq<string> = {value:"err"};`
	for _, test := range []struct{ name, source, want string }{
		{"outer", `
/** @@ derive Option<_> 0 */
export function option<A>(...args:[Eq<A>]):Option<A>{return {some:args[0].value}}
export const result=Derive<Option<number>>();`, `{"some":42}`},
		{"option", `
/** @@ type MyEq */
export type MyEq<A> = Eq<A>;
/** @@ derive Eq<_> 0 */
export function deriveOptionEq<A>(...args:[Eq<A>]):Eq<Option<A>>{return {value:{some:args[0].value}}}
export const result=Derive<MyEq<Option<number>>>().value;`, `{"some":42}`},
		{"constraint", `
/** @@ type MyEq */
export type MyEq<A> = { value:A };
/** @@ derive MyEq<_> 0 */
export function constrained<A extends number>(...args:[Eq<A>]):MyEq<Option<A>>{return {value:{some:args[0].value}}}
export const result=Derive<MyEq<Option<number>>>().value;`, `{"some":42}`},
		{"either", `
/** @@ derive Eq<_> 0 */
export function deriveEitherEq<E,A>(...args:[Eq<E>,Eq<A>]):Eq<Either<E,A>>{return {value:{left:args[0].value,right:args[1].value}}}
export const result=Derive<Eq<Either<string,number>>>().value;`, `{"left":"err","right":42}`},
	} {
		for _, flag := range []core.Tristate{core.TSFalse, core.TSTrue} {
			t.Run(fmt.Sprintf("%s/hkt=%v", test.name, flag), func(t *testing.T) {
				t.Parallel()
				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, ExperimentalHigherKindedTypes: flag}
				p := newProgram(t, map[string]string{"/src/main.ts": prelude + test.source}, []string{"/src/main.ts"}, options)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				if got := execute(t, emit(t, p), options.Module, "m.result"); got != test.want {
					t.Fatalf("got %s, want %s", got, test.want)
				}
			})
		}
	}
}

func TestTsPlusRecursiveDerivation(t *testing.T) {
	t.Parallel()

	source := evidenceLibrary + `
/** @@ derive Show lazy */
export declare function earlierLazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):string;
/** @@ derive Show lazy */
export function lazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):Show<A> {
 const result=args[0]({show:a=>result.show(a)});return result;
}
/** @@ derive Show<_> 0 */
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

	source := `/** @@ type Evidence
 * @@ derive nominal
 */
export interface Evidence<A>{readonly value:A;readonly rule:string}
/** @@ derive Evidence<[]> 2 */
export function tuple<A extends unknown[]>(...args:[A]):Evidence<A>{return {value:args[0],rule:"tuple"}}
/** @@ derive Evidence<|> 2 */
export function union<A extends unknown[]>(...args:[A]):Evidence<A[number]>{return {value:args[0][0],rule:"union"}}
/** @@ derive Evidence<&> 2 */
export function intersection<A extends unknown[]>(...args:[A]):Evidence<any>{return {value:Object.assign({},...args[0]),rule:"intersection"}}
/** @@ derive Evidence[_]<_> 99 */
export function specializedTie<A>(...args:[A]):Evidence<A>{return {value:args[0],rule:"wrong-key-order"}}
/** @@ derive Evidence<_> 99 */
export function fallback<A>(...args:[A]):Evidence<A>{return {value:args[0],rule:"fallback"}}
/** @@ derive Evidence<_> 99
 * @@ derive Evidence[_]<_> -1 */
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
		{"wrong-result", `/** @@ type Evidence */
export interface Evidence<A>{value:A}
/** @@ derive Evidence<_> 0 */
export function bad<A>(...args:[]):string{return "bad"}
export const x=Derive<Evidence<"x">>();`, 50221},
		{"no-recursion", evidenceLibrary + `
/** @@ derive Show lazy */
export declare function lazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):Show<A>;
/** @@ derive Show<_> 0 no-recursion */
export declare function cycle<A>(...args:[Show<A>]):Show<A>;
export const x=Derive<Show<{a:number}>>();`, 60002},
		{"auto-failure-no-backtrack", `function f(a:"x",/** @@ auto */ n:number):string;
function f(a:string):string;
function f(a:string,n?:number){return a}
export const x=f("x");`, 60000},
		{"self-initialization", `/** @@ implicit */
export const x:{n:number}=Derive<{n:number}>();`, 60001},
		{"optional-spread-auto", `function f(a:number=0,/** @@ auto */ e:{n:7}){return [a,e.n]}
const args:[number?]=[];
export const x=f(...args);`, 50217},
		{"tagged-template-auto", "export function tag(strings:TemplateStringsArray,/** @@ auto */ e:{n:7}){return e.n}\nexport const x=tag`x`;", 50218},
		{"eval-local-evidence", `export function f(e:{n:number}){eval("e");return Derive<{n:number}>()}`, 50219},
		{"parenthesized-eval-local-evidence", `export function f(e:{n:number}){(eval)("e");return Derive<{n:number}>()}`, 50219},
		{"asserted-eval-local-evidence", `export function f(e:{n:number}){(eval as typeof eval)("e");return Derive<{n:number}>()}`, 50219},
		{"parameter-property-initializer", `export class C {constructor(public e:{n:number},public derived=Derive<{n:number}>()){}}`, 50220},
		{"wrong-lazy-result", evidenceLibrary + `
/** @@ derive Show lazy */
export declare function badLazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):string;
/** @@ derive Show<_> 0 */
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

	source := `/** @@ type Evidence */
export interface Evidence<A>{value:A;kind:string}
/** @@ type Tagged */
export interface Tagged{tag:"tag"}
/** @@ derive Evidence[Tagged]<_> 0 */
export function specialized<A extends Tagged>(...args:[A]):Evidence<A>{return {value:args[0],kind:"special"}}
/** @@ derive Evidence<_> 1 */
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

	source := `/** @@ macro Derive */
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
