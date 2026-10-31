/** @tsplus type tsplus/LazyArgument */
export interface LazyArgument<A> { (): A }
function pick(a: LazyArgument<number>, flag: "lazy"): string;
function pick(a: number, flag: "eager"): string;
function pick(a: any, flag: any): string { return typeof a }
export const result = pick(1, "eager");
