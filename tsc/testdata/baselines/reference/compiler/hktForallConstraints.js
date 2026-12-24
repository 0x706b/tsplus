//// [tests/cases/compiler/hktForallConstraints.ts] ////

//// [hktForallConstraints.ts]
interface EitherT<F extends Kind<Out<_>>, E, A> { value: F<A>; error: E }
interface Monad<F extends Kind<_>> { pure<A>(a: A): F<A> }
declare const invalid: Monad<EitherT<Forall, string, _>>;

interface Dep<A, B extends A, C> { key: B; value: C }
interface Functor<F extends Kind<_>> { map<X, Y>(x: F<X>, f: (x: X) => Y): F<Y> }
interface Binary<F extends Kind<_, _>> {}
declare const d: Functor<Dep<string, Forall, _>>;
const valid: Functor<Dep<string, "hi", _>> = d;
const bad: Functor<Dep<string, number, _>> = d;
export const map = d.map;

type My<T> = Functor<Dep<T, Forall, _>>;
declare const strings: My<string>, numbers: My<number>;
export const stringMap = strings.map;
export const numberMap = numbers.map;
stringMap({ key: "ok", value: 1 }, x => x);
stringMap({ key: 1, value: 1 }, x => x);
numberMap({ key: 1, value: 1 }, x => x);
numberMap({ key: "bad", value: 1 }, x => x);

type Reverse<T> = Functor<Dep<T, Forall, _>>;
declare const first: Reverse<number>, second: Reverse<string>;
export const firstMap = first.map;
export const secondMap = second.map;

declare const open: Binary<Dep<_, Forall, _>>;
declare const dependent: Functor<Dep<Forall, Forall, _>>;


//// [hktForallConstraints.js]
const valid = d;
const bad = d;
export const map = d.map;
export const stringMap = strings.map;
export const numberMap = numbers.map;
stringMap({ key: "ok", value: 1 }, x => x);
stringMap({ key: 1, value: 1 }, x => x);
numberMap({ key: 1, value: 1 }, x => x);
numberMap({ key: "bad", value: 1 }, x => x);
export const firstMap = first.map;
export const secondMap = second.map;


//// [hktForallConstraints.d.ts]
interface Dep<A, B extends A, C> {
    key: B;
    value: C;
}
export declare const map: <B extends string, X, Y>(x: Dep<string, B, X>, f: (x: X) => Y) => Dep<string, B, Y>;
export declare const stringMap: <B extends string, X, Y>(x: Dep<string, B, X>, f: (x: X) => Y) => Dep<string, B, Y>;
export declare const numberMap: <B extends number, X, Y>(x: Dep<number, B, X>, f: (x: X) => Y) => Dep<number, B, Y>;
export declare const firstMap: <B extends number, X, Y>(x: Dep<number, B, X>, f: (x: X) => Y) => Dep<number, B, Y>;
export declare const secondMap: <B extends string, X, Y>(x: Dep<string, B, X>, f: (x: X) => Y) => Dep<string, B, Y>;
export {};
