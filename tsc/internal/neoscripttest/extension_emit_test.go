package neoscripttest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

const extensionLibrary = `/** @@ type test/Cell
 * @@ companion test/CellOps
 */
export interface Cell<A> { readonly value: A }
/** @@ getter test/Cell contents
 * @@ location "./lib.js"
 */
export function contents<A>(self: Cell<A>): A { return self.value }
/** @@ static test/CellOps make
 * @@ static test/CellOps __call
 * @@ location "./lib.js"
 */
export function make<A>(value: A): Cell<A> { return {value} }
/** @@ static test/Cell zero
 * @@ location "./lib.js"
 */
export const zero = 0;
/** @@ fluent test/Cell __call
 * @@ location "./lib.js"
 */
export function invoke<A>(self: Cell<A>, f: (value:A)=>A): A { return f(self.value) }
/** @@ operator test/Cell +
 * @@ location "./lib.js"
 */
export function add(left: Cell<number>, right: Cell<number>): Cell<number> { return {value:left.value+right.value} }
/** @@ index test/Cell
 * @@ location "./lib.js"
 */
export function index<A>(self: Cell<A>, key: number): A { return self.value }
`

func TestNeoscriptQualifiedCompanionEmit(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "declarationOnly"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()

				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Declaration: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				if mode == "declarationOnly" {
					options.EmitDeclarationOnly = core.TSTrue
				}
				main := `import * as P from "./barrel.js";
import type * as T from "./barrel.js";
import "./side.js";
const make = P.Box.make;
export const boxed = T.Box({ initial: "a", combine: (left, right) => left + right });
export const result = [
 P.Box<number>({ initial: 2, combine: (left, right) => left + right }).value,
 P.Nested.Box.empty.value,
 boxed.value,
 make({ initial: 3, combine: (left, right) => left + right }).value,
 P.Box.make({ initial: 4, combine: (left, right) => left + right }).value,
 P.runtime,
 (globalThis as any).qualifiedEffects,
];
`
				p := newProgram(t, map[string]string{
					"/src/lib.ts":    qualifiedCompanionLibrary + "\nexport const runtime = 5;",
					"/src/barrel.ts": `export * from "./lib.js"; export * as Nested from "./lib.js";`,
					"/src/side.ts":   `(globalThis as any).qualifiedEffects = ((globalThis as any).qualifiedEffects || 0) + 1; export {};`,
					"/src/main.ts":   main,
				}, []string{"/src/main.ts"}, options)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				if mode != "declarationOnly" {
					js := out["/out/main.js"]
					if strings.Contains(js, ".Box") || strings.Contains(js, ".Nested") || !strings.Contains(js, "make") || !strings.Contains(js, "empty") || !strings.Contains(js, "./side.js") {
						t.Fatalf("lost operation references or retained erased receiver:\n%s", js)
					}
					if got := execute(t, out, module, "m.result"); got != `[4,0,"aa",6,8,5,1]` {
						t.Fatalf("runtime=%s\n%s", got, js)
					}
				}
				consumer := newProgram(t, map[string]string{
					"/src/lib.d.ts":    out["/out/lib.d.ts"],
					"/src/barrel.d.ts": out["/out/barrel.d.ts"],
					"/src/side.d.ts":   out["/out/side.d.ts"],
					"/src/main.ts":     main,
				}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
				consumerOut := emit(t, consumer)
				requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
				if mode != "declarationOnly" {
					for _, name := range []string{"lib", "barrel", "side"} {
						consumerOut["/out/"+name+".js"] = out["/out/"+name+".js"]
					}
					if got := execute(t, consumerOut, module, "m.result"); got != `[4,0,"aa",6,8,5,1]` {
						t.Fatalf("declaration consumer runtime=%s", got)
					}
				}
			})
		}
	}
}

func TestNeoscriptQualifiedCompanionEmitRetainsRuntimeTypeOnlyErrors(t *testing.T) {
	t.Parallel()

	const main = `import type * as P from "./lib.js";
export const boxed = P.Box<number>({ initial: 1, combine: (left, right) => left + right });
export const runtime = P.runtime;
`
	p := newProgram(t, map[string]string{
		"/src/lib.ts":  qualifiedCompanionLibrary + "\nexport const runtime = 5;",
		"/src/main.ts": main,
	}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, Declaration: core.TSTrue, OutDir: "/out", Types: []string{}})
	for _, afterEmit := range []bool{false, true} {
		if afterEmit {
			emit(t, p)
		}
		ds := diagnostics(t.Context(), p)
		if len(ds) != 1 || ds[0].Code() != 1361 || ds[0].Pos() != strings.Index(main, "P.runtime") {
			t.Fatalf("afterEmit=%v: runtime type-only diagnostics changed: %v", afterEmit, ds)
		}
	}
}

func TestNeoscriptExtensionEmitAndDeclarationRoundTrip(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "declarationOnly"} {
			for _, remove := range []bool{false, true} {
				t.Run(fmt.Sprintf("%v/%s/remove=%v", module, mode, remove), func(t *testing.T) {
					t.Parallel()

					options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Declaration: core.TSTrue, OutDir: "/out", Types: []string{}, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse)}
					if mode == "noCheck" {
						options.NoCheck = core.TSTrue
					}
					if mode == "declarationOnly" {
						options.EmitDeclarationOnly = core.TSTrue
					}
					main := `import {Cell} from "./lib.js";
let count=0;
function receiver(): Cell<number> { count++; return {value:4} }
const a = Cell.make(2);
const b = Cell(3);
export const result = [a.contents, b.contents, receiver().zero, receiver()(n=>n+1), (a+b).contents, receiver()[0]];
export const calls=count;
`
					p := newProgram(t, map[string]string{"/src/lib.ts": extensionLibrary, "/src/main.ts": main}, []string{"/src/main.ts"}, options)
					if mode == "checked" {
						requireNoDiagnostics(t, diagnostics(t.Context(), p))
					}
					out := emit(t, p)
					if mode != "declarationOnly" {
						if got := execute(t, out, module, "[m.result,m.calls]"); got != "[[2,3,0,5,5,4],3]" {
							t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
						}
					}
					declaration := out["/out/lib.d.ts"]
					for _, tag := range []string{"companion test/CellOps", "getter test/Cell contents", "static test/Cell zero", "fluent test/Cell __call", "operator test/Cell +", "index test/Cell"} {
						if !strings.Contains(declaration, "@@ "+tag) {
							t.Fatalf("missing %s in %s", tag, declaration)
						}
					}
					consumer := newProgram(t, map[string]string{"/src/lib.d.ts": declaration, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
					requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
					consumerOut := emit(t, consumer)
					if mode != "declarationOnly" {
						consumerOut["/out/lib.js"] = out["/out/lib.js"]
						if got := execute(t, consumerOut, module, "[m.result,m.calls]"); got != "[[2,3,0,5,5,4],3]" {
							t.Fatalf("consumer runtime=%s", got)
						}
					}
					if again := emit(t, p)["/out/lib.d.ts"]; again != declaration {
						t.Fatal("repeated declaration emit changed metadata")
					}
				})
			}
		}
	}
}

func TestNeoscriptPipeableEvaluationOrder(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			source := `/** @@ type Box */
export interface Box { value:number }
const events:string[]=[];
/** @@ pipeable Box plus */
export function plus(n:number) { events.push("outer"); return (self:Box):number => { events.push("inner"); return self.value+n } }
/** @@ pipeable-operator Box + */
export function add(right:Box) { events.push("op-outer"); return (left:Box):number => { events.push("op-inner"); return left.value+right.value } }
/** @@ pipeable-index Box */
export function at(key:number) { events.push("index-outer"); return (self:Box):number => { events.push("index-inner"); return self.value+key } }
function self():Box { events.push("self"); return {value:2} }
function extra():number { events.push("extra"); return 3 }
export const result=[self().plus(extra()), self()+self(), self()[extra()]];
export const order=events;
`
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			expected := `[[5,4,5],["self","extra","outer","inner","self","self","op-outer","op-inner","self","extra","index-outer","index-inner"]]`
			if got := execute(t, out, module, "[m.result,m.order]"); got != expected {
				t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptPipeableCaptureExecutionScope(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, target := range []core.ScriptTarget{core.ScriptTargetES2020, core.ScriptTargetES2022} {
			t.Run(fmt.Sprintf("%v/%v", module, target), func(t *testing.T) {
				t.Parallel()

				source := `/** @@ type Box */
export interface Box {value:number}
/** @@ pipeable Box plus */
export function plus(n:number) { return (self:Box):number => self.value+n }
let serial=0,entered=false;
function self():Box { return {value:++serial} }
function argument():number { if (!entered) { entered=true; new C() } return 10 }
class C { result=self().plus(argument()) }
export const field=new C().result;
const box:Box={value:1};
const outer=2;
function defaults(value=box.plus(outer)) { const outer=99; return value }
export const parameters=[defaults.length,defaults(),defaults(8)];
function directEval() { let injected=1; const value=box.plus(eval("injected=7; 1")); return [value,injected] }
export const evaluated=directEval();
`
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: target, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, module, "[m.field,m.parameters,m.evaluated]"); got != "[11,[0,3,8],[2,7]]" {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
			})
		}
	}
}

func TestNeoscriptPipeableDoesNotAddIteration(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {value:number}
/** @@ pipeable Box plus */
export function plus(n:number) { return (self:Box):number => self.value+n }
const box:Box={value:1};
const original=Array.prototype[Symbol.iterator];
let iterations=0;
Array.prototype[Symbol.iterator]=function() { iterations++; return original.call(this) };
export const first=box.plus(1);
export const firstIterations=iterations;
export const second=box.plus(...[2] as const);
export const secondIterations=iterations;
Array.prototype[Symbol.iterator]=original;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "[m.first,m.firstIterations,m.second,m.secondIterations]"); got != "[2,0,3,1]" {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptPipeableExternalCallBinding(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			library := `/** @@ type Box */
export interface Box {value:number}
/** @@ pipeable Box plus
 * @@ location "./lib.js"
 */
export function plus(this:unknown,n:number) { return (self:Box):number => self.value+n+(this===undefined?0:10) }
export const local=({value:1} as Box).plus(2);
`
			p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": `import {Box,local} from "./lib.js"; export const result=[local,({value:1} as Box).plus(2)];`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if got := execute(t, out, module, "m.result"); got != "[3,13]" {
				t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptGetterFinalTrace(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {value:number}
/** @@ getter Box traced */
export function traced(self:Box,__neoscriptTrace:string):string { return __neoscriptTrace }
export const result=({value:1} as Box).traced;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source, "/src/maps.json": `{"traceMap":{"^/src/main\\.ts$":"mapped/main.ts"}}`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, ConfigFilePath: "/src/tsconfig.json", NeoscriptConfig: "./maps.json"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `"mapped/main.ts:5:46"` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptOverloadedLogicalOperandsAreEvaluated(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {value:number}
const events:string[]=[];
/** @@ operator Box ||
 * @@ operator Box ??
 */
export function combine(left:Box,right:Box):number { return left.value+right.value }
function value(n:number):Box { events.push("value"+n); return {value:n} }
export const result=[value(1)||value(2),value(3)??value(4)];
export const order=events;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "[m.result,m.order]"); got != `[[3,7],["value1","value2","value3","value4"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptStaticCallableEvaluatesReceiver(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Callable */
export interface Callable {readonly tag:"callable"}
/** @@ static Callable __call */
export function invoke(n:number):number { events.push("invoke"+n); return n+1 }
const events:string[]=[];
function receiver():Callable { events.push("receiver"); return {tag:"callable"} }
function argument():number { events.push("argument"); return 2 }
export const result=receiver()(argument());
export const order=events;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "[m.result,m.order]"); got != `[3,["receiver","argument","invoke2"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptPipeableCallable(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {value:number}
/** @@ pipeable Box __call */
export function add(n:number) { return (self:Box):number => self.value+n }
export const result=({value:2} as Box)(3);
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "5" {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptPipeableConditionalAndYieldBoundaries(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {value:number}
const events:string[]=[];
/** @@ pipeable Box plus */
export function plus(n:number) { events.push("outer"); return (self:Box):number => self.value+n }
function self(n:number):Box { events.push("self"+n); return {value:n} }
function* run(): Generator<number,number,number> { return self(2).plus(yield 4) }
const iterator=run();
export const first=iterator.next().value;
export const suspended=events.slice();
export const last=iterator.next(3).value;
export const skipped=false ? self(9).plus(1):0;
export const order=events;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2015, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "[m.first,m.suspended,m.last,m.skipped,m.order]"); got != `[4,["self2"],5,0,["self2","outer"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptStaticValueLiveLocalAndReceiver(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {value:number}
/** @@ static Box current */
export let current=1;
/** @@ static Box f */
export function operation(n:number):number { return n+current }
let count=0;
function receiver():Box { count++; return {value:0} }
export const first=receiver().current;
current=4;
function run(current:number, operation:number) { return [receiver().current, receiver().f(2)] }
export const result=run(99,99);
export const calls=count;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "[m.first,m.result,m.calls]"); got != "[1,[4,6],3]" {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}
