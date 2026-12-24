// @experimentalHigherKindedTypes: true
// @strict: true
// @declaration: true

export interface Either<E, A> { left: E; right: A }
export type Triple<A, B, C> = [A, B, C];
export interface Monad<F extends Kind<_>> {
    map<A, B>(fa: F<A>, f: (a: A) => B): F<B>;
    of<A>(a: A): F<A>;
}
declare const eitherMonad: Monad<Either<string, _>>;
declare const either: Either<string, number>;
export const mapped = eitherMonad.map(either, n => n.toString());

type Pair<F extends Kind<_, _>> = F<number, boolean>;
export declare const first: Pair<Triple<string, _, _>>;
export declare const middle: Pair<Triple<_, number, _>>;
export const firstValue: [string, number, boolean] = first;
export const middleValue: [number, number, boolean] = middle;

type FixLeft<F extends Kind<_, _>, E> = Monad<F<E, _>>;
declare const fixed: FixLeft<Either, string>;
declare const composed: FixLeft<Triple<boolean, _, _>, string>;
export const single = fixed.of(1);
export const nested = composed.of(1);
type Apply<F extends Kind<_>, A> = F<A>;
export function deferred<F extends Kind<_, _>, E, A>(x: Apply<F<E, _>, A>) {
    const result: F<E, A> = x;
    return result;
}
export function partial<F extends Kind<_, _>, E>(m: Monad<F<E, _>>) { return m; }

interface Dependent<E, A extends E> { value: A }
type Bounded<F extends Kind<"a">> = F<"a">;
export declare const bounded: Bounded<Dependent<string, _>>;
declare class Box<E, A> { left: E; right: A }
declare const boxed: Monad<Box<string, _>>;
export const box = boxed.of(1);

declare function lift<F extends Kind<_>, A, B>(m: Monad<F>, f: (a: A) => B): (fa: F<A>) => F<B>;
declare const arrays: Monad<Array>;
const stringify = (n: number) => n.toString();
export const inferred = lift(eitherMonad, stringify);
export const explicit = lift<Either<string, _>, number, string>(eitherMonad, stringify);
export const bare = lift<Array, number, string>(arrays, stringify);
export const specialized = lift<Either<string, _>, number, string>;
export const specializedArray = lift<Array, number, string>;
declare function choose<F extends Kind<_, _>>(): false;
declare function choose<F extends Kind<_>>(): true;
export const chosen = choose<Either<string, _>>();

export function ordinary() {
    type _ = boolean;
    const result: Either<string, _> = { left: "", right: true };
    return result;
}
