package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusFluentFirstLocation(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, first, want string
	}{
		{"valid", `"./first.js"`, "./first.js"},
		{"empty", `""`, "./mapped.js"},
		{"malformed", `./invalid.js`, "./mapped.js"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{
				"/src/lib.ts": `/** @tsplus type Box */
export interface Box { value: number }
/** @tsplus fluent Box add
 * @tsplus location ` + test.first + `
 * @tsplus location "./later.js"
 */
export function add(self: Box, n: number): number { return self.value + n }`,
				"/src/maps.json": `{"importMap":{"^/src/lib\\.ts$":"./mapped.js"}}`,
				"/src/main.ts": `import {Box} from "./lib.js";
export const result = ({value: 1} as Box).add(2);`,
			}
			p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, OutDir: "/out", Declaration: core.TSTrue, RemoveComments: core.TSTrue, Types: []string{}, ConfigFilePath: "/src/tsconfig.json", TsPlusConfig: "./maps.json"})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if js := out["/out/main.js"]; !strings.Contains(js, fmt.Sprintf(`from %q`, test.want)) || strings.Contains(js, "./later.js") {
				t.Errorf("expected runtime import from %q:\n%s", test.want, js)
			}
			if declaration := out["/out/lib.d.ts"]; !strings.Contains(declaration, fmt.Sprintf(`@tsplus location %q`, test.want)) || strings.Contains(declaration, "./later.js") {
				t.Errorf("expected declaration location %q:\n%s", test.want, declaration)
			}
		})
	}
}

func TestTsPlusFluentImportMappings(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(fmt.Sprint(module), func(t *testing.T) {
			t.Parallel()

			files := map[string]string{
				"/src/lib.ts":    strings.ReplaceAll(fluentLibrary, ` * @tsplus location "./lib.js"`+"\n", ""),
				"/src/maps.json": `{"importMap":{"^/src/lib\\.ts$":"./lib.js"}}`,
				"/src/main.ts": `import {Box} from "./lib.js";
export const result=({value:7} as Box<number>).map(n=>n+1);`,
			}
			p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Declaration: core.TSTrue, Types: []string{}, ConfigFilePath: "/src/tsconfig.json", TsPlusConfig: "./maps.json"})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			outputs := emit(t, p)
			if !strings.Contains(outputs["/out/lib.d.ts"], `@tsplus location "./lib.js"`) {
				t.Fatal("mapped declaration location missing")
			}
			if got := execute(t, outputs, module, "m.result.value"); got != "8" {
				t.Fatalf("runtime=%s", got)
			}
		})
	}
}
