//// [tests/cases/compiler/hktKindRecognition.ts] ////

//// [declared.ts]
export interface Kind<T> { value: T }
export interface Box<F extends Kind<number>> { item: F }
const box: Box<{ value: number }> = { item: { value: 1 } };

//// [imported.ts]
import type { Kind } from "./declared";
interface Box<F extends Kind<string>> { item: F }
const box: Box<{ value: string }> = { item: { value: "" } };

//// [qualified.ts]
import type * as ns from "./declared";
interface Box<F extends ns.Kind<number>> { item: F }
const box: Box<{ value: number }> = { item: { value: 1 } };
type Outside = Kind<number>;
interface Invalid<F extends Kind<Missing>> {}
interface Merged<F extends Kind<_, number>> {}
interface Merged<F extends Kind<_, number>> {}
interface Different<F extends Kind<number>> {}
interface Different<F extends Kind<string>> {}
interface Arity<F extends Kind<_>> {}
interface Arity<F extends Kind<_, _>> {}


//// [declared.js]
const box = { item: { value: 1 } };
export {};
//// [imported.js]
const box = { item: { value: "" } };
export {};
//// [qualified.js]
const box = { item: { value: 1 } };
export {};
