// @experimentalHigherKindedTypes: true
// @neoscriptEnabled: true
// @strict: true
// @target: es2020
// @module: commonjs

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
