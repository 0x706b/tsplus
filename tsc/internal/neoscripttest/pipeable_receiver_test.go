package neoscripttest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptPipeableCapturedReceiver(t *testing.T) {
	t.Parallel()

	source := `export const events:string[]=[];
function object(){events.push("owner");return {factor:5,f<A>(self:A,n=2):[A,number]{return [self,this.factor+n]}}}
function key():"f"{events.push("key");return "f"}
const property=Pipeable(object().f);
const indexed=Pipeable(object()[key()]);
export const result=[property()("x"),property(3)(true),indexed()(2),events];`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Types: []string{}, OutDir: "/out"})
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, module, "m.result"); got != `[["x",7],[true,8],[2,7],["owner","owner","key"]]` {
			t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
		}
	}
}
