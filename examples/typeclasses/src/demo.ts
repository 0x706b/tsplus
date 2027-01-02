import assert from "node:assert/strict";
import type {
    Eq,
    Monad,
    Monoid,
    Show,
} from "./index.js";
import {
    addInContext,
    concatAll,
    Either,
    eitherLeftFunctor,
    EitherT,
    flatMapOptionWith,
    Identity,
    identity,
    liftA2,
    liftA3,
    makeFailure,
    makeLeft,
    makeNone,
    makeRight,
    makeSome,
    makeSuccess,
    mapOptionWith,
    mapWithFunctor,
    NumericBox,
    Option,
    pipe,
    replicateM,
    scaleNumeric,
    Validation,
    zip,
} from "./index.js";

// ============================================================================
// 1. Value-level typeclasses, derivation, operators & union unification
// ============================================================================

const flag = Math.random() >= 0;
const unifiedOpt = flag ? makeSome(10) : makeNone;
const unifiedEither = flag ? makeRight(42) : makeLeft("boom");
const unifiedValidation = flag ? makeSuccess(7) : makeFailure(["bad"]);

const derivedShow = Derive<Show<Either<string, Option<number>>>>();
assert.equal(
    derivedShow.show(Either.right(Option.some(42))),
    "Right(Some(42))",
);
assert.equal(derivedShow.show(Either.right(Option.none)), "Right(None)");
assert.equal(derivedShow.show(Either.left("err")), 'Left("err")');

assert.equal(Option.some(10) == Option.some(10), true);
assert.equal(Option.some(10) == Option.some(20), false);
assert.equal((Option.some(10) + Option.some(5)).show(), "Some(15)");
assert.equal((Option.none + Option.some(5)).show(), "Some(5)");
assert.equal((Option.none | Option.some(99)).show(), "Some(99)");
assert.equal((Identity(3) + Identity(4)).extract, 7);
assert.equal(Identity(3) == Identity(3), true);
assert.equal(unifiedOpt.isSome, true);
assert.equal(unifiedEither.isRight, true);
assert.equal(unifiedValidation.isSuccess, true);

// Composed HKT + value derivation: Monoid<Identity<number>> from Applicative<Identity> + Monoid<number>
const identityNumberMonoid = Derive<Monoid<Identity<number>>>();
assert.equal(identityNumberMonoid.empty.extract, 0);
assert.equal(identityNumberMonoid.combine(Identity(12), Identity(30)).extract, 42);

// ============================================================================
// 2. Unary HKT fluent syntax & partial HKT inference
// ============================================================================

assert.equal(
    Option.some(20)
        .map(n => n + 1)
        .flatMap(n => Option.some(n * 2))
        .as(100)
        .getOrElse(0),
    100,
);
assert.equal(Identity(5).map(n => n * 3).extract, 15);

const eitherInput: Either<string, number> = Either.right(21);
const eitherResult = eitherInput
    .map(n => n + 1)
    .flatMap((n): Either<string, number> => n > 0 ? Either.right(n * 2) : Either.left("non-positive"));
assert.equal(eitherResult.show(), "Right(44)");
assert.equal(eitherResult == Either.right(44), true);

// ============================================================================
// 3. Error-accumulating Validation (liftA3 + derived Applicative<Validation<string[], _>>)
//    vs short-circuiting Either (Do notation)
// ============================================================================

interface User {
    readonly name: string;
    readonly age: number;
    readonly email: string;
}

const makeUser = (name: string, age: number, email: string): User => ({
    name,
    age,
    email,
});

function validateName(raw: string): Validation<string[], string> {
    return raw.trim().length > 0
        ? Validation.success(raw.trim())
        : Validation.failure(["name is required"]);
}

function validateAge(raw: number): Validation<string[], number> {
    return Number.isInteger(raw) && raw >= 0
        ? Validation.success(raw)
        : Validation.failure(["age must be a non-negative integer"]);
}

function validateEmail(raw: string): Validation<string[], string> {
    return raw.includes("@")
        ? Validation.success(raw)
        : Validation.failure(["email must contain @"]);
}

const invalidUser = liftA3(
    validateName(""),
    validateAge(-5),
    validateEmail("not-an-email"),
    makeUser,
);
/** @@ implicit local */
const eqUser: Eq<User> = {
    equals: (x, y) => x.name === y.name && x.age === y.age && x.email === y.email,
};
void eqUser;

assert.equal(
    invalidUser ==
        Validation.failure([
            "name is required",
            "age must be a non-negative integer",
            "email must contain @",
        ]),
    true,
);

const validUser = liftA3(
    validateName("Ada"),
    validateAge(36),
    validateEmail("ada@example.org"),
    makeUser,
);
assert.deepEqual(
    validUser,
    Validation.success({ name: "Ada", age: 36, email: "ada@example.org" }),
);

function parsePositive(raw: string): Either<string, number> {
    const n = Number(raw);
    return Number.isFinite(n) && n > 0
        ? Either.right(n)
        : Either.left(`invalid positive number: ${raw}`);
}

const shortCircuit: Either<string, number> = Do($ => {
    const a = $(parsePositive("10"));
    const b = $(parsePositive("-1"));
    const c = $(parsePositive("bad"));
    return a + b + c;
});
assert.equal(shortCircuit == Either.left("invalid positive number: -1"), true);

// ============================================================================
// 4. Polymorphic Do notation across Option, Either, Identity, and Array
// ============================================================================

assert.equal(addInContext(Option.some(2), Option.some(3)) == Option.some(5), true);
assert.equal(
    addInContext<Either<string, _>>(Either.right(2), Either.right(3)) ==
        Either.right(5),
    true,
);
assert.equal(addInContext(Identity(2), Identity(3)).extract, 5);
assert.deepEqual(addInContext([1, 2], [10, 20]), [11, 21, 12, 22]);

// ============================================================================
// 5. Bifunctor (`bimap`, `mapLeft`) on Either and Validation
// ============================================================================

const bimappedEither: Either<number, string> = Either.left(404);
assert.equal(
    bimappedEither.bimap(
        code => `HTTP ${code}`,
        v => v.toUpperCase(),
    ).show(),
    'Left("HTTP 404")',
);
assert.equal(
    bimappedEither.mapLeft(code => `ERR_${code}`).show(),
    'Left("ERR_404")',
);

const failedValidation: Validation<string[], number> = Validation.failure([
    "missing",
]);
assert.equal(
    failedValidation.mapLeft(errs => errs.map(e => e.toUpperCase())).show(),
    'Failure(["MISSING"])',
);

// ============================================================================
// 6. Foldable & Traversable (`foldMap`, `traverse`, `sequence`) with F<G<A>>
// ============================================================================

assert.equal(concatAll([1, 2, 3, 4]), 10);
assert.equal([1, 2, 3].foldMap(n => `${n}`), "123");

const sequencedOptions = [Option.some(1), Option.some(2), Option.some(3)].sequence();
assert.equal(sequencedOptions.show(), "Some([1, 2, 3])");

const sequencedWithNone = [Option.some(1), Option.none, Option.some(3)].sequence();
assert.equal(sequencedWithNone.show(), "None");

const traversedEither = ["1", "2", "3"].traverse(parsePositive);
assert.equal(traversedEither.show(), "Right([1, 2, 3])");

const optionOfArray: Option<number[]> = Option.some([10, 20]);
assert.deepEqual(optionOfArray.sequence(), [Option.some(10), Option.some(20)]);

assert.deepEqual(zip(Option.some("a"), Option.some(1)), Option.some(["a", 1] as const));
const e6: Either<string, number> = Either.right(6);
const e7: Either<string, number> = Either.right(7);
assert.equal(liftA2(e6, e7, (a, b) => a * b).show(), "Right(42)");

// ============================================================================
// 7. Alternative (`orElse` with Lazy<A> short-circuiting)
// ============================================================================

let fallbackCalls = 0;
const hit = Option.some(42).orElse((fallbackCalls++, Option.some(0)));
assert.equal(hit.show(), "Some(42)");
assert.equal(fallbackCalls, 0);

const miss = Option.none.orElse((fallbackCalls++, Option.some(7)));
assert.equal(miss.show(), "Some(7)");
assert.equal(fallbackCalls, 1);

// Verify `getOrElse` also short-circuits via `neoscript/LazyArgument`
let getOrElseCalls = 0;
assert.equal(Option.some("ok").getOrElse((getOrElseCalls++, "fallback")), "ok");
assert.equal(getOrElseCalls, 0);

// ============================================================================
// 8. `pipe` & `identity` macros + pipeable extensions
// ============================================================================

const piped = pipe(
    Option.some(5),
    mapOptionWith((n: number) => n + 1),
    flatMapOptionWith((n: number) => Option.some(n * 10)),
    identity,
);
assert.equal(piped.show(), "Some(60)");

// ============================================================================
// 9. Stack-safe `@@ tailRec` combinator (`replicateM`)
// ============================================================================

assert.equal(replicateM(4, Option.some("x")).show(), 'Some(["x", "x", "x", "x"])');
assert.equal(
    replicateM(3, Either.right(1) as Either<string, number>).show(),
    "Right([1, 1, 1])",
);

// ============================================================================
// 10. Constrained kind parameters (`F extends Kind<number>`)
// ============================================================================

const scaled = scaleNumeric(NumericBox.of(7), 6);
assert.deepEqual(scaled, NumericBox.of(42));

// ============================================================================
// 11. Layout-directed partial inference with stronger evidence
// ============================================================================

const leftInput: Either<string, number> = Either.left("hello");
const upperLeft = mapWithFunctor(
    leftInput,
    eitherLeftFunctor<number>(),
    e => e.toUpperCase(),
);
assert.equal(upperLeft.show(), 'Left("HELLO")');

// ============================================================================
// 12. Monad transformer `EitherT<F extends Kind<_>, E, A>`
// ============================================================================

const liftedOpt = EitherT.liftF<Option, string, number>(Option.some(20));
const rightOpt = EitherT.right<Option, string, number>(22);
const leftOpt = EitherT.left<Option, string, number>("missing");
const fromEitherOpt = EitherT.fromEither<Option, string, number>(
    Either.right(10),
);

assert.equal(
    liftedOpt
        .map(n => n + 1)
        .flatMap((n): EitherT<Option, string, number> => EitherT.right<Option, string, number>(n * 2))
        .show(),
    "EitherT(Some(Right(42)))",
);
assert.equal(
    liftA2(liftedOpt, rightOpt, (a, b) => a + b) ==
        EitherT.right<Option, string, number>(42),
    true,
);
assert.equal(
    addInContext<EitherT<Option, string, _>>(liftedOpt, rightOpt).show(),
    "EitherT(Some(Right(42)))",
);
assert.equal(
    Do($ => {
        const a = $(liftedOpt);
        const b = $(fromEitherOpt);
        return a + b;
    }).show(),
    "EitherT(Some(Right(30)))",
);
assert.equal(
    leftOpt
        .bimap(
            e => e.toUpperCase(),
            n => n * 2,
        )
        .show(),
    'EitherT(Some(Left("MISSING")))',
);
assert.equal(
    leftOpt.mapLeft(e => `ERR:${e}`).show(),
    'EitherT(Some(Left("ERR:missing")))',
);
assert.equal(liftedOpt.run.show(), "Some(Right(20))");

// EitherT over Array: branching combined with short-circuiting Either
const arrT: EitherT<Array, string, number> = Do($ => {
    const a = $(EitherT.liftF<Array, string, number>([1, 2]));
    const b = $(EitherT.liftF<Array, string, number>([10, 20]));
    return a + b;
});
assert.equal(
    arrT.show(),
    "EitherT([Right(11), Right(21), Right(12), Right(22)])",
);

const arrTShortCircuit: EitherT<Array, string, number> = Do($ => {
    const a = $(
        EitherT<Array, string, number>([Either.right(1), Either.left("boom")]),
    );
    const b = $(EitherT.liftF<Array, string, number>([10, 20]));
    return a + b;
});
assert.equal(
    arrTShortCircuit.show(),
    'EitherT([Right(11), Right(21), Left("boom")])',
);

// Stacked transformer: EitherT<Either<number, _>, string, number>
const stackedMonad = Derive<Monad<EitherT<Either<number, _>, string, _>>>();
assert.equal(
    stackedMonad.of(42).value.show(),
    "Right(Right(42))",
);
const stackedA: EitherT<Either<number, _>, string, number> = EitherT.right<
    Either<number, _>,
    string,
    number
>(20);
const stackedB: EitherT<Either<number, _>, string, number> = EitherT.right<
    Either<number, _>,
    string,
    number
>(22);
const stackedSum = Do($ => {
    const a = $(stackedA);
    const b = $(stackedB);
    return a + b;
});
assert.equal(stackedSum.show(), "EitherT(Right(Right(42)))");

console.log("All typeclasses HKT + neoscript assertions passed.");
