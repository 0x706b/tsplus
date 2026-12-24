//// [tests/cases/compiler/hktDeferredConstructorMerge.ts] ////

//// [hktDeferredConstructorMerge.ts]
interface IO<R, E, A> { run: (r: R) => A; error: E }
interface Just<A> { tag: "Just"; value: A }
type Maybe<A> = Just<A> | { tag: "Nothing" };
declare const Maybe: { just<A>(a: A): Just<A> };
declare function catchJust<F extends Kind<Out<_>, Out<_>>, E, A, E1, B>(a: F<E, A>, f: (e: E) => Maybe<F<E1, B>>): F<E | E1, A | B>;
declare function inspect<F extends Kind<Out<_>, Out<_>>, E, A, B>(a: F<E, A>, f: (a: F<E, A>) => B): B;
declare const ioR1: IO<{ x: string }, string, number>, ioR2: IO<{ y: number }, string, number>;
export const merged = catchJust(ioR1, e => Maybe.just(ioR2));
export const contextual = inspect(ioR1, a => a.run({ x: a.error }));


//// [hktDeferredConstructorMerge.js]
export const merged = catchJust(ioR1, e => Maybe.just(ioR2));
export const contextual = inspect(ioR1, a => a.run({ x: a.error }));


//// [hktDeferredConstructorMerge.d.ts]
interface IO<R, E, A> {
    run: (r: R) => A;
    error: E;
}
export declare const merged: IO<{
    x: string;
} & {
    y: number;
}, string, number>;
export declare const contextual: number;
export {};
