package tsplustest

import (
	"fmt"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusDistinctGeneratedImports(t *testing.T) {
	t.Parallel()
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()
				files := map[string]string{
					"/src/types.ts": `/** @tsplus type test/Box */
export interface Box { value: number }`,
					"/src/local.ts": `/** @tsplus type test/LocalBox */
export interface LocalBox { value: number }
export namespace First {
    /** @tsplus fluent test/LocalBox first */
    export function operation(self: LocalBox): number { return self.value + 1; }
}
export namespace Second {
    /** @tsplus fluent test/LocalBox second */
    export function operation(self: LocalBox): number { return self.value + 2; }
}
const local: LocalBox = { value: 1 };
export const result = local.first() + local.second();`,
					"/src/main.ts": `import type { Box } from "./types.js";
import { result as localResult } from "./local.js";
const value: Box = { value: 1 };
function nested(tsplus_module_1: number) { return value.one() + value.two() + value.three() + tsplus_module_1; }
export const result = nested(10) + localResult;`,
				}
				roots := []string{"/src/types.ts", "/src/local.ts", "/src/main.ts"}
				for i, name := range []string{"one", "two", "three"} {
					filename := "/src/" + name + ".ts"
					files[filename] = fmt.Sprintf(`import type { Box } from "./types.js";
/** @tsplus fluent test/Box %s
 * @tsplus location "./%s.js"
 */
export function operation(self: Box): number { return self.value + %d; }`, name, name, i)
					roots = append(roots, filename)
				}
				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				p := newProgram(t, files, roots, options)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				outputs := emit(t, p)
				if got := execute(t, outputs, module, "m.result"); got != "21" {
					t.Fatalf("runtime = %s\n%s", got, outputs["/out/main.js"])
				}
				if second := emit(t, p); second["/out/main.js"] != outputs["/out/main.js"] {
					t.Fatal("repeated emit changed names")
				}
			})
		}
	}
}
