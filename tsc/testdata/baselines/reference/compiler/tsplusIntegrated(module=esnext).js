//// [tests/cases/compiler/tsplusIntegrated.ts] ////

//// [lib.ts]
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

//// [main.ts]
import { Box, evaluate, evidence, identity, countdown } from "./lib.js";
const box: Box<number> = { value: 2 };
export const mapped = box.map(n => n.toFixed());
export const item = mapped.item;
export const lazy = evaluate(1 + box.item);
export const auto = evidence(identity(item));
export const derived = Derive<{ readonly label: "derived" }>();
export const recursive = countdown(100000);


//// [lib.js]
/**
 * @tsplus fluent integration/Box map
 * @tsplus location "./lib.js"
 */
export function transform(self, f) {
    return { value: f(self.value) };
}
/**
 * @tsplus getter integration/Box item
 * @tsplus location "./lib.js"
 */
export function item(self) { return self.value; }
export function evaluate(a) { return a(); }
export function evidence(a, /** @tsplus auto */ label) {
    return [a, label];
}
/** @tsplus tailRec */
export function countdown(n) {
    let n_1 = n;
    tailRec_1: while (true) {
        const current = n_1;
        if (n_1 === 0)
            return current;
        {
            const next_1 = n_1 - 1;
            n_1 = next_1;
            continue tailRec_1;
        }
    }
}
//// [main.js]
import * as tsplus_module_1 from "./lib.js";
import { evaluate, evidence, countdown } from "./lib.js";
const box = { value: 2 };
export const mapped = tsplus_module_1.transform(box, n => n.toFixed());
export const item = tsplus_module_1.item(mapped);
export const lazy = evaluate(() => 1 + tsplus_module_1.item(box));
export const auto = evidence(item, "evidence");
export const derived = { "label": "derived" };
export const recursive = countdown(100000);


//// [lib.d.ts]
/** @tsplus type integration/Box */
export interface Box<A> {
    readonly value: A;
}
/**
 * @tsplus fluent integration/Box map
 * @tsplus location "./lib.js"
 */
export declare function transform<A, B>(self: Box<A>, f: (a: A) => B): Box<B>;
/**
 * @tsplus getter integration/Box item
 * @tsplus location "./lib.js"
 */
export declare function item<A>(self: Box<A>): A;
/** @tsplus type tsplus/LazyArgument */
export interface Lazy<A> {
    (): A;
}
export declare function evaluate<A>(a: Lazy<A>): A;
export declare function evidence<A>(a: A, /** @tsplus auto */ label: "evidence"): [A, "evidence"];
/** @tsplus macro identity */
export declare function identity<A>(a: A): A;
/** @tsplus tailRec */
export declare function countdown(n: number): number;
//// [main.d.ts]
import { Box } from "./lib.js";
export declare const mapped: Box<string>;
export declare const item: string;
export declare const lazy: number;
export declare const auto: [string, "evidence"];
export declare const derived: {
    readonly label: "derived";
};
export declare const recursive: number;
