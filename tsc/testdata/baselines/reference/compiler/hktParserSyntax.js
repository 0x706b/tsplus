//// [tests/cases/compiler/hktParserSyntax.ts] ////

//// [hktParserSyntax.ts]
export interface Functor<F extends Kind<_>> {}
export interface Bifunctor<F extends Kind<_, _>> {}
export interface Constrained<F extends Kind<number>> {}
export interface NestedConstraint<F extends Kind<Array<number>>> {}
export type Apply<F extends Kind<_> = Array> = F<string>;
export class Container<F extends Kind<_>> {
    map<G extends Kind<_>>(value: G<number>): G<number> { return value; }
}
export interface Callable { <F extends Kind<_>>(value: F<number>): F<number>; }
export function identity<F extends Kind<_>>(value: F<number>) { return value; }


//// [hktParserSyntax.js]
export class Container {
    map(value) { return value; }
}
export function identity(value) { return value; }


//// [hktParserSyntax.d.ts]
export interface Functor<F extends Kind<_>> {
}
export interface Bifunctor<F extends Kind<_, _>> {
}
export interface Constrained<F extends Kind<number>> {
}
export interface NestedConstraint<F extends Kind<Array<number>>> {
}
export type Apply<F extends Kind<_> = Array> = F<string>;
export declare class Container<F extends Kind<_>> {
    map<G extends Kind<_>>(value: G<number>): G<number>;
}
export interface Callable {
    <F extends Kind<_>>(value: F<number>): F<number>;
}
export declare function identity<F extends Kind<_>>(value: F<number>): F<number>;
