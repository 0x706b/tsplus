//// [tests/cases/compiler/hktTransparentAlias.ts] ////

//// [hktTransparentAlias.ts]
interface Option<A> { some: A }
interface Either<E, A> { error: E; value: A }
type EitherT<F extends Kind<Out<_>>, E, A> = F<Either<E, A>>;
interface Instance<F extends Kind<Out<_>, Out<_>>> { value: F<number, boolean> }
declare function infer<F extends Kind<Out<_>, Out<_>>, E, A>(a: F<E, A>): Instance<F>;
declare const wrapped: EitherT<Option, string, number>;
const plain: Option<Either<string, number>> = wrapped;
const back: EitherT<Option, string, number> = plain;
interface Same { value: EitherT<Option, string, number> }
interface Same { value: Option<Either<string, number>> }
export const inferred = infer(wrapped);
const check: Instance<EitherT<Option, _, _>> = inferred;
export function merge<F extends Kind<Out<_>>, E, E1, B>(a: EitherT<F, E, B>, b: EitherT<F, E1, B>, flag: boolean) {
    const instance: Instance<EitherT<F, _, _>> = infer(a);
    return flag ? a : b;
}


//// [hktTransparentAlias.js]
const plain = wrapped;
const back = plain;
export const inferred = infer(wrapped);
const check = inferred;
export function merge(a, b, flag) {
    const instance = infer(a);
    return flag ? a : b;
}


//// [hktTransparentAlias.d.ts]
interface Option<A> {
    some: A;
}
interface Either<E, A> {
    error: E;
    value: A;
}
type EitherT<F extends Kind<Out<_>>, E, A> = F<Either<E, A>>;
interface Instance<F extends Kind<Out<_>, Out<_>>> {
    value: F<number, boolean>;
}
export declare const inferred: Instance<EitherT<Option, _, _>>;
export declare function merge<F extends Kind<Out<_>>, E, E1, B>(a: EitherT<F, E, B>, b: EitherT<F, E1, B>, flag: boolean): F<Either<E, B> | Either<E1, B>>;
export {};
