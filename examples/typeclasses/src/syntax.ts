import type { Lazy } from "./core.js";
import type {
    Either,
    EitherT,
    Identity,
    Option,
    Validation,
} from "./data.js";
import type {
    Alternative,
    Applicative,
    Bifunctor,
    Eq,
    Foldable,
    Functor,
    Monad,
    Monoid,
    Semigroup,
    Show,
    Traversable,
} from "./typeclasses.js";

// ============================================================================
// Global fluent extensions powered by HKT + `@@ auto`
// ============================================================================

/** @@ fluent global map */
export function map<F extends Kind<_>, A, B>(
    self: F<A>,
    f: (a: A) => B,
    /** @@ auto */ F: Functor<F>,
): F<B> {
    return F.map(self, f);
}

/** @@ fluent global flatMap */
export function flatMap<F extends Kind<_>, A, B>(
    self: F<A>,
    f: (a: A) => F<B>,
    /** @@ auto */ M: Monad<F>,
): F<B> {
    return M.flatMap(self, f);
}

/** @@ fluent global ap */
export function ap<F extends Kind<_>, A, B>(
    self: F<(a: A) => B>,
    fa: F<A>,
    /** @@ auto */ A: Applicative<F>,
): F<B> {
    return A.ap(self, fa);
}

/** @@ fluent global tap */
export function tap<F extends Kind<_>, A>(
    self: F<A>,
    f: (a: A) => void,
    /** @@ auto */ F: Functor<F>,
): F<A> {
    return F.map(self, a => {
        f(a);
        return a;
    });
}

/** @@ fluent global as */
export function as<F extends Kind<_>, A, B>(
    self: F<A>,
    value: B,
    /** @@ auto */ F: Functor<F>,
): F<B> {
    return F.map(self, () => value);
}

/** @@ fluent global bimap */
export function bimap<F extends Kind<_, _>, E, A, E2, B>(
    self: F<E, A>,
    f: (e: E) => E2,
    g: (a: A) => B,
    /** @@ auto */ B: Bifunctor<F>,
): F<E2, B> {
    return B.bimap(self, f, g);
}

/** @@ fluent global mapLeft */
export function mapLeft<F extends Kind<_, _>, E, A, E2>(
    self: F<E, A>,
    f: (e: E) => E2,
    /** @@ auto */ B: Bifunctor<F>,
): F<E2, A> {
    return B.bimap(self, f, a => a);
}

/** @@ fluent global foldMap */
export function foldMap<F extends Kind<_>, A, M>(
    self: F<A>,
    f: (a: A) => M,
    /** @@ auto */ F: Foldable<F>,
    /** @@ auto */ M: Monoid<M>,
): M {
    return F.foldMap(M, self, f);
}

/** @@ fluent global traverse */
export function traverse<F extends Kind<_>, G extends Kind<_>, A, B>(
    self: F<A>,
    f: (a: A) => G<B>,
    /** @@ auto */ T: Traversable<F>,
    /** @@ auto */ G: Applicative<G>,
): G<F<B>> {
    return T.traverse(G, self, f);
}

/** @@ fluent global sequence */
export function sequence<F extends Kind<_>, G extends Kind<_>, A>(
    self: F<G<A>>,
    /** @@ auto */ T: Traversable<F>,
    /** @@ auto */ G: Applicative<G>,
): G<F<A>> {
    return T.traverse(G, self, ga => ga);
}

/** @@ fluent global orElse */
export function orElse<F extends Kind<_>, A>(
    self: F<A>,
    fallback: Lazy<F<A>>,
    /** @@ auto */ A: Alternative<F>,
): F<A> {
    return A.alt(self, fallback);
}

/** @@ fluent global show */
export function show<A>(
    self: A,
    /** @@ auto */ S: Show<A>,
): string {
    return S.show(self);
}

/** @@ fluent global equals */
export function equals<A>(
    self: A,
    other: A,
    /** @@ auto */ E: Eq<A>,
): boolean {
    return E.equals(self, other);
}

/** @@ fluent global combine */
export function combine<A>(
    self: A,
    other: A,
    /** @@ auto */ S: Semigroup<A>,
): A {
    return S.combine(self, other);
}

// ============================================================================
// Pipeable extensions (data-last for use with `pipe(...)` and fluent calls)
// ============================================================================

/** @@ pipeable std/Option mapWith */
export function mapOptionWith<A, B>(
    f: (a: A) => B,
    /** @@ auto */ F: Functor<Option>,
) {
    return (self: Option<A>): Option<B> => F.map(self, f);
}

/** @@ pipeable std/Option flatMapWith */
export function flatMapOptionWith<A, B>(
    f: (a: A) => Option<B>,
    /** @@ auto */ M: Monad<Option>,
) {
    return (self: Option<A>): Option<B> => M.flatMap(self, f);
}

// ============================================================================
// Scoped operator extensions (never registered on `global`)
// ============================================================================

/** @@ operator std/Option == */
export function eqOptionOp<A>(
    left: Option<A>,
    right: Option<A>,
    /** @@ auto */ E: Eq<Option<A>>,
): boolean {
    return E.equals(left, right);
}

/** @@ operator std/Option + */
export function combineOptionOp<A>(
    left: Option<A>,
    right: Option<A>,
    /** @@ auto */ S: Semigroup<Option<A>>,
): Option<A> {
    return S.combine(left, right);
}

/** @@ operator std/Option | */
export function altOptionOp<A>(
    left: Option<A>,
    right: Option<A>,
    /** @@ auto */ Alt: Alternative<Option>,
): Option<A> {
    return Alt.alt(left, () => right);
}

/** @@ operator std/Either == */
export function eqEitherOp<E, A>(
    left: Either<E, A>,
    right: Either<E, A>,
    /** @@ auto */ Eq: Eq<Either<E, A>>,
): boolean {
    return Eq.equals(left, right);
}

/** @@ operator std/Validation == */
export function eqValidationOp<E, A>(
    left: Validation<E, A>,
    right: Validation<E, A>,
    /** @@ auto */ Eq: Eq<Validation<E, A>>,
): boolean {
    return Eq.equals(left, right);
}

/** @@ operator std/Identity == */
export function eqIdentityOp<A>(
    left: Identity<A>,
    right: Identity<A>,
    /** @@ auto */ Eq: Eq<Identity<A>>,
): boolean {
    return Eq.equals(left, right);
}

/** @@ operator std/Identity + */
export function combineIdentityOp<A>(
    left: Identity<A>,
    right: Identity<A>,
    /** @@ auto */ S: Semigroup<Identity<A>>,
): Identity<A> {
    return S.combine(left, right);
}

/** @@ operator std/EitherT == */
export function eqEitherTOp<F extends Kind<_>, E, A>(
    left: EitherT<F, E, A>,
    right: EitherT<F, E, A>,
    /** @@ auto */ Eq: Eq<EitherT<F, E, A>>,
): boolean {
    return Eq.equals(left, right);
}
