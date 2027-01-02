package neoscripttest

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptTraceFileIsolationAndUTF16(t *testing.T) {
	t.Parallel()

	a := `export const emoji="😀";export function leaf(__neoscriptTrace?:string){return __neoscriptTrace};export const result=leaf();`
	b := `import {leaf} from "./a.js";
function nested(__neoscriptTrace?:string){return leaf()}
export const result=[leaf(),nested("propagated")];`
	main := `import {result as a} from "./a.js";import {result as b} from "./b.js";export const result=[a,b];`
	expected := func(path, source, marker string) string {
		end := strings.LastIndex(source, marker) + len(marker)
		prefix := source[:end]
		line := strings.Count(prefix, "\n") + 1
		last := strings.LastIndex(prefix, "\n")
		return fmt.Sprintf("%s:%d:%d", path, line, len(utf16.Encode([]rune(prefix[last+1:])))+1)
	}
	aTrace := expected("/src/a.ts", a, "leaf()")
	bTrace := expected("/src/b.ts", b, "leaf()")
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()

				options := &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Types: []string{}, OutDir: "/out"}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				p := newProgram(t, map[string]string{"/src/a.ts": a, "/src/b.ts": b, "/src/main.ts": main}, []string{"/src/main.ts"}, options)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				out := emit(t, p)
				want := fmt.Sprintf(`[%q,[%q,"propagated"]]`, aTrace, bTrace)
				if got := execute(t, out, module, "m.result"); got != want {
					t.Fatalf("runtime=%s\nwant=%s\n%s", got, want, out["/out/a.js"])
				}
			})
		}
	}
}
