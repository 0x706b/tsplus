package neoscripttest

import (
	"fmt"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptFluentCyclicESMNamespace(t *testing.T) {
	t.Parallel()

	files := map[string]string{"/src/lib.ts": fluentLibrary + `
import {run} from "./main.js";
export const duringInit=run();`, "/src/main.ts": `import * as operations from "./lib.js";
import {Box} from "./lib.js";
export function run(){return ({value:2} as Box<number>).map(n=>n+1)}
export const result=operations.duringInit;
`}
	p := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindESNext, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	outputs := emit(t, p)
	if got := execute(t, outputs, core.ModuleKindESNext, "m.result.value"); got != "3" {
		t.Fatalf("cyclic runtime=%s", got)
	}
}

func TestNeoscriptFluentLateNamespaceImport(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, hoisted := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/hoisted=%v", module, hoisted), func(t *testing.T) {
				t.Parallel()

				call := `({value:2} as Box<number>).map(n=>n+1)`
				first := call
				if hoisted {
					first = "run()"
				}
				code := `import {Box} from "./lib.js";
export const result = ` + first + `;
import * as operations from "./lib.js";
export const direct=operations.transform({value:1},n=>n+1);
function run(){return ` + call + `;}`
				p := newProgram(t, map[string]string{"/src/lib.ts": fluentLibrary, "/src/main.ts": code}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, OutDir: "/out", Types: []string{}})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				if got := execute(t, emit(t, p), module, "[m.result.value,m.direct.value]"); got != "[3,2]" {
					t.Fatalf("runtime=%s", got)
				}
			})
		}
	}
}
