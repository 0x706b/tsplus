//// [tests/cases/compiler/neoscriptIntegratedErrors.ts] ////

//// [neoscriptIntegratedErrors.ts]
/** @@ type integration/Box */
export interface Box { readonly value: number }
/** @@ getter integration/Box item */
export function item(self: Box): number { return self.value; }
/** @@ pipeable integration/Box invalid */
export const invalid: { (n: number): (self: Box, extra: number) => number } =
    n => (self, extra) => self.value + n + extra;
const box: Box = { value: 1 };
box.item = 2;
export const bad = box.invalid(2, 3);
export const missing = Derive<number>();
/** @@ tailRec */
export function nonTail(n: number): number {
    if (n === 0) return n;
    return 1 + nonTail(n - 1);
}


//// [neoscriptIntegratedErrors.js]
/** @@ getter integration/Box item */
export function item(self) { return self.value; }
/** @@ pipeable integration/Box invalid */
export const invalid = n => (self, extra) => self.value + n + extra;
const box = { value: 1 };
box.item = 2;
export const bad = box.invalid(2, 3);
export const missing = (() => {
    throw new Error("Cannot derive neoscript evidence");
})();
/** @@ tailRec */
export function nonTail(n) {
    if (n === 0)
        return n;
    return 1 + nonTail(n - 1);
}
