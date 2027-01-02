//// [tests/cases/compiler/neoscriptSourceMaps.ts] ////

//// [neoscriptSourceMaps.ts]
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


//// [neoscriptSourceMaps.js]
"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.lazyVal = exports.derived = exports.done = exports.piped = exports.sum = exports.staticVal = exports.got = exports.mapped = exports.answer = void 0;
exports.map = map;
exports.flatMap = flatMap;
exports.item = item;
exports.add = add;
exports.withLazy = withLazy;
exports.countDown = countDown;
function neoscript_map_1() {
    return map;
}
function neoscript_item_1() {
    return item;
}
function neoscript_answer_1() {
    return exports.answer;
}
function neoscript_add_1() {
    return add;
}
/** @@ fluent test/Box map */
function map(self, f) {
    return { value: f(self.value) };
}
/** @@ fluent test/Box flatMap */
function flatMap(self, f) {
    return f(self.value);
}
/** @@ getter test/Box item */
function item(self) {
    return self.value;
}
/** @@ static test/BoxOps answer */
exports.answer = 42;
/** @@ operator test/Box + */
function add(left, right) {
    return { value: left.value + right.value };
}
function withLazy(fn) {
    return fn();
}
const box = { value: 1 };
exports.mapped = neoscript_map_1()(box, n => n + 1);
exports.got = neoscript_item_1()(box);
exports.staticVal = (neoscript_answer_1());
exports.sum = neoscript_add_1()(box, box);
exports.piped = ((pipe_1, pipe_2, pipe_3) => pipe_3(pipe_2(pipe_1)))(1, n => n + 1, n => n * 2);
exports.done = (neoscript_map_1()(box, n => n + 1));
exports.derived = { "ok": "yes" };
exports.lazyVal = withLazy(() => 1 + 2);
/** @@ tailRec */
function countDown(n, acc) {
    let n_1 = n, acc_1 = acc;
    tailRec_1: while (true) {
        let n_2 = n_1, acc_2 = acc_1;
        if (n_2 <= 0) {
            return acc_2;
        }
        {
            const next_1 = n_2 - 1;
            const next_2 = acc_2 + n_2;
            n_1 = next_1;
            acc_1 = next_2;
            continue tailRec_1;
        }
        return;
    }
}
//# sourceMappingURL=neoscriptSourceMaps.js.map