package tsplustest

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

const lazyAutoExtensions = `/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A>{():A}
/** @tsplus type Box */
export interface Box{n:number}
/** @tsplus implicit */
export const evidence:{extra:number}={extra:10};
let calls=0;
function receiver():Box{calls++;return {n:2}}
function operand():number{calls++;return 3}
/** @tsplus fluent Box deferred */
export function deferred(self:Lazy<Box>,n:Lazy<number>,/** @tsplus auto */ e:{extra:number}):()=>number{return ()=>self().n+n()+e.extra}
/** @tsplus operator Box + */
export function add(self:Lazy<Box>,n:Lazy<number>,/** @tsplus auto */ e:{extra:number}):()=>number{return ()=>self().n+n()+e.extra}
/** @tsplus index Box */
export function at(self:Lazy<Box>,n:Lazy<number>,/** @tsplus auto */ e:{extra:number}):()=>number{return ()=>self().n+n()+e.extra}
/** @tsplus getter Box delayed */
export function delayed(self:Lazy<Box>,/** @tsplus auto */ e:{extra:number}):()=>number{return ()=>self().n+e.extra}
/** @tsplus pipeable Box curried */
export function curried(n:Lazy<number>,/** @tsplus auto */ e:{extra:number}){return (self:Lazy<Box>):()=>number=>()=>self().n+n()+e.extra}
export function result(){
 calls=0;
 const fluent=receiver().deferred(operand());
 const binary=receiver()+operand();
 const index=receiver()[operand()];
 const getter=receiver().delayed;
 const pipeable=receiver().curried(operand());
 const before=calls;
 return [before,fluent(),binary(),index(),getter(),pipeable(),calls];
}
`

func TestTsPlusLazyAutoExtensions(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "signatureHelp"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()

				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				p := newProgram(t, map[string]string{"/src/main.ts": lazyAutoExtensions}, []string{"/src/main.ts"}, options)
				if mode == "signatureHelp" {
					file := p.GetSourceFile("/src/main.ts")
					c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
					for _, call := range tsPlusNodes(file, ast.KindCallExpression) {
						if ast.IsPropertyAccessExpression(call.Expression()) && call.Expression().Name().Text() == "deferred" {
							checker.GetResolvedSignatureForSignatureHelp(call, 1, c)
						}
					}
					for _, call := range tsPlusNodes(file, ast.KindCallExpression) {
						if result, ok := c.TsPlusResult(call); ok && (len(result.Plan.Auto) != 0 || len(result.Plan.Lazy) != 0) {
							t.Fatal("signature help published adaptation")
						}
					}
					release()
				}
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				if got := execute(t, out, module, "m.result()"); got != `[0,15,15,15,12,15,9]` {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
			})
		}
	}
}

func TestTsPlusRejectedOperandLazyConversion(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A>{():A}
/** @tsplus type Box */
export interface Box {n:number;[key:number]:number}
/** @tsplus operator Box + */
export function add(self:Lazy<Box>,right:string):number{return self().n+right.length}
/** @tsplus index Box */
export function at(self:Lazy<Box>,key:string):number{return self().n+key.length}
const box:Box={n:1,0:7};
export const invalid=box+1;
export const native=box[0];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	if len(diagnostics(t.Context(), p)) == 0 {
		t.Fatal("expected operator diagnostic")
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	if _, err := c.PrepareTsPlusEmit(t.Context(), file, tsplus.EmitJavaScript); err != nil {
		t.Fatal(err)
	}
	for _, binary := range tsPlusNodes(file, ast.KindBinaryExpression) {
		if ast.IsIdentifier(binary.AsBinaryExpression().Left) && binary.AsBinaryExpression().Left.Text() == "box" {
			if result, ok := c.TsPlusResult(binary.AsBinaryExpression().Left); ok && len(result.Plan.Lazy) != 0 {
				t.Fatal("recovery leaked rejected operand thunk")
			}
		}
	}
	release()
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.native"); got != "7" {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusEvidenceOrderAndCheckerIsolation(t *testing.T) {
	t.Parallel()

	for _, reverse := range []bool{false, true} {
		roots := []string{"/src/a.ts", "/src/b.ts", "/src/main.ts"}
		want := "first"
		if reverse {
			roots[0], roots[1] = roots[1], roots[0]
			want = "second"
		}
		files := map[string]string{
			"/src/a.ts": `/** @tsplus implicit
 * @tsplus location "./a.js" */
export const first:{n:number}={n:1};`,
			"/src/b.ts": `/** @tsplus implicit
 * @tsplus location "./b.js" */
export const second:{n:number}={n:2};`,
			"/src/main.ts": `export const result=Derive<{n:number}>();`,
		}
		count := 2
		p := newProgram(t, files, roots, &core.CompilerOptions{Strict: core.TSTrue, Checkers: &count, Types: []string{}})
		file := p.GetSourceFile("/src/main.ts")
		call := tsPlusNodes(file, ast.KindCallExpression)[0]
		var checked atomic.Int32
		p.ForEachCheckerParallel(func(_ int, c *checker.Checker) {
			for _, kind := range []tsplus.EmitKind{tsplus.EmitDeclaration, tsplus.EmitJavaScript} {
				if _, err := c.PrepareTsPlusEmit(t.Context(), file, kind); err != nil {
					t.Error(err)
					return
				}
				result, ok := c.TsPlusResult(call)
				if !ok || len(result.Plan.Evidence) != 1 || result.Plan.Evidence[0].Operation.ExportName != want {
					t.Errorf("wrong evidence: %+v", result)
					return
				}
				result.Plan.Evidence[0].Operation.ExportName = "mutated"
			}
			checked.Add(1)
		})
		if checked.Load() != 2 {
			t.Fatal("expected two isolated checkers")
		}
	}
}

func TestTsPlusAutoTupleSpread(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */
export interface Box {n:number}
function f(a:number,b:string,/** @tsplus auto */ e:{v:"ok"}) {return [a,b,e.v]}
/** @tsplus fluent Box f */
export function fluent(self:Box,a:number,b:string,/** @tsplus auto */ e:{v:"ok"}) {return [self.n,a,b,e.v]}
const box:Box={n:2};const args=[1,"x"] as const;
export const result=[f(...args),box.f(...args)];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[1,"x","ok"],[2,1,"x","ok"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusEvidenceAliasInteractions(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A>{():A}
function use(e:Lazy<{value:number}>){return e().value}
function f(e:{value:number}) {Derive<{value:number}>();return use(e)}
let calls=0;
function g(){
 /** @tsplus implicit local */
 let e:{value:number}={value:1};
 ({e = (calls++,{value:2})}={} as {e?:{value:number}});
 return Derive<{value:number}>().value;
}
export class C {constructor(public e:{value:number}){this.derived=(()=>{const e="shadow";return [Derive<{value:number}>().value,e]})();this.direct=e.value} derived:unknown;direct:number}
/** @tsplus implicit local */
export const publicEvidence={public:"public" as const};
export const publicDerived=Derive<{public:"public"}>();
const c=new C({value:7});
export const result=[f({value:9}),g(),calls,c.derived,c.direct,c["e"].value];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "[m.result,m.publicEvidence===m.publicDerived]"); got != `[[9,2,1,[7,"shadow"],7,7],true]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusEvidenceParameterInitializers(t *testing.T) {
	t.Parallel()

	source := `export function f(e:{n:number},derived=Derive<{n:number}>()){return [derived.n,derived===e]}
export class C {constructor(e:{n:number},derived=Derive<{n:number}>()){this.result=[derived.n,derived===e]} result:unknown}
export const result=[f({n:4}),new C({n:5}).result];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[4,true],[5,true]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusAutoMultipleAndConstructors(t *testing.T) {
	t.Parallel()

	source := `function f<A>(value:A,/** @tsplus auto */ a:{n:1},/** @tsplus auto */ b:{s:"b"}){return [value,a.n,b.s]}
class C<A>{constructor(readonly value:A,/** @tsplus auto */ readonly evidence:{n:1}){}}
export const result=[f(2),f<string>("x"),f(3,{n:1}),f(4,{n:1},{s:"b"}),new C<string>("class")];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[2,1,"b"],["x",1,"b"],[3,1,"b"],[4,1,"b"],{"value":"class","evidence":{"n":1}}]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusEvidenceCountsAsUsed(t *testing.T) {
	t.Parallel()

	source := `export function f(e:{n:number}){return Derive<{n:number}>()}
export function g(){
 /** @tsplus implicit local */
 const e:{n:number}={n:2};
 return Derive<{n:number}>();
}`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, NoUnusedLocals: core.TSTrue, NoUnusedParameters: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestTsPlusLazyContextualAndDiagnosticBoundaries(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, source string
		bad          bool
	}{
		{"callback-value", `function f(a:Lazy<(n:number)=>number>){return a()};export const result=f(n=>n+1)(2);`, false},
		{"already-thunk", `function f(a:Lazy<number>){return a()};export const result=f(()=>3);`, false},
		{"any", `declare const a:any;function f(a:Lazy<number>){};f(a);`, true},
		{"never", `declare const a:never;function f(a:Lazy<number>){};f(a);`, true},
		{"assignability", `const a:Lazy<number>=1;`, true},
		{"non-leading-tag", `/** @tsplus type Ordinary
 * @tsplus type tsplus/LazyArgument */
export interface NotLazy<A>{():A}
function f(a:NotLazy<number>){};f(1);`, true},
		{"plain-thunk", `function f(a:()=>number){};f(1);`, true},
		{"spread-value", `function f(a:Lazy<number>){};f(...([1] as const));`, true},
		{"spread-array-value", `function f(...a:Lazy<number>[]){};const values=[1,2];f(...values);`, true},
		{"spread-array-thunk", `function f(...a:Lazy<number>[]){return a.reduce<number>((n,f)=>n+f(),0)};const values=[()=>1,()=>2];export const result=f(...values);`, false},
		{"spread-thunk", `function f(a:Lazy<number>){return a()};export const result=f(...([()=>3] as const));`, false},
		{"await-value", `async function f(){function defer(a:Lazy<number>){};defer(await Promise.resolve(1))}`, true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			source := `/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A>{():A}
` + test.source
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			ds := diagnostics(t.Context(), p)
			if test.bad {
				if len(ds) == 0 {
					t.Fatal("expected diagnostic")
				}
				var wantCode int32
				switch test.name {
				case "any", "never":
					wantCode = 50004
				case "spread-value", "spread-array-value":
					wantCode = 50223
				case "await-value":
					wantCode = 50224
				}
				found := wantCode == 0
				for _, d := range ds {
					if d.Code() == 50100 {
						t.Fatalf("semantic failure used the external-input diagnostic: %v", d)
					}
					found = found || d.Code() == wantCode
				}
				if !found {
					t.Fatalf("missing lazy diagnostic %d: %v", wantCode, ds)
				}
			} else {
				requireNoDiagnostics(t, ds)
				out := emit(t, p)
				if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "3" {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestTsPlusAdaptationBlockedInferencePreparation(t *testing.T) {
	t.Parallel()

	for _, expression := range []string{`defer(7)()`, `auto(1)`, `Derive<{n:7}>().n`} {
		t.Run(expression, func(t *testing.T) {
			t.Parallel()

			source := `/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A>{():A}
function defer(a:Lazy<number>){return a}
function auto(a:number,/** @tsplus auto */ e:{n:7}){return a+e.n-1}
function use<A>(value:A,label:string):A{return value}
export const result=use(` + expression + `,"label");`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			for _, call := range tsPlusNodes(file, ast.KindCallExpression) {
				if ast.IsIdentifier(call.Expression()) && call.Expression().Text() == "use" {
					c.GetContextualType(call.Arguments()[1], checker.ContextFlagsIgnoreNodeInferences)
				}
			}
			if _, err := c.PrepareTsPlusEmit(t.Context(), file, tsplus.EmitJavaScript); err != nil {
				t.Fatal(err)
			}
			release()
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "7" {
				t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
			}
		})
	}
}

func TestTsPlusAdaptationCachedWrapperReplay(t *testing.T) {
	t.Parallel()

	for _, expression := range []string{`defer(value())()`, `auto(1)`, `Derive<{n:7}>().n`} {
		for _, mode := range []string{"checked", "signatureHelp", "canceled"} {
			t.Run(expression+"/"+mode, func(t *testing.T) {
				t.Parallel()

				source := `/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A>{():A}
let count=0;function value(){count++;return 7}
function defer(a:Lazy<number>){return a}
function auto(a:number,/** @tsplus auto */ e:{n:7}){return a+e.n-1}
function wrap<T>(a:T):T{return a}
function pick(a:number,flag:"a"):number;
function pick(a:number,flag:"b"):number;
function pick(a:number,flag:string){return a}
export const result=pick(wrap(` + expression + `),"b");export const calls=count;`
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
				if mode != "checked" {
					file := p.GetSourceFile("/src/main.ts")
					c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
					if mode == "signatureHelp" {
						for _, call := range tsPlusNodes(file, ast.KindCallExpression) {
							if ast.IsIdentifier(call.Expression()) && call.Expression().Text() == "pick" {
								checker.GetResolvedSignatureForSignatureHelp(call, 2, c)
							}
						}
					} else {
						ctx, cancel := context.WithCancel(t.Context())
						cancel()
						if _, err := c.PrepareTsPlusEmit(ctx, file, tsplus.EmitJavaScript); err == nil {
							t.Fatal("expected cancellation")
						}
					}
					release()
				}
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				want := `[7,0]`
				if strings.HasPrefix(expression, "defer") {
					want = `[7,1]`
				}
				if got := execute(t, out, core.ModuleKindCommonJS, "[m.result,m.calls]"); got != want {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
			})
		}
	}
}
