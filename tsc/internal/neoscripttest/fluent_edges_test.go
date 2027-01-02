package neoscripttest

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func TestNeoscriptFluentRetainsNamespaceAlias(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/src/lib.ts": fluentLibrary, "/src/main.ts": `import * as operations from "./lib.js";
const b:operations.Box<number>={value:1};
export const result=b.map(n=>n+1);`}
			p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			outputs := emit(t, p)
			if strings.Count(outputs["/out/main.js"], `"./lib.js"`) != 1 {
				t.Fatalf("namespace import not reused: %s", outputs["/out/main.js"])
			}
			if got := execute(t, outputs, module, "m.result.value"); got != "2" {
				t.Fatalf("runtime=%s", got)
			}
		})
	}
}

func TestNeoscriptFluentNamespaceEdges(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/src/lib.ts": fluentLibrary, "/src/main.ts": `"use client";
import * as operations from "./lib.js";
import { Box } from "./lib.js";
export {operations};
export {operations as renamed};
export const object = {operations:1};
export const shorthand = {operations};
export const property = object.operations;
export const result = ({value:2} as Box<number>).map(n=>n+1);
`}
			p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			outputs := emit(t, p)
			js := outputs["/out/main.js"]
			if strings.Index(js, `"use client"`) > strings.Index(js, "neoscript_module") {
				t.Fatalf("directive was displaced:\n%s", js)
			}
			if got := execute(t, outputs, module, "[m.result.value,m.object.operations,m.property,m.shorthand.operations===m.operations,m.renamed===m.operations]"); got != "[3,1,1,true,true]" {
				t.Fatalf("runtime=%s", got)
			}
		})
	}
}

func TestNeoscriptFluentNestedNamespace(t *testing.T) {
	t.Parallel()

	const library = `export namespace Ops {
/** @@ type Box */ export interface Box<A> {value:A}
/** @@ fluent Box map
 * @@ location "./lib.js"
 */
export function transform<A,B>(self:Box<A>, f:(a:A)=>B):Box<B>{return {value:f(self.value)}}
}
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, local := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/local=%v", module, local), func(t *testing.T) {
				t.Parallel()

				code := `import {Ops} from "./lib.js";
export const result=({value:2} as Ops.Box<number>).map(n=>n+1);`
				files := map[string]string{"/src/lib.ts": library, "/src/main.ts": code}
				if local {
					files = map[string]string{"/src/main.ts": library + `export const result=({value:2} as Ops.Box<number>).map(n=>n+1);`}
				}
				p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Declaration: core.TSTrue, Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				outputs := emit(t, p)
				if got := execute(t, outputs, module, "m.result.value"); got != "3" {
					t.Fatalf("runtime=%s", got)
				}
			})
		}
	}
}

func TestNeoscriptFluentScriptConsumerRequiresModule(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/src/lib.ts": fluentLibrary, "/src/main.ts": `const b: import("./lib.js").Box<number>={value:8}; console.log(b.map(n=>n+1).value);`}
			p := newProgram(t, files, []string{"/src/lib.ts", "/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			var writes sync.Map
			result := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name tspath.RootedFilePath, _ string, _ *compiler.WriteFileData) error {
				writes.Store(name.AsString(), true)
				return nil
			}})
			if result == nil || !result.EmitSkipped || len(result.Diagnostics) != 1 || !strings.Contains(result.Diagnostics[0].String(), "add export {}") {
				t.Fatalf("expected explicit module opt-in diagnostic, got %+v", result)
			}
			if _, written := writes.Load("/out/main.js"); written {
				t.Fatal("script with changed global semantics was emitted")
			}
			files["/src/main.ts"] += "\nexport {};"
			moduleProgram := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), moduleProgram))
			if got := execute(t, emit(t, moduleProgram), module, "0"); got != "9\n0" {
				t.Fatalf("explicit module runtime=%s", got)
			}
		})
	}
}
