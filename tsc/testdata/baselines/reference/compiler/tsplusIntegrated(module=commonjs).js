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
"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.transform = transform;
exports.item = item;
exports.evaluate = evaluate;
exports.evidence = evidence;
exports.countdown = countdown;
/**
 * @tsplus fluent integration/Box map
 * @tsplus location "./lib.js"
 */
function transform(self, f) {
    return { value: f(self.value) };
}
/**
 * @tsplus getter integration/Box item
 * @tsplus location "./lib.js"
 */
function item(self) { return self.value; }
function evaluate(a) { return a(); }
function evidence(a, /** @tsplus auto */ label) {
    return [a, label];
}
/** @tsplus tailRec */
function countdown(n) {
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
"use strict";
var __createBinding = (this && this.__createBinding) || (Object.create ? (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() { return m[k]; } };
    }
    Object.defineProperty(o, k2, desc);
}) : (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    o[k2] = m[k];
}));
var __setModuleDefault = (this && this.__setModuleDefault) || (Object.create ? (function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
}) : function(o, v) {
    o["default"] = v;
});
var __importStar = (this && this.__importStar) || (function () {
    var ownKeys = function(o) {
        ownKeys = Object.getOwnPropertyNames || function (o) {
            var ar = [];
            for (var k in o) if (Object.prototype.hasOwnProperty.call(o, k)) ar[ar.length] = k;
            return ar;
        };
        return ownKeys(o);
    };
    return function (mod) {
        if (mod && mod.__esModule) return mod;
        var result = {};
        if (mod != null) for (var k = ownKeys(mod), i = 0; i < k.length; i++) if (k[i] !== "default") __createBinding(result, mod, k[i]);
        __setModuleDefault(result, mod);
        return result;
    };
})();
Object.defineProperty(exports, "__esModule", { value: true });
exports.recursive = exports.derived = exports.auto = exports.lazy = exports.item = exports.mapped = void 0;
const tsplus_module_1 = __importStar(require("./lib.js"));
const lib_js_1 = require("./lib.js");
const box = { value: 2 };
exports.mapped = tsplus_module_1.transform(box, n => n.toFixed());
exports.item = tsplus_module_1.item(exports.mapped);
exports.lazy = (0, lib_js_1.evaluate)(() => 1 + tsplus_module_1.item(box));
exports.auto = (0, lib_js_1.evidence)(exports.item, "evidence");
exports.derived = { "label": "derived" };
exports.recursive = (0, lib_js_1.countdown)(100000);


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
