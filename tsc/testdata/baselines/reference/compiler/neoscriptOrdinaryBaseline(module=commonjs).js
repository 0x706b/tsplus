//// [tests/cases/compiler/neoscriptOrdinaryBaseline.ts] ////

//// [lib.ts]
export interface Box<T> { value: T }
export function map<T, U>(self: Box<T>, f: (value: T) => U): Box<U> {
    return { value: f(self.value) };
}

//// [main.ts]
import { map } from "./lib.js";
export const result = map({ value: 2 }, n => n + 1);
const n: number = result.value;
// @ts-expect-error result.value is number, not string
const s: string = result.value;


//// [lib.js]
"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.map = map;
function map(self, f) {
    return { value: f(self.value) };
}
//// [main.js]
"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.result = void 0;
const lib_js_1 = require("./lib.js");
exports.result = (0, lib_js_1.map)({ value: 2 }, n => n + 1);
const n = exports.result.value;
// @ts-expect-error result.value is number, not string
const s = exports.result.value;


//// [lib.d.ts]
export interface Box<T> {
    value: T;
}
export declare function map<T, U>(self: Box<T>, f: (value: T) => U): Box<U>;
//// [main.d.ts]
export declare const result: import("./lib.js").Box<number>;
