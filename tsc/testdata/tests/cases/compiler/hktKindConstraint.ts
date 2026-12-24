// @experimentalHigherKindedTypes: true
// @strict: true
// @declaration: true

export interface Box<F extends Kind<_> = Array> { value: F<number> }
export interface Pair<F extends Kind<_, Array<number>>> { value: F<string, number[]> }
export const identity = <F extends Kind<number>>(x: F<1>) => x;
