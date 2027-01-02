// @experimentalHigherKindedTypes: true
// @neoscriptEnabled: true
// @strict: true
// @declaration: true

interface Sink<in T> { consume: (value: T) => void }
interface Ref<in out T> extends Sink<T> { value: T }
interface Listener<T> { handle(value: T): void }
interface Phantom<T> { name: string }
type Unmeasurable<T> = { value: { [K in keyof T]-?: T[K] } };
type Fn<A, B> = (a: A) => B;
export interface Producer<F extends Kind<Out<_>>> { value: F<string> }
export interface Consumer<F extends Kind<In<_>>> { value: F<string> }
interface AnyKind<F extends Kind<InOut<_>>> { value: F<string> }
type Outputs = [Producer<Array>, Producer<Listener>, Producer<Phantom>, Producer<Fn<number, _>>];
type Inputs = [Consumer<Sink>, Consumer<Listener>, Consumer<Phantom>, Consumer<Fn<_, number>>];
type EitherWay = [AnyKind<Ref>, AnyKind<Unmeasurable>, AnyKind<Array>, AnyKind<Sink>];
type BadOut = [Producer<Sink>, Producer<Ref>, Producer<Unmeasurable>, Producer<Fn<_, number>>];
type BadIn = [Consumer<Array>, Consumer<Ref>, Consumer<Unmeasurable>, Consumer<Fn<number, _>>];
type Forward<G extends Kind<Out<_>>, H extends Kind<In<_>>, I extends Kind<_>> =
    [Producer<G>, Consumer<H>, AnyKind<I>, Consumer<G>, Producer<H>, Producer<I>, Consumer<I>];

interface Same<F extends Kind<InOut<_>>> {}
interface Same<F extends Kind<_>> {}
interface Different<F extends Kind<In<_>>> {}
interface Different<F extends Kind<Out<_>>> {}
type Outside = Out<string>;
interface Malformed<F extends Kind<Out<In<_>>, In<number, string>, InOut>> {}
namespace Shadow {
    type Out<T> = { out: T };
    type In<T> = { input: T };
    type InOut<T> = { both: T };
    interface Local<F extends Kind<Out<number>, In<string>, InOut<boolean>>> {
        ok: F<{ out: number }, { input: string }, { both: boolean }>;
        badOut: F<number, { input: string }, { both: boolean }>;
        badIn: F<{ out: number }, string, { both: boolean }>;
        badInOut: F<{ out: number }, { input: string }, boolean>;
    }
}

export const bounded = <F extends Kind<Out<number>>>(x: F<1>): F<number> => x;
export const mixed = <F extends Kind<In<_>, Out<_>>>(x: F<number, 1>): F<1, number> => x;
export const invariant = <F extends Kind<InOut<_>>>(x: F<string>) => x;
export function rebuilt() {
    return <F extends Kind<InOut<number>, _>>(x: F<1, string>) => x;
}
export function output<F extends Kind<Out<_>>>(a: F<string>, b: F<number>, flag: boolean) {
    const wide: F<string | number> = a;
    const narrow: F<string> = wide;
    return flag ? a : b;
}
export function input<F extends Kind<In<_>>>(a: F<string>, b: F<number>, wide: F<string | number>, flag: boolean) {
    const narrow: F<string> = wide;
    const bad: F<string | number> = a;
    return flag ? a : b;
}
export function bare<F extends Kind<_>>(a: F<string>, b: F<number>, flag: boolean) {
    const bad: F<string | number> = a;
    return flag ? a : b;
}
export function both<F extends Kind<InOut<_>>>(a: F<string>, b: F<number>, flag: boolean) {
    const bad: F<string | number> = a;
    return flag ? a : b;
}
export function pair<F extends Kind<Out<_>, Out<_>>>(a: F<string, 1>, b: F<number, 2>, flag: boolean) {
    return flag ? a : b;
}
declare function extract<F extends Kind<_>, A>(value: F<A>): A;
declare function intersect<F extends Kind<In<_>>, A>(a: F<A>, b: F<A>): A;
export function infer(value: Array<string> | Array<number>) {
    return extract(value);
}
export function invariantUnion<F extends Kind<_>>(value: F<string> | F<number>) {
    return extract(value); // Inference combines the candidates, but the argument is still invariant.
}
declare function extractInput<F extends Kind<In<_>>, A>(value: F<A>): A;
export function inferInput<F extends Kind<In<_>>>(value: F<{ a: string }> | F<{ b: number }>) {
    return extractInput(value);
}
export function contra<F extends Kind<In<_>>>(a: F<string | number>, b: F<string>) {
    return intersect(a, b);
}

/** @@ type fncts.Either */
export interface Either<E, B> { error: E; value: B }
/** @@ unify fncts.Either
 * @@ location "./hktKindVariance.js"
 */
export declare function unify<F extends Kind<_, _>, E, B>(self: F<E, B>): F<E, B>;
export function nested<F extends Kind<Out<_>>, E, E1, B>(a: F<Either<E, B>>, b: F<Either<E1, B>>, flag: boolean) {
    return flag ? a : b;
}
