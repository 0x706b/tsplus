//// [tests/cases/compiler/neoscriptCompanionQualified.ts] ////

//// [lib.ts]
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

//// [barrel.ts]
export * as Nested from "./lib.js";

//// [main.ts]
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


//// [lib.js]
/** @@ static QualifiedBoxOps __call
 * @@ static QualifiedBoxOps make
 * @@ location "./lib.js"
 */
export function make(value) {
    return { value: value.combine(value.initial, value.initial) };
}
/** @@ static QualifiedBoxOps empty
 * @@ location "./lib.js"
 */
export const empty = { value: 0 };
//// [barrel.js]
export * as Nested from "./lib.js";
//// [main.js]
function neoscript_module_1() {
    return P;
}
import * as P from "./lib.js";
export const named = neoscript_module_1().make({ initial: 1, combine: (left, right) => left + right });
export const explicit = neoscript_module_1().make({ initial: 1, combine: (left, right) => left + right });
export const inferred = neoscript_module_1().make({ initial: "a", combine: (left, right) => left + right });
export const nested = neoscript_module_1().empty;
export const makeBox = neoscript_module_1().make;
export const staticCall = neoscript_module_1().make({ initial: true, combine: (left, right) => left && right });
export const typeOnly = neoscript_module_1().make({ initial: 1, combine: (left, right) => left + right });


//// [lib.d.ts]
/** @@ companion QualifiedBoxOps */
export interface Box<A> {
    value: A;
}
/** @@ static QualifiedBoxOps __call
 * @@ static QualifiedBoxOps make
 * @@ location "./lib.js"
 */
export declare function make<A>(value: {
    initial: A;
    combine: (left: A, right: A) => A;
}): Box<A>;
/** @@ static QualifiedBoxOps empty
 * @@ location "./lib.js"
 */
export declare const empty: Box<number>;
//// [barrel.d.ts]
export * as Nested from "./lib.js";
//// [main.d.ts]
import { Box } from "./lib.js";
import * as P from "./lib.js";
export declare const named: Box<number>;
export declare const explicit: Box<number>;
export declare const inferred: Box<string>;
export declare const nested: Box<number>;
export declare const makeBox: typeof P.make;
export declare const staticCall: Box<boolean>;
export declare const typeOnly: Box<number>;
