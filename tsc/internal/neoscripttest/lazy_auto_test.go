package neoscripttest

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

const lazyAutoExtensions = `/** @@ type neoscript/LazyArgument */
export interface Lazy<A>{():A}
/** @@ type Box */
export interface Box{n:number}
/** @@ implicit */
export const evidence:{extra:number}={extra:10};
let calls=0;
function receiver():Box{calls++;return {n:2}}
function operand():number{calls++;return 3}
/** @@ fluent Box deferred */
export function deferred(self:Lazy<Box>,n:Lazy<number>,/** @@ auto */ e:{extra:number}):()=>number{return ()=>self().n+n()+e.extra}
/** @@ operator Box + */
export function add(self:Lazy<Box>,n:Lazy<number>,/** @@ auto */ e:{extra:number}):()=>number{return ()=>self().n+n()+e.extra}
/** @@ index Box */
export function at(self:Lazy<Box>,n:Lazy<number>,/** @@ auto */ e:{extra:number}):()=>number{return ()=>self().n+n()+e.extra}
/** @@ getter Box delayed */
export function delayed(self:Lazy<Box>,/** @@ auto */ e:{extra:number}):()=>number{return ()=>self().n+e.extra}
/** @@ pipeable Box curried */
export function curried(n:Lazy<number>,/** @@ auto */ e:{extra:number}){return (self:Lazy<Box>):()=>number=>()=>self().n+n()+e.extra}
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

func requireLazyInputs(t *testing.T, c *checker.Checker, owner *ast.Node, inputs ...*ast.Node) {
	t.Helper()
	result, _ := c.NeoscriptResult(owner)
	got := result.Plan.Lazy
	if len(got) != len(inputs) {
		t.Errorf("%v at %d: got %d lazy inputs, want %d", owner.Kind, owner.Pos(), len(got), len(inputs))
		return
	}
	for i, input := range inputs {
		if got[i].Expression != input {
			t.Errorf("%v at %d: wrong lazy input %d", owner.Kind, owner.Pos(), i)
		}
	}
}

func TestNeoscriptLazyOwnership(t *testing.T) {
	t.Parallel()
	source := lazyAutoExtensions + `
function consume(n:Lazy<number>){return n()}
class Holder { constructor(n:Lazy<number>){} }
/** @@ fluent Box many */
export function many(self:Lazy<Box>,a:Lazy<number>,b:Lazy<number>){return self().n+a()+b()}
const nested=consume(consume(operand()));
const constructed=new Holder(operand());
const multiple=receiver().many(operand(),operand());`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	checked := 0
	for _, decl := range neoscriptNodes(file, ast.KindVariableDeclaration) {
		n := decl.Initializer()
		var inputs []*ast.Node
		switch decl.Name().Text() {
		case "fluent", "pipeable", "multiple":
			inputs = append([]*ast.Node{n.Expression().Expression()}, n.Arguments()...)
		case "binary":
			inputs = []*ast.Node{n.AsBinaryExpression().Left, n.AsBinaryExpression().Right}
		case "index":
			inputs = []*ast.Node{n.Expression(), n.AsElementAccessExpression().ArgumentExpression}
		case "getter":
			inputs = []*ast.Node{n.Expression()}
		case "nested":
			requireLazyInputs(t, c, n, n.Arguments()[0])
			n = n.Arguments()[0]
			inputs = n.Arguments()
		case "constructed":
			inputs = n.Arguments()
		default:
			continue
		}
		requireLazyInputs(t, c, n, inputs...)
		for _, input := range inputs {
			requireLazyInputs(t, c, input)
		}
		checked++
	}
	if checked != 8 {
		t.Fatalf("checked %d consumers", checked)
	}
}

func TestNeoscriptLazyAutoExtensions(t *testing.T) {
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
					for _, call := range neoscriptNodes(file, ast.KindCallExpression) {
						if ast.IsPropertyAccessExpression(call.Expression()) && call.Expression().Name().Text() == "deferred" {
							checker.GetResolvedSignatureForSignatureHelp(call, 1, c)
						}
					}
					for _, call := range neoscriptNodes(file, ast.KindCallExpression) {
						if result, ok := c.NeoscriptResult(call); ok && (len(result.Plan.Auto) != 0 || len(result.Plan.Lazy) != 0) {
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

func TestNeoscriptLazyFluentCallback(t *testing.T) {
	t.Parallel()

	source := `/** @@ type neoscript/LazyArgument */
export interface Lazy<A> { (): A }
/** @@ type Ref */
export interface Ref<A> { value: A }
let calls = 0;
/** @@ fluent Ref update */
export function update<A>(self: Ref<A>, f: (a: A) => A): Ref<A> {
 calls++;
 return { value: f(self.value) };
}
/** @@ type IOOps */
export interface IOOps {}
export const IO: IOOps = {};
/** @@ static IOOps defer */
export function defer<A>(io: Lazy<Ref<A>>) { return io; }
/** @@ static IOOps acquireRelease */
export function acquireRelease<A>(io: Lazy<Ref<A>>, release: (a: A) => void) { return io; }
function choose(io: Lazy<Ref<string[]>>, flag: boolean): Lazy<Ref<string[]>>;
function choose(io: Ref<string[]>, flag: number): Ref<string[]>;
function choose(io: unknown, flag: unknown) { return io; }
const log: Ref<string[]> = { value: [] };
function inspect(io: () => Ref<string[]>) {
 const result = [calls, io().value, calls, io().value, calls];
 calls = 0;
 return result;
}
export function result() {
 const deferred = inspect(IO.defer(log.update(xs => {
  // @ts-expect-error xs must not be any
  const wrong: number = xs;
  return [...xs, "outer"];
 })));
 const acquired = inspect(IO.acquireRelease(log.update(xs => [...xs, "outer"]), a => {}));
 const explicit = inspect(IO.defer(() => log.update(xs => [...xs, "outer"])));
 const eager = choose(log.update(xs => [...xs, "outer"]), 1);
 return [deferred, acquired, explicit, calls, eager.value];
}
`
	for _, mode := range []string{"checked", "direct", "noCheck", "signatureHelp"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
			if mode == "noCheck" {
				options.NoCheck = core.TSTrue
			}
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, options)
			if mode == "signatureHelp" {
				file := p.GetSourceFile("/src/main.ts")
				c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
				for _, call := range neoscriptNodes(file, ast.KindCallExpression) {
					if ast.IsPropertyAccessExpression(call.Expression()) && call.Expression().Expression().Text() == "IO" {
						checker.GetResolvedSignatureForSignatureHelp(call, len(call.Arguments()), c)
					}
				}
				release()
			}
			if mode == "checked" {
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
			}
			out := emit(t, p)
			const lazy = `[0,["outer"],1,["outer"],2]`
			const want = `[` + lazy + `,` + lazy + `,` + lazy + `,1,["outer"]]`
			if got := execute(t, out, options.Module, "m.result()"); got != want {
				t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
			}
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			for _, decl := range neoscriptNodes(file, ast.KindVariableDeclaration) {
				call := decl.Initializer()
				switch decl.Name().Text() {
				case "deferred", "acquired":
					call = call.Arguments()[0]
					requireLazyInputs(t, c, call, call.Arguments()[0])
				case "explicit":
					call = call.Arguments()[0]
					requireLazyInputs(t, c, call)
				case "eager":
					requireLazyInputs(t, c, call)
				default:
					continue
				}
				requireLazyInputs(t, c, call.Arguments()[0])
			}
		})
	}
}

func TestNeoscriptRejectedOperandLazyConversion(t *testing.T) {
	t.Parallel()

	source := `/** @@ type neoscript/LazyArgument */
export interface Lazy<A>{():A}
/** @@ type Box */
export interface Box {n:number;[key:number]:number}
/** @@ operator Box + */
export function add(self:Lazy<Box>,right:string):number{return self().n+right.length}
/** @@ index Box */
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
	if _, err := c.PrepareNeoscriptEmit(t.Context(), file, neoscript.EmitJavaScript); err != nil {
		t.Fatal(err)
	}
	for _, binary := range neoscriptNodes(file, ast.KindBinaryExpression) {
		if ast.IsIdentifier(binary.AsBinaryExpression().Left) && binary.AsBinaryExpression().Left.Text() == "box" {
			requireLazyInputs(t, c, binary)
			requireLazyInputs(t, c, binary.AsBinaryExpression().Left)
		}
	}
	release()
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.native"); got != "7" {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptEvidenceOrderAndCheckerIsolation(t *testing.T) {
	t.Parallel()

	for _, reverse := range []bool{false, true} {
		roots := []string{"/src/a.ts", "/src/b.ts", "/src/main.ts"}
		want := "first"
		if reverse {
			roots[0], roots[1] = roots[1], roots[0]
			want = "second"
		}
		files := map[string]string{
			"/src/a.ts": `/** @@ implicit
 * @@ location "./a.js" */
export const first:{n:number}={n:1};`,
			"/src/b.ts": `/** @@ implicit
 * @@ location "./b.js" */
export const second:{n:number}={n:2};`,
			"/src/main.ts": `export const result=Derive<{n:number}>();`,
		}
		count := 2
		p := newProgram(t, files, roots, &core.CompilerOptions{Strict: core.TSTrue, Checkers: &count, Types: []string{}})
		file := p.GetSourceFile("/src/main.ts")
		call := neoscriptNodes(file, ast.KindCallExpression)[0]
		var checked atomic.Int32
		p.ForEachCheckerParallel(func(_ int, c *checker.Checker) {
			for _, kind := range []neoscript.EmitKind{neoscript.EmitDeclaration, neoscript.EmitJavaScript} {
				if _, err := c.PrepareNeoscriptEmit(t.Context(), file, kind); err != nil {
					t.Error(err)
					return
				}
				result, ok := c.NeoscriptResult(call)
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

func TestNeoscriptAutoTupleSpread(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {n:number}
function f(a:number,b:string,/** @@ auto */ e:{v:"ok"}) {return [a,b,e.v]}
/** @@ fluent Box f */
export function fluent(self:Box,a:number,b:string,/** @@ auto */ e:{v:"ok"}) {return [self.n,a,b,e.v]}
const box:Box={n:2};const args=[1,"x"] as const;
export const result=[f(...args),box.f(...args)];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[1,"x","ok"],[2,1,"x","ok"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptEvidenceAliasInteractions(t *testing.T) {
	t.Parallel()

	source := `/** @@ type neoscript/LazyArgument */
export interface Lazy<A>{():A}
function use(e:Lazy<{value:number}>){return e().value}
function f(e:{value:number}) {Derive<{value:number}>();return use(e)}
let calls=0;
function g(){
 /** @@ implicit local */
 let e:{value:number}={value:1};
 ({e = (calls++,{value:2})}={} as {e?:{value:number}});
 return Derive<{value:number}>().value;
}
export class C {constructor(public e:{value:number}){this.derived=(()=>{const e="shadow";return [Derive<{value:number}>().value,e]})();this.direct=e.value} derived:unknown;direct:number}
/** @@ implicit local */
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

func TestNeoscriptEvidenceParameterInitializers(t *testing.T) {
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

func TestNeoscriptAutoMultipleAndConstructors(t *testing.T) {
	t.Parallel()

	source := `function f<A>(value:A,/** @@ auto */ a:{n:1},/** @@ auto */ b:{s:"b"}){return [value,a.n,b.s]}
class C<A>{constructor(readonly value:A,/** @@ auto */ readonly evidence:{n:1}){}}
export const result=[f(2),f<string>("x"),f(3,{n:1}),f(4,{n:1},{s:"b"}),new C<string>("class")];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[2,1,"b"],["x",1,"b"],[3,1,"b"],[4,1,"b"],{"value":"class","evidence":{"n":1}}]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptEvidenceCountsAsUsed(t *testing.T) {
	t.Parallel()

	source := `export function f(e:{n:number}){return Derive<{n:number}>()}
export function g(){
 /** @@ implicit local */
 const e:{n:number}={n:2};
 return Derive<{n:number}>();
}`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, NoUnusedLocals: core.TSTrue, NoUnusedParameters: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestNeoscriptLazyContextualAndDiagnosticBoundaries(t *testing.T) {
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
		{"non-leading-tag", `/** @@ type Ordinary
 * @@ type neoscript/LazyArgument */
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

			source := `/** @@ type neoscript/LazyArgument */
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

func TestNeoscriptAdaptationBlockedInferencePreparation(t *testing.T) {
	t.Parallel()

	for _, expression := range []string{`defer(7)()`, `auto(1)`, `Derive<{n:7}>().n`} {
		t.Run(expression, func(t *testing.T) {
			t.Parallel()

			source := `/** @@ type neoscript/LazyArgument */
export interface Lazy<A>{():A}
function defer(a:Lazy<number>){return a}
function auto(a:number,/** @@ auto */ e:{n:7}){return a+e.n-1}
function use<A>(value:A,label:string):A{return value}
export const result=use(` + expression + `,"label");`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			for _, call := range neoscriptNodes(file, ast.KindCallExpression) {
				if ast.IsIdentifier(call.Expression()) && call.Expression().Text() == "use" {
					c.GetContextualType(call.Arguments()[1], checker.ContextFlagsIgnoreNodeInferences)
				}
			}
			if _, err := c.PrepareNeoscriptEmit(t.Context(), file, neoscript.EmitJavaScript); err != nil {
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

func TestNeoscriptAdaptationCachedWrapperReplay(t *testing.T) {
	t.Parallel()

	for _, expression := range []string{`defer(value())()`, `auto(1)`, `Derive<{n:7}>().n`} {
		for _, mode := range []string{"checked", "signatureHelp", "canceled"} {
			t.Run(expression+"/"+mode, func(t *testing.T) {
				t.Parallel()

				source := `/** @@ type neoscript/LazyArgument */
export interface Lazy<A>{():A}
let count=0;function value(){count++;return 7}
function defer(a:Lazy<number>){return a}
function auto(a:number,/** @@ auto */ e:{n:7}){return a+e.n-1}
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
						for _, call := range neoscriptNodes(file, ast.KindCallExpression) {
							if ast.IsIdentifier(call.Expression()) && call.Expression().Text() == "pick" {
								checker.GetResolvedSignatureForSignatureHelp(call, 2, c)
							}
						}
					} else {
						ctx, cancel := context.WithCancel(t.Context())
						cancel()
						if _, err := c.PrepareNeoscriptEmit(ctx, file, neoscript.EmitJavaScript); err == nil {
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

const optionalAutoCallPrelude = `interface Missing {missing:number}
interface Available {value:number}
/** @@ implicit */
export const available:Available={value:7};
`

func TestNeoscriptOptionalAutoArguments(t *testing.T) {
	t.Parallel()

	for _, exact := range []core.Tristate{core.TSFalse, core.TSTrue} {
		for _, test := range []struct{ name, source, want string }{
			{"trailing-omission", `function f(/** @@ auto */ e?:Missing){return [arguments.length,e===undefined]}
export const result=f();`, `[0,true]`},
			{"available", `function f(/** @@ auto */ e?:Available){return [arguments.length,e===available]}
export const result=f();`, `[1,true]`},
			{"explicit-value", `const supplied:Available={value:9};
function f(/** @@ auto */ e?:Available){return [arguments.length,e===supplied,e?.value]}
export const result=f(supplied);`, `[1,true,9]`},
			{"explicit-object-without-optional-field", `const supplied:{A:Available;M?:Available}={A:available};
function f(/** @@ auto */ e?:{A:Available;M?:Available}){return [arguments.length,e===supplied,e!==undefined&&!("M" in e)]}
export const result=f(supplied);`, `[1,true,true]`},
			{"explicit-undefined", `function f(/** @@ auto */ e?:Available){return [arguments.length,e===undefined]}
export const result=f(undefined);`, `[1,true]`},
		} {
			t.Run(fmt.Sprintf("exact=%v/%s", exact, test.name), func(t *testing.T) {
				t.Parallel()

				p := newProgram(t, map[string]string{"/src/main.ts": optionalAutoCallPrelude + test.source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, ExactOptionalPropertyTypes: exact, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != test.want {
					t.Fatalf("runtime=%s\nwant=%s\n%s", got, test.want, out["/out/main.js"])
				}
			})
		}
	}
}

func TestNeoscriptOptionalAutoCallPositions(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, test := range []struct{ name, source, expression, want string }{
			{"later-auto", `function f(/** @@ auto */ missing?:Missing,/** @@ auto */ e?:Available){return [arguments.length,missing===undefined,e===available]}`, `f()`, `[2,true,true]`},
			{"trace", `function f(/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,missing===undefined,__neoscriptTrace]}`, `f()`, `[2,true,"trace"]`},
			{"earlier-auto-and-trace", `function f(/** @@ auto */ e:Available,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,e===available,missing===undefined,__neoscriptTrace]}`, `f()`, `[3,true,true,"trace"]`},
			{"constructor-trace", `class C {result:unknown;constructor(/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){this.result=[arguments.length,missing===undefined,__neoscriptTrace]}}`, `new C().result`, `[2,true,"trace"]`},
			{"tuple-trace", `const pair=[1,"x"] as const;
function f(a:number,b:string,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,a,b,missing===undefined,__neoscriptTrace]}`, `f(...pair)`, `[4,1,"x",true,"trace"]`},
			{"tuple-earlier-auto-and-trace", `const pair=[1,"x"] as const;
function f(a:number,b:string,/** @@ auto */ e:Available,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,a,b,e===available,missing===undefined,__neoscriptTrace]}`, `f(...pair)`, `[5,1,"x",true,true,"trace"]`},
			{"fluent-trace", `/** @@ type OptionalBox */
export interface Box {n:number}
/** @@ fluent OptionalBox inspect */
export function inspect(self:Box,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,self.n,missing===undefined,__neoscriptTrace]}
const box:Box={n:2};`, `box.inspect()`, `[3,2,true,"trace"]`},
			{"pipeable-trace", `/** @@ type OptionalBox */
export interface Box {n:number}
/** @@ pipeable OptionalBox inspect */
export function inspect(/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){const count=arguments.length;return (self:Box)=>[count,self.n,missing===undefined,__neoscriptTrace]}
const box:Box={n:2};`, `box.inspect()`, `[2,2,true,"trace"]`},
			{"optimized-pipe-trace", `import {Box,inspect} from "./inspect.js";
/** @@ macro pipe */
declare function pipe<T>(value:Box,stage:(self:Box)=>T):T;
const box:Box={n:2};`, `pipe(box,inspect())`, `[3,2,true,"trace"]`},
			{"getter-trace", `/** @@ type OptionalBox */
export interface Box {n:number}
/** @@ getter OptionalBox inspect */
export function inspect(self:Box,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,self.n,missing===undefined,__neoscriptTrace]}
const box:Box={n:2};`, `box.inspect`, `[3,2,true,"trace"]`},
			{"indexer-trace", `/** @@ type OptionalBox */
export interface Box {n:number}
/** @@ index OptionalBox */
export function inspect(self:Box,key:number,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,self.n,key,missing===undefined,__neoscriptTrace]}
const box:Box={n:2};`, `box[3]`, `[4,2,3,true,"trace"]`},
			{"binary-trace", `/** @@ type OptionalBox */
export interface Box {n:number}
/** @@ operator OptionalBox + */
export function inspect(self:Box,right:number,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,self.n,right,missing===undefined,__neoscriptTrace]}
const box:Box={n:2};`, `box+3`, `[4,2,3,true,"trace"]`},
			{"unrelated-gap", `function f(ordinary?:number,__neoscriptTrace?:string){return [arguments.length,ordinary===undefined,__neoscriptTrace===undefined]}`, `f()`, `[0,true,true]`},
			{"unrelated-gap-before-optional-auto", `function f(ordinary?:number,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,missing===undefined,ordinary===undefined,__neoscriptTrace===undefined]}`, `f()`, `[0,true,true,true]`},
		} {
			t.Run(fmt.Sprintf("%v/%s", module, test.name), func(t *testing.T) {
				t.Parallel()

				source := optionalAutoCallPrelude + test.source + `
function run(__neoscriptTrace?:string){return ` + test.expression + `}
export const result=run("trace");`
				files := map[string]string{"/src/main.ts": source, "/src/inspect.ts": `/** @@ type OptionalBox */
export interface Box {n:number}
interface Missing {missing:number}
/** @@ fluent OptionalBox inspect
 * @@ location "./inspect.js" */
export function inspectFirst(self:Box,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string){return [arguments.length,self.n,missing===undefined,__neoscriptTrace]}
/** @@ pipeable OptionalBox inspect */
export function inspect(/** @@ auto */ missing?:Missing,__neoscriptTrace?:string):(self:Box)=>ReturnType<typeof inspectFirst>{throw new Error("stage not optimized")}`}
				p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != test.want {
					t.Fatalf("runtime=%s\nwant=%s\n%s", got, test.want, out["/out/main.js"])
				}
			})
		}
	}
}

func TestNeoscriptOptionalAutoDoTrace(t *testing.T) {
	t.Parallel()

	source := optionalAutoCallPrelude + `/** @@ type OptionalDoBox */
export interface Box<A> {run:()=>A}
function box<A>(a:A):Box<A>{return {run:()=>a}}
const events:unknown[]=[];
/** @@ fluent OptionalDoBox map */
export function map<A,B>(self:Box<A>,f:(a:A)=>B,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string):Box<B>{
 events.push(["map",arguments.length,missing===undefined,__neoscriptTrace]);return {run:()=>f(self.run())};
}
/** @@ fluent OptionalDoBox flatMap */
export function flatMap<A,B>(self:Box<A>,f:(a:A)=>Box<B>,/** @@ auto */ e:Available,/** @@ auto */ missing?:Missing,__neoscriptTrace?:string):Box<B>{
 events.push(["flatMap",arguments.length,e===available,missing===undefined,__neoscriptTrace]);return {run:()=>f(self.run()).run()};
}
function run(__neoscriptTrace?:string){
 const effect=Do($=>{const a=$(box(1));const b=$(box(a+1));return a+b});
 return [effect.run(),events];
}
export const result=run("trace");`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	want := `[3,[["flatMap",5,true,true,"trace"],["map",4,true,"trace"]]]`
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != want {
		t.Fatalf("runtime=%s\nwant=%s\n%s", got, want, out["/out/main.js"])
	}
}

func TestNeoscriptOptionalAutoDiagnosticBoundaries(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, source string
		code         int32
	}{
		{"explicit-invalid", `function f(/** @@ auto */ e?:Available){};f(1);`, 2345},
		{"array-spread", `function f(a:number,/** @@ auto */ e?:Missing){};const args:number[]=[1];f(...args);`, 2556},
		{"optional-tuple-spread", `function f(a?:number,/** @@ auto */ e?:Missing){};const args:[number?]=[];f(...args);`, 50217},
		{"variadic-tuple-spread", `function f(a:number,b?:Missing,/** @@ auto */ e?:Missing){};const args:[number,...Missing[]]=[1];f(...args);`, 50217},
		{"tagged-template", "function tag(strings:TemplateStringsArray,/** @@ auto */ e?:Missing){};tag`x`;", 50218},
		{"trace-optional-tuple-spread", `function f(a?:number,__neoscriptTrace?:string){};const args:[number?]=[];f(...args);`, 50216},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{"/src/main.ts": optionalAutoCallPrelude + test.source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			ds := diagnostics(t.Context(), p)
			if len(ds) != 1 || ds[0].Code() != test.code {
				t.Fatalf("expected diagnostic %d, got %v", test.code, ds)
			}
		})
	}
}
