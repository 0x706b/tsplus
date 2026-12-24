// @experimentalHigherKindedTypes: true
// @strict: true
// @declaration: true
// @module: esnext
// @moduleResolution: bundler

// @filename: lib.ts
export interface EitherT<F extends Kind<_>, E, A> { value: F<A>; error: E }

// @filename: main.ts
interface Option<A> { value?: A }
interface Witness<F extends Kind<_>> { value: F<number> }
export declare const witness: Witness<import("./lib").EitherT<Option, string, _>>;
