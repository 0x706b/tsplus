import type {
    Lazy,
    Ordering,
} from "./core.js";

// ============================================================================
// Value-level typeclasses
// ============================================================================

/**
 * Equivalence relation on values of type `A`.
 *
 * @@ type std/Eq
 * @@ derive nominal
 */
export interface Eq<A> {
    readonly equals: (x: A, y: A) => boolean;
}

/**
 * Total ordering on values of type `A`.
 *
 * @@ type std/Ord
 * @@ derive nominal
 */
export interface Ord<A> extends Eq<A> {
    readonly compare: (x: A, y: A) => Ordering;
}

/**
 * Human-readable string rendering for values of type `A`.
 *
 * @@ type std/Show
 * @@ derive nominal
 */
export interface Show<A> {
    readonly show: (a: A) => string;
}

/**
 * Associative binary operation on values of type `A`.
 *
 * @@ type std/Semigroup
 * @@ derive nominal
 */
export interface Semigroup<A> {
    readonly combine: (x: A, y: A) => A;
}

/**
 * A `Semigroup<A>` equipped with an identity element `empty`.
 *
 * @@ type std/Monoid
 * @@ derive nominal
 */
export interface Monoid<A> extends Semigroup<A> {
    readonly empty: A;
}

// ============================================================================
// Higher-kinded typeclasses
// ============================================================================

/**
 * Covariant type constructor supporting structure-preserving transformation.
 *
 * @@ type std/Functor
 * @@ derive nominal
 */
export interface Functor<F extends Kind<_>> {
    readonly map: <A, B>(fa: F<A>, f: (a: A) => B) => F<B>;
}

/**
 * A `Functor<F>` that can lift pure values and apply wrapped functions.
 *
 * @@ type std/Applicative
 * @@ derive nominal
 */
export interface Applicative<F extends Kind<_>> extends Functor<F> {
    readonly of: <A>(a: A) => F<A>;
    readonly ap: <A, B>(fab: F<(a: A) => B>, fa: F<A>) => F<B>;
}

/**
 * An `Applicative<F>` supporting sequential dependent computations.
 *
 * @@ type std/Monad
 * @@ derive nominal
 */
export interface Monad<F extends Kind<_>> extends Applicative<F> {
    readonly flatMap: <A, B>(fa: F<A>, f: (a: A) => F<B>) => F<B>;
}

/**
 * Data structures that can be reduced to a summary value.
 *
 * @@ type std/Foldable
 * @@ derive nominal
 */
export interface Foldable<F extends Kind<_>> {
    readonly reduce: <A, B>(fa: F<A>, initial: B, f: (acc: B, a: A) => B) => B;
    readonly foldMap: <M, A>(M: Monoid<M>, fa: F<A>, f: (a: A) => M) => M;
}

/**
 * Data structures that can be traversed left-to-right while accumulating effects.
 *
 * @@ type std/Traversable
 * @@ derive nominal
 */
export interface Traversable<F extends Kind<_>> extends Functor<F>, Foldable<F> {
    readonly traverse: <G extends Kind<_>, A, B>(
        G: Applicative<G>,
        fa: F<A>,
        f: (a: A) => G<B>,
    ) => G<F<B>>;
}

/**
 * An `Applicative<F>` with a monoidal choice operation whose fallback is lazy.
 *
 * @@ type std/Alternative
 * @@ derive nominal
 */
export interface Alternative<F extends Kind<_>> extends Applicative<F> {
    readonly zero: <A>() => F<A>;
    readonly alt: <A>(fa: F<A>, that: Lazy<F<A>>) => F<A>;
}

/**
 * Binary type constructor covariant in both type parameters.
 *
 * @@ type std/Bifunctor
 * @@ derive nominal
 */
export interface Bifunctor<F extends Kind<_, _>> {
    readonly bimap: <E, A, E2, B>(
        fea: F<E, A>,
        f: (e: E) => E2,
        g: (a: A) => B,
    ) => F<E2, B>;
}

/**
 * Constrained higher-kinded functor accepting only constructors whose parameter extends `number`.
 *
 * @@ type std/NumericFunctor
 * @@ derive nominal
 */
export interface NumericFunctor<F extends Kind<number>> {
    readonly mapNumeric: <A extends number, B extends number>(
        fa: F<A>,
        f: (a: A) => B,
    ) => F<B>;
}
