# Spec: Kind Variance Annotations (`Kind<Out<_>>`) and Automatic Covariant `TypeApplication` Unification

## 1. Goal and Acceptance Criteria

This specification adds slot variance wrappers (`Out<T>`, `In<T>`, and `InOut<T>`) inside non-shadowed `Kind<...>` constraints, validates constructor slot variance, uses declared slot variance when relating and inferring deferred `TypeApplicationType` values, fixes an inference gap for unaliased union sources against `TypeApplicationType` targets, and automatically unifies unaliased unions of all-`Out` `TypeApplicationType` values.

The goal is sound automatic union unification for covariant higher-kinded type constructors so the `EitherT.flatMap` case in `fncts/packages/base/src/data/EitherT/api.ts` infers `F<Either<E | E1, B>>` without casts once `Monad` and `EitherT` use `Kind<Out<_>>`.

Acceptance criteria:

1. When `experimentalHigherKindedTypes` is `true`, `F extends Kind<Out<_>>`, `F extends Kind<In<_>>`, `F extends Kind<InOut<_>>`, `F extends Kind<Out<number>>`, and multi-arity combinations such as `F extends Kind<In<_>, Out<_>>` parse as standard TypeScript and resolve to their declared slot variances and bounds.
2. When a user declares or imports a type named `Out`, `In`, or `InOut` in scope, that name keeps its ordinary TypeScript meaning inside `Kind<...>` and acts as an invariant slot bound rather than a variance wrapper.
3. Passing a concrete constructor or another constructor type parameter to a `Kind<...>` parameter succeeds in `validateTypeConstructorArgument` only when each open slot variance is compatible: `Out` accepts `Covariant`, `Bivariant`, or `Independent` (rejecting `Invariant`, `Contravariant`, and `Unmeasurable`), `In` accepts `Contravariant`, `Bivariant`, or `Independent` (rejecting `Invariant`, `Covariant`, and `Unmeasurable`), and `InOut` or bare `_`/bound accepts any slot variance. Incompatible variance reports diagnostic code `50263`.
4. Relating `F<A>` to `F<B>` in `relater.go` uses `getKindParameterVariances(s.target)` instead of a hardcoded all-`VarianceFlagsInvariant` slice, so `F<A>` is assignable to `F<B>` when `F extends Kind<Out<_>>` and `A` is assignable to `B`, while bare `F extends Kind<_>` stays invariant.
5. An unaliased reduced union `F<A1, ...> | F<A2, ...>` whose members all share the same `target` and arity (`arity > 0`) automatically unifies to `F<A1 | A2, ...>` when every slot of `F` has `kindVariance == VarianceFlagsCovariant`, whenever `experimentalHigherKindedTypes` is `true` regardless of `tsPlusEnabled`. If any slot is `In` or invariant, the union remains un-unified.
6. Per-slot `getUnionType` calls trigger inner `@tsplus unify` rules (for example, `Either<E, B> | Either<E1, B>` unifies to `Either<E | E1, B>`), so `F<Either<E, B>> | F<Either<E1, B>>` with `F extends Kind<Out<_>>` unifies to `F<Either<E | E1, B>>` and makes the `EitherT.flatMap` pattern infer and type-check without casts.
7. In `inference.go`, an unaliased union source against a `TypeApplicationType` target splits into its union constituents instead of dropping inference, and `inferFromTypeApplication` and `resolvePartialSites` pass `getKindParameterVariances(target.target)` to `inferFromTypeArguments`.
8. Declaration emit (`nodebuilderimpl.go`) and LSP hover (`hover.go`) render `Out<...>` for covariant slots, `In<...>` for contravariant slots, and bare `_` or bound type for invariant slots. All existing HKT compiler tests, `tsplustest`, LSP HKT tests, and the full `typescript-go` test suite pass without unintended baseline diffs.

## 2. Agreed Scope and Explicit Exclusions

In scope:

- Variance wrapper recognition (`Out<T>`, `In<T>`, `InOut<T>`) inside non-shadowed `Kind<...>` constraints in `typescript-go`.
- Storing slot variance on synthetic kind parameter types in `types.go` and enforcing slot variance compatibility in `validateTypeConstructorArgument`.
- Using declared slot variances in `relater.go` (`TypeApplicationType` relation) and `inference.go` (`inferFromTypeApplication`, `resolvePartialSites`, and relaxing `constructorVariances` for bare constructors).
- Fixing unaliased union sources against `TypeApplicationType` targets in `inference.go`.
- Automatic union unification for all-`Out` `TypeApplicationType` unions via `unifyHigherKindedUnion` in `getUnionTypeFromSortedListEx`.
- Updating `checker.go`, `exports.go`, `nodecopy.go`, `nodebuilderimpl.go`, `hover.go`, and `diagnosticMessages.json` (diagnostic code `50263`).
- Adding `tsc/testdata/tests/cases/compiler/hktKindVariance.ts` (with baselines), updating `tsc/internal/ls/hkt_test.go`, and verifying the `EitherT.flatMap` reproduction with the built local `tsc`.

Explicitly excluded:

- Modifying files in `fncts` (migrating `fncts` typeclasses and `EitherT` to `Kind<Out<_>>` is separate follow-up work).
- Automatic union unification for `TypeApplicationType` unions containing `In` (contravariant) or invariant slots.
- Parser or AST changes (`Out<T>`, `In<T>`, and `InOut<T>` already parse as standard `TypeReferenceNode` nodes).
- Higher-order kinds (such as `Kind<Out<Kind<_>>>`).

## 3. Requirements

### R1. Non-Shadowed Variance Wrappers Inside `Kind<...>`

User story: As a library author, I want to declare variance on `Kind<...>` slots with valid TypeScript syntax so existing formatters and tools keep working and user types named `Out`, `In`, or `InOut` are not broken.

1. WHEN `experimentalHigherKindedTypes` is `true` AND a slot node inside a recognized `Kind<...>` constraint is a bare `TypeReferenceNode` named `Out`, `In`, or `InOut` with exactly one type argument AND no type of that name resolves in scope THEN the checker SHALL unwrap the slot to `VarianceFlagsCovariant`, `VarianceFlagsContravariant`, or `VarianceFlagsInvariant` respectively and use the single type argument as the slot bound (`_` for unconstrained, any other `TypeNode` as the bound).
2. WHEN a type named `Out`, `In`, or `InOut` is declared or imported in scope THEN the checker SHALL NOT treat it as a variance wrapper inside `Kind<...>` and SHALL treat the entire slot node as an ordinary invariant slot bound.
3. WHEN `Out<...>`, `In<...>`, or `InOut<...>` appears outside a recognized `Kind<...>` constraint THEN the checker SHALL NOT treat it as a variance wrapper.
4. WHEN a variance wrapper is nested (for example `Out<In<_>>`) OR given zero or multiple type arguments (for example `Out<A, B>`) THEN the checker SHALL NOT unwrap it a second time and SHALL let standard TypeScript checking report diagnostics on the inner or malformed node.
5. WHEN two declarations of a merged interface declare type parameters at the same position THEN `areTypeParametersIdentical` SHALL require matching normalized slot variances, treating `InOut<T>` and bare `T` as identical (`VarianceFlagsInvariant`).

### R2. Constructor Variance Validation

User story: As a TypeScript user, I want the compiler to reject constructors whose variance is incompatible with a `Kind<...>` parameter so covariant unification and relation remain sound.

1. WHEN `validateTypeConstructorArgument` validates a concrete constructor (bare or partially applied) against a `Kind<...>` parameter THEN the checker SHALL read each open slot's actual variance from `constructorVariances`, including when `len(t.fixedArguments) == 0`.
2. WHEN an open kind slot has required variance `VarianceFlagsCovariant` (`Out`) and the argument is a concrete constructor THEN the checker SHALL accept only `VarianceFlagsCovariant`, `VarianceFlagsBivariant`, or `VarianceFlagsIndependent` (with `VarianceFlagsUnmeasurable` cleared) and SHALL reject `VarianceFlagsInvariant`, `VarianceFlagsContravariant`, and `VarianceFlagsUnmeasurable`.
3. WHEN an open kind slot has required variance `VarianceFlagsContravariant` (`In`) and the argument is a concrete constructor THEN the checker SHALL accept only `VarianceFlagsContravariant`, `VarianceFlagsBivariant`, or `VarianceFlagsIndependent` (with `VarianceFlagsUnmeasurable` cleared) and SHALL reject `VarianceFlagsInvariant`, `VarianceFlagsCovariant`, and `VarianceFlagsUnmeasurable`.
4. WHEN an open kind slot has required variance `VarianceFlagsInvariant` (`InOut` or bare) THEN the checker SHALL accept any actual slot variance.
5. WHEN the constructor argument is another constructor type parameter `G` THEN the checker SHALL accept `Out` only when `G`'s slot variance is `VarianceFlagsCovariant`, accept `In` only when `G`'s slot variance is `VarianceFlagsContravariant`, and accept `InOut`/bare for any variance. On mismatch (concrete or parameter), the checker SHALL report diagnostic code `50263`.

### R3. Variance-Aware Relation and Inference

User story: As a TypeScript user, I want deferred applications `F<A>` to respect `F`'s declared variance during assignability checks and type inference, and I want unaliased unions of `F<...>` to still infer `F` and its arguments.

1. WHEN `structuredTypeRelatedToWorker` in `relater.go` relates two `TypeApplicationType` values with the same `target` and arity THEN it SHALL pass `getKindParameterVariances(s.target)` to `typeArgumentsRelatedTo` instead of a hardcoded invariant slice.
2. WHEN `inferFromTypeApplication` or `resolvePartialSites` in `inference.go` infers type arguments against a `TypeApplicationType` target THEN it SHALL pass `getKindParameterVariances(target.target)` to `inferFromTypeArguments` so contravariant `In` slots infer contravariantly.
3. WHEN `inferFromTypes` in `inference.go` encounters `target.kind == typeKindTypeApplication` AND `source` is an unaliased union (`source.flags&TypeFlagsUnion != 0 && (source.alias == nil || len(source.alias.typeArguments) == 0)`) THEN it SHALL fall through to the union constituent-splitting case instead of calling `inferFromObjectTypes`.

### R4. Automatic Unification of Covariant `TypeApplicationType` Unions

User story: As a library author, I want unions like `F<Either<E, B>> | F<Either<E1, B>>` to collapse automatically to `F<Either<E | E1, B>>` when `F extends Kind<Out<_>>`, so generic combinators such as `EitherT.flatMap` infer without casts.

1. IF `experimentalHigherKindedTypes` is `true` (independent of `tsPlusEnabled`) THEN `getUnionTypeFromSortedListEx` SHALL call `unifyHigherKindedUnion` on newly constructed, unaliased, reduced unions.
2. WHEN a union has `len(types) >= 2`, every member has `kind == typeKindTypeApplication`, every member shares the exact same `target` and `len(typeArguments) == arity > 0`, AND every slot of `target` has `kindVariance == VarianceFlagsCovariant` THEN `unifyHigherKindedUnion` SHALL build `c.getUnionType(slotArgs[j])` for each slot `j` and return `c.getTypeApplicationType(target, unifiedArgs)`.
3. WHEN a union contains any non-`TypeApplicationType` member, different `target`s or arities, OR any slot whose `kindVariance` is not `VarianceFlagsCovariant` (`In` or invariant) THEN `unifyHigherKindedUnion` SHALL return the union unchanged.
4. WHEN `unifyHigherKindedUnion` calls `c.getUnionType` recursively on slot arguments THEN inner union unifiers (such as `@tsplus unify fncts.Either`) SHALL run normally, and reentrant construction of the same union SHALL be guarded so it cannot loop indefinitely.

### R5. Declaration Emit, NodeCopy, and LSP Hover

User story: As a library author and editor user, I want `.d.ts` emit, copied declarations, and hover tooltips to preserve `Out<...>` and `In<...>` while normalizing `InOut<...>` to bare syntax.

1. WHEN `nodebuilderimpl.go` emits a constructor type parameter whose slot has `kindVariance == VarianceFlagsCovariant` or `VarianceFlagsContravariant` THEN it SHALL wrap the emitted slot node in `Out<...>` or `In<...>`. Invariant slots (including those declared with `InOut<...>`) SHALL emit bare `_` or the bound node.
2. WHEN `nodecopy.go` walks or copies a `Kind<...>` constraint (`walkNodeForExpandability` and `copyTypeParameterDeclaration`) THEN it SHALL unwrap `Out`/`In`/`InOut` before checking `isTypePlaceholderNode`, preserve the wrapper node when copying, and visit only the inner non-placeholder bound node.
3. WHEN `tsc/internal/ls/hover.go` formats a kind constraint in `writeKindConstraint` THEN it SHALL render `Out<...>` for covariant slots, `In<...>` for contravariant slots, and bare `_` or bound type for invariant slots, using an exported helper on `Checker`.

### R6. Tests and Verification

User story: As a compiler maintainer, I want focused tests for every rule above and verification against the real `EitherT.flatMap` pattern so regressions are caught immediately.

1. WHEN `tsc/testdata/tests/cases/compiler/hktKindVariance.ts` and `tsc/internal/ls/hkt_test.go` are added/updated THEN they SHALL cover `Out`, `In`, `InOut`, bounded slots (`Kind<Out<number>>`), shadowing of `Out`/`In`/`InOut`, variance validation errors (`50263`), `F<A>` assignability under `Out`/`In`/invariant, automatic union unification (covariant collapses, `In` and invariant do not), interaction with `@tsplus unify`, unaliased union inference against `F<A>`, `.d.ts` emit, and hover output.
2. WHEN the local `tsc` binary is built and run against a minimal reproduction of `EitherT.flatMap` using `Kind<Out<_>>` THEN it SHALL infer and type-check `F<Either<E | E1, B>>` with zero errors and zero casts.

## 4. Design

### Overview and Architecture

All variance parsing stays inside the checker via one helper (`unwrapKindSlot`) in `tsc/internal/checker/hkt.go`. Slot variance rides on the existing synthetic slot `TypeParameter` structs via a single `kindVariance VarianceFlags` field, so instantiation, relation, inference, validation, declaration emit, and hover reuse the existing `getKindParametersOfTypeParameter` pipeline without parallel slices or new wrapper types.

```mermaid
flowchart LR
  Syntax["F extends Kind<Out<_>>"] --> Unwrap["hkt.go: unwrapKindSlot\n(non-shadowed Out/In/InOut)"]
  Unwrap --> SlotTP["types.go: TypeParameter.kindVariance\n(synthetic slot in kindParameters)"]
  SlotTP --> Validate["hkt.go: validateTypeConstructorArgument\n(reuses constructorVariances)"]
  SlotTP --> Relate["relater.go: TypeApplicationType\n(getKindParameterVariances)"]
  SlotTP --> Infer["inference.go: inferFromTypeApplication\n+ unaliased union fallthrough"]
  SlotTP --> Unify["hkt.go: unifyHigherKindedUnion\n(all-Out unions only, calls getUnionType)"]
  SlotTP --> Emit["nodebuilderimpl.go, nodecopy.go,\nhover.go (Out/In; InOut -> bare)"]
```

### Key Decisions

#### Decision 1: Single `unwrapKindSlot` helper with non-shadowed `Out`, `In`, `InOut`

**Context:** Variance markers must be valid standard TypeScript without parser/AST changes and must not break files that declare or import types named `Out`, `In`, or `InOut`.

**Options Considered:**
1. Non-shadowed `unwrapKindSlot(node *ast.Node) (VarianceFlags, *ast.Node)` in `hkt.go` - Pros: zero parser/AST changes, matches existing `isKindConstraintNode` shadowing rule, single source of truth shared by checker and `nodecopy.go`. Cons: files that import a type named `Out`/`In`/`InOut` must alias that import to use the marker.
2. Unconditional recognition inside `Kind<...>` - Pros: immune to shadowing. Cons: inconsistent with `Kind` shadowing and could misinterpret user types.

**Decision:** Option 1.

**Rationale:** Smallest complete change, consistent with `higher-kinded-types-kind-syntax.md`.

#### Decision 2: Store `kindVariance` on the existing synthetic slot `TypeParameter`

**Context:** `TypeParameter.kindParameters` already holds one synthetic `*Type` per kind slot, cloned on instantiation and returned to `nodebuilderimpl.go` and `ls/hover.go`.

**Options Considered:**
1. Add `kindVariance VarianceFlags` to `TypeParameter` in `types.go` and copy it when cloning in `getKindParametersOfTypeParameter` - Pros: one field, zero new structs, zero parallel slices, automatic availability in hover/emit. Cons: field is unused on non-slot `TypeParameter`s.
2. Store a parallel `kindVariances []VarianceFlags` slice on the outer `TypeParameter` - Pros: keeps slot structs untouched. Cons: two slices to keep synchronized across cloning, distribution (`checker.go:24176`), instantiation (`checker.go:25746`), and exports.

**Decision:** Option 1.

**Rationale:** Less code and impossible for variance and slot bounds to drift out of sync.

#### Decision 3: Reuse `constructorVariances` and reject `VarianceFlagsUnmeasurable` for `Out`/`In`

**Context:** `constructorVariances` in `inference.go:317` already computes alias/class/interface variances via `getAliasVariances` and `getVariances`, but exits early when `len(t.fixedArguments) == 0`. Complex recursive or conditional aliases can return `VarianceFlagsUnmeasurable`.

**Options Considered:**
1. Remove the `len(t.fixedArguments) == 0` early return and reject `VarianceFlagsUnmeasurable` when a slot requires `Out` or `In` - Pros: reuses existing helper, stays sound; authors can add explicit `out`/`in` modifiers on the type parameter when inference marks a slot unmeasurable. Cons: occasional false negatives on complex aliases without explicit modifiers.
2. Treat `VarianceFlagsUnmeasurable` as compatible - Pros: fewer rejections. Cons: unsound; lets contravariant/invariant constructors silently unify covariantly.

**Decision:** Option 1.

**Rationale:** Reuses existing checker logic and preserves soundness.

#### Decision 4: Unify only all-`Out` `TypeApplicationType` unions under `experimentalHigherKindedTypes`

**Context:** `F<A> | F<B>` -> `F<A | B>` is sound iff every slot of `F` is covariant (`Out`). Contravariant (`In`) unification (`F<A & B>`) and invariant unification are excluded by user decision.

**Options Considered:**
1. Call `unifyHigherKindedUnion` from `getUnionTypeFromSortedListEx` whenever `experimentalHigherKindedTypes` is `true` (independent of `tsPlusEnabled`), unifying only when all slots have `kindVariance == VarianceFlagsCovariant` - Pros: works for pure HKT code and tsplus code alike; ~25 lines; delegates inner unification (such as `Either<E, B> | Either<E1, B>`) directly to `c.getUnionType`. Cons: does not unify `In` slots.
2. Gate on `tsPlusEnabled` inside `unifyTsPlusUnion` - Pros: touches one file. Cons: skips unification in non-tsplus HKT programs and still hits `unifyTsPlusUnion`'s `c.isTypeAssignableTo` check.

**Decision:** Option 1.

**Rationale:** Matches the user's choice and keeps unification independent of tsplus tag lookup.

### Components and Interfaces

1. `tsc/internal/checker/types.go`:
   - Add `kindVariance VarianceFlags` to `TypeParameter` (line 1535).

2. `tsc/internal/checker/hkt.go`:
   - Add `unwrapKindSlot(node *ast.Node) (VarianceFlags, *ast.Node)`: returns `(VarianceFlagsCovariant, arg)`, `(VarianceFlagsContravariant, arg)`, or `(VarianceFlagsInvariant, arg)` when `node` is a bare `TypeReferenceNode` with 1 type argument whose identifier text is `Out`, `In`, or `InOut` and `c.resolveName(node, name, ast.SymbolFlagsType, nil, false, false) == nil`; otherwise returns `(VarianceFlagsInvariant, node)`. Do not recurse, so nested wrappers like `Out<In<_>>` fall through to standard diagnostics.
   - Update `getKindParametersOfTypeParameter` (lines 68-98): copy `kindVariance` when cloning `kp` for `tp.target != nil`; call `c.unwrapKindSlot(arg)` when synthesizing slots from `kind.TypeArguments()`, setting `kp.AsTypeParameter().kindVariance = variance` and using the unwrapped node for `isTypePlaceholderNode` / `c.getTypeFromTypeNode`.
   - Add `getKindParameterVariances(target *Type) []VarianceFlags`: maps `c.getKindParametersOfTypeParameter(target)` to each slot's `kindVariance`.
   - Add `isSlotVarianceCompatible(required, actual VarianceFlags, isParam bool) bool` implementing R2.2-R2.5.
   - Update `validateTypeConstructorArgument` (lines 517-603): for each open slot, read `req := kinds[open].AsTypeParameter().kindVariance`. When `req != VarianceFlagsInvariant`, look up `actual` from `params[i].AsTypeParameter().kindVariance` (if `ctor` targets a constructor type parameter) or `variances[i]` from `c.constructorVariances(ctor.AsTypeConstructorType())` (if concrete; default to `VarianceFlagsInvariant` if out of range). On mismatch, report diagnostic `50263` when `reportErrors` is true and return `false`.
   - Add `unifyHigherKindedUnion(union *Type) *Type`: guard reentrancy; require `len(types) >= 2`; verify every member is `typeKindTypeApplication` with identical `target` and `len(typeArguments) == arity > 0`; verify `variances := c.getKindParameterVariances(target)` has length `arity` and every element equals `VarianceFlagsCovariant`; compute `unifiedArgs[j] = c.getUnionType(slotArgs[j])` for each slot `j`; return `c.getTypeApplicationType(target, unifiedArgs)`.

3. `tsc/internal/checker/relater.go`:
   - Line 3492-3500 (`structuredTypeRelatedToWorker`): replace `invariant := make([]VarianceFlags, len(s.typeArguments))` with `r.c.getKindParameterVariances(s.target)`.

4. `tsc/internal/checker/inference.go`:
   - Line 263 (`inferFromTypes`): change `case target.kind == typeKindTypeApplication:` to:
     ```go
     case target.kind == typeKindTypeApplication && (source.flags&TypeFlagsUnion == 0 || source.alias != nil && len(source.alias.typeArguments) != 0):
     ```
     so unaliased union sources fall through to constituent splitting.
   - Line 317 (`constructorVariances`): remove `|| len(t.fixedArguments) == 0` so bare constructors return variances.
   - Lines 821 (`inferFromTypeApplication`) and 879 (`resolvePartialSites`): pass `c.getKindParameterVariances(target.target)` instead of `nil` to `inferFromTypeArguments`.

5. `tsc/internal/checker/checker.go`:
   - Line 2710 (`checkTypeParameter`): unwrap each `Kind<...>` argument with `_, arg = c.unwrapKindSlot(arg)` before checking `!isTypePlaceholderNode(arg)` and calling `c.checkSourceElement(arg)`.
   - Lines 4615-4634 (`areTypeParametersIdentical`): unwrap each slot with `variance, bound := c.unwrapKindSlot(arg)`, treat `isTypePlaceholderNode(bound)` as `bound = nil`, and require `variance == targetKinds[j].AsTypeParameter().kindVariance` in addition to matching bounds.
   - Line 23499 (`isTypeParameterPossiblyReferenced`): unwrap each `Kind<...>` argument with `_, arg = c.unwrapKindSlot(arg)` before checking `!isTypePlaceholderNode(arg) && containsReference(arg)`.
   - Line 27061 (`getUnionTypeFromSortedListEx`): for `alias == nil && unionReduction != UnionReductionNone`, call `t = c.unifyHigherKindedUnion(t)` when `c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()` (and keep `c.unifyTsPlusUnion(t)`).

6. `tsc/internal/checker/exports.go`:
   - Export `GetKindSlotVariance(t *Type) VarianceFlags` returning `t.AsTypeParameter().kindVariance` when `t != nil && t.flags&TypeFlagsTypeParameter != 0`.

7. `tsc/internal/checker/nodecopy.go`:
   - Line 83 (`walkNodeForExpandability`): unwrap each slot with `_, arg = b.ch.unwrapKindSlot(arg)` before checking `!isTypePlaceholderNode(arg)`.
   - Line 697 (`copyTypeParameterDeclaration`): unwrap with `_, inner := b.ch.unwrapKindSlot(arg)`. If `inner != arg`, skip visiting when `isTypePlaceholderNode(inner)`; otherwise update the wrapper `TypeReferenceNode` with `visitor.VisitNode(inner)` so `Out`/`In`/`InOut` is preserved while only the bound is visited.

8. `tsc/internal/checker/nodebuilderimpl.go`:
   - Lines 1446-1456 (`typeParameterToDeclarationWithConstraint`): build `slotNode` (`_` or constraint type node), then wrap it in `Out<slotNode>` when `kp.AsTypeParameter().kindVariance == VarianceFlagsCovariant` or `In<slotNode>` when `VarianceFlagsContravariant`. Leave invariant (`InOut`/bare) unwrapped.

9. `tsc/internal/ls/hover.go`:
   - Lines 604-622 (`writeKindConstraint`): check `checker.GetKindSlotVariance(kp)` (or `c.GetKindSlotVariance(kp)`); write `Out<` / `In<` before the slot and `>` after when covariant or contravariant.

10. `tsc/internal/diagnostics/diagnosticMessages.json` (regenerated via `npx hereby generate`):
    - Add diagnostic code `50263`:
      `"Type constructor '{0}' has incompatible variance for kind parameter '{1}'."` (category `Error`).

### Affected Files Summary

- `tsc/internal/diagnostics/diagnosticMessages.json` (edit + run `npx hereby generate`)
- `tsc/internal/checker/types.go`
- `tsc/internal/checker/hkt.go`
- `tsc/internal/checker/relater.go`
- `tsc/internal/checker/inference.go`
- `tsc/internal/checker/checker.go`
- `tsc/internal/checker/exports.go`
- `tsc/internal/checker/nodecopy.go`
- `tsc/internal/checker/nodebuilderimpl.go`
- `tsc/internal/ls/hover.go`
- `tsc/testdata/tests/cases/compiler/hktKindVariance.ts` (new, plus baselines)
- `tsc/internal/ls/hkt_test.go`

### Error Handling

- Incompatible constructor variance (for example passing `Predicate` or `Ref` to `F extends Kind<Out<_>>`, or passing `Array` to `F extends Kind<In<_>>`): diagnostic `50263`.
- Unmeasurable constructor variance (such as a complex conditional alias without explicit `out`/`in` modifier) passed to `Out` or `In`: diagnostic `50263`.
- Shadowed `Out`, `In`, or `InOut`: no special error; handled as an ordinary type reference bound inside `Kind<...>`.
- Nested wrapper (`Out<In<_>>`) or multi-argument wrapper (`Out<A, B>`): unwrapped at most once (or not at all for arity != 1); standard TS2304 reports on the unresolved name.
- `In` or invariant `TypeApplicationType` unions: left un-unified; no error introduced by `unifyHigherKindedUnion` itself.

### Testing Strategy

1. Compiler golden test `tsc/testdata/tests/cases/compiler/hktKindVariance.ts` (with `experimentalHigherKindedTypes: true`, `tsPlusEnabled: true`, `declaration: true`, `strict: true`):
   - Positive declarations: `Kind<Out<_>>`, `Kind<In<_>>`, `Kind<InOut<_>>`, `Kind<Out<number>>`, `Kind<In<_>, Out<_>>`.
   - Shadowing test: declare `type Out<T> = { out: T }` (and `In`, `InOut`) in a nested scope and confirm `Kind<Out<number>>` acts as an ordinary invariant bound.
   - Validation: `Out` accepts covariant, bivariant, and independent constructors and rejects invariant, contravariant, and unmeasurable constructors; `In` accepts contravariant, bivariant, and independent constructors and rejects invariant, covariant, and unmeasurable constructors; `InOut`/bare accepts all; constructor parameter `G` forwarding checks matching variance.
   - Relation: `F<string>` assignable to `F<string | number>` for `Out`, reversed for `In`, rejected for bare/`InOut`.
   - Union unification: `F<string> | F<number>` -> `F<string | number>` for `Out`; stays union for `In` and invariant; `F<Either<E, B>> | F<Either<E1, B>>` -> `F<Either<E | E1, B>>` with `@tsplus unify`.
   - Inference: unaliased union source `F<string> | F<number>` against target `F<A>` infers `A = string | number`; `In` slot infers contravariantly.
   - `.d.ts` emit: verify `Out<...>` and `In<...>` are emitted and `InOut<_>` normalizes to `_`.
   - Non-tsplus check: verify `Out` union unification also works when `tsPlusEnabled` is omitted/false.
2. LSP hover tests in `tsc/internal/ls/hkt_test.go`: verify hover renders `Kind<Out<_>>`, `Kind<In<_>>`, `Kind<Out<number>>`, and normalizes `Kind<InOut<_>>` to `Kind<_>`.
3. End-to-end check with built `built/local/tsc` on a minimal reproduction of `EitherT.flatMap` using `Kind<Out<_>>`.

### Risks and Assumptions

- Risk: Complex recursive or conditional type aliases can produce `VarianceFlagsUnmeasurable` in `getAliasVariances`. Rejecting them for `Out`/`In` preserves soundness, but library authors may need an explicit `out` or `in` modifier on the alias type parameter.
- Risk: `unifyHigherKindedUnion` calls `c.getUnionType` recursively on each slot argument. Because `getUnionTypeFromSortedListEx` caches the unfinished union before calling unification, a cyclic type argument could observe the unfinished union unless `unifyHigherKindedUnion` uses a reentrancy guard (matching the pattern used by `c.tsPlus.unifying`).
- Assumption: `EitherT.flatMap` in `fncts` will adopt `Kind<Out<_>>` on `Functor`/`FlatMap`/`Monad`/`Pointed` and `EitherT` in a separate `fncts` change after this compiler feature lands.
- Assumption: `constructorVariances` callers elsewhere in `inference.go` and `relater.go` continue to work when `len(t.fixedArguments) == 0` returns the underlying symbol's variances.

## 5. Implementation Tasks

- [x] 1. Diagnostic and slot variance representation
  - [x] 1.1 Add diagnostic `50263` (`Type constructor '{0}' has incompatible variance for kind parameter '{1}'.`) to `tsc/internal/diagnostics/diagnosticMessages.json` and run `npx hereby generate`.
    - _Requirements: R2.5_
  - [x] 1.2 Add `kindVariance VarianceFlags` to `TypeParameter` in `tsc/internal/checker/types.go`.
    - _Requirements: R1.1_
  - [x] 1.3 Add `unwrapKindSlot` and `getKindParameterVariances` in `tsc/internal/checker/hkt.go`, and update `getKindParametersOfTypeParameter` to populate and clone `kindVariance`.
    - _Requirements: R1.1, R1.2, R1.3, R1.4_

- [x] 2. Checker, nodecopy, declaration emit, and hover plumbing
  - [x] 2.1 Update `checkTypeParameter`, `areTypeParametersIdentical`, and `isTypeParameterPossiblyReferenced` in `tsc/internal/checker/checker.go` to unwrap kind slots and compare normalized slot variances.
    - _Requirements: R1.1, R1.4, R1.5_
  - [x] 2.2 Export `GetKindSlotVariance` in `tsc/internal/checker/exports.go`.
    - _Requirements: R5.3_
  - [x] 2.3 Update `walkNodeForExpandability` and `copyTypeParameterDeclaration` in `tsc/internal/checker/nodecopy.go` to unwrap `Out`/`In`/`InOut` while preserving wrapper nodes.
    - _Requirements: R5.2_
  - [x] 2.4 Update `typeParameterToDeclarationWithConstraint` in `tsc/internal/checker/nodebuilderimpl.go` and `writeKindConstraint` in `tsc/internal/ls/hover.go` to emit/render `Out<...>` and `In<...>` (normalizing `InOut` to bare).
    - _Requirements: R5.1, R5.3_

- [x] 3. Variance validation, relater, and inference
  - [x] 3.1 Remove the `len(t.fixedArguments) == 0` early return in `constructorVariances` in `tsc/internal/checker/inference.go`.
    - _Requirements: R2.1_
  - [x] 3.2 Add `isSlotVarianceCompatible` and enforce slot variance checking (reporting `50263`) in `validateTypeConstructorArgument` in `tsc/internal/checker/hkt.go`.
    - _Requirements: R2.1, R2.2, R2.3, R2.4, R2.5_
  - [x] 3.3 Update `structuredTypeRelatedToWorker` in `tsc/internal/checker/relater.go` to pass `r.c.getKindParameterVariances(s.target)` to `typeArgumentsRelatedTo`.
    - _Requirements: R3.1_
  - [x] 3.4 Guard `target.kind == typeKindTypeApplication` in `inferFromTypes` for unaliased union sources, and pass `c.getKindParameterVariances(target.target)` to `inferFromTypeArguments` in `inferFromTypeApplication` and `resolvePartialSites` in `tsc/internal/checker/inference.go`.
    - _Requirements: R3.2, R3.3_

- [x] 4. Automatic covariant union unification
  - [x] 4.1 Implement `unifyHigherKindedUnion` in `tsc/internal/checker/hkt.go` with a reentrancy guard, checking identical `target`/`arity > 0` and all slots `VarianceFlagsCovariant`, delegating each slot to `c.getUnionType`.
    - _Requirements: R4.1, R4.2, R4.3, R4.4_
  - [x] 4.2 Call `c.unifyHigherKindedUnion(t)` in `getUnionTypeFromSortedListEx` in `tsc/internal/checker/checker.go` when `c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()`.
    - _Requirements: R4.1_

- [x] 5. Tests and verification
  - [x] 5.1 Add `tsc/testdata/tests/cases/compiler/hktKindVariance.ts` (and accept intended new baselines) and update `tsc/internal/ls/hkt_test.go`.
    - _Requirements: R6.1_
  - [x] 5.2 Run the verification commands below, build `built/local/tsc`, and verify a minimal `EitherT.flatMap` reproduction with `Kind<Out<_>>`.
    - _Requirements: R6.1, R6.2_

### Verification Commands

```sh
go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
go -C ./tsc test ./internal/tsplustest ./internal/ls ./internal/checker
npx hereby lint
npx hereby test
go build -o built/local/tsc ./tsc/cmd/tsc
```
