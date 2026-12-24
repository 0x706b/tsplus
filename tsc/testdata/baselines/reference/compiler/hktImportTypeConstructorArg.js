//// [tests/cases/compiler/hktImportTypeConstructorArg.ts] ////

//// [lib.ts]
export interface EitherT<F extends Kind<_>, E, A> { value: F<A>; error: E }

//// [main.ts]
interface Option<A> { value?: A }
interface Witness<F extends Kind<_>> { value: F<number> }
export declare const witness: Witness<import("./lib").EitherT<Option, string, _>>;


//// [lib.js]
export {};
//// [main.js]
export {};


//// [lib.d.ts]
export interface EitherT<F extends Kind<_>, E, A> {
    value: F<A>;
    error: E;
}
//// [main.d.ts]
interface Option<A> {
    value?: A;
}
interface Witness<F extends Kind<_>> {
    value: F<number>;
}
export declare const witness: Witness<import("./lib").EitherT<Option, string, _>>;
export {};
