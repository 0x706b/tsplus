// @strict: true
// @target: es2020
// @module: commonjs, esnext
// @declaration: true

// @filename: lib.ts
export interface Box<T> { value: T }
export function map<T, U>(self: Box<T>, f: (value: T) => U): Box<U> {
    return { value: f(self.value) };
}

// @filename: main.ts
import { map } from "./lib.js";
export const result = map({ value: 2 }, n => n + 1);
const n: number = result.value;
// @ts-expect-error result.value is number, not string
const s: string = result.value;
