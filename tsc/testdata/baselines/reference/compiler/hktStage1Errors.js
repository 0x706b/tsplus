//// [tests/cases/compiler/hktStage1Errors.ts] ////

//// [hktStage1Errors.ts]
export interface Box<A> {
    value: A;
}

export interface Either<E, A> {
    left?: E;
    right?: A;
}

export interface Plain {
    x: number;
}

export interface Functor<F extends Kind<_>> {
    map<A, B>(fa: F<A>, f: (a: A) => B): F<B>;
}

// Ordinary bare generic still requires type arguments (TS2314).
export type BareBox = Box;

// Arity mismatch: Either takes 2 arguments, F expects 1 (TS50259).
export type BadArity = Functor<Either>;

// Non-constructors rejected (TS50260).
export type BadPrimitive = Functor<number>;
export type BadNonGeneric = Functor<Plain>;

// Wrong application arity on constructor parameter (TS2314).
export type BadApply<F extends Kind<_>, A, B> = F<A, B>;

// Recursive alias with deferred application should terminate cleanly.
export type Rec<F extends Kind<_>, A> = Rec<F, F<A>>;
export type RecBox = Rec<Box, number>;


//// [hktStage1Errors.js]
export {};
