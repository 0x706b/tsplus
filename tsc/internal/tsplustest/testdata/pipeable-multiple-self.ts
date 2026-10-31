/** @tsplus type Box */
export interface Box { value: number }
/** @tsplus pipeable Box f */
export const f: { (n: number): (self: Box, extra: number) => number } =
    n => (self, extra) => self.value + n + extra;
export const result = ({ value: 1 } as Box).f(2, 3);
