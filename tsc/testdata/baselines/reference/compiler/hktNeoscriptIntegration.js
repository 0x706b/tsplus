//// [tests/cases/compiler/hktNeoscriptIntegration.ts] ////

//// [hktNeoscriptIntegration.ts]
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


//// [hktNeoscriptIntegration.js]
"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.result = exports.ruleResult = exports.partialResults = exports.Either = exports.numberShow = exports.unified = exports.sum = exports.concrete = void 0;
exports.contents = contents;
exports.map = map;
exports.flatMap = flatMap;
exports.add = add;
exports.deferred = deferred;
exports.invalid = invalid;
exports.wrongArity = wrongArity;
exports.functor = functor;
exports.uninferred = uninferred;
exports.show = show;
exports.constrained = constrained;
exports.mismatched = mismatched;
exports.deriveEitherMonad = deriveEitherMonad;
function neoscript_map_1() {
    return map;
}
function neoscript_contents_1() {
    return contents;
}
function neoscript_add_1() {
    return add;
}
function neoscript_flatMap_1() {
    return flatMap;
}
function neoscript_deriveEitherMonad_1() {
    return deriveEitherMonad;
}
function neoscript_functor_1() {
    return functor;
}
function neoscript_numberShow_1() {
    return exports.numberShow;
}
function neoscript_show_1() {
    return show;
}
function box(value) { return { value }; }
/** @@ getter global contents
 * @@ fluent global __call
 * @@ location "./hktNeoscriptIntegration.js"
 */
function contents(self) { return self.value; }
/** @@ fluent global map
 * @@ location "./hktNeoscriptIntegration.js"
 */
function map(self, f) {
    return box(f(contents(self)));
}
/** @@ fluent global flatMap
 * @@ location "./hktNeoscriptIntegration.js"
 */
function flatMap(self, f) {
    return f(contents(self));
}
/** @@ operator Box +
 * @@ location "./hktNeoscriptIntegration.js"
 */
function add(left, right) {
    return box(contents(left) + contents(right));
}
function deferred(x) {
    const mapped = neoscript_map_1()(x, n => n + 1);
    return neoscript_map_1()(mapped, n => n + neoscript_contents_1()(x) + neoscript_contents_1()(x));
}
const x = box(2);
exports.concrete = neoscript_map_1()(x, n => n * 3);
exports.sum = neoscript_add_1()(x, box(3));
exports.unified = Math.random() < 0 ? box("s") : box(4);
/** @@ derive Functor<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
function invalid(...args) { throw new Error(); }
/** @@ derive Functor<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
function wrongArity(...args) { throw new Error(); }
/** @@ derive Functor[Box]<_> 1
 * @@ location "./hktNeoscriptIntegration.js"
 */
function functor(...args) { return { lift: n => box(n) }; }
/** @@ implicit
 * @@ location "./hktNeoscriptIntegration.js"
 */
exports.numberShow = { show: n => "n" + n };
/** @@ derive Show<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
function uninferred(...args) { throw new Error(); }
/** @@ derive Show<_> 1
 * @@ location "./hktNeoscriptIntegration.js"
 */
function show(...args) {
    return { show: a => args[1].show(contents(a)) };
}
exports.Either = {
    right(value) { return { value }; },
    left(error) { return { error, get value() { throw error; } }; }
};
const mappedEither = neoscript_map_1()(exports.Either.right(21), n => n + 1);
const input = exports.Either.right(21);
const chained = neoscript_flatMap_1()(input, (n) => n > 0 ? exports.Either.right(n * 2) : exports.Either.left("negative"));
function liftA2(fa, fb, f) {
    return map(fa, a => f(a, contents(fb)));
}
const combined = liftA2(input, input, (a, b) => a + b);
const bound = neoscript_map_1()(input, n => n + 1);
exports.partialResults = [mappedEither.value, chained.value, combined.value, bound.value];
/** @@ derive std/Monad[std/Either]<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
function constrained(...args) { throw new Error(); }
/** @@ derive std/Monad[std/Either]<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
function mismatched(...args) { throw new Error(); }
/** @@ derive std/Monad[std/Either]<_> 1
 * @@ location "./hktNeoscriptIntegration.js"
 */
function deriveEitherMonad(...args) {
    return { name: "rule", lift: n => ({ value: n }) };
}
exports.ruleResult = neoscript_deriveEitherMonad_1()().name;
const instance = neoscript_functor_1()();
const evidence = neoscript_show_1()(neoscript_functor_1()(), neoscript_numberShow_1());
exports.result = [exports.concrete.value, deferred(x).value, exports.sum.value, exports.unified.value, evidence.show(instance.lift(8))];


//// [hktNeoscriptIntegration.d.ts]
/** @@ type Box
 * @@ derive nominal
 */
export interface Box<A> {
    value: A;
}
/** @@ getter global contents
 * @@ fluent global __call
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function contents<F extends Kind<_>, A>(self: F<A>): A;
/** @@ fluent global map
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function map<F extends Kind<_>, A, B>(self: F<A>, f: (a: A) => B): F<B>;
/** @@ fluent global flatMap
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function flatMap<F extends Kind<_>, A, B>(self: F<A>, f: (a: A) => F<B>): F<B>;
/** @@ operator Box +
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function add<F extends Kind<_>>(left: F<number>, right: F<number>): F<number>;
/** @@ unify Box
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function unify<F extends Kind<_>, A>(self: F<A>): F<A>;
export declare function deferred<G extends Kind<_>>(x: G<number>): G<number>;
export declare const concrete: Box<number>;
export declare const sum: Box<number>;
export declare const unified: Box<string | number>;
/** @@ type Functor
 * @@ derive nominal
 */
export interface Functor<F extends Kind<_>> {
    lift: (n: number) => F<number>;
}
/** @@ derive Functor<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function invalid<A>(...args: []): Functor<Box>;
/** @@ derive Functor<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function wrongArity<F extends Kind<_, _>>(...args: []): Functor<Box>;
/** @@ derive Functor[Box]<_> 1
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function functor<F extends Kind<_>>(...args: []): Functor<F>;
/** @@ type Show
 * @@ derive nominal
 */
export interface Show<A> {
    show: (a: A) => string;
}
/** @@ implicit
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare const numberShow: Show<number>;
/** @@ derive Show<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function uninferred<F extends Kind<_>, A>(...args: []): Show<A>;
/** @@ derive Show<_> 1
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function show<F extends Kind<_>, A>(...args: [Functor<F>, Show<A>]): Show<F<A>>;
/** @@ type std/Either
 * @@ derive nominal
 */
export interface Either<E, A> {
    error?: E;
    value: A;
}
export declare const Either: {
    right<A>(value: A): Either<never, A>;
    left<E>(error: E): Either<E, never>;
};
export declare const partialResults: number[];
/** @@ type std/Monad
 * @@ derive nominal
 */
export interface Monad<F extends Kind<_>> extends Functor<F> {
    name: string;
}
/** @@ derive std/Monad[std/Either]<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function constrained<E extends number>(...args: []): Monad<Either<E, _>>;
/** @@ derive std/Monad[std/Either]<_> 0
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function mismatched<E>(...args: []): Monad<Either<_, E>>;
/** @@ derive std/Monad[std/Either]<_> 1
 * @@ location "./hktNeoscriptIntegration.js"
 */
export declare function deriveEitherMonad<E extends string>(...args: []): Monad<Either<E, _>>;
export declare const ruleResult: string;
export declare const result: (string | number)[];
