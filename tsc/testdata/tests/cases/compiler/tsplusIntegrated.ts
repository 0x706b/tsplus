// @strict: true
// @target: es2020
// @module: commonjs, esnext
// @declaration: true
// @tsPlusEnabled: true

// @filename: lib.ts
/** @tsplus type integration/Box */
export interface Box<A> { readonly value: A }
/**
 * @tsplus fluent integration/Box map
 * @tsplus location "./lib.js"
 */
export function transform<A, B>(self: Box<A>, f: (a: A) => B): Box<B> {
    return { value: f(self.value) };
}
/**
 * @tsplus getter integration/Box item
 * @tsplus location "./lib.js"
 */
export function item<A>(self: Box<A>): A { return self.value; }
/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A> { (): A }
export function evaluate<A>(a: Lazy<A>): A { return a(); }
export function evidence<A>(a: A, /** @tsplus auto */ label: "evidence"): [A, "evidence"] {
    return [a, label];
}
/** @tsplus macro identity */
export declare function identity<A>(a: A): A;
/** @tsplus tailRec */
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
