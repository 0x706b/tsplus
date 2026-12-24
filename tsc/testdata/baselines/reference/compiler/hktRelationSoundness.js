//// [tests/cases/compiler/hktRelationSoundness.ts] ////

//// [hktRelationSoundness.ts]
function widen<F extends Kind<_>>(value: F<'foo'>): F<string> { return value; }
type Pair<A, B extends A> = [A, B];
type Apply<F extends Kind<_, _>> = F<number, string>;
type ApplyOne<F extends Kind<_>> = F<number>;
type Invalid = Apply<Pair>;
type InvalidFixed = ApplyOne<Pair<_, string>>;
type ValidFixed = ApplyOne<Pair<unknown, _>>;
type InvalidBound = ApplyOne<Pair<string, _>>;
interface A<T> { value: T }
interface B<T> { value: T }
interface Functor<F extends Kind<_>> { get(): F<number> }
interface Monad<F extends Kind<_>> extends Functor<F> { name: string }
declare const monad: Monad<A>;
const valid: Functor<A> = monad;
const invalid: Functor<B> = monad;
const literal: Functor<A> = { get: () => ({ value: 1 }) };
interface Unrelated { get(): A<number> }
declare const unrelated: Unrelated;
const noBase: Functor<A> = unrelated;


//// [hktRelationSoundness.js]
"use strict";
function widen(value) { return value; }
const valid = monad;
const invalid = monad;
const literal = { get: () => ({ value: 1 }) };
const noBase = unrelated;
