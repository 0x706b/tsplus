package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

const extensionLibrary = `/** @tsplus type test/Cell
 * @tsplus companion test/CellOps
 */
export interface Cell<A> { readonly value: A }
/** @tsplus getter test/Cell contents
 * @tsplus location "./lib.js"
 */
export function contents<A>(self: Cell<A>): A { return self.value }
/** @tsplus static test/CellOps make
 * @tsplus static test/CellOps __call
 * @tsplus location "./lib.js"
 */
export function make<A>(value: A): Cell<A> { return {value} }
/** @tsplus static test/Cell zero
 * @tsplus location "./lib.js"
 */
export const zero = 0;
/** @tsplus fluent test/Cell __call
 * @tsplus location "./lib.js"
 */
export function invoke<A>(self: Cell<A>, f: (value:A)=>A): A { return f(self.value) }
/** @tsplus operator test/Cell +
 * @tsplus location "./lib.js"
 */
export function add(left: Cell<number>, right: Cell<number>): Cell<number> { return {value:left.value+right.value} }
/** @tsplus index test/Cell
 * @tsplus location "./lib.js"
 */
export function index<A>(self: Cell<A>, key: number): A { return self.value }
`

func TestTsPlusExtensionEmitAndDeclarationRoundTrip(t *testing.T) {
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
						if !strings.Contains(declaration, "@tsplus "+tag) {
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

func TestTsPlusPipeableEvaluationOrder(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			source := `/** @tsplus type Box */
export interface Box { value:number }
const events:string[]=[];
/** @tsplus pipeable Box plus */
export function plus(n:number) { events.push("outer"); return (self:Box):number => { events.push("inner"); return self.value+n } }
/** @tsplus pipeable-operator Box + */
export function add(right:Box) { events.push("op-outer"); return (left:Box):number => { events.push("op-inner"); return left.value+right.value } }
/** @tsplus pipeable-index Box */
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

func TestTsPlusPipeableCaptureExecutionScope(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, target := range []core.ScriptTarget{core.ScriptTargetES2020, core.ScriptTargetES2022} {
			t.Run(fmt.Sprintf("%v/%v", module, target), func(t *testing.T) {
				t.Parallel()

				source := `/** @tsplus type Box */
export interface Box {value:number}
/** @tsplus pipeable Box plus */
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

func TestTsPlusPipeableDoesNotAddIteration(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */
export interface Box {value:number}
/** @tsplus pipeable Box plus */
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

func TestTsPlusPipeableExternalCallBinding(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			library := `/** @tsplus type Box */
export interface Box {value:number}
/** @tsplus pipeable Box plus
 * @tsplus location "./lib.js"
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

func TestTsPlusGetterFinalTrace(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */
export interface Box {value:number}
/** @tsplus getter Box traced */
export function traced(self:Box,__tsplusTrace:string):string { return __tsplusTrace }
export const result=({value:1} as Box).traced;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source, "/src/maps.json": `{"traceMap":{"^/src/main\\.ts$":"mapped/main.ts"}}`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, ConfigFilePath: "/src/tsconfig.json", TsPlusConfig: "./maps.json"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `"mapped/main.ts:5:46"` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusOverloadedLogicalOperandsAreEvaluated(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */
export interface Box {value:number}
const events:string[]=[];
/** @tsplus operator Box ||
 * @tsplus operator Box ??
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

func TestTsPlusStaticCallableEvaluatesReceiver(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Callable */
export interface Callable {readonly tag:"callable"}
/** @tsplus static Callable __call */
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

func TestTsPlusPipeableCallable(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */
export interface Box {value:number}
/** @tsplus pipeable Box __call */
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

func TestTsPlusPipeableConditionalAndYieldBoundaries(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */
export interface Box {value:number}
const events:string[]=[];
/** @tsplus pipeable Box plus */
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

func TestTsPlusStaticValueLiveLocalAndReceiver(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Box */
export interface Box {value:number}
/** @tsplus static Box current */
export let current=1;
/** @tsplus static Box f */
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
