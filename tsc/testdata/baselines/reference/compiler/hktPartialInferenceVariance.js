//// [tests/cases/compiler/hktPartialInferenceVariance.ts] ////

//// [hktPartialInferenceVariance.ts]
interface Reader<in R, A> { run: (env: R) => A }
interface Evidence<F extends Kind<_>> { value: F<number> }
interface A { a: string }
interface B { b: string }
declare const source: Reader<A, number> | Reader<B, number>;

// Allow both readers even when the outer R is unconstrained.
type Input<F extends Kind<_>> = F<number> | Reader<never, number>;

// The recursive call keeps the fixed slot R in the inference context.
function infer<R, F extends Kind<_>>(ev: Evidence<F>, x: Input<F>): R {
    const reader = {} as Evidence<Reader<R, _>>;
    const inferred = infer(reader, source);
    const check: A & B = inferred;
    throw new Error();
}


//// [hktPartialInferenceVariance.js]
"use strict";
// The recursive call keeps the fixed slot R in the inference context.
function infer(ev, x) {
    const reader = {};
    const inferred = infer(reader, source);
    const check = inferred;
    throw new Error();
}
