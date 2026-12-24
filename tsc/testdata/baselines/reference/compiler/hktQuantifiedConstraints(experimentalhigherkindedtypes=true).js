//// [tests/cases/compiler/hktQuantifiedConstraints.ts] ////

//// [hktQuantifiedConstraints.ts]
interface Either<E, A> { error: E; value: A }
interface IO<R, E, A> extends Either<E, A> { run: (r: R) => A }
interface Functor<F extends Kind<Out<_>>> { map<A, B>(a: F<A>, f: (a: A) => B): F<B> }
interface Applicative<F extends Kind<Out<_>>> extends Functor<F> { pure<A>(a: A): F<A> }
interface Monad<F extends Kind<Out<_>>> extends Applicative<F> {
    flatMap<A, B>(a: F<A>, f: (a: A) => F<B>): F<B>;
}
interface ApplicativeExcept<F extends Kind<Out<_>, Out<_>>> {
    catchAll<E, A, E1, B>(a: F<E, A>, f: (e: E) => F<E1, B>): F<E1, A | B>;
}
export interface MonadExcept<F extends Kind<Out<_>, Out<_>>> extends Monad<F<Forall, _>>, ApplicativeExcept<F> {}
export declare const either: MonadExcept<Either>;
export declare const io: MonadExcept<IO<Forall, _, _>>;
declare const left: Either<string, number>, next: Either<number, boolean>;
declare const first: IO<{ x: string }, string, number>, second: IO<{ y: number }, number, boolean>;
export const mapped = either.flatMap(left, n => next);
export const recovered = io.catchAll(first, e => second);
function specialize<R, E>() {
    const m: Monad<Either<E, _>> = either;
    const a: Applicative<Either<E, _>> = either;
    const f: Functor<Either<E, _>> = either;
    const ex: MonadExcept<IO<R, _, _>> = io;
    const im: Monad<IO<R, E, _>> = io;
}
declare const fixed: Monad<Either<string, _>>;
const invalid: Monad<Either<Forall, _>> = fixed;
type Outside = Forall;
namespace Shadow {
    type Forall = string;
    const ordinary: Monad<Either<Forall, _>> = fixed;
}
interface Witness<F extends Kind<Out<_>>> { value: F<boolean> }
declare function peel<F extends Kind<Out<_>, Out<_>>, E>(w: Witness<F<E, _>>): F<E, number>;
declare const one: Witness<Either<string, _>>, two: Witness<IO<Date, string, _>>, anyError: Witness<Either<Forall, _>>;
export const simple = peel(one);
export const prefix = peel(two);
export const unconstrained = peel(anyError);
declare function inputs<F extends Kind<In<_>, Out<_>>, R>(a: Witness<F<R, _>>, b: Witness<F<R, _>>): R;
interface Reader<R, A> { run: (r: R) => A }
declare const x: Witness<Reader<{ x: string }, _>>, y: Witness<Reader<{ y: number }, _>>;
declare const xy: Witness<Reader<{ x: string; y: number }, _>>;
export const narrower = inputs(x, xy);
const incompatible = inputs(x, y);


//// [hktQuantifiedConstraints.js]
export const mapped = either.flatMap(left, n => next);
export const recovered = io.catchAll(first, e => second);
function specialize() {
    const m = either;
    const a = either;
    const f = either;
    const ex = io;
    const im = io;
}
const invalid = fixed;
var Shadow;
(function (Shadow) {
    const ordinary = fixed;
})(Shadow || (Shadow = {}));
export const simple = peel(one);
export const prefix = peel(two);
export const unconstrained = peel(anyError);
export const narrower = inputs(x, xy);
const incompatible = inputs(x, y);


//// [hktQuantifiedConstraints.d.ts]
interface Either<E, A> {
    error: E;
    value: A;
}
interface IO<R, E, A> extends Either<E, A> {
    run: (r: R) => A;
}
interface Functor<F extends Kind<Out<_>>> {
    map<A, B>(a: F<A>, f: (a: A) => B): F<B>;
}
interface Applicative<F extends Kind<Out<_>>> extends Functor<F> {
    pure<A>(a: A): F<A>;
}
interface Monad<F extends Kind<Out<_>>> extends Applicative<F> {
    flatMap<A, B>(a: F<A>, f: (a: A) => F<B>): F<B>;
}
interface ApplicativeExcept<F extends Kind<Out<_>, Out<_>>> {
    catchAll<E, A, E1, B>(a: F<E, A>, f: (e: E) => F<E1, B>): F<E1, A | B>;
}
export interface MonadExcept<F extends Kind<Out<_>, Out<_>>> extends Monad<F<Forall, _>>, ApplicativeExcept<F> {
}
export declare const either: MonadExcept<Either>;
export declare const io: MonadExcept<IO<Forall, _, _>>;
export declare const mapped: Either<string | number, boolean>;
export declare const recovered: IO<{
    x: string;
} & {
    y: number;
}, number, number | boolean>;
export declare const simple: Either<string, number>;
export declare const prefix: IO<Date, string, number>;
export declare const unconstrained: Either<unknown, number>;
export declare const narrower: {
    x: string;
    y: number;
};
export {};
