//// [tests/cases/compiler/hktStage3.ts] ////

//// [hktStage3.ts]
interface Functor<F extends Kind<_>> {
    map<A, B>(fa: F<A>, f: (a: A) => B): F<B>;
}
declare const ArrayFunctor: Functor<Array>;
declare function lift<F extends Kind<_>, A, B>(functor: Functor<F>, f: (a: A) => B): (fa: F<A>) => F<B>;
const stringify = lift(ArrayFunctor, (n: number) => n.toString());
const strings = stringify([1, 2]);
function forward<G extends Kind<_>>(functor: Functor<G>) {
    return lift(functor, (s: string) => s.length);
}

type Option<A> = { value: A } | { empty: true };
declare const option: Option<number>;
declare function extract<F extends Kind<_>, A>(fa: F<A>): A;
const value = extract(option);
declare function replace<F extends Kind<_>, A>(fa: F<A>): F<boolean>;
const replaced = replace(option);

function local<T>(outer: T) {
    class Local<A> { constructor(readonly first: T, readonly second: A) {} }
    return extract(new Local(outer, 1));
}

class Box<A> { value!: A }
declare function nested<F extends Kind<_>, G extends Kind<_>, A>(fga: F<G<A>>): G<F<A>>;
declare const boxes: Box<string>[];
const swapped = nested(boxes);

interface Either<E, A> { left: E; right: A }
declare const either: Either<string, number>;
declare function flip<F extends Kind<_, _>, E, A>(fea: F<E, A>): F<A, E>;
const flipped = flip(either);
const extracted = extract(either);
const partial = replace(either);
const mismatch = flip(option);

interface Effect<R, E, A> { env: R; error: E; value: A }
declare const effect: Effect<Date, string, number>;
const flippedEffect = flip(effect);

type Defaulted<E, A = number> = { error: E; result: A };
declare const defaulted: Defaulted<string>;
const aliasValue = extract(defaulted);

function partialForward<G extends Kind<_, _>, E, A>(source: G<E, A>) {
    return [extract(source), replace(source)] as const;
}
function partialLocal<T>(outer: T) {
    class Local<E, A> { constructor(readonly env: T, readonly error: E, readonly value: A) {} }
    return extract(new Local(outer, "error", 1));
}


//// [hktStage3.js]
"use strict";
const stringify = lift(ArrayFunctor, (n) => n.toString());
const strings = stringify([1, 2]);
function forward(functor) {
    return lift(functor, (s) => s.length);
}
const value = extract(option);
const replaced = replace(option);
function local(outer) {
    class Local {
        first;
        second;
        constructor(first, second) {
            this.first = first;
            this.second = second;
        }
    }
    return extract(new Local(outer, 1));
}
class Box {
    value;
}
const swapped = nested(boxes);
const flipped = flip(either);
const extracted = extract(either);
const partial = replace(either);
const mismatch = flip(option);
const flippedEffect = flip(effect);
const aliasValue = extract(defaulted);
function partialForward(source) {
    return [extract(source), replace(source)];
}
function partialLocal(outer) {
    class Local {
        env;
        error;
        value;
        constructor(env, error, value) {
            this.env = env;
            this.error = error;
            this.value = value;
        }
    }
    return extract(new Local(outer, "error", 1));
}
