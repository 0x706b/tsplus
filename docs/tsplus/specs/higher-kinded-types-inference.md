# Higher-kinded type inference for partially applied constructors

**Status:** This specification defines the authoritative rules for partial constructor inference under [Higher-Kinded Types, R6](higher-kinded-types.md#r6-exact-arity-constructor-inference). They apply when the source has more arguments than the target needs. Constructor identity and partial application syntax remain unchanged.

## 1. Requirements

A constructor is a type with open argument positions. For example, `Either<string, _>` fixes the error type to `string` and leaves the value type open. Its **arity** is one. Applying it to `number` gives `Either<string, number>`. The **layout** identifies which positions are open, not just how many.

### R1. Infer fixed arguments

**User story:** As a library author, I want to write one function for all `Monad<Either<E, _>>` instances instead of one function per error type.

1. **R1.1** WHEN `Monad<Either<string, _>>` is passed to a parameter of type `Monad<Either<E, _>>` THEN the checker SHALL infer `E = string`.
2. **R1.2** WHEN `G<string, _>` is matched against `F<E, _>` for compatible constructor parameters THEN the checker SHALL infer `F` from `G` and `E = string`.
3. **R1.3** IF two concrete constructors have different resolved symbols, arities, or open positions THEN the checker SHALL NOT infer fixed arguments by pairing their slots, even if their members are structurally identical.

### R2. Infer a constructor from an applied type

**User story:** As a caller, I want `extract`, `liftA2`, fluent operations, and `Do` to infer the constructor and its open arguments from my values.

Let `m` be the number of local source arguments after applying alias defaults. Let `k` be the number of arguments in the target application `F<T₀, …, Tₖ₋₁>`.

1. **R2.1** WHEN `m = k` THEN the checker SHALL preserve exact-arity inference and its priority. WHEN `m < k` THEN the checker SHALL infer neither `F` nor its arguments from that site.
2. **R2.2** WHEN `m > k` and no stronger constructor determines the layout THEN the checker SHALL fix the first `m − k` arguments and infer the open arguments from the last `k` in order. This applies to named constructors, aliases with defaults, and applications of constructor parameters.
3. **R2.3** WHEN a fixed or higher-priority constructor supplies a compatible layout THEN the checker SHALL use that layout in either argument order. The discarded guess SHALL NOT contribute candidates for the open arguments.
4. **R2.4** WHEN a stronger constructor conflicts with the source identity or fixed arguments THEN the checker SHALL retain the stronger constructor and check the argument against it, not substitute a right-biased guess to make the call succeed.
5. **R2.5** WHEN compatible candidates differ in covariant or contravariant fixed slots THEN the checker SHALL produce one applicable constructor with a union in each covariant slot and an intersection in each contravariant slot. It SHALL NOT merge distinct constructor identities or layouts.

Examples for R2 (each row is independent):

| Source | Target | Stronger evidence | Required inference from this site |
| --- | --- | --- | --- |
| `Option<number>` | `F<A>` | None | `F = Option`, `A = number` |
| `Option<number>` | `F<E, A>` | None | No candidates |
| `Either<string, number>` | `F<A>` | None | `F = Either<string, _>`, `A = number` |
| `Either<string, number>` | `F<A>` | `Functor<Either<_, number>>` for `Functor<F>` | `F = Either<_, number>`, `A = string`, not `string \| number` |
| `Effect<Env, Err, number>` | `F<E, A>` | None | `F = Effect<Env, _, _>`, `E = Err`, `A = number` |
| `G<E, A>` | `F<T>` | None | `F = G<E, _>`, `T = A` |

### R3. Preserve the constructor through inheritance

**User story:** As a caller, I want to pass a `Monad` where a `Functor` is expected without restating the constructor.

1. **R3.1** WHEN an interface or class reaches a requested generic base through one or more inheritance steps THEN the checker SHALL infer the constructor from the instantiated base. For `Monad<T> → Applicative<T> → Functor<T>`, both `Either<string, _>` and `Either<_, number>` SHALL retain their original layout when inferring `Functor<F>`.
2. **R3.2** WHEN a provider returns a subtype of the requested evidence THEN the deriver SHALL infer the provider's parameters from the corresponding instantiated base of its return type. This does not make a base value assignable to a subtype.

### R4. Infer generic derivation rules

**User story:** As a typeclass author, I want a single rule to derive `Monad<Either<E, _>>` for every permitted `E`.

1. **R4.1** WHEN `Derive<Monad<Either<string, _>>>()` selects the rule below THEN the deriver SHALL infer `E = string`, not `E = Either<string, _>`, even though the two argument lists have equal length.
2. **R4.2** IF an inferred HKT candidate violates a constraint, fails rule validation, or returns a type not assignable to the request THEN the deriver SHALL skip it and try the next candidate. IF none succeeds THEN it SHALL report the existing derivation failure without reporting a rejected candidate as the selected rule.

```ts
/** @tsplus derive std/Monad[std/Either]<_> 1 */
export declare function deriveEitherMonad<E>(...args: []): Monad<Either<E, _>>;
```

### R5. Use generic implicit factories

**User story:** As a library author, I want to export one generic factory that supplies evidence to both `Derive` and `@tsplus auto` callers.

```ts
/** @tsplus implicit */
export declare function makeEitherMonad<E>(): Monad<Either<E, _>>;
```

1. **R5.1** WHEN a top-level `@tsplus implicit` function or variable has a generic call signature callable with no arguments and no auto dependencies THEN the deriver SHALL consider its result for HKT evidence. Optional, defaulted, and rest parameters qualify only if the empty argument list is valid.
2. **R5.2** WHEN the example factory is the only provider THEN `Derive` and omitted `@tsplus auto` arguments SHALL resolve `Monad`, `Applicative`, and `Functor` applied to `Either<string, _>` with `E = string`. Each use SHALL emit one `makeEitherMonad()` call, not a reference to the function or a shared result.
3. **R5.3** IF a factory requires an argument, needs auto evidence, is block-local, or is being initialized at the use site THEN the deriver SHALL NOT invoke it. WHEN a variable is unavailable before its declaration THEN the deriver SHALL skip it. A hoisted function declaration SHALL remain eligible before its declaration.
4. **R5.4** WHEN existing local evidence matches THEN it SHALL retain precedence. WHEN a registered variable matches directly as a value THEN the deriver SHALL use the value without invoking it. IF a factory fails tag, constraint, or result checks THEN search SHALL continue.

### R6. Compatibility and exclusions

**User story:** As a project maintainer, I want to enable HKT support without changing ordinary inference or implicit lookup.

1. **R6.1** WHEN `experimentalHigherKindedTypes` is off THEN the compiler SHALL preserve existing inference, diagnostics, evidence selection, and emit.
2. **R6.2** WHEN the flag is on but the inference or evidence request does not involve higher-kinded types THEN the compiler SHALL preserve ordinary generic inference and evidence lookup. A generic signature alone does not qualify.

This proposal does not add declaration-site slot annotations, structural matching of unrelated constructors, local implicit factories, or automatic dependency injection into factories. Use `@tsplus derive` for providers that need evidence. No new syntax, compiler options, AST nodes, or emit formats are required.

## 2. Design

### D1. Compare constructors before structural inference (R1)

[The inference engine](../../../tsc/internal/checker/inference.go) compares reference arguments but does not currently decompose two `TypeConstructorType` values. Add `inferFromTypeConstructors` to `inferFromTypes` before the object fallback.

Require equal arity, equal `fixedArguments` lengths, and identical `nil` positions **for every match**. For named constructors, also require the same symbol after `SkipAlias`. For two constructor parameters, infer from the source `targetType` to the target `targetType`. Do not treat two absent symbols as proof of identity.

Infer each non-`nil` pair using the target parameter's variance. Follow [constructor comparison in the relater](../../../tsc/internal/checker/relater.go#L3496-L3520) for alias and reference variances. Reuse the checker's recursion guard and existing type-argument inference rather than comparing members of the constructed types.

### D2. Choose the layout before committing open arguments (R2)

`inferFromTypeApplication` currently rejects unequal arities. Keep its source selection: use the arguments of a `TypeApplicationType`, the alias arguments, or the local arguments of a non-tuple reference. Exclude outer type parameters and fill omitted alias defaults with `fillMissingTypeArguments` before comparing arities.

For `m ≤ k`, follow R2.1. For `m > k`:

1. Inspect the inference information for `F`. A usable constructor must match the source symbol or constructor parameter, have `m` positions, and leave exactly `k` open. Infer from fixed pairs where applicable and pass the open source arguments to the target arguments in position order.
2. Without a stronger candidate, construct a `TypeConstructorType` with the leading arguments fixed and `k` trailing `nil` entries. Retain the named symbol or `targetType` for a source such as `G<E, A>`. Give both the constructor and its open arguments lower priority than direct evidence.
3. Retain the source, target, and inference context needed to revisit provisional sites within the same inference pass. If stronger evidence changes the layout, replay those sites with the winning layout before fixing the affected arguments. Replace only provisional contributions; preserve candidates from independent sites. Do not append a second equal-priority guess or rewrite an already fixed parameter.

**Why priority alone is insufficient:** In `use(either, leftFunctor)`, the first argument suggests `A = number`. Replacing only `F` leaves the wrong `A`. The reverse argument order must also produce `A = string`.

In `getCovariantInference` and `getContravariantInference`, merge only candidates with the same identity and layout. Keep equal fixed slots unchanged and combine differing slots as in R2.5. If a differing slot has no supported variance, leave the candidates to existing inference and applicability checks. A union of constructors is not itself applicable: the expected result for two covariant error types is `Either<string | number, _>`.

### D3. Match instantiated bases in the correct direction (R3, R6)

`inferFromObjectTypes` currently compares reference arguments directly for matching targets or arrays. Preserve those paths. For different class or interface targets, use the new walk only with the flag enabled and an HKT inference target, such as `Functor<F>` where `F<_>` is a constructor parameter.

Walk from the subtype to its bases. At each step, instantiate `getBaseTypes` results with a mapper from the current reference's type parameters to its actual arguments. Track visited references to avoid cycles. Match by reference target, not member shape. If no base matches, retain ordinary structural inference.

| Caller | Walk from | Infer from | Infer into |
| --- | --- | --- | --- |
| Function argument | Actual `Monad<Either<string, _>>` | Its `Functor<Either<string, _>>` base | Parameter `Functor<F>` |
| Evidence request | Provider result `Monad<Either<E, _>>` | Request `Functor<Either<string, _>>` | Provider base `Functor<Either<E, _>>` |

Share the base lookup, not the inference direction. For evidence, `inferFromRequestedTypeToReturnType` should use the exact return type when the heads already match. Always check the **full instantiated result** against the request before accepting evidence.

### D4. Validate inferred providers before selection (R4–R6)

In [tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go), `derive` currently infers only on an argument-count mismatch with a constructor parameter. `validRuleArguments` correctly rejects a constructor supplied for an ordinary parameter. Change how the arguments are obtained, not what validation accepts.

- **Rules:** Preserve registration filters, ordering, and existing transformations. For HKT requests, use return-type inference when counts differ, transformed arguments include a constructor, or positional validation fails for an HKT signature. Create a fresh inference context per candidate. Check argument count before `validRuleArguments`, instantiate the signature, and retain the rest-tuple dependency checks. For inferred HKT candidates, reject an incompatible return before committing diagnostics or resolving dependencies. Preserve the existing non-HKT error path.
- **Factories:** `evidence` currently checks registered variables as values. Keep local lookup unchanged. In registry order, try the existing direct variable match first. For HKT requests only, inspect eligible top-level function and variable call signatures. Require type parameters, zero minimum arguments, a valid empty call, and no auto dependencies. Keep `tsPlusInitializing` for both declaration forms and the declaration-order check for variables only.
- **Matching:** Check requested implicit tags against the matching result or instantiated base, not the factory function type. Infer and validate as for rules, without requiring a rule's rest-tuple signature. Reject a mismatch without preventing later providers from matching.
- **Emit:** Keep `DerivationExported` for direct values. For a factory, use `DerivationRule` with the registered operation and no inputs. [The evidence transformer](../../../tsc/internal/transformers/tsplustransforms/evidence.go#L98-L119) already emits the call. Stateful dictionaries that need shared identity should remain values.

### D5. Limits of inference (R2, R6)

Partial inference can make a previously inapplicable overload viable. Candidate priority governs inference within a signature, not overload order. Keep normal overload resolution.

The checker can fix `F = Either<never, _>` from `Either.right(21)` before checking a context-sensitive `flatMap` callback. Replaying provisional layouts does not reopen fixed parameters across passes. Use an input annotated `Either<string, number>` when the callback can return either `Left<string>` or `Right<number>`.

## 3. Implementation tasks and verification

For each task, add the smallest failing case first. Inspect inferred types and diagnostics, not just whether a call compiles. Keep rule and factory fixtures separate so one provider cannot hide a failure in the other.

- [x] **T1. Compare fixed slots** (R1; D1). Create `tsc/testdata/tests/cases/compiler/hktPartialInference.ts`. Test named and parameter constructors, different symbols with identical members, and mismatched layouts. Implement constructor comparison in `inference.go`. Verify the positive cases infer `string` and negative cases contribute no fixed-slot inference.
- [x] **T2. Infer trailing arguments** (R2.1–R2.2; D2). In [hktStage3.ts](../../../tsc/testdata/tests/cases/compiler/hktStage3.ts), expect `extract(either)` to return `number` and add `flip(option)` as the lower-arity error. Implement source normalization and partial synthesis. Cover the R2 table, an alias with an omitted default, and a local class with outer parameters.
- [x] **T3. Honor stronger evidence** (R2.3–R2.4; D2). Add both argument orders with `Either<_, number>`, an incompatible fixed slot, and an independent argument contributing to `A`. Implement provisional-site handling. Verify both orders infer exactly `string` for the table example and incompatible calls fail.
- [x] **T4. Merge compatible candidates** (R2.5; D2). Exercise both inference directions, covariant union, contravariant intersection, and incompatible layouts. Implement the merge and verify the resulting constructor can be applied, including `Either<string | number, _>`.
- [x] **T5. Infer through bases** (R3.1, R6; D3). Test transitive interface and class bases with both layouts, plus ordinary generic controls. Implement instantiated base lookup and verify `Functor<F>` preserves the supplied constructor.
- [x] **T6. Infer rule arguments** (R3.2, R4, R6; D3–D4). In [hktTsPlusIntegration.ts](../../../tsc/testdata/tests/cases/compiler/hktTsPlusIntegration.ts) and [hkt_test.go](../../../tsc/internal/tsplustest/hkt_test.go), isolate the `Either` rule. Implement provider inference. Verify equal counts, a rejected candidate followed by a valid rule, and failure when all candidates are invalid.
- [x] **T7. Resolve and emit factories** (R3.2, R5, R6; D3–D4). Extend the integration fixtures with function and variable factories. Test all three requested typeclasses through `Derive` and `auto`, including a hoisted function, optional/defaulted parameters, and rest tuples accepting or rejecting `[]`. Check required and auto parameters, local scope, initialization, declaration order, tags, direct values, and ordinary non-HKT requests. Verify emitted calls and value references separately.
- [x] **T8. Verify callers and compatibility** (R2, R3, R5, R6; D2–D5). Cover `Either.right(21).map(n => n + 1)`, annotated `flatMap`, `liftA2`, and `Do`. Compare ordinary inference and evidence controls with the flag on and off. Update the scope and R6 of [the original HKT spec](higher-kinded-types.md) when implementing the change. Review and accept only intended baseline changes.

Run focused tests from the repository root with a session-specific temporary `GOCACHE`:

```sh
go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
go -C ./tsc test ./internal/tsplustest
```

Compare generated files in `tsc/testdata/baselines/local` with `tsc/testdata/baselines/reference`. Before running `npx hereby baseline-accept`, confirm that no unrelated local baselines would be accepted. Review the resulting diff, rerun both focused suites, then run `npx hereby lint` and `npx hereby test`. Completion requires passing suites, the expected inferred types and emitted calls, and no unrelated diagnostic or baseline changes.
