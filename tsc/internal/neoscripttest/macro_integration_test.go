package neoscripttest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func TestNeoscriptPipeDataFirstOptimization(t *testing.T) {
	t.Parallel()

	source := `export const log:string[]=[];
/** @@ fluent Number add */
export function add(self:number,n:number,__neoscriptTrace?:string){log.push("run:"+n+":"+__neoscriptTrace);return self+n}
const addP=Pipeable(add);
/** @@ macro pipe */
declare function pipe(a:number,...stages:((n:number)=>number)[]):number;
function value(name:string,n:number){log.push(name);return n}
function stage(){log.push("stage");return (n:number)=>{log.push("last");return n*2}}
function run(__neoscriptTrace?:string){
 const first=pipe(value("self",1),addP(value("extra",2)),stage());
 const second=addP(value("extra2",3))(value("self2",4));
 return [first,second];
}
export const result=run("trace");`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "[m.result,m.log]"); got != `[[6,7],["self","extra","stage","run:2:trace","last","extra2","self2","run:3:trace"]]` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
		// The capture list includes the original callee read but not its invocation.
		if strings.Contains(out["/out/main.js"], "addP(value(") {
			t.Fatalf("stage wrapper call not optimized\n%s", out["/out/main.js"])
		}
	}
}

func TestNeoscriptLazyPipeImports(t *testing.T) {
	t.Parallel()
	library := `/** @@ type neoscript/LazyArgument */
export interface Lazy<A>{():A}
/**
 * @@ fluent Number add
 * @@ location "./lib.js"
 */
export function add(self:number,n:Lazy<number>){return self+n()}
export const addP=Pipeable(add);`
	for _, wrapped := range []bool{false, true} {
		t.Run(fmt.Sprintf("wrapped=%t", wrapped), func(t *testing.T) {
			t.Parallel()
			main := `import {addP, type Lazy} from "./lib.js";
type Stage=(n:number)=>number;
/** @@ macro pipe */
`
			if wrapped {
				main += `declare function pipe(a:number,stage:Lazy<Stage>):Stage;
export const result=pipe(1,addP(2))(3);`
			} else {
				main += `declare function pipe(a:number,stage:Stage):number;
export const result=pipe(3,addP(2));`
			}
			p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			prepared, err := c.PrepareNeoscriptEmit(t.Context(), file, neoscript.EmitJavaScript)
			release()
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for entry := range prepared.Nodes() {
				n := entry.Node
				if ast.IsCallExpression(n) && ast.IsIdentifier(n.Expression()) && n.Expression().Text() == "addP" {
					found = true
					if (entry.Plan.DataFirst != nil) == wrapped {
						t.Errorf("unexpected DataFirst: %+v", entry.Plan.DataFirst)
					}
				}
			}
			if !found {
				t.Fatal("missing prepared stage")
			}
			out := emit(t, p)
			if js := out["/out/main.js"]; strings.Contains(js, "import * as neoscript_module_") == wrapped {
				t.Errorf("unexpected backing import:\n%s", js)
			}
			if got := execute(t, out, core.ModuleKindESNext, "m.result"); got != "5" {
				t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptUnappliedPipeableNeedsNoBackingImport(t *testing.T) {
	t.Parallel()

	library := `/** @@ fluent Number add */
export function add(self:number,n:number){return self+n}
export const addP=Pipeable(add);`
	main := `import {addP} from "./lib.js";export const stage=addP(2);export const result=stage(3);`
	p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindESNext, "m.result"); got != "5" {
		t.Fatal(got)
	}
}

func TestNeoscriptDoTraces(t *testing.T) {
	t.Parallel()

	library := strings.ReplaceAll(doLibrary, "f:(a:A)=>B):Box<B>", "f:(a:A)=>B,__neoscriptTrace?:string):Box<B>")
	library = strings.ReplaceAll(library, "f:(a:A)=>Box<B>):Box<B>", "f:(a:A)=>Box<B>,__neoscriptTrace?:string):Box<B>")
	library = strings.ReplaceAll(library, "return {run:()=>f(self.run())}", "events.push(__neoscriptTrace!);return {run:()=>f(self.run())}")
	library = strings.ReplaceAll(library, "return {run:()=>f(self.run()).run()}", "events.push(__neoscriptTrace!);return {run:()=>f(self.run()).run()}")
	library += "\nexport const events:string[]=[];"
	main := `import {box,events} from "./lib.js";
function program(__neoscriptTrace?:string){return Do($=>{const a=$(box(1));const b=$(box(a+2));return b})}
export const result=[program("outer").run(),events];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/lib.ts": library, "/src/main.ts": main}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "m.result"); got != `[3,["outer","outer"]]` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}

func TestNeoscriptPipeableDefaultsReferenceSelf(t *testing.T) {
	t.Parallel()

	source := `export const events:string[]=[];
function f(self:{value:number},{n}={n:(events.push("default"),self.value)}){events.push("call");return self.value+n}
const p=Pipeable(f);
const stage=p();
const before=events.slice();
export const result=[before,stage({value:3}),p({n:5})({value:2}),events];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != `[[],6,7,["default","call","call"]]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestNeoscriptMacroInvalidEmit(t *testing.T) {
	t.Parallel()

	for _, source := range []string{`const invalid=Pipeable((self:number,...args:number[])=>self);export const result=1;`, `export const result=Do($=>{const n=$(1);return n});`} {
		for _, noEmit := range []bool{false, true} {
			t.Run(fmt.Sprintf("noEmit=%v/%s", noEmit, source[:10]), func(t *testing.T) {
				t.Parallel()

				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}, NoEmitOnError: core.IfElse(noEmit, core.TSTrue, core.TSFalse)})
				if len(diagnostics(t.Context(), p)) == 0 {
					t.Fatal("missing diagnostic")
				}
				if noEmit {
					result := p.Emit(t.Context(), compiler.EmitOptions{})
					if result == nil || !result.EmitSkipped {
						t.Fatal("noEmitOnError produced files")
					}
				} else {
					out := emit(t, p)
					if !strings.Contains(out["/out/main.js"], "Cannot derive neoscript evidence") {
						t.Fatal(out["/out/main.js"])
					}
				}
			})
		}
	}
}
