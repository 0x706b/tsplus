package neoscripttest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptInlineAutoMemberBasics(t *testing.T) {
	t.Parallel()

	for _, expression := range []string{"Derive<Evidence>()", "read()"} {
		t.Run(expression, func(t *testing.T) {
			t.Parallel()

			source := `/** @@ type Evidence
 * @@ derive nominal
 */
export interface Evidence { value:number }
function read(/** @@ auto */ evidence:Evidence) { return evidence }
function use(/** @@ auto */ _: { F:Evidence }) { return ` + expression + `.value }
export const result = use({ F:{ value:42 } });`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `42` {
				t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
			}
		})
	}
}

const inlineAutoMemberEvidence = `/** @@ type Evidence
 * @@ derive nominal
 */
export interface Evidence { value:number }
`

func TestNeoscriptInlineAutoMemberLookup(t *testing.T) {
	t.Parallel()

	for _, strict := range []core.Tristate{core.TSFalse, core.TSTrue} {
		for _, exact := range []core.Tristate{core.TSFalse, core.TSTrue} {
			if strict == core.TSFalse && exact == core.TSTrue {
				continue
			}
			for _, test := range []struct {
				name, source string
				ok           bool
			}{
				{"inline", `export function use(/** @@ auto */ _:{F:Evidence}) { return Derive<Evidence>() }`, true},
				{"parenthesized", `export function use(/** @@ auto */ _:(({F:Evidence}))) { return Derive<Evidence>() }`, true},
				{"default", `export function use(/** @@ auto */ _:{F:Evidence}={F:{value:1}}) { return Derive<Evidence>() }`, true},
				{"optional-parameter", `export function use(/** @@ auto */ _?:{F:Evidence}) { return Derive<Evidence>() }`, false},
				{"optional-property", `export function use(/** @@ auto */ _:{F?:Evidence}) { return Derive<Evidence>() }`, strict == core.TSFalse},
				{"optional-read", `export function use(/** @@ auto */ _:{F?:Evidence}) { return Derive<Evidence|undefined>() }`, true},
				{"alias", `type Wrapper={F:Evidence}; export function use(/** @@ auto */ _:Wrapper) { return Derive<Evidence>() }`, false},
				{"interface", `interface Wrapper {F:Evidence} export function use(/** @@ auto */ _:Wrapper) { return Derive<Evidence>() }`, false},
				{"intersection", `export function use(/** @@ auto */ _:{F:Evidence}&{}) { return Derive<Evidence>() }`, false},
				{"nested", `export function use(/** @@ auto */ _:{nested:{F:Evidence}}) { return Derive<Evidence>() }`, false},
				{"not-auto", `export function use(_:{F:Evidence}) { return Derive<Evidence>() }`, false},
				{"initializing", `export function use(/** @@ auto */ _:{F:Evidence}={F:Derive<Evidence>()}) { return _ }`, false},
				{"later-parameter", `export function use(value=Derive<Evidence>(), /** @@ auto */ _:{F:Evidence}) { return value }`, false},
				{"unique-symbol", `declare const key:unique symbol; export function use(/** @@ auto */ _:{[key]:Evidence}) { return Derive<Evidence>() }`, false},
				{"well-known-symbol", `export function use(/** @@ auto */ _:{[Symbol.iterator]:Evidence}) { return Derive<Evidence>() }`, false},
				{"callable", `export function use(/** @@ auto */ _:{():void;F:Evidence}) { return Derive<Evidence>() }`, false},
				{"constructable", `export function use(/** @@ auto */ _:{new():object;F:Evidence}) { return Derive<Evidence>() }`, false},
				{"index-signature", `export function use(/** @@ auto */ _:{[key:string]:Evidence;F:Evidence}) { return Derive<Evidence>() }`, false},
				{"destructured", `export function use(/** @@ auto */ {F}:{F:Evidence}) { return Derive<Evidence>() }`, false},
			} {
				t.Run(fmt.Sprintf("%s/strict=%v/exact=%v", test.name, strict, exact), func(t *testing.T) {
					t.Parallel()

					p := newProgram(t, map[string]string{"/src/main.ts": inlineAutoMemberEvidence + test.source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, StrictNullChecks: strict, ExactOptionalPropertyTypes: exact, OutDir: "/out", Types: []string{}})
					ds := diagnostics(t.Context(), p)
					if test.ok {
						requireNoDiagnostics(t, ds)
					} else {
						requireOnlyDiagnosticCode(t, ds, 60001)
					}
				})
			}
		}
	}
}

func TestNeoscriptInlineAutoMemberOrdering(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ name, source, binding string }{
		{"direct-parameter", `export function use(/** @@ auto */ wrapper:{F:Evidence}, /** @@ auto */ direct:Evidence) { return Derive<Evidence>("explain") }`, "direct"},
		{"direct-local", `export function use(/** @@ auto */ wrapper:{F:Evidence}) {
 /** @@ implicit local */
 const direct:Evidence={value:2}; return Derive<Evidence>("explain") }`, "direct"},
		{"direct-order", `export function use(first:Evidence, second:Evidence) { return Derive<Evidence>("explain") }`, "first"},
		{"inner-member", `export function use(outer:Evidence) { return function inner(/** @@ auto */ wrapper:{F:Evidence}) { return Derive<Evidence>("explain") } }`, "wrapper"},
		{"parameter-order", `export function use(/** @@ auto */ first:{F:Evidence}, /** @@ auto */ second:{F:Evidence}) { return Derive<Evidence>("explain") }`, "first"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{"/src/main.ts": inlineAutoMemberEvidence + test.source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			ds := diagnostics(t.Context(), p)
			requireOnlyDiagnosticCode(t, ds, 60004)
			if len(ds) != 1 || !strings.Contains(ds[0].String(), "using local "+test.binding) {
				t.Fatalf("wrong evidence selection: %v", ds)
			}
		})
	}
}

func TestNeoscriptInlineAutoMemberSafety(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, source string
		code         int32
	}{
		{"eval", `export function use(/** @@ auto */ _:{F:Evidence}) { eval("_"); return Derive<Evidence>() }`, 50219},
		{"parameter-property", `export class C { constructor(/** @@ auto */ public _:{F:Evidence}, /** @@ auto */ public derived=Derive<Evidence>()) {} }`, 50220},
		{"optional-auto-eval", `function read(/** @@ auto */ evidence?:Evidence) {} export function use(/** @@ auto */ _:{F:Evidence}) { eval("_"); read() }`, 50219},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{"/src/main.ts": inlineAutoMemberEvidence + test.source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			found := false
			for _, diagnostic := range diagnostics(t.Context(), p) {
				found = found || diagnostic.Code() == test.code
				if diagnostic.Code() != test.code && diagnostic.Code() != 60000 {
					t.Errorf("unexpected diagnostic: %s", diagnostic.String())
				}
			}
			if !found {
				t.Fatalf("expected safety diagnostic TS%d", test.code)
			}
			if js := emit(t, p)["/out/main.js"]; !strings.Contains(js, "Cannot derive neoscript evidence") {
				t.Fatalf("safety failure was discarded:\n%s", js)
			}
		})
	}
}

func TestNeoscriptInlineAutoMemberKeys(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ name, declarations, key, access string }{
		{"identifier", "", "F", ".F"},
		{"string", "", `"my-ev"`, `["my-ev"]`},
		{"empty", "", `""`, `[""]`},
		{"number", "", `0`, `["0"]`},
		{"computed-identifier", `const key="F";`, `[key]`, `.F`},
		{"computed-string", `const key="my-ev";`, `[key]`, `["my-ev"]`},
		{"computed-number", `const key=0;`, `[key]`, `["0"]`},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			source := inlineAutoMemberEvidence + test.declarations + `
export function use(/** @@ auto */ _:{` + test.key + `:Evidence}) { return Derive<Evidence>().value }
export const result=use({` + test.key + `:{value:42}});`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, NoUnusedParameters: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if js := out["/out/main.js"]; !strings.Contains(js, "return implicit__1"+test.access+".value") || execute(t, out, core.ModuleKindCommonJS, "m.result") != `42` {
				t.Fatalf("wrong member read:\n%s", js)
			}
		})
	}
}

func TestNeoscriptInlineAutoMemberRuntime(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, test := range []struct{ name, source, want string }{
			{"unused-parameter", `function use(/** @@ auto */ evidence:{F:Evidence}) { return Derive<Evidence>().value }
export const result=use({F:{value:42}});`, `42`},
			{"destination", `function use(/** @@ auto */ _:{F:Evidence}) { return Derive<{out:Evidence}>() }
export const result=use({F:{value:42}});`, `{"out":{"value":42}}`},
			{"shadowing", `function use(/** @@ auto */ _:{F:Evidence}) { function inner() { const _="shadow"; return [Derive<Evidence>().value,_] } return inner() }
export const result=use({F:{value:42}});`, `[42,"shadow"]`},
			{"parameter-property", `export class C { value:number; constructor(/** @@ auto */ public _:{ev:Evidence}) { this.value=Derive<Evidence>().value } }
const c=new C({ev:{value:42}}); c._={ev:{value:9}}; export const result=[c.value,c._.ev.value];`, `[42,9]`},
			{"parameter-order", `function use(/** @@ auto */ first:{F:Evidence}, /** @@ auto */ second:{F:Evidence}) { void second; return Derive<Evidence>().value }
export const result=use({F:{value:1}},{F:{value:2}});`, `1`},
			{"property-order", `function use(/** @@ auto */ _:{second:Evidence;first:Evidence}) { return Derive<Evidence>().value }
export const result=use({first:{value:1},second:{value:2}});`, `2`},
			{"direct-parameter", `function use(/** @@ auto */ _:{F:Evidence}, /** @@ auto */ direct:Evidence) { void _; return Derive<Evidence>().value }
export const result=use({F:{value:1}},{value:2});`, `2`},
			{"direct-local", `function use(/** @@ auto */ _:{F:Evidence}) {
 /** @@ implicit local */
 const direct:Evidence={value:2}; void _; return Derive<Evidence>().value }
export const result=use({F:{value:1}});`, `2`},
			{"inner-member", `function use(outer:Evidence) { void outer; return function inner(/** @@ auto */ _:{F:Evidence}) { return Derive<Evidence>().value } }
export const result=use({value:1})({F:{value:2}});`, `2`},
			{"default", `function use(/** @@ auto */ _:{F:Evidence}={F:{value:42}}) { return Derive<Evidence>().value }
export const result=use(undefined);`, `42`},
			{"optional-read", `function use(/** @@ auto */ _:{F?:Evidence}) { return Derive<Evidence|undefined>()?.value ?? "absent" }
export const result=[use({}),use({F:{value:42}})];`, `["absent",42]`},
		} {
			t.Run(fmt.Sprintf("%s/%v", test.name, module), func(t *testing.T) {
				t.Parallel()

				p := newProgram(t, map[string]string{"/src/main.ts": inlineAutoMemberEvidence + test.source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, NoUnusedParameters: core.TSTrue, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != test.want {
					t.Fatalf("runtime=%s, want %s\n%s", got, test.want, out["/out/main.js"])
				}
			})
		}
	}
}

func TestNeoscriptInlineAutoMemberExplanation(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ parameter, want string }{
		{`/** @@ auto */ _:{F:Evidence}`, "using local _.F"},
		{`direct:Evidence`, "using local direct"},
		{`/** @@ auto */ _:{"":Evidence}`, "using local _."},
	} {
		t.Run(test.want, func(t *testing.T) {
			t.Parallel()

			source := inlineAutoMemberEvidence + `export function use(` + test.parameter + `) { return Derive<Evidence>("explain") }`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			ds := diagnostics(t.Context(), p)
			requireOnlyDiagnosticCode(t, ds, 60004)
			if len(ds) != 1 || !strings.Contains(ds[0].String(), test.want+".") {
				t.Fatalf("wrong explanation: %v", ds)
			}
		})
	}
}

func TestNeoscriptInlineAutoMemberHigherKinded(t *testing.T) {
	t.Parallel()

	source := `interface Option<A> { value:A }
/** @@ derive nominal */
interface Foldable<F extends Kind<Out<_>>> { id:number; lift(n:number):F<number> }
/** @@ derive nominal */
interface RichFoldable<F extends Kind<Out<_>>> extends Foldable<F> { rich:true }
/** @@ derive nominal */
interface Monoid<M> { value:M }
function readFoldable<F extends Kind<Out<_>>>(/** @@ auto */ f:Foldable<F>) { return f.id }
function readMonoid<M>(/** @@ auto */ m:Monoid<M>) { return m.value }
function use<F extends Kind<Out<_>>, M>(/** @@ auto */ _:{F:RichFoldable<F>;M:Monoid<M>}) {
 return [Derive<Foldable<F>>().id, Derive<Monoid<M>>().value, readFoldable<F>(), readMonoid<M>()];
}
export const result=use<Option,number>({F:{id:7,lift:value=>({value}),rich:true},M:{value:42}});`
	options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, NeoscriptEnabled: core.TSTrue, ExperimentalHigherKindedTypes: core.TSTrue}
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, options)
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, options.Module, "m.result"); got != `[7,42,7,42]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptOptionalAutoFailures(t *testing.T) {
	t.Parallel()

	const invalidRule = `/** @@ type Evidence */
export interface Evidence<A>{value:A}
/** @@ derive Evidence<_> 0 */
export function bad<A>(...args:[]):string{return "bad"}
`
	for _, test := range []struct {
		name, source string
		code         int32
	}{
		{"eval", `interface E { n:number }
function read(/** @@ auto */ e?:E) { return e }
export function use(e:E) { eval("e"); return read() }`, 50219},
		{"parameter-property", `interface E { n:number }
function read(/** @@ auto */ e?:E) { return e }
export class C { constructor(public e:E, public derived=read()) {} }`, 50220},
		{"cycle", `interface Loop { next:Loop }
function read(/** @@ auto */ e?:Loop) {}
read();`, 60002},
		{"invalid-rule", invalidRule + `function read(/** @@ auto */ e?:Evidence<number>) {}
read();`, 50221},
		{"missing-before-invalid", invalidRule + `function read(/** @@ auto */ e?:{ missing?:number; bad?:Evidence<number> }) {}
export function use(whole:{ missing?:number; bad:Evidence<number> }) { read() }`, 50221},
		{"dependency-cycle", `interface Loop { next:Loop }
interface Both { missing:number; loop:Loop }
function read(/** @@ auto */ e:Both) {}
read();`, 60002},
		{"invalid-lazy", evidenceLibrary + `
/** @@ derive Show lazy */
export declare function badLazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):string;
/** @@ derive Show<_> 0 */
export declare function cycle<A>(...args:[Show<A>]):Show<A>;
function read(/** @@ auto */ e?:Show<{a:number}>) {}
read();`, 50222},
		{"missing-before-cycle", `interface Loop { next:Loop }
function read(/** @@ auto */ e?:{ missing:number; loop?:Loop }) {}
read();`, 60002},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{"/src/main.ts": test.source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			ds := diagnostics(t.Context(), p)
			found := false
			for _, d := range ds {
				found = found || d.Code() == test.code
			}
			if !found {
				t.Fatalf("expected %d, got %v", test.code, ds)
			}
			if js := emit(t, p)["/out/main.js"]; !strings.Contains(js, "Cannot derive neoscript evidence") {
				t.Fatalf("failed search was omitted or replaced:\n%s", js)
			}
		})
	}
}

func TestNeoscriptOptionalAutoDiscardedEvidence(t *testing.T) {
	t.Parallel()

	main := `import type { Show } from "./lib.js";
function dependency(/** @@ auto */ a?:Show<{x:boolean}>) { return arguments.length }
function partial(/** @@ auto */ a?:{ showNumber:Show<number>; missing:number }) { return arguments.length }
export const result = [dependency(), partial()];`
	p := newProgram(t, map[string]string{"/src/main.ts": main, "/src/lib.ts": evidenceLibrary}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if js := out["/out/main.js"]; strings.Contains(js, "./lib.js") || execute(t, out, core.ModuleKindCommonJS, "m.result") != `[0,0]` {
		t.Fatalf("discarded evidence leaked into emit:\n%s", js)
	}
}

func TestNeoscriptStructuralDerivation(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()

				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				source := `export const result = Derive<{a:"hello"; n:42; tuple:["x",3]; both: {left:"L"}&{right:"R"}; empty:{}}>();`
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, options)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != `{"a":"hello","n":42,"tuple":["x",3],"both":{"left":"L","right":"R"},"empty":{}}` {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
			})
		}
	}
}

const evidenceLibrary = `/** @@ type Show
 * @@ derive nominal
 */
export interface Show<A> { show:(value:A)=>string }
/** @@ implicit
 * @@ location "./lib.js"
 */
export const showNumber:Show<number>={show:n=>"n"+n};
/** @@ implicit
 * @@ location "./lib.js"
 */
export const showString:Show<string>={show:s=>"s"+s};
/** @@ derive Show<_> 10
 * @@ location "./lib.js"
 */
export function showObject<A>(...args:[fields:A extends object ? {[K in keyof A]:Show<A[K]>}:never]):Show<A> {
 return {show:a=>Object.keys(args[0]).map(k=>(args[0] as any)[k].show((a as any)[k])).join(",")};
}
export function show<A>(a:A, /** @@ auto */ evidence:Show<A>):string { return evidence.show(a) }
`

func TestNeoscriptEvidenceAutoRoundTrip(t *testing.T) {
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
					main := `import {Show,show} from "./lib.js";
export const result=[Derive<Show<{a:number;b:string}>>().show({a:2,b:"!"}),show(4),show<string>("x"),show(2,{show:()=>"supplied"})];`
					p := newProgram(t, map[string]string{"/src/lib.ts": evidenceLibrary, "/src/main.ts": main}, []string{"/src/main.ts"}, options)
					if mode == "checked" {
						requireNoDiagnostics(t, diagnostics(t.Context(), p))
					}
					out := emit(t, p)
					if mode != "declarationOnly" {
						if got := execute(t, out, module, "m.result"); got != `["n2,s!","n4","sx","supplied"]` {
							t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
						}
					}
					declaration := out["/out/lib.d.ts"]
					for _, tag := range []string{"derive nominal", "implicit", "derive Show<_> 10", "auto"} {
						if !strings.Contains(declaration, "@@ "+tag) {
							t.Fatalf("missing %s\n%s", tag, declaration)
						}
					}
					consumer := newProgram(t, map[string]string{"/src/lib.d.ts": declaration, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
					requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
					consumerOut := emit(t, consumer)
					if mode != "declarationOnly" {
						consumerOut["/out/lib.js"] = out["/out/lib.js"]
						if got := execute(t, consumerOut, module, "m.result"); got != `["n2,s!","n4","sx","supplied"]` {
							t.Fatal(got)
						}
					}
				})
			}
		}
	}
}

func TestNeoscriptRecursiveEvidenceDeclarationRoundTrip(t *testing.T) {
	t.Parallel()

	library := evidenceLibrary + `
/** @@ derive Show lazy
 * @@ location "./lib.js" */
export function lazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):Show<A>{const result=args[0]({show:a=>result.show(a)});return result}
/** @@ derive Show<_> 0
 * @@ location "./lib.js" */
export function array<A extends readonly unknown[]>(...args:[element:Show<A[number]>]):Show<A>{return {show:values=>"["+values.map(args[0].show).join(";")+"]"}}
`
	main := `import {Show} from "./lib.js";
interface Tree{value:number;children:Tree[]}
export const result=Derive<Show<Tree>>().show({value:1,children:[{value:2,children:[]}]});`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, Declaration: core.TSTrue, RemoveComments: core.TSTrue}
		p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": main}, []string{"/src/main.ts"}, options)
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		producer := emit(t, p)
		consumer := newProgram(t, map[string]string{"/src/lib.d.ts": producer["/out/lib.d.ts"], "/src/main.ts": main}, []string{"/src/main.ts"}, options)
		requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
		out := emit(t, consumer)
		out["/out/lib.js"] = producer["/out/lib.js"]
		if got := execute(t, out, module, "m.result"); got != `"n1,[n2,[]]"` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}

func TestNeoscriptLocalEvidenceHygiene(t *testing.T) {
	t.Parallel()

	source := `export interface Evidence { value:number }
/** @@ implicit */
export const global:Evidence={value:1};
function parameter(e:Evidence) {
 const original=e;
 function nested() {
  const e="shadow";
  return [Derive<Evidence>().value,e];
 }
 return [nested(),original===e,{e}.e.value];
}
function locals() {
 /** @@ implicit local */
 const first:Evidence={value:2};
 /** @@ implicit local */
 const second:Evidence={value:3};
 const before=Derive<Evidence>().value;
 {
 /** @@ implicit local */
 const inner:Evidence={value:4};
 return [before,Derive<Evidence>().value,first.value,second.value,inner.value]; }
}
export const result=[parameter({value:9}),locals()];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[[9,"shadow"],true,9],[2,4,2,3,4]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptLazyConversion(t *testing.T) {
	t.Parallel()

	source := `/** @@ type neoscript/LazyArgument */
export interface Lazy<A>{():A}
let calls=0;
function value(){calls++;return 7}
function defer<A>(a:Lazy<A>):Lazy<A>{return a}
function pick(a:Lazy<number>,flag:"lazy"):string;
function pick(a:number,flag:"eager"):string;
function pick(a:any,flag:any):string{return typeof a}
const thunk=defer(value());
const already=defer(()=>3);
const before=calls;
export const result=[before,thunk(),thunk(),already(),calls,pick(1,"eager")];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "m.result"); got != `[0,7,7,3,2,"number"]` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}

const optionalAutoDerivationTypes = `interface ListHKT { readonly list:boolean }
interface OptionHKT { readonly option:boolean }
/** @@ type Functor
 * @@ derive nominal */
export interface Functor<F> { readonly kind:"functor"; readonly F:F }
/** @@ type Applicative
 * @@ derive nominal */
export interface Applicative<F> { readonly kind:"applicative"; readonly F:F }
/** @@ type Monad
 * @@ derive nominal */
export interface Monad<F> { readonly kind:"monad"; readonly F:F }
`

func TestNeoscriptOptionalAutoRequiredFailures(t *testing.T) {
	t.Parallel()

	for _, exact := range []core.Tristate{core.TSFalse, core.TSTrue} {
		for _, test := range []struct {
			shape string
			code  int32
		}{
			{`{F:Functor<F>;A:Applicative<F>;M?:Monad<F>}`, 60001},
			{`Monad<F> | undefined`, 60000},
			{`{():string;F:Functor<F>}`, 60000},
			{`{new():object;F:Functor<F>}`, 60000},
			{`{[key:string]:Functor<F>;F:Functor<F>}`, 60000},
		} {
			t.Run(fmt.Sprintf("%s/exact=%v", test.shape, exact), func(t *testing.T) {
				t.Parallel()
				source := optionalAutoDerivationTypes + `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:null!};
function example<F>(/** @@ auto */ a:` + test.shape + `) {}
example<ListHKT>();`
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, ExactOptionalPropertyTypes: exact, OutDir: "/out", Types: []string{}})
				requireOnlyDiagnosticCode(t, diagnostics(t.Context(), p), test.code)
			})
		}
	}
}

func TestNeoscriptOptionalAutoInlineObject(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ name, evidence, parameter, want string }{
		{
			name: "all fields without whole object",
			evidence: `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:null!};
/** @@ implicit */
export const applicative:Applicative<ListHKT>={kind:"applicative",F:null!};
/** @@ implicit */
export const monad:Monad<ListHKT>={kind:"monad",F:null!};
export const whole=undefined;`,
			parameter: `a:{F:Functor<F>;A:Applicative<F>;M?:Monad<F>}`,
			want:      `[1,false,["F","A","M"],"functor","applicative","monad"]`,
		},
		{
			name: "all fields beat whole object",
			evidence: `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:null!};
/** @@ implicit */
export const applicative:Applicative<ListHKT>={kind:"applicative",F:null!};
/** @@ implicit */
export const monad:Monad<ListHKT>={kind:"monad",F:null!};
/** @@ implicit */
export const whole:{F:Functor<ListHKT>;A:Applicative<ListHKT>;M?:Monad<ListHKT>}={F:functor,A:applicative};`,
			parameter: `a:{F:Functor<F>;A:Applicative<F>;M?:Monad<F>}`,
			want:      `[1,false,["F","A","M"],"functor","applicative","monad"]`,
		},
		{
			name: "missing optional field is absent",
			evidence: `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:null!};
/** @@ implicit */
export const applicative:Applicative<ListHKT>={kind:"applicative",F:null!};
export const whole=undefined;`,
			parameter: `a:{F:Functor<F>;A:Applicative<F>;M?:Monad<F>}`,
			want:      `[1,false,["F","A"],"functor","applicative",null]`,
		},
		{
			name: "successful fields do not merge whole object",
			evidence: `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:null!};
/** @@ implicit */
export const applicative:Applicative<ListHKT>={kind:"applicative",F:null!};
/** @@ implicit */
export const whole:{F:Functor<ListHKT>;A:Applicative<ListHKT>;M?:Monad<ListHKT>}={F:functor,A:applicative,M:{kind:"monad",F:null!}};`,
			parameter: `a:{F:Functor<F>;A:Applicative<F>;M?:Monad<F>}`,
			want:      `[1,false,["F","A"],"functor","applicative",null]`,
		},
		{
			name: "inferred whole object lacks optional field",
			evidence: `const functor:Functor<ListHKT>={kind:"functor",F:null!};
const applicative:Applicative<ListHKT>={kind:"applicative",F:null!};
/** @@ implicit */
export const whole={F:functor,A:applicative};`,
			parameter: `a:{F:Functor<F>;A:Applicative<F>;M?:Monad<F>}`,
			want:      `[1,true,["F","A"],"functor","applicative",null]`,
		},
		{
			name: "missing required field forwards whole object",
			evidence: `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:null!};
/** @@ implicit */
export const whole:{F:Functor<ListHKT>;A:Applicative<ListHKT>;M?:Monad<ListHKT>}={F:functor,A:{kind:"applicative",F:null!},M:{kind:"monad",F:null!}};`,
			parameter: `a:{F:Functor<F>;A:Applicative<F>;M?:Monad<F>}`,
			want:      `[1,true,["F","A","M"],"functor","applicative","monad"]`,
		},
		{
			name: "missing required field omits optional object",
			evidence: `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:null!};
export const whole=undefined;`,
			parameter: `a?:{F:Functor<F>;A:Applicative<F>;M?:Monad<F>}`,
			want:      `[0,true,[],null,null,null]`,
		},
	} {
		for _, exact := range []core.Tristate{core.TSFalse, core.TSTrue} {
			t.Run(fmt.Sprintf("%s/exact=%v", test.name, exact), func(t *testing.T) {
				t.Parallel()

				source := optionalAutoDerivationTypes + test.evidence + `
function example<F>(/** @@ auto */ ` + test.parameter + `) {
 return [arguments.length,a===whole,Object.keys(a??{}),a?.F?.kind??null,a?.A?.kind??null,a?.M?.kind??null];
}
export const result=example<ListHKT>();`
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, ExactOptionalPropertyTypes: exact, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != test.want {
					t.Fatalf("runtime=%s, want=%s\n%s", got, test.want, out["/out/main.js"])
				}
			})
		}
	}
}

func TestNeoscriptOptionalAutoPartialWholeObject(t *testing.T) {
	t.Parallel()

	source := `interface Logger { log():void }
interface Clock { now():number }
function required(/** @@ auto */ a:{ logger?:Logger; clock?:Clock }) { return a }
function optional(/** @@ auto */ a?:{ logger?:Logger; clock?:Clock }) { return a }
function run(unchecked:any, impossible:never, whole:{ logger:Logger }) {
 return [required()===whole, optional()===whole];
}
const logger={log(){}};
const whole={logger};
export const result=run({}, {} as never, whole);`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[true,true]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptOptionalAutoOnlyOptionalFields(t *testing.T) {
	t.Parallel()

	for _, optional := range []bool{false, true} {
		for _, evidence := range []string{"none", "whole", "standalone", "both"} {
			for _, exact := range []core.Tristate{core.TSFalse, core.TSTrue} {
				t.Run(fmt.Sprintf("optional=%v/%s/exact=%v", optional, evidence, exact), func(t *testing.T) {
					t.Parallel()

					source := optionalAutoDerivationTypes
					if evidence == "standalone" || evidence == "both" {
						source += `/** @@ implicit */
export const monad:Monad<ListHKT>={kind:"monad",F:null!};
`
					}
					if evidence == "whole" || evidence == "both" {
						source += `/** @@ implicit */
export const whole:{M?:Monad<ListHKT>}={M:{kind:"monad",F:null!}};
`
					} else {
						source += "export const whole=undefined;\n"
					}
					question := ""
					if optional {
						question = "?"
					}
					source += `function example<F>(/** @@ auto */ a` + question + `:{M?:Monad<F>}) {
 return [arguments.length,a===whole,Object.keys(a??{}),a?.M?.kind??null];
}
export const result=example<ListHKT>();`
					want := `[1,false,["M"],"monad"]`
					if evidence == "whole" {
						want = `[1,true,["M"],"monad"]`
					} else if evidence == "none" {
						want = `[1,false,[],null]`
						if optional {
							want = `[0,true,[],null]`
						}
					}
					p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, ExactOptionalPropertyTypes: exact, OutDir: "/out", Types: []string{}})
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
					out := emit(t, p)
					if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != want {
						t.Fatalf("runtime=%s, want=%s\n%s", got, want, out["/out/main.js"])
					}
				})
			}
		}
	}
}

func TestNeoscriptOptionalAutoGenericMethod(t *testing.T) {
	t.Parallel()

	for _, withMonad := range []bool{false, true} {
		for _, exact := range []core.Tristate{core.TSFalse, core.TSTrue} {
			t.Run(fmt.Sprintf("monad=%v/exact=%v", withMonad, exact), func(t *testing.T) {
				t.Parallel()

				source := optionalAutoDerivationTypes + `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:{list:true}};
interface Box<F> {
 example<G>(/** @@ auto */ a?:{F:Functor<F>;G?:Monad<G>}):unknown;
}
const box:Box<ListHKT>={example(a){return [arguments.length,Object.keys(a??{}),a?.F===functor,a?.F.F,a?.G?.F]}};
`
				want := `[1,["F"],true,{"list":true},null]`
				if withMonad {
					source += `/** @@ implicit */
export const monad:Monad<OptionHKT>={kind:"monad",F:{option:true}};
`
					want = `[1,["F","G"],true,{"list":true},{"option":true}]`
				}
				source += `export const result=box.example<OptionHKT>();`
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, ExactOptionalPropertyTypes: exact, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != want {
					t.Fatalf("runtime=%s, want=%s\n%s", got, want, out["/out/main.js"])
				}
			})
		}
	}
}

func TestNeoscriptOptionalAutoInlineSignatures(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ name, shape, evidence, use, want string }{
		{"call", `{():string;F:Functor<ListHKT>}`, `export const whole=Object.assign(()=>"called",{F:functor});`, `a()`, `"called"`},
		{"construct", `{new():{value:string};F:Functor<ListHKT>}`, `export const whole=class {static F=functor;value="constructed"};`, `(new a()).value`, `"constructed"`},
		{"index", `{[key:string]:Functor<ListHKT>;F:Functor<ListHKT>}`, `export const whole:{[key:string]:Functor<ListHKT>;F:Functor<ListHKT>}={F:functor,item:functor};`, `a["item"].kind`, `"functor"`},
	} {
		for _, withWhole := range []bool{false, true} {
			for _, exact := range []core.Tristate{core.TSFalse, core.TSTrue} {
				t.Run(fmt.Sprintf("%s/whole=%v/exact=%v", test.name, withWhole, exact), func(t *testing.T) {
					t.Parallel()

					source := optionalAutoDerivationTypes + `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:null!};
`
					parameter := "a?:" + test.shape
					want := `[0,true,null]`
					if withWhole {
						source += "/** @@ implicit */\n" + test.evidence
						parameter = "a:" + test.shape
						want = `[1,true,` + test.want + `]`
					} else {
						source += "export const whole=undefined;"
					}
					source += `
function example(/** @@ auto */ ` + parameter + `) {
 return [arguments.length,a===whole,a===undefined?null:` + test.use + `];
}
export const result=example();`
					p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, ExactOptionalPropertyTypes: exact, OutDir: "/out", Types: []string{}})
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
					out := emit(t, p)
					if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != want {
						t.Fatalf("runtime=%s, want=%s\n%s", got, want, out["/out/main.js"])
					}
				})
			}
		}
	}
}

func TestNeoscriptOptionalAutoNamedAndDirectCompatibility(t *testing.T) {
	t.Parallel()

	for _, exact := range []core.Tristate{core.TSFalse, core.TSTrue} {
		t.Run(fmt.Sprintf("exact=%v", exact), func(t *testing.T) {
			t.Parallel()

			source := optionalAutoDerivationTypes + `/** @@ implicit */
export const functor:Functor<ListHKT>={kind:"functor",F:null!};
/** @@ implicit */
export const monad:Monad<ListHKT>={kind:"monad",F:null!};
type Named={F:Functor<ListHKT>;M?:Monad<ListHKT>};
interface Instances {F:Functor<ListHKT>;M?:Monad<ListHKT>}
/** @@ implicit */
export const whole:Named={F:functor};
function named(/** @@ auto */ a:Named){return a===whole}
function interfaced(/** @@ auto */ a:Instances){return a===whole}
type RequiredNamed={F:Functor<ListHKT>;A:Applicative<ListHKT>};
interface RequiredInstances {F:Functor<ListHKT>;A:Applicative<ListHKT>}
/** @@ implicit */
export const applicative:Applicative<ListHKT>={kind:"applicative",F:null!};
function structuralNamed(/** @@ auto */ a:RequiredNamed){return a.F===functor&&a.A===applicative}
function structuralInterface(/** @@ auto */ a:RequiredInstances){return a.F===functor&&a.A===applicative}
const direct=Derive<RequiredNamed>();
export const result=[named(),interfaced(),Derive<Named>()===whole,Derive<Instances>()===whole,Derive<{F:Functor<ListHKT>;M?:Monad<ListHKT>}>()===whole,structuralNamed(),structuralInterface(),direct.F===functor&&direct.A===applicative];`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, ExactOptionalPropertyTypes: exact, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[true,true,true,true,true,true,true,true]` {
				t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptOptionalAutoExplicitUnionTargets(t *testing.T) {
	t.Parallel()

	for _, undefinedEvidence := range []bool{false, true} {
		for _, exact := range []core.Tristate{core.TSFalse, core.TSTrue} {
			t.Run(fmt.Sprintf("undefined=%v/exact=%v", undefinedEvidence, exact), func(t *testing.T) {
				t.Parallel()

				value := `{value:"union"}`
				unionResult := `"union"`
				if undefinedEvidence {
					value = "undefined"
					unionResult = `"undefined"`
				}
				source := `/** @@ type Evidence
 * @@ derive nominal */
export interface Evidence {value:string}
/** @@ implicit */
export const union:Evidence|undefined=` + value + ` as Evidence|undefined;
/** @@ implicit */
export const plain:Evidence={value:"plain"};
function describe(a:Evidence|undefined){return a?.value??"undefined"}
function optional(/** @@ auto */ a?:Evidence){return describe(a)}
function explicit(/** @@ auto */ a?:Evidence|undefined){return describe(a)}
function generic<T>(/** @@ auto */ a?:T){return describe(a as Evidence|undefined)}
function required(/** @@ auto */ a:Evidence|undefined){return [arguments.length,describe(a)]}
function property(/** @@ auto */ a:{value?:Evidence}){return ["value" in a,describe(a.value)]}
function explicitProperty(/** @@ auto */ a:{value?:Evidence|undefined}){return ["value" in a,describe(a.value)]}
function genericProperty<T>(/** @@ auto */ a:{value?:T}){return ["value" in a,describe(a.value as Evidence|undefined)]}
export const result=[optional(),explicit(),generic<Evidence|undefined>(),required(),property(),explicitProperty(),genericProperty<Evidence|undefined>()];`
				want := `["plain",` + unionResult + `,` + unionResult + `,[1,` + unionResult + `],[true,"plain"],[true,` + unionResult + `],[true,` + unionResult + `]]`
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, ExactOptionalPropertyTypes: exact, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != want {
					t.Fatalf("runtime=%s, want=%s\n%s", got, want, out["/out/main.js"])
				}
			})
		}
	}
}
