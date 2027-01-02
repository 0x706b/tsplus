package neoscripttest

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptIntegratedCompilerFixture(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../../testdata/tests/cases/compiler/neoscriptIntegrated.ts")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, part := range strings.Split(string(text), "// @filename: ")[1:] {
		name, source, ok := strings.Cut(part, "\n")
		if !ok {
			t.Fatal("missing fixture source")
		}
		files["/src/"+strings.TrimSpace(name)] = source
	}
	if len(files) != 2 {
		t.Fatalf("expected two compiler fixture files, got %d", len(files))
	}
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "declarationOnly"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()
				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Declaration: core.TSTrue, OutDir: "/out", Types: []string{}, NeoscriptEnabled: core.TSTrue}
				options.NoCheck = core.IfElse(mode == "noCheck", core.TSTrue, core.TSFalse)
				options.EmitDeclarationOnly = core.IfElse(mode == "declarationOnly", core.TSTrue, core.TSFalse)
				p := newProgram(t, files, []string{"/src/main.ts", "/src/lib.ts"}, options)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				if mode != "declarationOnly" {
					if got := execute(t, out, module, "[m.mapped.value,m.item,m.lazy,m.auto,m.derived,m.recursive]"); got != `["2","2",3,["2","evidence"],{"label":"derived"},0]` {
						t.Fatalf("integrated runtime: %s", got)
					}
				}
				consumer := newProgram(t, map[string]string{
					"/src/lib.d.ts": out["/out/lib.d.ts"],
					"/src/main.ts": `import {Box, evidence} from "./lib.js";
const box: Box<number> = {value:4};
export const result: [string, "evidence"] = evidence(box.map(n => n.toFixed()).item);`,
				}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Types: []string{}, OutDir: "/out"})
				requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
				if mode != "declarationOnly" {
					consumerOut := emit(t, consumer)
					consumerOut["/out/lib.js"] = out["/out/lib.js"]
					if got := execute(t, consumerOut, module, "m.result"); got != `["4","evidence"]` {
						t.Fatalf("declaration consumer runtime: %s", got)
					}
				}
			})
		}
	}
}
