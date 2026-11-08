package tsplustest

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

const doLibrary = `/** @tsplus type DoBox */
export interface Box<A> { run:()=>A }
export function box<A>(a:A):Box<A> { return {run:()=>a} }
/** @tsplus fluent DoBox map
 * @tsplus location "./lib.js"
 */
export function map<A,B>(self:Box<A>,f:(a:A)=>B):Box<B> { return {run:()=>f(self.run())} }
/** @tsplus fluent DoBox flatMap
 * @tsplus location "./lib.js"
 */
export function flatMap<A,B>(self:Box<A>,f:(a:A)=>Box<B>):Box<B> { return {run:()=>f(self.run()).run()} }
`

func TestTsPlusDoSequencing(t *testing.T) {
	t.Parallel()

	var group strings.Builder
	var groupEvents []string
	for i := range 128 {
		event := fmt.Sprintf("group:%d", i)
		fmt.Fprintf(&group, "events.push(%q);\n", event)
		groupEvents = append(groupEvents, fmt.Sprintf("%q", event))
	}
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "signatureHelp"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()

				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, Declaration: core.TSTrue}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				main := `import {box,Box} from "./lib.js";
const events:string[]=[];
function effect<A>(name:string,a:A):Box<A> {events.push("make:"+name);return {run:()=>{events.push("run:"+name);return a}}}
const effectful:Box<number> = Do($=>{
 events.push("before");
 const {a,b:[b]}=$(effect("a",{a:2,b:[3]}));
 events.push("middle:"+a);
 const c=$(Do($=>{const n=$(effect("b",a+b));
` + group.String() + ` return n*2}));
 $(effect("ignored",0));
 events.push("after:"+c);
 return c+1;
});
const before=events.slice();
const n=effectful.run();
const bound=Do($=>{const x=$(box(4));return $(box(x+1))});
const terminal=Do($=>{$(box(0))});
export const result={before,n,events,bound:bound.run(),terminal:terminal.run()};`
				p := newProgram(t, map[string]string{"/src/lib.ts": doLibrary, "/src/main.ts": main}, []string{"/src/main.ts"}, options)
				if mode == "signatureHelp" {
					file := p.GetSourceFile("/src/main.ts")
					c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
					for _, call := range tsPlusNodes(file, ast.KindCallExpression) {
						if ast.IsIdentifier(call.Expression()) && call.Expression().Text() == "Do" {
							checker.GetResolvedSignatureForSignatureHelp(call, 1, c)
						}
					}
					for _, call := range tsPlusNodes(file, ast.KindCallExpression) {
						if result, ok := c.TsPlusResult(call); ok && len(result.Plan.Do) != 0 {
							t.Fatal("signature help published Do lowering")
						}
					}
					release()
				}
				if mode == "checked" || mode == "signatureHelp" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				want := `{"before":["before","make:a"],"n":11,"events":["before","make:a","run:a","middle:2","make:b","run:b",` + strings.Join(groupEvents, ",") + `,"make:ignored","run:ignored","after:10"],"bound":5}`
				if got := execute(t, out, module, "m.result"); got != want {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
				if !strings.Contains(out["/out/main.d.ts"], "result:") {
					t.Fatal(out)
				}
			})
		}
	}
}

func TestTsPlusDoResourceScopes(t *testing.T) {
	t.Parallel()

	const setup = `/// <reference lib="esnext.disposable" />
import {box} from "./lib.js";
const events: string[] = [];
function resource(name: string) {
    events.push("open:" + name);
    return { [Symbol.dispose]() { events.push("close:" + name); } };
}
`
	for _, test := range []struct{ name, source string }{
		{"across-bind", `export const effect = Do($ => {
    using crosses = resource("outer");
    const n = $(box(1));
    return n;
});`},
		{"contained", `const effect = Do($ => {
    { using nested = resource("nested"); }
    const n = $(box(1));
    using final = resource("final");
    return n;
});
const terminal = Do($ => {
    using last = resource("last");
    return $(box(2));
});
const before = events.slice();
export const result = [before, effect.run(), terminal.run(), events];`},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			source := setup + test.source
			p := newProgram(t, map[string]string{"/src/lib.ts": doLibrary, "/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{
				Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{},
			})
			ds := diagnostics(t.Context(), p)
			if test.name == "across-bind" {
				if len(ds) != 1 || ds[0].Code() != 50256 || ds[0].Pos() != strings.Index(source, "crosses") {
					t.Errorf("expected diagnostic on the resource declaration, got %v", ds)
				}
				file := p.GetSourceFile("/src/main.ts")
				c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
				defer release()
				for _, call := range tsPlusNodes(file, ast.KindCallExpression) {
					if ast.IsIdentifier(call.Expression()) && call.Expression().Text() == "Do" {
						if result, ok := c.TsPlusResult(call); ok && len(result.Plan.Do) != 0 {
							t.Error("published a lowering plan for the rejected Do")
						}
						return
					}
				}
				t.Fatal("Do call not found")
			}
			requireNoDiagnostics(t, ds)
			want := `[["open:nested","close:nested","open:last","close:last"],1,2,["open:nested","close:nested","open:last","close:last","open:final","close:final"]]`
			if got := execute(t, emit(t, p), core.ModuleKindCommonJS, "m.result"); got != want {
				t.Fatalf("resource order = %s, want %s", got, want)
			}
		})
	}
}

func TestTsPlusDoContextualOperatorCallback(t *testing.T) {
	t.Parallel()

	main := `/** @tsplus type Effect */
export interface Effect<R,E,A> { readonly r:R; readonly e:E; readonly a:A }
/** @tsplus companion EffectOps */
export interface EffectOps {}
/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A> {():A}
/** @tsplus fluent Effect map */
export declare function map<R,E,A,B>(self:Effect<R,E,A>, f:(a:A)=>B):Effect<R,E,B>;
/** @tsplus fluent Effect flatMap */
export declare function flatMap<R,E,A,R1,E1,B>(self:Effect<R,E,A>, f:(a:A)=>Effect<R1,E1,B>):Effect<R|R1,E|E1,B>;
/** @tsplus pipeable-operator Effect > */
export function zip<R1,E1,B>(fb:Effect<R1,E1,B>) {return <R,E,A>(self:Effect<R,E,A>):Effect<R|R1,E|E1,B>=>null as any}
/** @tsplus static EffectOps bracket */
export declare function bracket<R,E,A,E1,R1,A1,R2,E2>(acquire:Lazy<Effect<R,E,A>>,use:(a:A)=>Effect<R1,E1,A1>,release:(a:A)=>Effect<R2,E2,unknown>):Effect<R|R1|R2,E|E1|E2,A1>;
/** @tsplus getter Effect fork */
export declare function fork<R,E,A>(self:Effect<R,E,A>):Effect<R,never,A>;
declare const unit:Effect<never,never,void>;
declare const forever:Effect<never,never,never>;
declare function latch<R,E,A>(f:(release:Effect<never,never,void>)=>Effect<R,E,A>):Effect<R,E,A>;
declare function expect(x:Effect<"env",never,string>):void;
declare const env:Effect<"env",never,number>;
expect(Do($=>{const x=$(env);const n=$(latch(release=>EffectOps.bracket(unit,()=>release > forever,()=>unit).fork));return "ok"}));
`
	p := newProgram(t, map[string]string{"/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, node := range tsPlusNodes(file, ast.KindBinaryExpression) {
		if node.AsBinaryExpression().OperatorToken.Kind == ast.KindGreaterThanToken {
			if result, ok := c.TsPlusResult(node); !ok || len(result.Plan.Operations) != 1 {
				t.Fatalf("missing operator selection: %+v", result)
			}
			return
		}
	}
	t.Fatal("operator expression not found")
}

func TestTsPlusDoDiagnostics(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"no-binds":          `Do($=>{return 1})`,
		"optional-do":       `Do?.($=>{const n=$(box(1));return n})`,
		"optional-bind":     `Do($=>{const n=$?.(box(1));return n})`,
		"concise":           `Do($=>$(box(1)))`,
		"let-bind":          `Do($=>{let n=$(box(1));return n})`,
		"multi-declarator":  `Do($=>{const n=$(box(1)),m=2;return n})`,
		"nested-expression": `Do($=>{const n=1+$(box(1));return n})`,
		"conditional":       `Do($=>{if(true){$(box(1))}return 1})`,
		"loop":              `Do($=>{for(let i=0;i<1;i++){$(box(1))}return 1})`,
		"callback":          `Do($=>{[1].map(n=>$(box(n)));return 1})`,
		"early-return":      `Do($=>{if(true)return 1;const n=$(box(1));return n})`,
		"missing-map":       `Do($=>{const n=$(1);return n})`,
		"outside": `/** @tsplus macro Bind */
declare function bind<X>(x:X):X;
bind(box(1))`,
		"var":                     `Do($=>{var x=1; const n=$(box(x));return n})`,
		"function-declaration":    `Do($=>{function f(){return 1}const n=$(box(f()));return n})`,
		"escape":                  `Do($=>{const bind=$; const n=$(box(1));return bind})`,
		"escape-closure":          `Do($=>{const f=()=>$; const n=$(box(1));return f})`,
		"escape-shorthand":        `Do($=>{const bind={$}; const n=$(box(1));return bind})`,
		"capture-later":           `Do($=>{const f=()=>x; const n=$(box(1));const x=n;return f()})`,
		"direct-eval":             `Do($=>{const n=$(box(1));return eval("n")})`,
		"parenthesized-eval":      `Do($=>{const n=$(box(1));return (eval)("n")})`,
		"asserted-eval":           `Do($=>{const n=$(box(1));return (eval as typeof eval)("n")})`,
		"async":                   `Do(async $=>{const n=$(box(1));return n})`,
		"nonterminal-return-bind": `Do($=>{return $(box(1)); $(box(2))})`,
		"spread-bind":             `Do($=>{const n=$(...[box(1)] as const);return n})`,
	}
	wantCodes := map[string]int32{
		"optional-do":             50200,
		"optional-bind":           50200,
		"early-return":            50202,
		"var":                     50208,
		"function-declaration":    50207,
		"escape":                  50206,
		"escape-closure":          50206,
		"escape-shorthand":        50206,
		"capture-later":           50209,
		"direct-eval":             50205,
		"parenthesized-eval":      50205,
		"asserted-eval":           50205,
		"async":                   50201,
		"nonterminal-return-bind": 50202,
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{"/src/lib.ts": doLibrary, "/src/main.ts": `import {box} from "./lib.js";` + "\n" + source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			ds := diagnostics(t.Context(), p)
			found := false
			for _, d := range ds {
				if d.Code() == 50100 {
					t.Fatalf("semantic failure used the external-input diagnostic: %v", d)
				}
				if want := wantCodes[name]; want != 0 && d.Code() == want || want == 0 && d.Code() >= 51000 && d.Code() <= 51005 {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected Do diagnostic %d, got %v", wantCodes[name], ds)
			}
		})
	}
}

func TestTsPlusDoAccumulatedInference(t *testing.T) {
	t.Parallel()

	library := `/** @tsplus type DoEffect */
export interface Effect<R,E,A> { env:R; error:E; run:()=>A }
export function effect<R,E,A>(env:R,error:E,value:A):Effect<R,E,A>{ return {env,error,run:()=>value} }
/** @tsplus fluent DoEffect map
 * @tsplus location "./lib.js"
 */
export function map<R,E,A,B>(self:Effect<R,E,A>,f:(a:A)=>B):Effect<R,E,B> { return {...self,run:()=>f(self.run())} }
/** @tsplus fluent DoEffect flatMap
 * @tsplus location "./lib.js"
 */
export function flatMap<R,E,A,R2,E2,B>(self:Effect<R,E,A>,f:(a:A)=>Effect<R2,E2,B>):Effect<R|R2,E|E2,B> {return {...self,run:()=>f(self.run()).run()} }
`
	main := `import {effect,Effect} from "./lib.js";
export const result=Do($=>{
 const a=$(effect("one" as const,"e1" as const,2));
 const b=$(effect("two" as const,"e2" as const,"ok"));
 const n:number=a;
 const s:string=b;
 return s+n;
});
export const bound=Do($=>{const a=$(effect("one" as const,"e1" as const,2));return $(effect("two" as const,"e2" as const,a+1))});
type Equal<A,B>=(<T>()=>T extends A?1:2) extends (<T>()=>T extends B?1:2)?true:false;
const inferred:Equal<typeof result,Effect<"one"|"two","e1"|"e2",string>>=true;
const inferredBound:Equal<typeof bound,Effect<"one"|"two","e1"|"e2",number>>=true;
`
	p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}, Declaration: core.TSTrue, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "[m.result.run(),m.bound.run()]"); got != `["ok2",3]` {
		t.Fatal(got)
	}
	declaration := out["/out/main.d.ts"]
	if !strings.Contains(declaration, `Effect<"one" | "two", "e1" | "e2", string>`) {
		t.Fatal(declaration)
	}
}

func TestTsPlusDoPipeableOperations(t *testing.T) {
	t.Parallel()

	library := `/** @tsplus type DoBox */
export interface Box<A> {run:()=>A}
export function box<A>(a:A):Box<A>{return {run:()=>a}}
/** @tsplus pipeable DoBox map
 * @tsplus location "./lib.js"
 */
export function map<A,B>(f:(a:A)=>B){return (self:Box<A>):Box<B>=>({run:()=>f(self.run())})}
/** @tsplus pipeable DoBox flatMap
 * @tsplus location "./lib.js"
 */
export function flatMap<A,B>(f:(a:A)=>Box<B>){return (self:Box<A>):Box<B>=>({run:()=>f(self.run()).run()})}
`
	p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": `import {box} from "./lib.js";
export const result=Do($=>{const a=$(box(2));const b=$(box(a+3));return b*2}).run()`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "10" {
		t.Fatalf("%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusDoAutoAndLazy(t *testing.T) {
	t.Parallel()

	library := strings.ReplaceAll(doLibrary, `f:(a:A)=>B):Box<B>`, `f:(a:A)=>B,/** @tsplus auto */ evidence:{tag:"auto"}):Box<B>`)
	library = strings.ReplaceAll(library, `f:(a:A)=>Box<B>):Box<B>`, `f:(a:A)=>Box<B>,/** @tsplus auto */ evidence:{tag:"auto"}):Box<B>`)
	library = strings.ReplaceAll(library, `return {run:()=>f(self.run())}`, `if(evidence.tag!=="auto")throw Error("missing auto"); return {run:()=>f(self.run())}`)
	library = strings.ReplaceAll(library, `return {run:()=>f(self.run()).run()}`, `if(evidence.tag!=="auto")throw Error("missing auto"); return {run:()=>f(self.run()).run()}`)
	library += `
/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A>{():A}
export function delay<A>(a:Lazy<A>):Box<A>{return {run:a}}
`
	p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": `import {box,delay} from "./lib.js";
let n=0;
const program=Do($=>{const a=$(delay(++n));const b=$(box(a+2));return b});
const before=n;
export const result=[before,program.run(),n];`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "[0,3,1]" {
		t.Fatalf("%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusDoDeclarationIdentity(t *testing.T) {
	t.Parallel()

	library := doLibrary + `
/** @tsplus macro Do */
export declare function sequence<A>(f: (_: {
 /** @tsplus macro Bind */
 <X>(a:X):X;
})=>A):A;
`
	main := `import {box,sequence as runDo} from "./lib.js";
function Do(f:(x:number)=>number){return f(3)}
const plain=Do(x=>x+1);
const effect=runDo(bind=>{const a=bind(box(2));return a+3});
export const result=[plain,effect.run()];`
	p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "[4,5]" {
		t.Fatalf("%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusDoOperationDiagnostics(t *testing.T) {
	t.Parallel()

	for name, library := range map[string]string{
		"missing-flatMap":      strings.ReplaceAll(doLibrary, "fluent DoBox flatMap", "fluent OtherBox flatMap"),
		"invalid-map-callback": strings.ReplaceAll(doLibrary, "f:(a:A)=>B", "f:(a:A,b:number)=>B"),
		"no-common-family": doLibrary + `
/** @tsplus type OtherBox */
export interface OtherBox<A>{value:A}
/** @tsplus fluent OtherBox map */
export declare function otherMap<A,B>(self:OtherBox<A>,f:(a:A)=>B):OtherBox<B>;
/** @tsplus fluent OtherBox flatMap */
export declare function otherFlatMap<A,B>(self:OtherBox<A>,f:(a:A)=>OtherBox<B>):OtherBox<B>;
export function other<A>(a:A):OtherBox<A>{return {value:a}}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			main := `import {box} from "./lib.js";Do($=>{const a=$(box(1));return a})`
			if name == "no-common-family" {
				main = `import {box,other} from "./lib.js";Do($=>{const a=$(box(1));const b=$(other(2));return a+b})`
			}
			p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			ds := diagnostics(t.Context(), p)
			found := false
			for _, d := range ds {
				if d.Code() == 51002 || d.Code() == 51004 {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected map/flatMap selection diagnostic; got %v", ds)
			}
		})
	}
}

func TestTsPlusDoCheckerIsolation(t *testing.T) {
	t.Parallel()

	count := 2
	p := newProgram(t, map[string]string{"/src/lib.ts": doLibrary, "/src/main.ts": `import {box} from "./lib.js"; export const result=Do($=>{const a=$(box(1));const b=$(box(a+1));return b})`}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Checkers: &count, Types: []string{}})
	file := p.GetSourceFile("/src/main.ts")
	var checked atomic.Int32
	p.ForEachCheckerParallel(func(_ int, c *checker.Checker) {
		for _, kind := range []tsplus.EmitKind{tsplus.EmitDeclaration, tsplus.EmitJavaScript} {
			prepared, err := c.PrepareTsPlusEmit(t.Context(), file, kind)
			if err != nil {
				t.Error(err)
				return
			}
			found := false
			for entry := range prepared.Nodes() {
				if len(entry.Plan.Do) != 0 {
					found = true
					if len(entry.Plan.Do) != 2 || entry.Plan.Do[0].Operation.ExportName != "flatMap" || entry.Plan.Do[1].Operation.ExportName != "map" {
						t.Errorf("bad Do plan: %+v", entry.Plan.Do)
					}
					entry.Plan.Do[0].Operation.ExportName = "mutated"
					result, _ := c.TsPlusResult(entry.Node)
					if result.Plan.Do[0].Operation.ExportName != "flatMap" {
						t.Error("detached plan mutated checker")
					}
				}
			}
			if !found {
				t.Error("no prepared Do plan")
			}
		}
		checked.Add(1)
	})
	if checked.Load() != 2 {
		t.Fatal("expected two isolated checkers")
	}
}

func TestTsPlusDoRejectedOverloadReplay(t *testing.T) {
	t.Parallel()

	main := `import {box,Box} from "./lib.js";
function cached<A>(a:A):A{return a}
function accept(value:Box<number>,flag:"wrong"):Box<number>;
function accept(value:Box<number>,flag:"right"):Box<number>;
function accept(value:Box<number>,flag:string){return value}
export const result=accept(cached(Do($=>{const a=$(box(2));const b=$(box(a+1));return b})),"right").run();`
	p := newProgram(t, map[string]string{"/src/lib.ts": doLibrary, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "3" {
		t.Fatalf("%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusDoDestructuringDefaults(t *testing.T) {
	t.Parallel()

	main := `import {box} from "./lib.js";
export const result=Do($=>{
 const [a,,...rest]=$(box([2,0,3,4] as const));
 const {x=a,y=x+1,...other}=$(box({z:4} as {x?:number;y?:number;z:number}));
 return a+rest[0]+rest[1]+x+y+other.z;
}).run();`
	p := newProgram(t, map[string]string{"/src/lib.ts": doLibrary, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "18" {
		t.Fatalf("%s\n%s", got, out["/out/main.js"])
	}
}
