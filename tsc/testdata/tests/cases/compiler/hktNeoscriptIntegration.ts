// @experimentalHigherKindedTypes: true
// @neoscriptEnabled: true
// @strict: true
// @target: es2020
// @module: commonjs
// @declaration: true

/** @@ type Box
 * @@ derive nominal
 */
export interface Box<A> { value: A }
function box<A>(value: A): Box<A> { return { value }; }

/** @@ getter global contents
 * @@ fluent global __call
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function contents<F extends Kind<_>, A>(self: F<A>): A { return (self as any).value; }
/** @@ fluent global map
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function map<F extends Kind<_>, A, B>(self: F<A>, f: (a: A) => B): F<B> {
    return box(f(contents(self))) as any;
}
/** @@ fluent global flatMap
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function flatMap<F extends Kind<_>, A, B>(self: F<A>, f: (a: A) => F<B>): F<B> {
    return f(contents(self));
}
/** @@ operator Box +
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function add<F extends Kind<_>>(left: F<number>, right: F<number>): F<number> {
    return box(contents(left) + contents(right)) as any;
}
/** @@ unify Box
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function unify<F extends Kind<_>, A>(self: F<A>): F<A>;

export function deferred<G extends Kind<_>>(x: G<number>) {
    const mapped = x.map(n => n + 1);
    return Do($ => { const n = $(mapped); return n + x.contents + x(); });
}
const x = box(2);
export const concrete = Do($ => { const n = $(x); return n * 3; });
export const sum = x + box(3);
export const unified = Math.random() < 0 ? box("s") : box(4);

/** @@ type Functor
 * @@ derive nominal
 */
export interface Functor<F extends Kind<_>> { lift: (n: number) => F<number> }
/** @@ derive Functor<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function invalid<A>(...args: []): Functor<Box> { throw new Error(); }
/** @@ derive Functor<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function wrongArity<F extends Kind<_, _>>(...args: []): Functor<Box> { throw new Error(); }
/** @@ derive Functor[Box]<_> 1
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function functor<F extends Kind<_>>(...args: []): Functor<F> { return { lift: n => box(n) as any }; }
/** @@ type Show
 * @@ derive nominal
 */
export interface Show<A> { show: (a: A) => string }
/** @@ implicit
 * @@ location "./hktNeoscriptIntegration.js"
 */
export const numberShow: Show<number> = { show: n => "n" + n };
/** @@ derive Show<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function uninferred<F extends Kind<_>, A>(...args: []): Show<A> { throw new Error(); }
/** @@ derive Show<_> 1
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function show<F extends Kind<_>, A>(...args: [Functor<F>, Show<A>]): Show<F<A>> {
    return { show: a => args[1].show(contents(a)) };
}
/** @@ type std/Either
 * @@ derive nominal
 */
export interface Either<E, A> { error?: E; value: A }
export const Either = {
    right<A>(value: A): Either<never, A> { return { value }; },
    left<E>(error: E): Either<E, never> { return { error, get value(): never { throw error; } }; }
};
const mappedEither = Either.right(21).map(n => n + 1);
const input: Either<string, number> = Either.right(21);
const chained = input.flatMap((n): Either<string, number> => n > 0 ? Either.right(n * 2) : Either.left("negative"));
function liftA2<F extends Kind<_>, A, B, C>(fa: F<A>, fb: F<B>, f: (a: A, b: B) => C): F<C> {
    return map(fa, a => f(a, contents(fb)));
}
const combined = liftA2(input, input, (a, b) => a + b);
const bound = Do($ => { const n = $(input); return n + 1; });
export const partialResults = [mappedEither.value, chained.value, combined.value, bound.value];
/** @@ type std/Monad
 * @@ derive nominal
 */
export interface Monad<F extends Kind<_>> extends Functor<F> { name: string }
/** @@ derive std/Monad[std/Either]<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function constrained<E extends number>(...args: []): Monad<Either<E, _>> { throw new Error(); }
/** @@ derive std/Monad[std/Either]<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function mismatched<E>(...args: []): Monad<Either<_, E>> { throw new Error(); }
/** @@ derive std/Monad[std/Either]<_> 1
 * @@ location "./hktNeoscriptIntegration.js"
 */
export function deriveEitherMonad<E extends string>(...args: []): Monad<Either<E, _>> {
    return { name: "rule", lift: n => ({ value: n }) };
}
export const ruleResult = Derive<Monad<Either<string, _>>>().name;
const instance = Derive<Functor<Box>>();
const evidence = Derive<Show<Box<number>>>();
export const result = [concrete.value, deferred(x).value, sum.value, unified.value, evidence.show(instance.lift(8))];
