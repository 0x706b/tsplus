//// [tests/cases/compiler/hktConstructorArgsMerge.ts] ////

//// [hktConstructorArgsMerge.ts]
export {};
interface Option<A> { readonly some: A }
interface Either<E, A> { readonly left: E; readonly right: A }
interface EitherT<F extends Kind<_>, E, A> { readonly value: F<Either<E, A>> }
declare function merge<G extends Kind<_>>(a: G<number>, b: G<number>): G<Date>;

declare const text: EitherT<Option, string, number>;
declare const numeric: EitherT<Option, number, number>;
declare const array: EitherT<Array, string, number>;
declare const left: EitherT<Either<string, _>, number, number>;
declare const right: EitherT<Either<boolean, _>, number, number>;
const ordinary = merge(text, numeric);
const nested = merge(left, right);
const incompatible = merge(text, array);

interface Sink<A> { consume: (value: A) => void }
interface Cell<A> extends Sink<A> { read: A }
declare const sinkX: EitherT<Sink, { x: string }, number>;
declare const sinkY: EitherT<Sink, { y: number }, number>;
const consumer = merge(sinkX, sinkY);
declare const cellX: EitherT<Cell, string, number>;
declare const cellY: EitherT<Cell, number, number>;
const invariant = merge(cellX, cellY);

interface Explicit<F extends Kind<_>, in out E> { readonly value: F<E> }
declare let wide: Explicit<Option, string | number>;
declare const narrow: Explicit<Option, string>;
wide = narrow;

function unknown<F extends Kind<_>, G extends Kind<_>>(a: EitherT<F, string, number>, b: EitherT<G, string, number>) {
    return merge(a, b);
}


//// [hktConstructorArgsMerge.js]
const ordinary = merge(text, numeric);
const nested = merge(left, right);
const incompatible = merge(text, array);
const consumer = merge(sinkX, sinkY);
const invariant = merge(cellX, cellY);
wide = narrow;
function unknown(a, b) {
    return merge(a, b);
}
export {};
