//// [tests/cases/compiler/hktPartialInference.ts] ////

//// [hktPartialInference.ts]
interface Either<E, A> { left: E; right: A }
interface Other<E, A> { left: E; right: A }
interface Monad<F extends Kind<_>> { value: F<boolean> }
declare function fixed<E>(m: Monad<Either<E, _>>): E;
declare function generic<F extends Kind<_, _>, E>(m: Monad<F<E, _>>): [E, F<E, number>];
declare const named: Monad<Either<string, _>>;
declare const other: Monad<Other<string, _>>;
declare const reversed: Monad<Either<_, string>>;
const inferred = fixed(named);
const differentSymbol = fixed(other);
const differentLayout = fixed(reversed);
function forward<G extends Kind<_, _>>(m: Monad<G<string, _>>) {
    return generic(m);
}

interface Functor<F extends Kind<_>> { map<A, B>(fa: F<A>, f: (a: A) => B): F<B> }
declare const either: Either<string, number>;
declare const left: Functor<Either<_, number>>;
declare const incompatible: Functor<Either<_, boolean>>;
declare function use<F extends Kind<_>, A>(fa: F<A>, ev: Functor<F>, extra?: A): A;
declare function first<F extends Kind<_>, A>(ev: Functor<F>, fa: F<A>): A;
const later = use(either, left);
const earlier = first(left, either);
declare const extra: string | Date;
const independent = use(either, left, extra);
use(either, incompatible);
first(incompatible, either);

interface Sink<in E, A> { consume: (e: E) => void; value: A }
declare const numeric: Either<number, number>;
declare const sinkX: Sink<{ x: number }, number>;
declare const sinkY: Sink<{ y: number }, number>;
declare function merge<F extends Kind<_>>(a: F<number>, b: F<number>): F<Date>;
const union = merge(either, numeric);
const intersection = merge(sinkX, sinkY);
declare function dictionaries<F extends Kind<_>>(a: Monad<F>, b: Monad<F>): F<Date>;
const layouts = dictionaries(named, reversed);
const symbols = dictionaries(named, other);

declare function consumers<F extends Kind<_>>(a: (m: F<number>) => void, b: (m: F<number>) => void): F<Date>;
const consumed = consumers((m: Either<{ x: number }, number>) => {}, (m: Either<{ y: number }, number>) => {});

interface Applicative<F extends Kind<_>> extends Functor<F> {}
interface Derived<F extends Kind<_>> extends Applicative<F> {}
declare const rightDerived: Derived<Either<string, _>>;
declare const leftDerived: Derived<Either<_, number>>;
declare function viaBase<F extends Kind<_>>(ev: Functor<F>): F<Date>;
const rightBase = viaBase(rightDerived);
const leftBase = viaBase(leftDerived);

declare class Base<F extends Kind<_>> { map<A, B>(fa: F<A>, f: (a: A) => B): F<B> }
declare class Middle<F extends Kind<_>> extends Base<F> {}
declare class Child<F extends Kind<_>> extends Middle<F> {}
declare function viaClass<F extends Kind<_>>(ev: Base<F>): F<Date>;
declare const rightChild: Child<Either<string, _>>;
declare const leftChild: Child<Either<_, number>>;
const rightClass = viaClass(rightChild);
const leftClass = viaClass(leftChild);

interface Ordinary<T> { value: T }
interface OrdinaryChild<T> extends Ordinary<T[]> {}
declare function ordinary<T>(ev: Ordinary<T>): T;
declare const child: OrdinaryChild<string>;
const control = ordinary(child);


//// [hktPartialInference.js]
"use strict";
const inferred = fixed(named);
const differentSymbol = fixed(other);
const differentLayout = fixed(reversed);
function forward(m) {
    return generic(m);
}
const later = use(either, left);
const earlier = first(left, either);
const independent = use(either, left, extra);
use(either, incompatible);
first(incompatible, either);
const union = merge(either, numeric);
const intersection = merge(sinkX, sinkY);
const layouts = dictionaries(named, reversed);
const symbols = dictionaries(named, other);
const consumed = consumers((m) => { }, (m) => { });
const rightBase = viaBase(rightDerived);
const leftBase = viaBase(leftDerived);
const rightClass = viaClass(rightChild);
const leftClass = viaClass(leftChild);
const control = ordinary(child);
