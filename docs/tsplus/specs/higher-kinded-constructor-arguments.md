# Partial application with constructor-kinded fixed arguments

**Status:** Specification for enabling partial application of generic constructors that take higher-kinded type parameters (such as monad transformers `EitherT<F<_>, E, A>`, `OptionT<F<_>, A>`, `ReaderT<F<_>, R, A>`, and `StateT<F<_>, S, A>`) into first-order constructors like `EitherT<Option, string, _>`, `EitherT<F, E, _>`, `EitherT<Option, _, _>`, and nested `EitherT<Either<number, _>, string, _>`, without introducing higher-order kinds (`_<_>`). Derived from [higher-kinded-types.md](higher-kinded-types.md) and [higher-kinded-types-inference.md](higher-kinded-types-inference.md).

## 1. Requirements

### R1. Resolve constructor-kinded fixed arguments in partial applications

**User story:** As a library author, I want to partially apply `EitherT<F<_>, E, A>` as `EitherT<Option, string, _>`, `EitherT<F, E, _>`, or `EitherT<Either<number, _>, string, _>` so monad transformers can participate in first-order typeclasses like `Monad<F<_>>` and `Bifunctor<F<_, _>>`.

1. **R1.1** WHEN `experimentalHigherKindedTypes` is `true` AND a type reference in constructor-expected mode partially applies a target whose `i`-th type parameter is a constructor parameter `F<...>` AND the `i`-th argument is not `_` THEN the checker SHALL resolve the `i`-th argument in constructor mode (`getTypeArgumentNodeType`), supporting bare constructors (`EitherT<Option, string, _>`), constructor type parameters (`EitherT<F, E, _>`), and nested partial applications (`EitherT<Either<number, _>, string, _>`).
2. **R1.2** WHEN checking the AST of a constructor-expected type argument THEN the checker SHALL check constructor-kinded fixed arguments as constructor type arguments rather than ordinary type references, avoiding false `TS2314` diagnostics.

### R2. Reject open constructor-kinded slots (no higher-order kinds)

**User story:** As a compiler maintainer, I want the kind system to remain strictly first-order so transformer definitions cannot create unsupported higher-order constructors.

1. **R2.1** WHEN `_` appears in a position whose target type parameter is a constructor parameter (such as `EitherT<_, string, number>`) THEN the checker SHALL reject the partial application as an invalid type constructor.
2. **R2.2** WHEN a bare constructor with a constructor-kinded parameter (such as bare `EitherT` or `OptionT`) is passed to or inferred for a first-order kind parameter (such as `G<_, _, _>` or `F<_>`) THEN the checker SHALL reject it as an invalid type constructor.

### R3. Validate arity and kind constraints of fixed constructor arguments

**User story:** As a developer, I want invalid fixed constructor arguments in a partial application to be caught at the instantiation site with clear diagnostics.

1. **R3.1** WHEN validating a partially applied constructor whose `i`-th parameter is a constructor parameter `F<...>` THEN the checker SHALL validate the fixed argument's constructor kind, arity, and contravariant kind constraints against `F<...>` (using the fixed-argument mapper for dependent kind bounds).
2. **R3.2** IF a non-constructor type (`EitherT<number, string, _>`), wrong-arity constructor (`EitherT<Either, string, _>`), or incompatible-constraint constructor (`EitherT<NumericBox, string, _>`) is supplied THEN the checker SHALL report the existing HKT diagnostics at the fixed argument node.

### R4. Preserve constructor-kinded fixed slots during candidate merging

**User story:** As a caller, I want inference across multiple `EitherT` arguments to keep constructor slots well-formed instead of producing nonsensical unions or intersections of type constructors.

1. **R4.1** WHEN `mergeConstructorCandidates` merges multiple `TypeConstructorType` candidates that differ in a constructor-kinded fixed slot THEN it SHALL NOT synthesize a union or intersection of constructors (for example, never `Option | Array`).
2. **R4.2** WHEN candidates share the same constructor identity and layout in a fixed constructor slot (such as `EitherT<Either<string, _>, number, _>` and `EitherT<Either<boolean, _>, number, _>`) THEN `mergeConstructorCandidates` SHALL recursively merge that fixed constructor slot; otherwise it SHALL return `nil`.

### R5. Integration with inference, `tsplus` derivation, and `.d.ts` emit

**User story:** As a `tsplus` user, I want fluent methods, `Do`, `liftA2`, `@tsplus derive`, and declaration emit to work seamlessly with `EitherT` once its constructor-kinded fixed arguments are supported.

1. **R5.1** WHEN inferring `G<A>` from `EitherT<Option, string, number>` THEN the checker SHALL infer `G = EitherT<Option, string, _>` and `A = number`, and WHEN inferring `B<E, A>` THEN it SHALL infer `B = EitherT<Option, _, _>`, `E = string`, and `A = number`.
2. **R5.2** WHEN `Derive<Monad<EitherT<Option, string, _>>>()` or `@tsplus auto` requests `Monad<EitherT<Option, string, _>>` (or its bases `Applicative`/`Functor`) with a rule `/** @tsplus derive std/Monad[std/EitherT]<_> 1 */ deriveEitherTMonad<F<_>, E>(...args: [Monad<F>]): Monad<EitherT<F, E, _>>` THEN the deriver SHALL infer `F = Option` and `E = string`, derive `Monad<Option>`, and emit the rule call.
3. **R5.3** WHEN emitting `.d.ts` declarations containing `EitherT<Option, string, _>`, `EitherT<F, E, _>`, or `EitherT<Either<number, _>, string, _>` THEN `NodeBuilder` SHALL preserve native syntax cleanly for downstream consumers.

### Scope and explicit exclusions

**In scope:**
- The four checker updates in [hkt.go](../../../tsc/internal/checker/hkt.go) and [inference.go](../../../tsc/internal/checker/inference.go).
- Compiler golden tests (`tsc/testdata/tests/cases/compiler/hktConstructorArgs.ts`).
- `tsplus` integration tests in [hkt_test.go](../../../tsc/internal/tsplustest/hkt_test.go).
- An `EitherT` addition/example in `examples/typeclasses/`.

**Explicitly excluded:**
- Higher-order kind parameters (`T<_<_>, _>`) and `MonadTrans<T<_<_>, _>>`.
- New syntax, AST nodes, compiler options, or diagnostic codes.
- Transparent union-alias transformers (`type EitherT<F<_>, E, A> = F<Either<E, A>>`), which collapse to `F` instead of preserving nominal transformer identity.

## 2. Design

### Overview

The smallest complete diff keeps the existing HKT representation (`TypeConstructorType` and `TypeApplicationType`) and extends four sites so fixed slots in a partial application are resolved, checked, validated, and merged according to whether the corresponding target parameter is itself a constructor parameter. No new AST kinds, compiler flags, or diagnostics are introduced.

```mermaid
flowchart LR
  Node["EitherT<Option, string, _>"] --> Resolve["getTypeConstructorFromTypeNodeWorker\n(getTypeArgumentNodeType per slot)"]
  Node --> Check["checkConstructorTypeArgumentNode\n(recursive check per slot)"]
  Resolve --> Validate["validateTypeConstructorArgument\n(recursive kind check on fixed slots;\nreject open constructor slots)"]
  Validate --> Merge["mergeConstructorCandidates\n(recursive merge on fixed constructor slots)"]
  Merge --> Ready["Existing instantiate, relate,\ninfer, derive, and .d.ts emit"]
```

### Key decisions

1. **Reuse existing constructor resolution and validation recursively.**
   - *Context:* `EitherT<Option, string, _>` has a constructor-kinded fixed argument (`Option`) in slot 0 and ordinary fixed/open slots in positions 1 and 2.
   - *Options:* (1) Add a parallel transformer representation. (2) Reuse `getTypeArgumentNodeType`, `checkConstructorTypeArgumentNode`, and `validateTypeConstructorArgument` for slots whose target parameter satisfies `isConstructorTypeParameter`.
   - *Decision:* Option 2.
   - *Rationale:* Zero new types or caches, and nesting (`EitherT<Either<number, _>, string, _>`) works automatically.

2. **Reject open constructor-kinded slots to stay strictly first-order.**
   - *Context:* Allowing `_` in `F<_>` position (`EitherT<_, string, number>`) or passing bare `EitherT` to `G<_, _, _>` would create a higher-order constructor.
   - *Decision:* Return `c.errorType` in `getTypeConstructorFromTypeNodeWorker` when a `_` placeholder targets a constructor parameter, and reject open constructor-kinded parameters in `validateTypeConstructorArgument`.
   - *Rationale:* Preserves the non-goal from [higher-kinded-types.md](higher-kinded-types.md) without silently mis-typing transformers.

3. **Recursively merge constructor-kinded fixed slots (never union/intersection of constructors).**
   - *Context:* `mergeConstructorCandidates` currently combines differing fixed arguments with `getUnionType` or `getIntersectionType`. For `EitherT<Option, string, _>` vs `EitherT<Array, string, _>`, that would synthesize `Option | Array`, which is not a valid constructor.
   - *Decision:* When a differing fixed slot holds constructor types (or constructor type parameters), recursively call `mergeConstructorCandidates` on those slot arguments (if they are `TypeConstructorType` values with compatible identity and layout); otherwise return `nil`.
   - *Rationale:* Matches [higher-kinded-types-inference.md](higher-kinded-types-inference.md#r2-infer-a-constructor-from-an-applied-type) R2.5 ("It SHALL NOT merge distinct constructor identities or layouts").

4. **Use a wrapper `interface` for nominal transformers.**
   - *Context:* A transparent alias `type EitherT<F<_>, E, A> = F<Either<E, A>>` reduces to `F<Either<E, A>>` and loses `EitherT`'s constructor identity during fluent lookup and `Monad` derivation.
   - *Decision:* Document and test transformers as wrapper interfaces (`export interface EitherT<F<_>, E, A> { readonly value: F<Either<E, A>>; }`).
   - *Rationale:* Gives `EitherT` a distinct nominal constructor symbol while `F<Either<E, A>>` remains accessible via `.value`.

### Components and interfaces

#### D1. `getTypeConstructorFromTypeNodeWorker` ([tsc/internal/checker/hkt.go:173-224](../../../tsc/internal/checker/hkt.go#L173-L224)) — R1.1, R2.1
- In the loop over `args`:
  - If `isTypePlaceholderNode(arg)`:
    - If `c.isConstructorTypeParameter(params[i])`, return `c.errorType` (open constructor-kinded slot is unsupported).
    - Otherwise increment `open`.
  - Else resolve `fixed[i]` with `c.getTypeArgumentNodeType(arg, params[i])` instead of `c.getTypeFromTypeNode(arg)`.
- Bare constructors (`len(args) == 0`), constructor type parameters (`EitherT<F, E, _>`), and nested partial applications (`EitherT<Either<number, _>, string, _>`) are all handled by this single change.

#### D2. `checkConstructorTypeArgumentNode` ([tsc/internal/checker/hkt.go:403-411](../../../tsc/internal/checker/hkt.go#L403-L411)) — R1.2
- Fetch target type parameters via `params := c.getTypeReferenceTypeParametersForCheck(node)`.
- For each non-placeholder argument `arg` at index `i`:
  - If `i < len(params) && c.isConstructorTypeParameter(params[i])`, recurse with `c.checkConstructorTypeArgumentNode(arg)`.
  - Otherwise keep `c.checkSourceElement(arg)`.

#### D3. `validateTypeConstructorArgument` ([tsc/internal/checker/hkt.go:480-551](../../../tsc/internal/checker/hkt.go#L480-L551)) — R2.2, R3.1, R3.2
- In the loop over `params`:
  - When `c.isConstructorTypeParameter(param)`:
    - If `!isFixed` (an open slot, including bare `EitherT` passed to a first-order parameter `G<_, _, _>`): reject as invalid (report `Type_0_is_not_a_valid_type_constructor_for_kind_parameter_1` when `reportErrors` is true) and return `false`.
    - If `isFixed`: validate `arg` recursively with `c.validateTypeConstructorArgument(arg, param, fixedMapper, argArgNode)`, where `argArgNode` is `argNode.TypeArguments()[i]` when `argNode != nil && i < len(argNode.TypeArguments())` (else `argNode`). If validation returns `false`, return `false`.
    - `continue` (do not run the ordinary `getConstraintOfTypeParameter` check on constructor parameters).
  - Keep existing `getConstraintOfTypeParameter` checking for ordinary (non-constructor) slots.

#### D4. `mergeConstructorCandidates` ([tsc/internal/checker/inference.go:1678-1720](../../../tsc/internal/checker/inference.go#L1678-L1720)) — R4.1, R4.2
- Before calling `getUnionType`/`getIntersectionType` on differing `args` for slot `i`:
  - Check whether any element of `args` satisfies `a.kind == typeKindTypeConstructor || c.isConstructorTypeParameter(a)`.
  - If so, compute slot contravariance (`slotContravariant := (variance == VarianceFlagsContravariant) != contravariant`) and recursively call `merged := c.mergeConstructorCandidates(args, slotContravariant)`.
  - If `merged == nil`, return `nil`. Otherwise assign `fixed[i] = merged` and `continue`.
- This preserves covariant/contravariant merging for compatible nested constructors while refusing to union distinct constructor identities (`Option` vs `Array`) or bare constructor parameters (`F` vs `G`).

#### D5. Already-working paths (verify, no changes expected) — R5
- `instantiateHigherKindedType` and `applyTypeConstructor` ([tsc/internal/checker/hkt.go:272-353](../../../tsc/internal/checker/hkt.go#L272-L353)): instantiate non-nil `fixedArguments` and fill open slots left-to-right.
- `relater.go` ([tsc/internal/checker/relater.go:3491-3512](../../../tsc/internal/checker/relater.go#L3491-L3512)): compares `fixedArguments` with `typeArgumentsRelatedTo`, which handles `TypeConstructorType` slots.
- `inference.go` (`inferFromTypeConstructors` and `inferFromTypeApplication`): pairs fixed constructor slots and leaves trailing open slots.
- `nodebuilderimpl.go` ([tsc/internal/checker/nodebuilderimpl.go:3595-3625](../../../tsc/internal/checker/nodebuilderimpl.go#L3595-L3625)): serializes each non-nil `fixedArguments[i]` via `typeToTypeNode`, which already handles `TypeConstructorType` and constructor `TypeParameter`.
- `tsplus_derivation.go`: `inferProvider` and `tsPlusImplicitTags` already traverse `TypeConstructorType` and `fixedArguments`.

### Error handling and risks

- **Diagnostics reused (no new codes):**
  - Open constructor slot / bare higher-order constructor: `Type_0_is_not_a_valid_type_constructor_for_kind_parameter_1`.
  - Wrong-arity fixed constructor (`EitherT<Either, string, _>`): `Type_constructor_0_takes_1_type_argument_s_but_kind_parameter_2_expects_3`.
  - Incompatible fixed constructor constraint (`EitherT<NumericBox, string, _>`): `Type_constructor_0_has_parameter_constraint_1_which_does_not_accept_kind_constraint_2`.
  - Non-constructor in constructor slot (`EitherT<number, string, _>`): `Type_0_is_not_a_valid_type_constructor_for_kind_parameter_1`.
- **Recursion bound:** Recursive calls in `checkConstructorTypeArgumentNode` and `validateTypeConstructorArgument` descend strictly into AST child type arguments / fixed constructor slots; cyclic alias definitions are guarded by existing instantiation depth checks.
- **Zero flag-off impact:** All touched functions only execute when `experimentalHigherKindedTypes` is `true` and a constructor-expected type position is resolved.
- **Note on `relater.go`:** Verify during implementation that `typeArgumentsRelatedTo` handles nested `TypeConstructorType` arguments (`EitherT<Option, string, _>` vs `EitherT<Array, string, _>` and `EitherT<Either<string, _>, number, _>` vs `EitherT<Either<number, _>, number, _>`) without reporting spurious assignability errors or passing incompatible constructors.
- **Note on `nodebuilderimpl.go`:** Verify `EitherT<Option, string, _>` prints `Option` cleanly (not `Option<A>`) inside `typeToTypeNode`.

## 3. Implementation tasks and verification

Follow [AGENTS.md](../../../AGENTS.md): add minimal failing tests first, verify failure, apply the minimal diff, re-run tests, and accept only intended baselines.

- [x] **T1. Resolve and check constructor-kinded fixed arguments (R1, R2.1)**
  - Add compiler test `tsc/testdata/tests/cases/compiler/hktConstructorArgs.ts` covering `EitherT<Option, string, _>`, `EitherT<F, E, _>`, `EitherT<Either<number, _>, string, _>`, `Bifunctor<EitherT<Option, _, _>>`, partial inference (`G<A>` and `B<E, A>` from `EitherT<Option, string, number>`), and `.d.ts` emit.
  - Implement D1 (`getTypeConstructorFromTypeNodeWorker`) and D2 (`checkConstructorTypeArgumentNode`) in [tsc/internal/checker/hkt.go](../../../tsc/internal/checker/hkt.go).
  - Verify `go -C ./tsc test -run='TestLocal/hktConstructorArgs' ./internal/testrunner`.
  - _Requirements: R1.1, R1.2, R2.1, R5.1, R5.3_

- [x] **T2. Validate fixed and open constructor slots (R2.2, R3)**
  - Add negative compiler test `tsc/testdata/tests/cases/compiler/hktConstructorArgsErrors.ts` covering `EitherT<number, string, _>`, `EitherT<Either, string, _>`, `EitherT<NumericBox, string, _>`, `EitherT<_, string, number>`, and bare `EitherT` passed to `G<_, _, _>`.
  - Implement D3 (`validateTypeConstructorArgument`) in [tsc/internal/checker/hkt.go](../../../tsc/internal/checker/hkt.go).
  - Verify expected diagnostics at the offending argument nodes and confirm `EitherT<Option, string, _>` vs `EitherT<Array, string, _>` is rejected by relation.
  - _Requirements: R2.1, R2.2, R3.1, R3.2_

- [x] **T3. Safely merge constructor-kinded fixed slots (R4)**
  - Add compiler test cases covering compatible merges (`EitherT<Option, string, _>` + `EitherT<Option, number, _>`, nested `EitherT<Either<string, _>, number, _>` + `EitherT<Either<boolean, _>, number, _>`) and incompatible merges (`EitherT<Option, string, _>` + `EitherT<Array, string, _>`).
  - Implement D4 (`mergeConstructorCandidates`) in [tsc/internal/checker/inference.go](../../../tsc/internal/checker/inference.go).
  - Verify no `Option | Array` constructor union is synthesized.
  - _Requirements: R4.1, R4.2_

- [x] **T4. Verify `tsplus` integration and declaration consumers (R5)**
  - Add an integration test in [tsc/internal/tsplustest/hkt_test.go](../../../tsc/internal/tsplustest/hkt_test.go) defining `EitherT<F<_>, E, A>` with `/** @tsplus derive std/Monad[std/EitherT]<_> 1 */ deriveEitherTMonad<F<_>, E>(...args: [Monad<F>]): Monad<EitherT<F, E, _>>`.
  - Exercise `Derive<Monad<EitherT<Option, string, _>>>()`, fluent `.map`/`.flatMap`, `Do`, `liftA2`, stacked `EitherT<Either<number, _>, string, _>`, and a fresh `.d.ts` consumer.
  - _Requirements: R5.1, R5.2, R5.3_

- [x] **T5. Run full validation and add `EitherT` example**
  - Run the verification commands below, review diffs before `npx hereby baseline-accept`, and confirm zero unrelated baseline changes.
  - Optionally add `EitherT` (and its `Monad` derive rule) to `examples/typeclasses/`.
  - _Requirements: R1, R2, R3, R4, R5_

### Verification commands

```sh
go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
go -C ./tsc test ./internal/tsplustest
npx hereby lint
npx hereby test
```
