import type { Lazy } from "./core.js";
import type {
    Either,
    EitherT,
    Identity,
    Left,
    NumericBox,
    Option,
    Right,
    Validation,
} from "./data.js";
import {
    failure,
    isFailureValidation,
    isLeftEither,
    isRightEither,
    isSomeOption,
    isSuccessValidation,
    left,
    makeEitherT,
    makeIdentity,
    makeNumericBox,
    none,
    right,
    some,
    success,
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
    NumericFunctor,
    Ord,
    Semigroup,
    Show,
    Traversable,
} from "./typeclasses.js";

// Helper extractors used by `@@ derive` rules, which receive the full applied
// type argument (e.g. `Option<number>`) rather than its inner type parameters.
type OptionValue<T> = T extends Option<infer A> ? A : never;
type EitherError<T> = T extends Either<infer E, any> ? E : never;
type EitherValue<T> = T extends Either<any, infer A> ? A : never;
type ValidationError<T> = T extends Validation<infer E, any> ? E : never;
type ValidationValue<T> = T extends Validation<any, infer A> ? A : never;
type IdentityValue<T> = T extends Identity<infer A> ? A : never;

// ============================================================================
// Primitive `@@ implicit` instances
// ============================================================================

/** @@ implicit */
export const eqNumber: Eq<number> = {
    equals: (x, y) => x === y,
};

/** @@ implicit */
export const eqString: Eq<string> = {
    equals: (x, y) => x === y,
};

/** @@ implicit */
export const eqBoolean: Eq<boolean> = {
    equals: (x, y) => x === y,
};

/** @@ implicit */
export const ordNumber: Ord<number> = {
    equals: eqNumber.equals,
    compare: (x, y) => (x < y ? -1 : x > y ? 1 : 0),
};

/** @@ implicit */
export const ordString: Ord<string> = {
    equals: eqString.equals,
    compare: (x, y) => (x < y ? -1 : x > y ? 1 : 0),
};

/** @@ implicit */
export const showNumber: Show<number> = {
    show: a => String(a),
};

/** @@ implicit */
export const showString: Show<string> = {
    show: a => JSON.stringify(a),
};

/** @@ implicit */
export const showBoolean: Show<boolean> = {
    show: a => String(a),
};

/** @@ implicit */
export const monoidString: Monoid<string> = {
    empty: "",
    combine: (x, y) => x + y,
};

/** @@ implicit */
export const semigroupString: Semigroup<string> = monoidString;

/** @@ implicit */
export const monoidNumber: Monoid<number> = {
    empty: 0,
    combine: (x, y) => x + y,
};

/** @@ implicit */
export const semigroupNumber: Semigroup<number> = monoidNumber;

// ============================================================================
// Concrete higher-kinded `@@ implicit` instances
// ============================================================================

// Option
/** @@ implicit */
export const optionMonad: Monad<Option> = {
    of: some,
    map: (fa, f) => (isSomeOption(fa) ? some(f(fa.value)) : none),
    ap: (fab, fa) => isSomeOption(fab) && isSomeOption(fa) ? some(fab.value(fa.value)) : none,
    flatMap: (fa, f) => (isSomeOption(fa) ? f(fa.value) : none),
};

/** @@ implicit */
export const optionFunctor: Functor<Option> = optionMonad;

/** @@ implicit */
export const optionApplicative: Applicative<Option> = optionMonad;

/** @@ implicit */
export const optionTraversable: Traversable<Option> = {
    map: optionMonad.map,
    reduce: (fa, initial, f) => isSomeOption(fa) ? f(initial, fa.value) : initial,
    foldMap: (M, fa, f) => (isSomeOption(fa) ? f(fa.value) : M.empty),
    traverse: <G extends Kind<_>, A, B>(
        G: Applicative<G>,
        fa: Option<A>,
        f: (a: A) => G<B>,
    ): G<Option<B>> => isSomeOption(fa) ? G.map(f(fa.value), some) : G.of<Option<B>>(none),
};

/** @@ implicit */
export const optionFoldable: Foldable<Option> = optionTraversable;

/** @@ implicit */
export const optionAlternative: Alternative<Option> = {
    of: optionMonad.of,
    map: optionMonad.map,
    ap: optionMonad.ap,
    zero: () => none,
    alt: (fa, that: Lazy<Option<any>>) => (isSomeOption(fa) ? fa : that()),
};

// Array
/** @@ implicit */
export const arrayMonad: Monad<Array> = {
    of: a => [a],
    map: (fa, f) => fa.map(f),
    ap: (fab, fa) => {
        const out: Array<any> = [];
        for (const f of fab) {
            for (const a of fa) {
                out.push(f(a));
            }
        }
        return out;
    },
    flatMap: (fa, f) => {
        const out: Array<any> = [];
        for (const a of fa) {
            const next = f(a);
            for (const b of next) {
                out.push(b);
            }
        }
        return out;
    },
};

/** @@ implicit */
export const arrayFunctor: Functor<Array> = arrayMonad;

/** @@ implicit */
export const arrayApplicative: Applicative<Array> = arrayMonad;

/** @@ implicit */
export const arrayTraversable: Traversable<Array> = {
    map: arrayMonad.map,
    reduce: (fa, initial, f) => fa.reduce(f, initial),
    foldMap: (M, fa, f) => {
        let acc = M.empty;
        for (const a of fa) {
            acc = M.combine(acc, f(a));
        }
        return acc;
    },
    traverse: <G extends Kind<_>, A, B>(
        G: Applicative<G>,
        fa: Array<A>,
        f: (a: A) => G<B>,
    ): G<Array<B>> => {
        let acc: G<Array<B>> = G.of<Array<B>>([]);
        for (const a of fa) {
            acc = G.ap(
                G.map(acc, items => (b: B) => [...items, b]),
                f(a),
            );
        }
        return acc;
    },
};

/** @@ implicit */
export const arrayFoldable: Foldable<Array> = arrayTraversable;

/** @@ implicit */
export const arrayAlternative: Alternative<Array> = {
    of: arrayMonad.of,
    map: arrayMonad.map,
    ap: arrayMonad.ap,
    zero: () => [],
    alt: (fa, that) => [...fa, ...that()],
};

// Identity
/** @@ implicit */
export const identityMonad: Monad<Identity> = {
    of: makeIdentity,
    map: (fa, f) => makeIdentity(f(fa.value)),
    ap: (fab, fa) => makeIdentity(fab.value(fa.value)),
    flatMap: (fa, f) => f(fa.value),
};

/** @@ implicit */
export const identityFunctor: Functor<Identity> = identityMonad;

/** @@ implicit */
export const identityApplicative: Applicative<Identity> = identityMonad;

/** @@ implicit */
export const identityTraversable: Traversable<Identity> = {
    map: identityMonad.map,
    reduce: (fa, initial, f) => f(initial, fa.value),
    foldMap: (_M, fa, f) => f(fa.value),
    traverse: (G, fa, f) => G.map(f(fa.value), makeIdentity),
};

/** @@ implicit */
export const identityFoldable: Foldable<Identity> = identityTraversable;

// Bifunctors & constrained kind instances
/** @@ implicit */
export const eitherBifunctor: Bifunctor<Either> = {
    bimap: (fea, f, g) => isLeftEither(fea) ? left(f(fea.left)) : right(g((fea as Right<any>).right)),
};

/** @@ implicit */
export const validationBifunctor: Bifunctor<Validation> = {
    bimap: (fea, f, g) =>
        isFailureValidation(fea)
            ? failure(f(fea.error))
            : success(g((fea as any).value)),
};

/** @@ implicit */
export const numericBoxFunctor: NumericFunctor<NumericBox> = {
    mapNumeric: (fa, f) => makeNumericBox(f(fa.value)),
};

// ============================================================================
// Generic `@@ implicit` HKT factories (0-arg, no auto dependencies)
// ============================================================================

/**
 * Supplies `Monad<Either<E, _>>`, and via base-type matching also satisfies
 * `Applicative<Either<E, _>>` and `Functor<Either<E, _>>`.
 *
 * @@ implicit
 */
export function eitherMonad<E>(): Monad<Either<E, _>> {
    return {
        of: right,
        map: (fa, f) => (isRightEither(fa) ? right(f(fa.right)) : (fa as Left<E>)),
        ap: (fab, fa) =>
            isLeftEither(fab)
                ? fab
                : isLeftEither(fa)
                ? fa
                : right((fab as Right<any>).right((fa as Right<any>).right)),
        flatMap: (fa, f) => isRightEither(fa) ? f(fa.right) : (fa as Left<E>),
    };
}

/**
 * Supplies `Traversable<Either<E, _>>`, and via base-type matching also satisfies
 * `Foldable<Either<E, _>>`.
 *
 * @@ implicit
 */
export function eitherTraversable<E>(): Traversable<Either<E, _>> {
    return {
        map: (fa, f) => (isRightEither(fa) ? right(f(fa.right)) : (fa as Left<E>)),
        reduce: (fa, initial, f) => isRightEither(fa) ? f(initial, fa.right) : initial,
        foldMap: (M, fa, f) => (isRightEither(fa) ? f(fa.right) : M.empty),
        traverse: <G extends Kind<_>, A, B>(
            G: Applicative<G>,
            fa: Either<E, A>,
            f: (a: A) => G<B>,
        ): G<Either<E, B>> =>
            isRightEither(fa)
                ? G.map(f(fa.right), (b): Either<E, B> => right(b))
                : G.of<Either<E, B>>(fa as Left<E>),
    };
}

/**
 * Explicit non-trailing functor over `Either<_, A>` (kept non-implicit so it does not
 * compete with the standard right-biased `eitherMonad`). Pass it as stronger evidence to
 * demonstrate layout-directed partial constructor inference.
 */
export function eitherLeftFunctor<A>(): Functor<Either<_, A>> {
    return {
        map: (fa, f) => (isLeftEither(fa) ? left(f(fa.left)) : (fa as Right<A>)),
    };
}

// ============================================================================
// `@@ derive` rules (HKT with evidence dependencies & polymorphic values)
// ============================================================================

/** @@ derive std/Applicative[std/Validation]<_> 1 */
export function deriveValidationApplicative<E>(
    ...args: [Semigroup<E>]
): Applicative<Validation<E, _>> {
    const [E] = args;
    return {
        of: success,
        map: (fa, f) => isSuccessValidation(fa) ? success(f(fa.value)) : (fa as any),
        ap: (fab, fa) => {
            if (isFailureValidation(fab) && isFailureValidation(fa)) {
                return failure(E.combine(fab.error, fa.error));
            }
            if (isFailureValidation(fab)) {
                return fab;
            }
            if (isFailureValidation(fa)) {
                return fa;
            }
            return success((fab as any).value((fa as any).value));
        },
    };
}

/** @@ derive std/Monoid[std/Array]<_> 1 */
export function deriveArrayMonoid<A extends Array<any>>(
    ..._args: []
): Monoid<A> {
    return {
        empty: [] as unknown as A,
        combine: (x, y) => [...x, ...y] as unknown as A,
    };
}

/** @@ derive std/Semigroup[std/Array]<_> 1 */
export function deriveArraySemigroup<A extends Array<any>>(
    ..._args: []
): Semigroup<A> {
    return deriveArrayMonoid<A>();
}

/** @@ derive std/Eq[std/Array]<_> 1 */
export function deriveArrayEq<A extends Array<any>>(
    ...args: [Eq<A[number]>]
): Eq<A> {
    const [E] = args;
    return {
        equals: (x, y) => x.length === y.length && x.every((item, idx) => E.equals(item, y[idx])),
    };
}

/** @@ derive std/Show[std/Array]<_> 1 */
export function deriveArrayShow<A extends Array<any>>(
    ...args: [Show<A[number]>]
): Show<A> {
    const [S] = args;
    return {
        show: items => `[${items.map(item => S.show(item)).join(", ")}]`,
    };
}

/** @@ derive std/Eq[std/Option]<_> 1 */
export function deriveOptionEq<A extends Option<any>>(
    ...args: [Eq<OptionValue<A>>]
): Eq<A> {
    const [E] = args;
    return {
        equals: (x, y) => {
            if (!isSomeOption(x) && !isSomeOption(y)) {
                return true;
            }
            if (isSomeOption(x) && isSomeOption(y)) {
                return E.equals(x.value, y.value);
            }
            return false;
        },
    };
}

/** @@ derive std/Show[std/Option]<_> 1 */
export function deriveOptionShow<A extends Option<any>>(
    ...args: [Show<OptionValue<A>>]
): Show<A> {
    const [S] = args;
    return {
        show: opt => (isSomeOption(opt) ? `Some(${S.show(opt.value)})` : "None"),
    };
}

/** @@ derive std/Monoid[std/Option]<_> 1 */
export function deriveOptionMonoid<A extends Option<any>>(
    ...args: [Semigroup<OptionValue<A>>]
): Monoid<A> {
    const [S] = args;
    return {
        empty: none as unknown as A,
        combine: (x, y) => {
            if (!isSomeOption(x)) {
                return y;
            }
            if (!isSomeOption(y)) {
                return x;
            }
            return some(S.combine(x.value, y.value)) as A;
        },
    };
}

/** @@ derive std/Semigroup[std/Option]<_> 1 */
export function deriveOptionSemigroup<A extends Option<any>>(
    ...args: [Semigroup<OptionValue<A>>]
): Semigroup<A> {
    return deriveOptionMonoid<A>(args[0]);
}

/** @@ derive std/Eq[std/Either]<_> 1 */
export function deriveEitherEq<A extends Either<any, any>>(
    ...args: [Eq<EitherError<A>>, Eq<EitherValue<A>>]
): Eq<A> {
    const [E, V] = args;
    return {
        equals: (x, y) => {
            if (isLeftEither(x) && isLeftEither(y)) {
                return E.equals(x.left, y.left);
            }
            if (isRightEither(x) && isRightEither(y)) {
                return V.equals(x.right, y.right);
            }
            return false;
        },
    };
}

/** @@ derive std/Show[std/Either]<_> 1 */
export function deriveEitherShow<A extends Either<any, any>>(
    ...args: [Show<EitherError<A>>, Show<EitherValue<A>>]
): Show<A> {
    const [E, V] = args;
    return {
        show: either =>
            isLeftEither(either)
                ? `Left(${E.show(either.left)})`
                : `Right(${V.show((either as any).right)})`,
    };
}

/** @@ derive std/Eq[std/Validation]<_> 1 */
export function deriveValidationEq<A extends Validation<any, any>>(
    ...args: [Eq<ValidationError<A>>, Eq<ValidationValue<A>>]
): Eq<A> {
    const [E, V] = args;
    return {
        equals: (x, y) => {
            if (isFailureValidation(x) && isFailureValidation(y)) {
                return E.equals(x.error, y.error);
            }
            if (isSuccessValidation(x) && isSuccessValidation(y)) {
                return V.equals(x.value, y.value);
            }
            return false;
        },
    };
}

/** @@ derive std/Show[std/Validation]<_> 1 */
export function deriveValidationShow<A extends Validation<any, any>>(
    ...args: [Show<ValidationError<A>>, Show<ValidationValue<A>>]
): Show<A> {
    const [E, V] = args;
    return {
        show: v =>
            isFailureValidation(v)
                ? `Failure(${E.show(v.error)})`
                : `Success(${V.show((v as any).value)})`,
    };
}

/** @@ derive std/Eq[std/Identity]<_> 1 */
export function deriveIdentityEq<A extends Identity<any>>(
    ...args: [Eq<IdentityValue<A>>]
): Eq<A> {
    const [E] = args;
    return {
        equals: (x, y) => E.equals(x.value, y.value),
    };
}

/** @@ derive std/Show[std/Identity]<_> 1 */
export function deriveIdentityShow<A extends Identity<any>>(
    ...args: [Show<IdentityValue<A>>]
): Show<A> {
    const [S] = args;
    return {
        show: id => `Identity(${S.show(id.value)})`,
    };
}

/**
 * Lifts any `Monoid<A>` into any `Applicative<F>` to produce `Monoid<F<A>>`.
 * Demonstrates composing HKT evidence with value-level evidence in a single derivation rule.
 *
 * @@ derive std/Monoid<_> 10 no-recursion
 */
export function deriveApplicativeMonoid<F extends Kind<_>, A>(
    ...args: [Applicative<F>, Monoid<A>]
): Monoid<F<A>> {
    const [F, M] = args;
    return {
        empty: F.of(M.empty),
        combine: (x, y) =>
            F.ap(
                F.map(x, a => (b: A) => M.combine(a, b)),
                y,
            ),
    };
}

/**
 * Lifts any `Semigroup<A>` into any `Applicative<F>` to produce `Semigroup<F<A>>`.
 *
 * @@ derive std/Semigroup<_> 10 no-recursion
 */
export function deriveApplicativeSemigroup<F extends Kind<_>, A>(
    ...args: [Applicative<F>, Semigroup<A>]
): Semigroup<F<A>> {
    const [F, S] = args;
    return {
        combine: (x, y) =>
            F.ap(
                F.map(x, a => (b: A) => S.combine(a, b)),
                y,
            ),
    };
}

// ============================================================================
// `EitherT<F extends Kind<_>, E, A>` transformer derivation rules
// ============================================================================

/**
 * @@ derive std/Monad[std/EitherT]<_> 1
 * @@ derive std/Applicative[std/EitherT]<_> 1
 * @@ derive std/Functor[std/EitherT]<_> 1
 */
export function deriveEitherTMonad<F extends Kind<_>, E>(
    ...args: [Monad<F>]
): Monad<EitherT<F, E, _>> {
    const [F] = args;
    return {
        of: a => makeEitherT(F.of<Either<E, typeof a>>(right(a))),
        map: (fa, f) =>
            makeEitherT(
                F.map(fa.value, (either): Either<E, ReturnType<typeof f>> => isRightEither(either) ? right(f(either.right)) : (either as Left<E>)),
            ),
        ap: (fab, fa) =>
            makeEitherT(
                F.flatMap(fab.value, ef =>
                    isLeftEither(ef)
                        ? F.of<Either<E, any>>(ef)
                        : F.map(fa.value, (ea): Either<E, any> =>
                            isRightEither(ea)
                                ? right((ef as Right<any>).right(ea.right))
                                : (ea as Left<E>))),
            ),
        flatMap: (fa, f) =>
            makeEitherT(
                F.flatMap(fa.value, either =>
                    isLeftEither(either)
                        ? F.of<Either<E, any>>(either)
                        : f((either as Right<any>).right).value),
            ),
    };
}

/** @@ derive std/Bifunctor[std/EitherT]<_> 1 */
export function deriveEitherTBifunctor<F extends Kind<_>>(
    ...args: [Functor<F>]
): Bifunctor<EitherT<F, _, _>> {
    const [F] = args;
    return {
        bimap: <E, A, E2, B>(
            fea: EitherT<F, E, A>,
            f: (e: E) => E2,
            g: (a: A) => B,
        ): EitherT<F, E2, B> =>
            makeEitherT(
                F.map(fea.value, (either): Either<E2, B> =>
                    isLeftEither(either)
                        ? left(f(either.left))
                        : right(g((either as Right<A>).right))),
            ),
    };
}

/** @@ derive std/Eq[std/EitherT]<_> 1 */
export function deriveEitherTEq<F extends Kind<_>, E, A>(
    ...args: [Eq<F<Either<E, A>>>]
): Eq<EitherT<F, E, A>> {
    const [E] = args;
    return {
        equals: (x, y) => E.equals(x.value, y.value),
    };
}

/** @@ derive std/Show[std/EitherT]<_> 1 */
export function deriveEitherTShow<F extends Kind<_>, E, A>(
    ...args: [Show<F<Either<E, A>>>]
): Show<EitherT<F, E, A>> {
    const [S] = args;
    return {
        show: et => `EitherT(${S.show(et.value)})`,
    };
}
