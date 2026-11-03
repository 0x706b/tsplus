package tsplustest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusOperatorCachedCallbacksInRejectedOverload(t *testing.T) {
	t.Parallel()
	source := `
/** @tsplus type Box */
export interface Box<A> { readonly value: A }
/** @tsplus operator Box + */
export function map<A, B>(self: Box<A>, f: (a: A) => B): Box<B> { return {value: f(self.value)}; }
function pick(value: Box<number>, label: "a"): Box<number>;
function pick(value: Box<number>, label: "b"): Box<number>;
function pick(value: Box<number>, label: "a" | "b"): Box<number> { return value; }
const box: Box<number> = {value: 42};
export const result = pick((box + (n => n.toFixed())) + (s => s.length), "b");
const check: Box<number> = result;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result.value"); got != "2" {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusOperatorGenericFunctionInference(t *testing.T) {
	t.Parallel()
	source := `
/** @tsplus type Box */
export interface Box { readonly value: number }
/** @tsplus operator Box + */
export function identity(left: Box, right: Box): <T>(value: T) => T { return value => value; }
function apply<T>(f: (value: T) => T, value: T): T { return f(value); }
const box: Box = {value: 1};
export const result: 123 = apply(box + box, 123 as const);
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result"); got != "123" {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}

func TestTsPlusOperatorCachePreservesLoopFlow(t *testing.T) {
	t.Parallel()
	source := `
/** @tsplus type Box */
export interface Box<A> { readonly value: A }
/** @tsplus operator Box + */
export function combine(left: Box<number> | Box<string>, right: Box<number> | Box<string>): Box<number> | Box<string> { return right; }
const a: Box<number> = {value: 1};
const b: Box<string> = {value: "b"};
export function result(): number {
  let current: Box<number> | Box<string> = a;
  let count = 0;
  while (count < 3) {
    const next = current + current;
    const check: Box<number> | Box<string> = next;
    current = count === 0 ? b : a;
    count++;
  }
  return count;
}
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, OutDir: "/out"})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if got := execute(t, out, core.ModuleKindCommonJS, "m.result()"); got != "3" {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}
}
