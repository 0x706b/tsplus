package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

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
