// @experimentalHigherKindedTypes: true
// @strict: true
// @declaration: true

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
