// @strict: true
// @target: es2020
// @module: commonjs, esnext
// @declaration: true
// @neoscriptEnabled: true

// @filename: lib.ts
/** @@ type integration/Box */
export interface Box<A> { readonly value: A }
/**
 * @@ fluent integration/Box map
 * @@ location "./lib.js"
 */
export function transform<A, B>(self: Box<A>, f: (a: A) => B): Box<B> {
    return { value: f(self.value) };
}
/**
 * @@ getter integration/Box item
 * @@ location "./lib.js"
 */
export function item<A>(self: Box<A>): A { return self.value; }
/** @@ type neoscript/LazyArgument */
export interface Lazy<A> { (): A }
export function evaluate<A>(a: Lazy<A>): A { return a(); }
export function evidence<A>(a: A, /** @@ auto */ label: "evidence"): [A, "evidence"] {
    return [a, label];
}
/** @@ macro identity */
export declare function identity<A>(a: A): A;
/** @@ tailRec */
export function countdown(n: number): number {
    const current = n;
    if (n === 0) return current;
    return countdown(n - 1);
}

// @filename: main.ts
import { Box, evaluate, evidence, identity, countdown } from "./lib.js";
const box: Box<number> = { value: 2 };
export const mapped = box.map(n => n.toFixed());
export const item = mapped.item;
export const lazy = evaluate(1 + box.item);
export const auto = evidence(identity(item));
export const derived = Derive<{ readonly label: "derived" }>();
export const recursive = countdown(100000);
