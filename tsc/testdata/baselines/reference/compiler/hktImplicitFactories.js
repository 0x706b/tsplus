//// [tests/cases/compiler/hktImplicitFactories.ts] ////

//// [hktImplicitFactories.ts]
/** @@ type std/Either
 * @@ derive nominal
 */
export interface Either<E, A> { error?: E; value: A }
/** @@ derive nominal */
export interface Functor<F extends Kind<_>> { id: number; lift(n: number): F<number> }
/** @@ derive nominal */
export interface Applicative<F extends Kind<_>> extends Functor<F> { pure: true }
/** @@ derive nominal */
export interface Monad<F extends Kind<_>> extends Applicative<F> { bind: true }
function monad(/** @@ auto */ ev: Monad<Either<string, _>>) { return ev.id; }
function applicative(/** @@ auto */ ev: Applicative<Either<string, _>>) { return ev.id; }
function functor(/** @@ auto */ ev: Functor<Either<string, _>>) { return ev.id; }
let calls = 0;
export const result = [
    Derive<Monad<Either<string, _>>>().id,
    Derive<Applicative<Either<string, _>>>().id,
    Derive<Functor<Either<string, _>>>().id,
    monad(), applicative(), functor()
];
/** @@ implicit
 * @@ location "./hktImplicitFactories.js"
 */
export function makeEitherMonad<E>(): Monad<Either<E, _>> {
    return { id: ++calls, lift: n => ({ value: n }), pure: true, bind: true };
}


//// [hktImplicitFactories.js]
"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.result = void 0;
exports.makeEitherMonad = makeEitherMonad;
function neoscript_makeEitherMonad_1() {
    return makeEitherMonad;
}
function monad(/** @@ auto */ ev) { return ev.id; }
function applicative(/** @@ auto */ ev) { return ev.id; }
function functor(/** @@ auto */ ev) { return ev.id; }
let calls = 0;
exports.result = [
    neoscript_makeEitherMonad_1()().id,
    neoscript_makeEitherMonad_1()().id,
    neoscript_makeEitherMonad_1()().id,
    monad(neoscript_makeEitherMonad_1()()), applicative(neoscript_makeEitherMonad_1()()), functor(neoscript_makeEitherMonad_1()())
];
/** @@ implicit
 * @@ location "./hktImplicitFactories.js"
 */
function makeEitherMonad() {
    return { id: ++calls, lift: n => ({ value: n }), pure: true, bind: true };
}
