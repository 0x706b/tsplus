# Typeclasses Standard Library Example

A self-contained standard library demonstrating native Higher-Kinded Types (`experimentalHigherKindedTypes`) integrated with `neoscript` features in this TypeScript-Go checkout.

## Layout

| File | Contents |
| --- | --- |
| `src/core.ts` | `Ordering`, `Lazy<A>` (`neoscript/LazyArgument`), `identity` and `pipe` macros |
| `src/typeclasses.ts` | Value-level (`Eq`, `Ord`, `Show`, `Semigroup`, `Monoid`) and HKT (`Functor`, `Applicative`, `Monad`, `Foldable`, `Traversable`, `Alternative`, `Bifunctor`, `NumericFunctor`) typeclasses |
| `src/data.ts` | `Option`, `Either`, `Validation`, `Identity`, `NumericBox`, `EitherT<F extends Kind<_>, E, A>`, global `Array` tag, companions, getters, and `@@ unify` |
| `src/instances.ts` | `@@ implicit` values, generic `@@ implicit` HKT factories (`eitherMonad`, `eitherTraversable`), explicit non-trailing `eitherLeftFunctor`, and `@@ derive` rules |
| `src/syntax.ts` | Global fluent & pipeable extensions powered by `@@ auto`, plus scoped operators (`==`, `+`, `|`) |
| `src/combinators.ts` | Polymorphic combinators (`liftA2`, `liftA3`, `zip`, `concatAll`, polymorphic `Do`, `@@ tailRec` `replicateM`, constrained `scaleNumeric`, `mapWithFunctor`) |
| `src/index.ts` | Public barrel export |
| `src/demo.ts` | Executable showcase with assertions |

## Feature Integration Matrix

| HKT / neoscript Feature | Where Demonstrated |
| --- | --- |
| Unary kind parameters `F extends Kind<_>` | `Functor`, `Applicative`, `Monad`, `Foldable`, `Traversable`, `Alternative` |
| Binary kind parameters `F extends Kind<_, _>` | `Bifunctor` (`Either`, `Validation`) |
| Constrained kind parameters `F extends Kind<number>` | `NumericFunctor`, `NumericBox`, `scaleNumeric` |
| Partial application `Either<E, _>` / `Validation<E, _>` | `eitherMonad`, `eitherTraversable`, `deriveValidationApplicative` |
| Fixed constructor args in partial applications | `EitherT<Option, string, _>`, `EitherT<F, E, _>`, `EitherT<F, _, _>`, stacked `EitherT<Either<number, _>, string, _>` |
| Layout-directed partial inference | `mapWithFunctor(either, eitherLeftFunctor<number>(), ...)` |
| `@@ implicit` generic HKT factories | `eitherMonad<E>()`, `eitherTraversable<E>()` |
| `@@ derive` rules with dependencies | `deriveValidationApplicative` (needs `Semigroup<E>`), `deriveApplicativeMonoid` (needs `Applicative<F>` + `Monoid<A>`) |
| `@@ auto` + fluent/pipeable extensions | `map`, `flatMap`, `bimap`, `foldMap`, `traverse`, `sequence`, `orElse`, `show`, `equals`, `combine`, `mapOptionWith`, `flatMapOptionWith` |
| `@@ implicit local` | `addInContext` (`Functor<F>` from `Monad<F>`) and `eqUser` in `src/demo.ts` |
| `@@ unify` | `Option.some`/`Option.none`, `Either.left`/`Either.right`, `Validation.failure`/`Validation.success` |
| Scoped `@@ operator` | `==`, `+`, `|` on `Option`, `Either`, `Validation`, `Identity` |
| Polymorphic `Do` notation | `addInContext` running over `Option`, `Either`, `Identity`, `Array` |
| `neoscript/LazyArgument` | `Alternative.alt` / `orElse`, `getOrElse` |
| `@@ macro pipe` & `identity` | `pipe(...)` pipelines in `src/demo.ts` |
| `@@ tailRec` | `replicateMLoop` inside `replicateM` |
| Native `.d.ts` emit | `dist/typeclasses.d.ts`, `dist/instances.d.ts`, `dist/combinators.d.ts` |

## Build and Run

```sh
cd examples/typeclasses
npm start
```

Or run the compiler and Node directly:

```sh
../../built/local/tsc -p tsconfig.json
node dist/demo.js
```
