import type {
    Applicative,
    Foldable,
    Functor,
    Monad,
    Monoid,
    NumericFunctor,
} from "./typeclasses.js";

/**
 * Lifts a binary function into any `Applicative<F>`.
 */
export function liftA2<F extends Kind<_>, A, B, C>(
    fa: F<A>,
    fb: F<B>,
    f: (a: A, b: B) => C,
    /** @@ auto */ F: Applicative<F>,
): F<C> {
    return F.ap(
        F.map(fa, a => (b: B) => f(a, b)),
        fb,
    );
}

/**
 * Lifts a ternary function into any `Applicative<F>`.
 */
export function liftA3<F extends Kind<_>, A, B, C, D>(
    fa: F<A>,
    fb: F<B>,
    fc: F<C>,
    f: (a: A, b: B, c: C) => D,
    /** @@ auto */ F: Applicative<F>,
): F<D> {
    return F.ap(
        F.ap(
            F.map(fa, a => (b: B) => (c: C) => f(a, b, c)),
            fb,
        ),
        fc,
    );
}

/**
 * Combines two applicative values into a tuple.
 */
export function zip<F extends Kind<_>, A, B>(
    fa: F<A>,
    fb: F<B>,
    /** @@ auto */ F: Applicative<F>,
): F<readonly [A, B]> {
    return liftA2(fa, fb, (a, b) => [a, b] as const, F);
}

/**
 * Combines all elements of a `Foldable<F>` using a `Monoid<A>`.
 */
export function concatAll<F extends Kind<_>, A>(
    fa: F<A>,
    /** @@ auto */ F: Foldable<F>,
    /** @@ auto */ M: Monoid<A>,
): A {
    return F.foldMap(M, fa, a => a);
}

/**
 * Polymorphic `Do` notation over any `Monad<F>`.
 * Runs identically for `Option`, `Either`, `Identity`, and any other monadic constructor.
 */
export function addInContext<F extends Kind<_>>(
    fa: F<number>,
    fb: F<number>,
    /** @@ auto */ M: Monad<F>,
): F<number> {
    /** @@ implicit local */
    const F: Functor<F> = M;
    void F;
    return Do($ => {
        const a = $(fa);
        const b = $(fb);
        return a + b;
    });
}

/**
 * Tail-recursive helper that replicates an effect `n` times and collects the results.
 *
 * @@ tailRec
 */
function replicateMLoop<F extends Kind<_>, A>(
    remaining: number,
    fa: F<A>,
    acc: F<Array<A>>,
    M: Monad<F>,
): F<Array<A>> {
    if (remaining <= 0) {
        return acc;
    }
    const next = M.flatMap(acc, items => M.map(fa, value => [...items, value]));
    return replicateMLoop(remaining - 1, fa, next, M);
}

/**
 * Repeats an applicative/monadic computation `count` times, collecting the results in order.
 */
export function replicateM<F extends Kind<_>, A>(
    count: number,
    fa: F<A>,
    /** @@ auto */ M: Monad<F>,
): F<Array<A>> {
    return replicateMLoop(count, fa, M.of<Array<A>>([]), M);
}

/**
 * Demonstrates a constrained kind parameter (`F extends Kind<number>`).
 */
export function scaleNumeric<F extends Kind<number>>(
    fa: F<number>,
    factor: number,
    /** @@ auto */ F: NumericFunctor<F>,
): F<number> {
    return F.mapNumeric(fa, n => n * factor);
}

/**
 * Maps over `F<A>` using an explicitly supplied `Functor<F>`.
 * Useful for demonstrating stronger-evidence layout selection (e.g. `eitherLeftFunctor`).
 */
export function mapWithFunctor<F extends Kind<_>, A, B>(
    fa: F<A>,
    F: Functor<F>,
    f: (a: A) => B,
): F<B> {
    return F.map(fa, f);
}
