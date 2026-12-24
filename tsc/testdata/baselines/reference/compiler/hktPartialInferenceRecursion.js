//// [tests/cases/compiler/hktPartialInferenceRecursion.ts] ////

//// [hktPartialInferenceRecursion.ts]
interface Either<E, A> { left: E; right: A }
declare function extract<F extends Kind<_>, A>(fa: F<A>): A;
declare const value: Either<string, number>;
const single = extract(value);

declare function nested<F extends Kind<_>, A>(fa: F<F<A>>): A;
declare const pair: Either<string, Either<string, number>>;
const double = nested(pair);

interface Target<F extends Kind<_>> { value: F<Target<F>> }
declare function match<F extends Kind<_>>(input: Target<F>): void;
interface Self<E, A> { value: Self<E, Self<E, A>> }
interface Growing<E, A> { value: Growing<E, Growing<E, Growing<E, A>>> }
declare const recursive: Self<string, number>;
declare const growing: Growing<string, number>;
match(recursive);
match(growing);


//// [hktPartialInferenceRecursion.js]
"use strict";
const single = extract(value);
const double = nested(pair);
match(recursive);
match(growing);
