// @strict: true
// @target: es2020
// @module: esnext
// @declaration: true
// @neoscriptEnabled: true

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
