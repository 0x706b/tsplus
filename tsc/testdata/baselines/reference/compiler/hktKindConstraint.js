//// [tests/cases/compiler/hktKindConstraint.ts] ////

//// [hktKindConstraint.ts]
export interface Box<F extends Kind<_> = Array> { value: F<number> }
export interface Pair<F extends Kind<_, Array<number>>> { value: F<string, number[]> }
export const identity = <F extends Kind<number>>(x: F<1>) => x;


//// [hktKindConstraint.js]
export const identity = (x) => x;


//// [hktKindConstraint.d.ts]
export interface Box<F extends Kind<_> = Array> {
    value: F<number>;
}
export interface Pair<F extends Kind<_, Array<number>>> {
    value: F<string, number[]>;
}
export declare const identity: <F extends Kind<number>>(x: F<1>) => F<1>;
