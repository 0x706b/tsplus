package tsplustest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusLazyContextualInference(t *testing.T) {
	t.Parallel()
	source := `/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A> { (): A }
/** @tsplus type Eval */
export interface Eval<A> { readonly variance: { readonly value: (_: never) => A } }
/** @tsplus type EvalOps */
export interface EvalOps {}
export const Eval: EvalOps = {};
/** @tsplus unify Eval */
export declare function unifyEval<X extends Eval<any>>(self: X): Eval<[X] extends [Eval<infer A>] ? A : never>;
declare const numberEval: Eval<number>;
declare function ordinary<A>(check: () => boolean, body: () => Eval<A>, process: (a: A) => void): void;
/** @tsplus static EvalOps whileLoop */
export declare function whileLoop<A>(check: Lazy<boolean>, body: Lazy<Eval<A>>, process: (a: A) => void): void;
ordinary(() => true, () => numberEval, n => { const value: number = n; });
whileLoop(() => true, () => numberEval, n => { const value: number = n; });
Eval.whileLoop(() => true, () => numberEval, n => { const value: number = n; });
whileLoop(true, numberEval, n => { const value: number = n; });
Eval.whileLoop(true, numberEval, n => { const value: number = n; });
function forEach<A, B>(as: A[], f: (a: A) => Eval<B>) {
 const value = as[0];
 Eval.whileLoop(() => true, () => f(value), b => {
  const result: B = b;
  // @ts-expect-error an inferred generic value is not any
  const wrong: string = b;
 });
}
Eval.whileLoop(true, numberEval, n => {
 // @ts-expect-error the callback must retain number, not any
 const wrong: string = n;
});
// @ts-expect-error a string callback cannot process Eval<number>
Eval.whileLoop(true, numberEval, (n: string) => {});
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestTsPlusLazyIOContextualInference(t *testing.T) {
	t.Parallel()
	source := `/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A> { (): A }
/** @tsplus type IO
 * @tsplus companion IOOps */
export abstract class IO<R, E, A> {
 readonly variance!: { readonly environment: () => R; readonly error: () => E; readonly value: () => A };
}
/** @tsplus unify IO */
export declare function unifyIO<X extends IO<any, any, any>>(self: X): IO<
 [X] extends [IO<infer R, any, any>] ? R : never,
 [X] extends [IO<any, infer E, any>] ? E : never,
 [X] extends [IO<any, any, infer A>] ? A : never>;
/** @tsplus static IOOps acquireRelease
 * @tsplus fluent IO acquireRelease */
export declare function acquireRelease<R, E, A, R1>(acquire: Lazy<IO<R, E, A>>, release: (a: A) => IO<R1, never, any>): IO<R | R1, E, A>;
/** @tsplus static IOOps defer */
export declare function defer<R = never, E = never, A = never>(io: Lazy<IO<R, E, A>>): IO<R, E, A>;
/** @tsplus pipeable IO tap */
export declare function tap<A, R1, E1, B>(f: (a: A) => IO<R1, E1, B>): <R = never, E = never>(self: IO<R, E, A>) => IO<R | R1, E | E1, A>;
export interface Fiber { interrupt: IO<never, never, void> }
declare const acquire: IO<"env", "error", Fiber>;
const direct: IO<"env", "error", Fiber> = acquireRelease(acquire, fiber => fiber.interrupt);
const explicitThunk: IO<"env", "error", Fiber> = IO.acquireRelease(() => acquire, fiber => fiber.interrupt);
const staticCall: IO<"env", "error", Fiber> = IO.acquireRelease(acquire, fiber => fiber.interrupt);
const fluent: IO<"env", "error", Fiber> = acquire.acquireRelease(fiber => fiber.interrupt);
const defaulted: IO<"env", "error", Fiber> = IO.defer(acquire);
const pipeable: IO<"env", "error", Fiber> = acquire.tap(fiber => fiber.interrupt);
IO.acquireRelease(acquire, fiber => {
 // @ts-expect-error the inferred resource is not any
 const wrong: string = fiber;
 return fiber.interrupt;
});
// @ts-expect-error a string callback cannot release Fiber
IO.acquireRelease(acquire, (fiber: string) => acquire);
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}
