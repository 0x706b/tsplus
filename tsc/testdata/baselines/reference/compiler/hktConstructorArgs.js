//// [tests/cases/compiler/hktConstructorArgs.ts] ////

//// [hktConstructorArgs.ts]
interface Option<A> { readonly some: A }
interface Either<E, A> { readonly left: E; readonly right: A }
interface EitherT<F extends Kind<_>, E, A> { readonly value: F<Either<E, A>> }
interface Monad<F extends Kind<_>> { readonly value: F<boolean> }
interface Bifunctor<B extends Kind<_, _>> { readonly value: B<string, boolean> }

export declare const option: Monad<EitherT<Option, string, _>>;
export declare const stacked: Monad<EitherT<Either<number, _>, string, _>>;
export declare const binary: Bifunctor<EitherT<Option, _, _>>;
export declare function transformer<F extends Kind<_>, E>(base: Monad<F>): Monad<EitherT<F, E, _>>;

declare function unary<G extends Kind<_>, A>(value: G<A>): [Monad<G>, A];
declare function pair<B extends Kind<_, _>, E, A>(value: B<E, A>): [Bifunctor<B>, E, A];
declare const value: EitherT<Option, string, number>;
export const inferredUnary = unary(value);
export const inferredBinary = pair(value);


//// [hktConstructorArgs.js]
export const inferredUnary = unary(value);
export const inferredBinary = pair(value);


//// [hktConstructorArgs.d.ts]
interface Option<A> {
    readonly some: A;
}
interface Either<E, A> {
    readonly left: E;
    readonly right: A;
}
interface EitherT<F extends Kind<_>, E, A> {
    readonly value: F<Either<E, A>>;
}
interface Monad<F extends Kind<_>> {
    readonly value: F<boolean>;
}
interface Bifunctor<B extends Kind<_, _>> {
    readonly value: B<string, boolean>;
}
export declare const option: Monad<EitherT<Option, string, _>>;
export declare const stacked: Monad<EitherT<Either<number, _>, string, _>>;
export declare const binary: Bifunctor<EitherT<Option, _, _>>;
export declare function transformer<F extends Kind<_>, E>(base: Monad<F>): Monad<EitherT<F, E, _>>;
export declare const inferredUnary: [Monad<EitherT<Option, string, _>>, number];
export declare const inferredBinary: [Bifunctor<EitherT<Option, _, _>>, string, number];
export {};
