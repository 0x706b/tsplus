package tsplustest

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusOperatorLogicalContextReplay(t *testing.T) {
	t.Parallel()
	for _, operator := range []string{"&&", "||", "??"} {
		t.Run(operator, func(t *testing.T) {
			t.Parallel()
			source := strings.ReplaceAll(`
/** @tsplus type Box */
export interface Box<T> { readonly value: T }
/** @tsplus operator Box OP */
export declare function compose<T>(left: Box<T>, right: Box<T>): Box<T>;
declare function empty<T>(): Box<T>;
declare const left: Box<never>;
declare function pick(value: Box<string>, flag: "a"): Box<string>;
declare function pick(value: Box<never>, flag: "b"): Box<never>;
export const result: Box<never> = pick(left OP empty(), "b");
`, "OP", operator)
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
		})
	}
}

func TestTsPlusOperatorGenericOperandInference(t *testing.T) {
	t.Parallel()
	source := `
/** @tsplus type Box */
export interface Box<T> { readonly value: T }
/** @tsplus operator Box + */
export function map<A, B>(self: Box<A>, f: (value: A) => B): Box<B> { return {value: f(self.value)}; }
function use<T>(value: Box<T>, hint: T): Box<T> { return value; }
const left: Box<"value"> = {value: "value"};
export const result: Box<"value"> = use(left + (<A>(value: A) => value), "value" as const);
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result.value"); got != `"value"` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}
