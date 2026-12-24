//// [tests/cases/compiler/hktStage1.ts] ////

//// [hktStage1.ts]
export interface Box<A> {
    value: A;
}

export interface DefaultBox<A = string> {
    value: A;
}

export type Wrap<A> = {
    wrapped: A;
};

export type Apply<F extends Kind<_>, A> = F<A>;

export type AppliedBox = Apply<Box, number>;
export type AppliedArray = Apply<Array, string>;
export type AppliedWrap = Apply<Wrap, boolean>;
export type AppliedDefaultBox = Apply<DefaultBox, number>;

// Bare generic with default in ordinary position still fills its default.
export const defaultBox: DefaultBox = { value: "hello" };

export const appliedBox: AppliedBox = { value: 42 };
export const appliedArray: AppliedArray = ["a", "b"];
export const appliedWrap: AppliedWrap = { wrapped: true };
export const appliedDefaultBox: AppliedDefaultBox = { value: 1 };

export interface Functor<F extends Kind<_>> {
    map<A, B>(fa: F<A>, f: (a: A) => B): F<B>;
}

// Passing a constructor parameter to another constructor parameter.
export interface Monad<F extends Kind<_>> extends Functor<F> {
    of<A>(a: A): F<A>;
}

export declare const boxFunctor: Functor<Box>;
export const mappedBox = boxFunctor.map({ value: 42 }, n => String(n));

export declare const arrayFunctor: Functor<Array>;
export const mappedArray = arrayFunctor.map([1, 2, 3], n => String(n));

// Preserving kind parameter constraints in declaration emit.
export interface ConstrainedFunctor<F extends Kind<number>> {
    id<A extends number>(fa: F<A>): F<A>;
}


//// [hktStage1.js]
// Bare generic with default in ordinary position still fills its default.
export const defaultBox = { value: "hello" };
export const appliedBox = { value: 42 };
export const appliedArray = ["a", "b"];
export const appliedWrap = { wrapped: true };
export const appliedDefaultBox = { value: 1 };
export const mappedBox = boxFunctor.map({ value: 42 }, n => String(n));
export const mappedArray = arrayFunctor.map([1, 2, 3], n => String(n));


//// [hktStage1.d.ts]
export interface Box<A> {
    value: A;
}
export interface DefaultBox<A = string> {
    value: A;
}
export type Wrap<A> = {
    wrapped: A;
};
export type Apply<F extends Kind<_>, A> = F<A>;
export type AppliedBox = Apply<Box, number>;
export type AppliedArray = Apply<Array, string>;
export type AppliedWrap = Apply<Wrap, boolean>;
export type AppliedDefaultBox = Apply<DefaultBox, number>;
export declare const defaultBox: DefaultBox;
export declare const appliedBox: AppliedBox;
export declare const appliedArray: AppliedArray;
export declare const appliedWrap: AppliedWrap;
export declare const appliedDefaultBox: AppliedDefaultBox;
export interface Functor<F extends Kind<_>> {
    map<A, B>(fa: F<A>, f: (a: A) => B): F<B>;
}
export interface Monad<F extends Kind<_>> extends Functor<F> {
    of<A>(a: A): F<A>;
}
export declare const boxFunctor: Functor<Box>;
export declare const mappedBox: Box<string>;
export declare const arrayFunctor: Functor<Array>;
export declare const mappedArray: string[];
export interface ConstrainedFunctor<F extends Kind<number>> {
    id<A extends number>(fa: F<A>): F<A>;
}
