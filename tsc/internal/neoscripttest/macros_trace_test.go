package neoscripttest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptMacroDispatchAndOrder(t *testing.T) {
	t.Parallel()

	library := `/** @@ macro pipe */
export function flow<A,B,C>(a:A,f:(a:A)=>B,g:(b:B)=>C):C {throw new Error("macro ran")}
/** @@ macro identity */
export function same<A>(a:A):A {throw new Error("macro ran")}
/** @@ macro remove */
export function erase(...args:unknown[]):void {throw new Error("macro ran")}
`
	source := `import {flow as pipeline,same as id,erase as gone} from "./lib.js";
const log:string[]=[];
function value(){log.push("value");return 2}
function stage(name:string,n:number){log.push(name);return (x:number)=>{log.push("run"+name);return x+n}}
function identity(x:number){log.push("ordinary");return x*3}
const piped=pipeline(value(),stage("first",3),stage("second",4));
const kept=id(value());
gone(value(),stage("erased",10));
export const result=[piped,kept,identity(2),log];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()

				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": source}, []string{"/src/main.ts"}, options)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != `[9,2,6,["value","first","second","runfirst","runsecond","value","ordinary"]]` {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
			})
		}
	}
}

func TestNeoscriptMacroExtensionForms(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {value:number}
/** @@ fluent Box pipe
 * @@ macro pipe */
export function pipe<A>(self:Box,f:(self:Box)=>A):A {throw new Error("macro ran")}
/** @@ operator Box >>
 * @@ macro pipe */
export function apply<A>(self:Box,f:(self:Box)=>A):A {throw new Error("macro ran")}
/** @@ getter Box identity
 * @@ macro identity */
export function identity(self:Box):Box {throw new Error("macro ran")}
const log:string[]=[];
function box():Box {log.push("box");return {value:3}}
function stage(){log.push("stage");return (b:Box)=>{log.push("run");return b.value+1}}
export const result=[box().pipe(stage()),box() >> stage(),box().identity.value,log];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[4,4,3,["box","stage","run","box","stage","run","box"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptTraceInjectionAndPropagation(t *testing.T) {
	t.Parallel()

	source := `export function leaf(__neoscriptTrace?:string){return __neoscriptTrace}
function outer(__neoscriptTrace?:string){
 const shadow=(__neoscriptTrace:string)=>leaf();
 return [leaf(),shadow("shadow"),leaf("explicit")];
}
function arrowScope(){const f=(__neoscriptTrace?:string)=>leaf();return f("not propagated")}
export function wrong(___neoscriptTrace?:string){return ___neoscriptTrace}
export const result=[leaf(),outer(),outer("provided"),arrowScope(),wrong()];`
	// Every injected literal uses the original call's one-based end coordinates.
	leafEnd := strings.Index(source, "export const result=[leaf()") + len("export const result=[leaf()")
	prefix := source[:leafEnd]
	line := strings.Count(prefix, "\n") + 1
	column := len(prefix) - strings.LastIndex(prefix, "\n")
	mapped := fmt.Sprintf("mapped/main.ts:%d:%d", line, column)
	outerEnd := strings.Index(source, "export const result=[leaf(),outer()") + len("export const result=[leaf(),outer()")
	prefix = source[:outerEnd]
	outerTrace := fmt.Sprintf("mapped/main.ts:%d:%d", strings.Count(prefix, "\n")+1, len(prefix)-strings.LastIndex(prefix, "\n"))
	arrowEnd := strings.Index(source, "=>leaf();return f") + len("=>leaf()")
	prefix = source[:arrowEnd]
	arrowTrace := fmt.Sprintf("mapped/main.ts:%d:%d", strings.Count(prefix, "\n")+1, len(prefix)-strings.LastIndex(prefix, "\n"))
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/main.ts": source, "/src/maps.json": `{"traceMap":{"^/src/":"mapped/"}}`}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, NeoscriptConfig: "./maps.json", ConfigFilePath: "/src/tsconfig.json"})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		want := fmt.Sprintf(`[%q,[%q,%q,"explicit"],["provided","provided","explicit"],%q,null]`, mapped, outerTrace, outerTrace, arrowTrace)
		if got := execute(t, out, module, "m.result"); got != want {
			t.Fatalf("runtime=%s\nwant=%s\n%s", got, want, out["/out/main.js"])
		}
	}
}

func TestNeoscriptTraceAutoLazyAndExtensions(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {value:number}
/** @@ type neoscript/LazyArgument */
export interface Lazy<A>{():A}
/** @@ fluent Box inspect */
export function inspect(self:Box, f:Lazy<number>, e:{kind:"evidence"},__neoscriptTrace?:string){return [self.value,f(),e.kind,__neoscriptTrace]}
function evidence(/** @@ auto */ e:{kind:"evidence"}){return e}
/** @@ getter Box trace */
export function getTrace(self:Box,__neoscriptTrace?:string){return __neoscriptTrace}
/** @@ operator Box + */
export function plus(self:Box,n:number,__neoscriptTrace?:string){return [self.value+n,__neoscriptTrace]}
function use(__neoscriptTrace?:string){const b:Box={value:2};return [b.inspect(3,evidence()),b.trace,b+4]}
export const result=use("trace");`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[2,3,"evidence","trace"],"trace",[6,"trace"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptMacroIdentityExtensionReceivers(t *testing.T) {
	t.Parallel()

	lib := `/** @@ type Box
 * @@ companion BoxOps */
export interface Box {value:number}
/** @@ fluent Box id
 * @@ macro identity */
export function id(self:Box):Box {throw new Error("macro ran")}
/** @@ fluent Box tag
 * @@ macro identity */
export function tag(self:Box, label:string):string {return label+":"+self.value}
/** @@ fluent Box __call
 * @@ macro identity */
export function callBox(self:Box):Box;
/** @@ fluent Box __call
 * @@ macro identity */
export function callBox(self:Box, n:number):number;
export function callBox(self:Box, n?:number):Box|number {
	if (n === undefined) throw new Error("macro ran");
	return self.value + n;
}
/** @@ type StaticBox */
export interface StaticBox {value:number}
/** @@ static StaticBox id
 * @@ static BoxOps id
 * @@ macro identity */
export function staticId<A>(value:A):A {throw new Error("macro ran")}
export const log:string[]=[];
export function box():Box {log.push("box");return {value:2}}
export function getBox():StaticBox {log.push("getBox");return {value:10}}
`
	source := `import {box, getBox, log, type Box} from "./lib.js";
const b = box();
const r0 = b.id().value;
const r1 = box().tag("x");
const c0 = b().value;
const c1 = b(3);
const s0 = getBox().id(7);
const s1 = getBox().id!(7);
const s2 = (getBox().id<number>)(7);
const s3 = Box.id(7);
export const result = [r0, r1, c0, c1, s0, s1, s2, s3, log];
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprintf("%v", module), func(t *testing.T) {
			t.Parallel()

			options := &core.CompilerOptions{
				Target:          core.ScriptTargetES2020,
				Module:          module,
				Strict:          core.TSTrue,
				OutDir:          "/out",
				Types:           []string{},
				NeoscriptConfig: "./maps.json",
				ConfigFilePath:  "/src/tsconfig.json",
			}
			p := newProgram(t, map[string]string{
				"/src/lib.ts":    lib,
				"/src/main.ts":   source,
				"/src/maps.json": `{"importMap":{"^/src/lib\\.ts$":"./lib.js"}}`,
			}, []string{"/src/main.ts"}, options)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			want := `[2,"x:2",2,5,7,7,7,7,["box","box","getBox","getBox","getBox"]]`
			if got := execute(t, out, module, "m.result"); got != want {
				t.Fatalf("runtime=%s\nwant=%s\n%s", got, want, out["/out/main.js"])
			}
			if strings.Contains(out["/out/main.js"], "Box.id") {
				t.Fatalf("expected synthetic companion static identity call to emit only value:\n%s", out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptMacroOverloadIsolationAndTypedVariable(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Box */
export interface Box {value:number}
const log:string[]=[];
/** @@ macro identity */
export function same(x:number):number;
export function same(x:string, suffix:string):string;
export function same(x:number|string, suffix?:string):number|string {
	if (typeof x === "number") throw new Error("macro ran");
	log.push("same");
	return x + suffix;
}
/** @@ macro remove */
export function erase(x:number):void;
export function erase(x:string):string;
export function erase(x:number|string):string|void {
	if (typeof x === "number") throw new Error("macro ran");
	log.push("erase");
	return x + "!";
}
/** @@ fluent Box overId
 * @@ macro identity */
export function overId(self:Box):Box;
/** @@ fluent Box overId */
export function overId(self:Box, label:string):string;
export function overId(self:Box, label?:string):Box|string {
	if (label === undefined) throw new Error("macro ran");
	log.push("overId");
	return label + ":" + self.value;
}
/** @@ fluent Box overRemove
 * @@ macro remove */
export function overRemove(self:Box):void;
/** @@ fluent Box overRemove */
export function overRemove(self:Box, label:string):string;
export function overRemove(self:Box, label?:string):string|void {
	if (label === undefined) throw new Error("macro ran");
	log.push("overRemove");
	return label + ":" + self.value;
}
type IdType = (self: Box) => Box;
/** @@ fluent Box varId
 * @@ macro identity */
export const varId: IdType = () => { throw new Error("macro ran") };
const b:Box = {value:4};
const erasedOrdinary = erase(1);
const erasedExtension = b.overRemove();
export const result = [
	same(5),
	same("a", "b"),
	erasedOrdinary === undefined,
	erase("hi"),
	b.overId().value,
	b.overId("k"),
	erasedExtension === undefined,
	b.overRemove("r"),
	b.varId().value,
	log,
];
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprintf("%v", module), func(t *testing.T) {
			t.Parallel()

			options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, options)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			want := `[5,"ab",true,"hi!",4,"k:4",true,"r:4",4,["same","erase","overId","overRemove"]]`
			if got := execute(t, out, module, "m.result"); got != want {
				t.Fatalf("runtime=%s\nwant=%s\n%s", got, want, out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptMacroDiscardsAutoParameters(t *testing.T) {
	t.Parallel()

	evidence := `export interface Ev {readonly tag:"ev"}
/** @@ implicit */
export const ev: Ev = {tag:"ev"};
`
	lib := `import type {Ev} from "./evidence.js";
/** @@ type Box */
export interface Box {value:number}
/** @@ macro remove */
export function erase(x:number, /** @@ auto */ e:Ev):void {throw new Error("macro ran")}
/** @@ getter Box id
 * @@ macro identity */
export function getId(self:Box, /** @@ auto */ e:Ev):Box {throw new Error("macro ran")}
`
	for _, kind := range []struct {
		name   string
		module core.ModuleKind
		main   string
	}{
		{
			name:   "module-cjs",
			module: core.ModuleKindCommonJS,
			main: `import {type Box, erase} from "./lib.js";
const b:Box = {value:7};
erase(1);
export const result = b.id.value;
`,
		},
		{
			name:   "module-esm",
			module: core.ModuleKindESNext,
			main: `import {type Box, erase} from "./lib.js";
const b:Box = {value:7};
erase(1);
export const result = b.id.value;
`,
		},
		{
			name:   "script",
			module: core.ModuleKindCommonJS,
			main: `const b: import("./lib.js").Box = {value:7};
eraseGlobal(1);
const result = b.id.value;
`,
		},
	} {
		t.Run(kind.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{
				"/src/evidence.ts": evidence,
				"/src/lib.ts":      lib,
				"/src/main.ts":     kind.main,
			}
			roots := []string{"/src/evidence.ts", "/src/lib.ts", "/src/main.ts"}
			if kind.name == "script" {
				files["/src/globals.d.ts"] = `/** @@ macro remove */
declare function eraseGlobal(x:number, /** @@ auto */ e: import("./evidence.js").Ev):void;
`
				roots = append(roots, "/src/globals.d.ts")
			}
			options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: kind.module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
			p := newProgram(t, files, roots, options)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if strings.Contains(out["/out/main.js"], "evidence") {
				t.Fatalf("expected unused @@ auto evidence import to be omitted:\n%s", out["/out/main.js"])
			}
			if kind.name != "script" {
				if got := execute(t, out, kind.module, "m.result"); got != "7" {
					t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
				}
			}
		})
	}
}
