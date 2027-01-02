/**
 * Ordering result returned by `Ord.compare`.
 * `-1` means less than, `0` means equal, and `1` means greater than.
 */
export type Ordering = -1 | 0 | 1;

/**
 * A thunk parameter type recognized by neoscript as a lazy argument.
 * Callers can pass a plain expression and the compiler wraps it in `() => expr`.
 *
 * @@ type neoscript/LazyArgument
 */
export interface Lazy<A> {
    (): A;
}

/**
 * Returns its argument unchanged. Rewritten away at compile time by neoscript.
 *
 * @@ macro identity
 */
export function identity<A>(value: A): A {
    return value;
}

/**
 * Pipes a value left-to-right through a sequence of unary functions.
 * Rewritten to direct nested calls at compile time by neoscript.
 *
 * @@ macro pipe
 */
export function pipe<A>(a: A): A;
export function pipe<A, B>(a: A, ab: (a: A) => B): B;
export function pipe<A, B, C>(a: A, ab: (a: A) => B, bc: (b: B) => C): C;
export function pipe<A, B, C, D>(
    a: A,
    ab: (a: A) => B,
    bc: (b: B) => C,
    cd: (c: C) => D,
): D;
export function pipe<A, B, C, D, E>(
    a: A,
    ab: (a: A) => B,
    bc: (b: B) => C,
    cd: (c: C) => D,
    de: (d: D) => E,
): E;
export function pipe<A, B, C, D, E, F>(
    a: A,
    ab: (a: A) => B,
    bc: (b: B) => C,
    cd: (c: C) => D,
    de: (d: D) => E,
    ef: (e: E) => F,
): F;
export function pipe(a: unknown, ...fns: ReadonlyArray<(x: unknown) => unknown>): unknown {
    let acc = a;
    for (const fn of fns) {
        acc = fn(acc);
    }
    return acc;
}
