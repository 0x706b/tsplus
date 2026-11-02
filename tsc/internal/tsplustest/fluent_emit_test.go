package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/sourcemap"
)

const fluentLibrary = `/** A boxed value.
 * @tsplus type test/Box
 */
export interface Box<A> { readonly value: A }
/** Map a box.
 * @tsplus fluent test/Box map
 * @tsplus location "./lib.js"
 */
export function transform<A, B>(self: Box<A>, f: (a: A) => B): Box<B> {
 return {value: f(self.value)};
}
export { transform as publicMap };
`

func requireFluentSourceMap(t *testing.T, javascript, sourceMap string) {
	t.Helper()
	var raw struct {
		Sources  []string `json:"sources"`
		Mappings string   `json:"mappings"`
	}
	if err := json.Unmarshal([]byte(sourceMap), &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Sources) != 1 || !strings.HasSuffix(raw.Sources[0], "main.ts") {
		t.Fatalf("unexpected sources: %v", raw.Sources)
	}
	lines := strings.Split(javascript, "\n")
	decoder := sourcemap.DecodeMappings(raw.Mappings)
	found := false
	for mapping := range decoder.Values() {
		if mapping.IsSourceMapping() && mapping.SourceLine == 3 && mapping.GeneratedLine < len(lines) && strings.Contains(lines[mapping.GeneratedLine], "transform(") {
			found = true
		}
	}
	if err := decoder.Error(); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("lowered call has no mapping to its source line:\n%s\n%s", javascript, sourceMap)
	}
}

func TestTsPlusFluentRoundTrip(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "declarationOnly"} {
			for _, remove := range []bool{false, true} {
				t.Run(fmt.Sprintf("%v/%s/remove=%v", module, mode, remove), func(t *testing.T) {
					t.Parallel()
					options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Declaration: core.TSTrue, OutDir: "/out", Types: []string{}, SourceMap: core.TSTrue, DeclarationMap: core.TSTrue, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse)}
					if mode == "noCheck" {
						options.NoCheck = core.TSTrue
					}
					if mode == "declarationOnly" {
						options.EmitDeclarationOnly = core.TSTrue
					}
					files := map[string]string{"/src/lib.ts": fluentLibrary, "/src/main.ts": `import { Box } from "./lib.js";
let calls = 0;
function receiver(): Box<number> { calls++; return {value:2} }
export const result = receiver().map(n => { calls++; return n+1 });
export const count = calls;
`}
					program := newProgram(t, files, []string{"/src/lib.ts", "/src/main.ts"}, options)
					if mode == "checked" {
						requireNoDiagnostics(t, diagnostics(t.Context(), program))
					}
					outputs := emit(t, program)
					if mode != "declarationOnly" {
						if got := execute(t, outputs, module, "[m.result.value,m.count]"); got != "[3,2]" {
							t.Fatalf("runtime=%s", got)
						}
						requireFluentSourceMap(t, outputs["/out/main.js"], outputs["/out/main.js.map"])
					}
					declaration := outputs["/out/lib.d.ts"]
					for _, tag := range []string{"@tsplus type test/Box", "@tsplus fluent test/Box map", `@tsplus location "./lib.js"`} {
						if !strings.Contains(declaration, tag) {
							t.Fatalf("missing %s in %s", tag, declaration)
						}
					}
					if remove && strings.Contains(declaration, "Map a box") {
						t.Fatal("ordinary documentation survived removeComments")
					}
					consumerFiles := map[string]string{"/src/lib.d.ts": declaration, "/src/main.ts": `import { Box } from "./lib.js";
const b: Box<number> = {value:4};
export const result = b.map(n => n.toFixed());
const s: string = result.value;
// @ts-expect-error the generic result must not be any
const n: number = result.value;
`}
					consumer := newProgram(t, consumerFiles, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
					requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
					consumerOutput := emit(t, consumer)
					if mode != "declarationOnly" {
						consumerOutput["/out/lib.js"] = outputs["/out/lib.js"]
						if got := execute(t, consumerOutput, module, "m.result.value"); got != `"4"` {
							t.Fatalf("consumer runtime=%s", got)
						}
					}
					// Repeated emit must neither duplicate tags nor mutate parsed comments.
					again := emit(t, program)
					if declaration != again["/out/lib.d.ts"] {
						t.Fatal("declaration changed on repeated emit")
					}
				})
			}
		}
	}
}

func TestTsPlusFluentLocalHygiene(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/src/main.ts": fluentLibrary + `
export const early = ({value:1} as Box<number>).map(n=>n+1);
function run(transform: number, tsplus_transform_1 = 99) { return ({value:2} as Box<number>).map(n=>n+transform) }
export const result = run(3);
export const aliased = publicUse();
function publicUse() { return transform({value:5},n=>n+1) }
`}
			p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			if got := execute(t, emit(t, p), module, "[m.early.value,m.result.value,m.aliased.value,m.publicMap({value:6},n=>n+1).value]"); got != "[2,5,6,7]" {
				t.Fatalf("runtime=%s", got)
			}
		})
	}
}

func TestTsPlusFluentNamespaceReuse(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/src/lib.ts": fluentLibrary, "/src/main.ts": `import * as operations from "./lib.js";
import { Box } from "./lib.js";
export const direct = operations.transform({value:1},n=>n+1);
function use(operations: string, tsplus_module_1 = 99) { return ({value:2} as Box<number>).map(n=>n+operations.length) }
export const result = use("abc");
`}
			p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			outputs := emit(t, p)
			if count := strings.Count(outputs["/out/main.js"], `"./lib.js"`); count != 1 {
				t.Fatalf("expected one namespace import, got %d:\n%s", count, outputs["/out/main.js"])
			}
			if got := execute(t, outputs, module, "[m.direct.value,m.result.value]"); got != "[2,5]" {
				t.Fatalf("runtime=%s", got)
			}
		})
	}
}

func TestTsPlusFluentMissingImportMapping(t *testing.T) {
	t.Parallel()

	files := map[string]string{"/src/lib.ts": strings.ReplaceAll(fluentLibrary, ` * @tsplus location "./lib.js"`+"\n", ""), "/src/main.ts": `import {Box} from "./lib.js"; export const result=({value:1} as Box<number>).map(n=>n+1)`}
	p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	result := p.Emit(t.Context(), compiler.EmitOptions{})
	if result == nil || !result.EmitSkipped || len(result.Diagnostics) == 0 {
		t.Fatalf("expected an import mapping diagnostic, got %v", result)
	}
}
