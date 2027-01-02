// @target: esnext
// @module: esnext
// @moduleResolution: bundler
// @strict: true
// @declaration: true
// @neoscriptEnabled: true

// @filename: lib.ts
/** @@ companion QualifiedBoxOps */
export interface Box<A> { value: A }
/** @@ static QualifiedBoxOps __call
 * @@ static QualifiedBoxOps make
 * @@ location "./lib.js"
 */
export function make<A>(value: { initial: A; combine: (left: A, right: A) => A }): Box<A> {
    return { value: value.combine(value.initial, value.initial) };
}
/** @@ static QualifiedBoxOps empty
 * @@ location "./lib.js"
 */
export const empty: Box<number> = { value: 0 };

// @filename: barrel.ts
export * as Nested from "./lib.js";

// @filename: main.ts
import { Box } from "./lib.js";
import * as P from "./lib.js";
import * as B from "./barrel.js";
import type * as T from "./lib.js";

export const named = Box<number>({ initial: 1, combine: (left, right) => left + right });
export const explicit = P.Box<number>({ initial: 1, combine: (left, right) => left + right });
export const inferred = P.Box({ initial: "a", combine: (left, right) => left + right });
export const nested = B.Nested.Box.empty;
export const makeBox = P.Box.make;
export const staticCall = P.Box.make({ initial: true, combine: (left, right) => left && right });
export const typeOnly = T.Box<number>({ initial: 1, combine: (left, right) => left + right });
