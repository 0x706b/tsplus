import type { Lazy } from "./core.js";
import type {
    Applicative,
    Functor,
} from "./typeclasses.js";

// Augment global Array with a nominal neoscript tag so derivation rules can target `[std/Array]`.
declare global {
    /**
     * @@ type std/Array
     */
    interface Array<T> {}
}

// ============================================================================
// Option<A>
// ============================================================================

/**
 * Represents an optional value: either `Some<A>` or `None`.
 * Declared as a nominal interface so `neoscript` derivation rules can target `std/Option` directly.
 *
 * @@ type std/Option
 * @@ companion std/OptionOps
 * @@ derive nominal
 */
export interface Option<A> {
    readonly _tag: "Some" | "None";
    readonly _A?: () => A;
}

/**
 * @@ type std/Some
 */
export interface Some<A> extends Option<A> {
    readonly _tag: "Some";
    readonly value: A;
}

/**
 * @@ type std/None
 */
export interface None extends Option<never> {
    readonly _tag: "None";
}

/**
 * Unifies `Some<A>` and `None` branches into `Option<A>`.
 *
 * @@ unify std/Some
 * @@ unify std/None
 */
export declare function unifyOption<T extends Some<any> | None>(
    self: T,
): Option<T extends Some<infer A> ? A : never>;

export function makeSome<A>(value: A): Some<A> {
    return { _tag: "Some", value };
}

export const makeNone: None = { _tag: "None" };

/**
 * @@ static std/OptionOps some
 */
export function some<A>(value: A): Option<A> {
    return makeSome(value);
}

/**
 * @@ static std/OptionOps none
 */
export const none: Option<never> = makeNone;

/**
 * @@ static std/OptionOps fromNullable
 */
export function fromNullable<A>(
    value: A | null | undefined,
): Option<NonNullable<A>> {
    return value === null || value === undefined
        ? none
        : some(value as NonNullable<A>);
}

export function isSomeOption<A>(self: Option<A>): self is Some<A> {
    return self._tag === "Some";
}

export function isNoneOption<A>(self: Option<A>): self is None {
    return self._tag === "None";
}

/**
 * @@ getter std/Option isSome
 */
export function isSome<A>(self: Option<A>): self is Some<A> {
    return self._tag === "Some";
}

/**
 * @@ getter std/Option isNone
 */
export function isNone<A>(self: Option<A>): self is None {
    return self._tag === "None";
}

/**
 * @@ fluent std/Option getOrElse
 */
export function getOrElseOption<A>(self: Option<A>, fallback: Lazy<A>): A {
    return isSomeOption(self) ? self.value : fallback();
}

// ============================================================================
// Either<E, A>
// ============================================================================

/**
 * Represents a computation that yields either an error `Left<E>` or a value `Right<A>`.
 * Declared as a nominal interface so `neoscript` derivation rules can target `std/Either` directly.
 *
 * @@ type std/Either
 * @@ companion std/EitherOps
 * @@ derive nominal
 */
export interface Either<E, A> {
    readonly _tag: "Left" | "Right";
    readonly _E?: () => E;
    readonly _A?: () => A;
}

/**
 * @@ type std/Left
 */
export interface Left<E> extends Either<E, never> {
    readonly _tag: "Left";
    readonly left: E;
}

/**
 * @@ type std/Right
 */
export interface Right<A> extends Either<never, A> {
    readonly _tag: "Right";
    readonly right: A;
}

/**
 * Unifies `Left<E>` and `Right<A>` branches into `Either<E, A>`.
 *
 * @@ unify std/Left
 * @@ unify std/Right
 */
export declare function unifyEither<T extends Left<any> | Right<any>>(
    self: T,
): Either<
    T extends Left<infer E> ? E : never,
    T extends Right<infer A> ? A : never
>;

export function makeLeft<E>(error: E): Left<E> {
    return { _tag: "Left", left: error };
}

export function makeRight<A>(value: A): Right<A> {
    return { _tag: "Right", right: value };
}

/**
 * @@ static std/EitherOps left
 */
export function left<E>(error: E): Either<E, never> {
    return makeLeft(error);
}

/**
 * @@ static std/EitherOps right
 */
export function right<A>(value: A): Either<never, A> {
    return makeRight(value);
}

/**
 * @@ static std/EitherOps tryCatch
 */
export function tryCatch<E, A>(
    evaluate: () => A,
    onError: (cause: unknown) => E,
): Either<E, A> {
    try {
        return right(evaluate());
    }
    catch (cause) {
        return left(onError(cause));
    }
}

export function isLeftEither<E, A>(self: Either<E, A>): self is Left<E> {
    return self._tag === "Left";
}

export function isRightEither<E, A>(self: Either<E, A>): self is Right<A> {
    return self._tag === "Right";
}

/**
 * @@ getter std/Either isLeft
 */
export function isLeft<E, A>(self: Either<E, A>): self is Left<E> {
    return self._tag === "Left";
}

/**
 * @@ getter std/Either isRight
 */
export function isRight<E, A>(self: Either<E, A>): self is Right<A> {
    return self._tag === "Right";
}

/**
 * @@ fluent std/Either getOrElse
 */
export function getOrElseEither<E, A>(
    self: Either<E, A>,
    fallback: Lazy<A>,
): A {
    return isRightEither(self) ? self.right : fallback();
}

// ============================================================================
// Validation<E, A>
// ============================================================================

/**
 * Error-accumulating applicative result: either `Failure<E>` or `Success<A>`.
 * Declared as a nominal interface so `neoscript` derivation rules can target `std/Validation` directly.
 *
 * @@ type std/Validation
 * @@ companion std/ValidationOps
 * @@ derive nominal
 */
export interface Validation<E, A> {
    readonly _tag: "Failure" | "Success";
    readonly _E?: () => E;
    readonly _A?: () => A;
}

/**
 * @@ type std/Failure
 */
export interface Failure<E> extends Validation<E, never> {
    readonly _tag: "Failure";
    readonly error: E;
}

/**
 * @@ type std/Success
 */
export interface Success<A> extends Validation<never, A> {
    readonly _tag: "Success";
    readonly value: A;
}

/**
 * Unifies `Failure<E>` and `Success<A>` branches into `Validation<E, A>`.
 *
 * @@ unify std/Failure
 * @@ unify std/Success
 */
export declare function unifyValidation<T extends Failure<any> | Success<any>>(
    self: T,
): Validation<
    T extends Failure<infer E> ? E : never,
    T extends Success<infer A> ? A : never
>;

export function makeFailure<E>(error: E): Failure<E> {
    return { _tag: "Failure", error };
}

export function makeSuccess<A>(value: A): Success<A> {
    return { _tag: "Success", value };
}

/**
 * @@ static std/ValidationOps failure
 */
export function failure<E>(error: E): Validation<E, never> {
    return makeFailure(error);
}

/**
 * @@ static std/ValidationOps success
 */
export function success<A>(value: A): Validation<never, A> {
    return makeSuccess(value);
}

export function isFailureValidation<E, A>(
    self: Validation<E, A>,
): self is Failure<E> {
    return self._tag === "Failure";
}

export function isSuccessValidation<E, A>(
    self: Validation<E, A>,
): self is Success<A> {
    return self._tag === "Success";
}

/**
 * @@ getter std/Validation isFailure
 */
export function isFailure<E, A>(self: Validation<E, A>): self is Failure<E> {
    return self._tag === "Failure";
}

/**
 * @@ getter std/Validation isSuccess
 */
export function isSuccess<E, A>(self: Validation<E, A>): self is Success<A> {
    return self._tag === "Success";
}

// ============================================================================
// Identity<A>
// ============================================================================

/**
 * The trivial identity functor wrapping a value of type `A`.
 *
 * @@ type std/Identity
 * @@ companion std/IdentityOps
 * @@ derive nominal
 */
export interface Identity<A> {
    readonly _tag: "Identity";
    readonly value: A;
}

/**
 * @@ static std/IdentityOps of
 * @@ static std/IdentityOps __call
 */
export function makeIdentity<A>(value: A): Identity<A> {
    return { _tag: "Identity", value };
}

/**
 * @@ getter std/Identity extract
 */
export function extractIdentity<A>(self: Identity<A>): A {
    return self.value;
}

// ============================================================================
// NumericBox<A extends number>
// ============================================================================

/**
 * A box constrained to numeric values, used to demonstrate constrained kind parameters.
 *
 * @@ type std/NumericBox
 * @@ companion std/NumericBoxOps
 * @@ derive nominal
 */
export interface NumericBox<A extends number> {
    readonly _tag: "NumericBox";
    readonly value: A;
}

/**
 * @@ static std/NumericBoxOps of
 */
export function makeNumericBox<A extends number>(value: A): NumericBox<A> {
    return { _tag: "NumericBox", value };
}

// ============================================================================
// EitherT<F extends Kind<_>, E, A>
// ============================================================================

/**
 * Monad transformer layering `Either<E, A>` over an arbitrary effect constructor `F extends Kind<_>`.
 * Wrapped in an interface so `EitherT` keeps nominal constructor identity separate from `F`.
 *
 * @@ type std/EitherT
 * @@ companion std/EitherTOps
 * @@ derive nominal
 */
export interface EitherT<F extends Kind<_>, E, A> {
    readonly value: F<Either<E, A>>;
}

/**
 * @@ static std/EitherTOps of
 * @@ static std/EitherTOps __call
 */
export function makeEitherT<F extends Kind<_>, E, A>(
    value: F<Either<E, A>>,
): EitherT<F, E, A> {
    return { value };
}

/**
 * @@ static std/EitherTOps right
 */
export function rightEitherT<F extends Kind<_>, E = never, A = never>(
    value: A,
    /** @@ auto */ F: Applicative<F>,
): EitherT<F, E, A> {
    return makeEitherT(F.of<Either<E, A>>(right(value)));
}

/**
 * @@ static std/EitherTOps left
 */
export function leftEitherT<F extends Kind<_>, E, A = never>(
    error: E,
    /** @@ auto */ F: Applicative<F>,
): EitherT<F, E, A> {
    return makeEitherT(F.of<Either<E, A>>(left(error)));
}

/**
 * @@ static std/EitherTOps liftF
 */
export function liftFEitherT<F extends Kind<_>, E = never, A = never>(
    fa: F<A>,
    /** @@ auto */ F: Functor<F>,
): EitherT<F, E, A> {
    return makeEitherT(F.map(fa, (a): Either<E, A> => right(a)));
}

/**
 * @@ static std/EitherTOps fromEither
 */
export function fromEitherT<F extends Kind<_>, E, A>(
    either: Either<E, A>,
    /** @@ auto */ F: Applicative<F>,
): EitherT<F, E, A> {
    return makeEitherT(F.of(either));
}

/**
 * @@ getter std/EitherT run
 */
export function runEitherT<F extends Kind<_>, E, A>(
    self: EitherT<F, E, A>,
): F<Either<E, A>> {
    return self.value;
}
