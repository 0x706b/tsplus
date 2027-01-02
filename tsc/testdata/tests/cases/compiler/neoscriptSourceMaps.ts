// @sourceMap: true
// @neoscriptEnabled: true
// @target: es2020
// @strict: true
// @module: commonjs, esnext

/** @@ type test/Box
 * @@ companion test/BoxOps
 */
export interface Box<A> {
    readonly value: A;
}

/** @@ fluent test/Box map */
export function map<A, B>(self: Box<A>, f: (a: A) => B): Box<B> {
    return { value: f(self.value) };
}

/** @@ fluent test/Box flatMap */
export function flatMap<A, B>(self: Box<A>, f: (a: A) => Box<B>): Box<B> {
    return f(self.value);
}

/** @@ getter test/Box item */
export function item<A>(self: Box<A>): A {
    return self.value;
}

/** @@ static test/BoxOps answer */
export const answer = 42;

/** @@ operator test/Box + */
export function add(left: Box<number>, right: Box<number>): Box<number> {
    return { value: left.value + right.value };
}

/** @@ type neoscript/LazyArgument */
export interface LazyArgument<A> {
    (): A;
}

export function withLazy(fn: LazyArgument<number>): number {
    return fn();
}

/** @@ macro pipe */
export declare function pipe<A, B, C>(a: A, f: (a: A) => B, g: (b: B) => C): C;

/** @@ macro Do */
export declare function Do<A>(f: ($: {
    /** @@ macro Bind */
    <X>(a: X): X;
}) => A): A;

const box: Box<number> = { value: 1 };
export const mapped = box.map(n => n + 1);
export const got = box.item;
export const staticVal = Box.answer;
export const sum = box + box;
export const piped = pipe(1, n => n + 1, n => n * 2);
export const done = Do($ => {
    const n = $(box);
    return n + 1;
});
export const derived = Derive<{ ok: "yes" }>();
export const lazyVal = withLazy(1 + 2);

/** @@ tailRec */
export function countDown(n: number, acc: number): number {
    if (n <= 0) {
        return acc;
    }
    return countDown(n - 1, acc + n);
}
