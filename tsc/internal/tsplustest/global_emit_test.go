package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusGlobalValueEmitIsCheckerIndependent(t *testing.T) {
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()
				options := &core.CompilerOptions{Module: module, Target: core.ScriptTargetES2020, Strict: core.TSTrue, Declaration: core.TSTrue, OutDir: "/out", Types: []string{}}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				files := map[string]string{
					"/src/globals.ts": `/** @tsplus global */
import { value as Magic, double as Twice } from "pkg";
export {};`,
					"/src/main.ts":                       `export const result = [Magic, {Magic}.Magic, Twice(3), (() => { const Magic = 9; return Magic; })()];`,
					"/src/node_modules/pkg/package.json": `{"types":"index.d.ts"}`,
					"/src/node_modules/pkg/index.d.ts":   `export const value: 7; export function double(n: number): number;`,
				}
				p := newProgram(t, files, []string{"/src/main.ts", "/src/globals.ts"}, options)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				if strings.Contains(out["/out/globals.js"], `"pkg"`) {
					t.Fatalf("foreign global use retained original registration import: %s", out["/out/globals.js"])
				}
				packageType := "commonjs"
				runtime := `exports.value = 7; exports.double = n => n * 2;`
				if module == core.ModuleKindESNext {
					packageType = "module"
					runtime = `export const value = 7; export const double = n => n * 2;`
				}
				out["/out/node_modules/pkg/package.json"] = `{"main":"index.js","type":"` + packageType + `"}`
				out["/out/node_modules/pkg/index.js"] = runtime
				if got := execute(t, out, module, "m.result"); got != "[7,7,6,9]" {
					t.Fatalf("runtime=%s", got)
				}
				again := emit(t, p)
				for _, path := range []string{"/out/main.js", "/out/globals.js", "/out/main.d.ts", "/out/globals.d.ts"} {
					if out[path] != again[path] {
						t.Fatalf("repeated emit changed %s", path)
					}
				}
			})
		}
	}
}
