# Spec: Quantified Constructor Constraints (`Forall`), Transparent HKT Aliases, and Deferred Constructor Merging

## 1. Goal and Acceptance Criteria

This specification adds the compiler features in `typescript-go` needed to define and instantiate `MonadExcept`, `ApplicativeExcept`, and `Fail` from `fncts` without a fixed error type `E`. It covers `Either`, `Exit`, `IO` (with unfixed `R` and `E`), `Pure`, and the transparent type alias `EitherT<F, E, A> = F<Either<E, A>>`. All syntax stays valid TypeScript with no parser or AST changes.

This work builds on [higher-kinded-types-kind-variance.md](higher-kinded-types-kind-variance.md) (`Out`, `In`, `InOut` slot variance and automatic covariant `TypeApplicationType` union unification).

Acceptance criteria:

1. When `experimentalHigherKindedTypes` is `true`, `interface MonadExcept<F extends Kind<Out<_>, Out<_>>> extends Monad<F<Forall, _>>, ApplicativeExcept<F>` parses as standard TypeScript and compiles with zero errors.
2. Each non-shadowed `Forall` marker inside a constructor argument (such as `Monad<F<Forall, _>>` or `MonadExcept<IO<Forall, _, _>>`) lifts to a per-method universal type parameter on inherited and direct members. Calling `flatMap` on `MonadExcept<Either>` with `Either<E, A>` and `(a: A) => Either<E1, B>` infers `Either<E | E1, B>`. Calling `catchAll` on `MonadExcept<IO<Forall, _, _>>` with `IO<R1, E, A>` and `(e: E) => IO<R2, E1, B>` infers `IO<R1 & R2, E1, A | B>`.
3. `MonadExcept<Either>` is assignable to `Monad<Either<E, _>>`, `Applicative<Either<E, _>>`, and `Functor<Either<E, _>>` for any concrete or generic `E`. `MonadExcept<IO<Forall, _, _>>` is assignable to `MonadExcept<IO<R, _, _>>` and `Monad<IO<R, E, _>>` for any `R` and `E`. A concrete `Monad<Either<string, _>>` is not assignable to `Monad<Either<Forall, _>>`.
4. When a user declares or imports a type named `Forall` in scope, `Forall` keeps its ordinary TypeScript meaning and does not act as a quantified marker.
5. `inferFromTypeConstructors` infers `F = Either` and `E = string` when matching `Either<string, _>` against `F<E, _>`, infers `F = IO<R, _, _>` and `E = string` when matching `IO<R, string, _>` against `F<E, _>`, uses `getKindParameterVariances` when the target is a constructor type parameter, and leaves target parameters unconstrained for `Forall` source slots.
6. A transparent higher-kinded type alias (`type EitherT<F extends Kind<Out<_>>, E, A> = F<Either<E, A>>`) retains its `alias` metadata on `TypeReference` and `TypeApplicationType` instantiations so `inferFromTypeApplication` and `@tsplus auto` recognize `EitherT<Option, E, A>` as `EitherT<Option, _, _>` while keeping it assignable to `Option<Either<E, A>>`.
7. In a free function such as `catchJust(ioR1, (e) => Maybe.just(ioR2))` where `F` has only provisional partial-constructor candidates and does not appear in the callback parameter type, the checker defers fixing `F` until after the callback return type runs, so `mergeConstructorCandidates` produces `F = IO<R1 & R2, _, _>`.
8. Declaration emit (`.d.ts`) and LSP hover render `Forall` cleanly in constructor arguments. When `experimentalHigherKindedTypes` is `false` or omitted, existing tests produce zero baseline diffs.

## 2. Agreed Scope and Explicit Exclusions

In scope:

- Anonymous non-shadowed `Forall` quantified slots in constructor arguments, including member signature lifting, universal instantiation during relation, evidence lookup through `instantiatedBaseFor`, declaration emit, `nodecopy.go`, and LSP hover.
- Concrete-to-parameter constructor decomposition, higher-arity prefix peeling, and parameter-target variance lookup in `tsc/internal/checker/inference.go`.
- `alias` preservation on `TypeReference` and `TypeApplicationType` instantiations for transparent higher-kinded type aliases (aliases that declare at least one constructor type parameter) and alias-first fallback in `inferFromTypeApplication`.
- Deferred fixing of provisional partial-constructor parameters across context-sensitive callbacks when the parameter does not appear in the callback parameter types.
- Compiler golden tests (`hktQuantifiedConstraints.ts`, `hktTransparentAlias.ts`, `hktDeferredConstructorMerge.ts`), `tsplustest` integration tests, and LSP hover tests.

Explicitly excluded:

- Modifications to files in `fncts` (migrating `fncts/packages/base` typeclasses and instances is a separate follow-up).
- Custom parser grammar or AST extensions (all syntax remains standard TypeScript that Prettier, ESLint, and `dprint` parse without plugins).
- Named quantified variables that link two slots to the same variable (`Pure<Forall, S, S, Forall, _, _>` keeps a generic factory `getMonadExcept<S>(): MonadExcept<Pure<Forall, S, S, Forall, _, _>>`).
- Inline type lambdas and unary arity adaptation for types without an error slot such as `Maybe<A>`.
- Variadic kind parameter packs (`Kind<...P, Out<_>>`).

## 3. Requirements

### R1. Non-Shadowed `Forall` Marker and Member Signature Lifting

User story: As a library author, I want to quantify over fixed slots in constructor arguments using valid TypeScript syntax so `MonadExcept<F extends Kind<Out<_>, Out<_>>>` can inherit `Monad<F<Forall, _>>` and `IOMonadExcept` can type `IO<Forall, _, _>` without duplicating the unary `Monad` hierarchy.

1. WHEN `experimentalHigherKindedTypes` is `true` AND a fixed slot node inside a constructor argument is a bare `TypeReferenceNode` named `Forall` with zero type arguments AND no type named `Forall` resolves in scope THEN the checker SHALL resolve that slot as a synthetic quantified `TypeParameter` (`quantified = true`) whose constraint equals the corresponding target parameter's constraint (if any).
2. WHEN a type named `Forall` is declared or imported in scope THEN the checker SHALL treat `Forall` as an ordinary TypeScript type reference and SHALL NOT treat it as a quantified marker.
3. WHEN `Forall` appears outside a constructor argument position THEN the checker SHALL NOT treat it as a quantified marker.
4. WHEN `resolveObjectTypeMembers` resolves a class or interface type whose `typeArguments` or `instantiatedBaseTypes` contain quantified `TypeParameter`s THEN the checker SHALL prepend any quantified `TypeParameter`s referenced by each callable member's signature to that member's signature type parameters without mutating the base interface's cached member symbols.
5. IF `experimentalHigherKindedTypes` is `false` or omitted THEN the checker SHALL treat `Forall` as an ordinary TypeScript type reference with zero baseline diffs on existing tests.

### R2. Universal Instantiation in Constructor Relation and Evidence Lookup

User story: As a caller, I want an instance typed with `Forall` to satisfy any concrete or generic instantiation of that slot while rejecting the reverse assignment.

1. WHEN `structuredTypeRelatedToWorker` relates two `TypeConstructorType` values `s` and `t` and slot `s.fixedArguments[i]` is a quantified `TypeParameter` THEN the relater SHALL accept `t.fixedArguments[i]` when `t.fixedArguments[i]` is quantified or satisfies the quantified parameter's constraint.
2. WHEN `structuredTypeRelatedToWorker` relates two `TypeConstructorType` values `s` and `t` and slot `t.fixedArguments[i]` is a quantified `TypeParameter` while `s.fixedArguments[i]` is not THEN the relater SHALL reject the relation.
3. WHEN `@tsplus auto` or `evidence` requests `Monad<Either<E, _>>`, `Applicative<Either<E, _>>`, `Functor<Either<E, _>>`, `MonadExcept<IO<R, _, _>>`, or `Monad<IO<R, E, _>>` and a matching `Forall`-quantified instance is in scope THEN `instantiatedBaseFor` and `evidence` SHALL resolve that instance as a direct value (`DerivationExported`).

### R3. Concrete-to-Parameter Constructor Inference and Prefix Peeling

User story: As a library author, I want generic helpers and rules with a parameter target like `F<E, _>` to infer `F` and `E` from concrete constructors like `Either<string, _>` and higher-arity constructors like `IO<R, string, _>`.

1. WHEN `inferFromTypeConstructors` matches a constructor `s` against a target `t` where `t.targetType != nil` and `len(s.fixedArguments) >= len(t.fixedArguments)` with matching open-slot positions in the trailing `len(t.fixedArguments)` slots THEN the checker SHALL compute `prefix := len(s.fixedArguments) - len(t.fixedArguments)`.
2. WHEN `prefix == 0` THEN `inferFromTypeConstructors` SHALL infer `t.targetType` from `s.targetType` (if `s.targetType != nil`) or from the bare constructor `getTypeConstructorType(s.targetSymbol, nil, nil, len(s.fixedArguments))`.
3. WHEN `prefix > 0` THEN `inferFromTypeConstructors` SHALL construct a partial constructor fixing `s.fixedArguments[:prefix]` with the trailing `len(t.fixedArguments)` slots open and infer `t.targetType` from that constructor.
4. WHEN `inferFromTypeConstructors` pairs trailing fixed slot `(s.fixedArguments[prefix+i], t.fixedArguments[i])` THEN it SHALL skip inference if `s.fixedArguments[prefix+i]` is a quantified `TypeParameter`, and otherwise infer using `constructorVariances(t)`.
5. WHEN `constructorVariances(t)` is called with `t.targetSymbol == nil` and `t.targetType != nil` THEN it SHALL return `c.getKindParameterVariances(t.targetType)`.

### R4. Transparent HKT Alias Preservation

User story: As a library author, I want `type EitherT<F extends Kind<Out<_>>, E, A> = F<Either<E, A>>` to keep its `EitherT` identity during HKT inference and `@tsplus auto` without turning `EitherT` into a wrapper interface.

1. WHEN `experimentalHigherKindedTypes` is `true` AND `instantiateTypeWithAlias` instantiates a type alias that declares at least one constructor type parameter AND the instantiated result is a `TypeReference` or `TypeApplicationType` with `alias == nil` THEN the checker SHALL clone the result with `alias` attached and cache it under the alias instantiation key.
2. WHEN `inferFromTypeApplication` receives a `source` whose `source.alias != nil` and `len(source.alias.typeArguments) != 0` THEN it SHALL try the alias source first when the alias argument count is at least `arity`, and fall back to the underlying `TypeApplicationType` or `TypeReference` otherwise.
3. WHEN a preserved-alias `EitherT<Option, E, A>` is compared against `Option<Either<E, A>>` in the relater THEN it SHALL remain structurally assignable and identical.

### R5. Deferred Provisional Constructor Fixing Across Context-Sensitive Callbacks

User story: As a caller, I want free functions like `catchJust(ioR1, (e) => Maybe.just(ioR2))` to infer `IO<R1 & R2, E, A>` instead of locking `F` to `IO<R1, _, _>` before the callback runs.

1. WHEN the checker prepares a context-sensitive pass during signature inference AND a type parameter `P` is a constructor type parameter whose candidates are all provisional (`InferencePriorityPartialConstructor`) AND `P` is not referenced in the parameter types of the context-sensitive callback being checked THEN the checker SHALL skip fixing `P` for that pass.
2. WHEN `P` is referenced in the parameter types of the context-sensitive callback THEN the checker SHALL preserve existing fixing behavior so callback parameter contextual typing does not degrade.
3. WHEN the callback returns a type contributing another partial constructor candidate (for example `IO<R2, _, _>`) THEN `resolvePartialSites` and `mergeConstructorCandidates` SHALL merge the candidates into `IO<R1 & R2, _, _>`.

### R6. Declaration Emit, NodeCopy, LSP Hover, and Tests

User story: As a library author and editor user, I want `.d.ts` files, copied declarations, and hover tooltips to display `Forall` cleanly, backed by focused compiler, `tsplus`, and LSP tests.

1. WHEN `nodebuilderimpl.go` serializes a quantified `TypeParameter` inside a `TypeConstructorType` THEN it SHALL emit the identifier `Forall`.
2. WHEN `nodecopy.go` checks expandability on constructor arguments THEN it SHALL skip non-shadowed `Forall` nodes.
3. WHEN `tsc/internal/ls/hover.go` formats a constructor type containing a quantified `TypeParameter` THEN it SHALL render `Forall`.
4. WHEN the test suites run THEN `hktQuantifiedConstraints.ts`, `hktTransparentAlias.ts`, `hktDeferredConstructorMerge.ts`, `tsc/internal/tsplustest/hkt_test.go`, and `tsc/internal/ls/hkt_test.go` SHALL verify all requirements in R1 through R6.

## 4. Design

### Overview and Architecture

The design reuses the existing checker-only HKT pipeline (`TypeParameter`, `TypeConstructorType`, `TypeApplicationType`, `resolveObjectTypeMembers`, `relater.go`, `inference.go`, and `instantiateTypeWithAlias`) with no parser or AST changes.

```mermaid
flowchart LR
  Forall["Forall in constructor slot"] --> Synth["hkt.go: synthetic TypeParameter\n(quantified = true)"]
  Synth --> Lift["checker.go: resolveObjectTypeMembers\n(lift to member signatures)"]
  Synth --> Relate["relater.go: universal instantiation\n(Forall -> concrete; reject reverse)"]
  Synth --> Emit["nodebuilderimpl.go, nodecopy.go,\nhover.go (render Forall)"]
  Infer["inference.go: inferFromTypeConstructors\n(concrete -> param + prefix peeling)"] --> Merge["inference.go: mergeConstructorCandidates"]
  Alias["checker.go: instantiateTypeWithAlias\n(preserve alias on HKT aliases)"] --> AppInfer["inference.go: inferFromTypeApplication\n(alias-first fallback)"]
  Defer["checker.go: inferTypeArguments\n(defer fixing provisional F)"] --> Merge
```

### Key Decisions

#### Decision 1: Anonymous non-shadowed `Forall` as a synthetic `TypeParameter` (`quantified bool`)

**Context:** `MonadExcept<F extends Kind<Out<_>, Out<_>>>` must inherit unary `Monad<F<Forall, _>>`, and `IOMonadExcept` must quantify `R` in `IO<Forall, _, _>`, without parser or AST changes.

**Options Considered:**
1. Synthetic `TypeParameter` with `quantified bool` recognized by non-shadowed `isForallMarkerNode` - Pros: zero parser/AST changes, matches `Kind`/`Out`/`In` shadowing design, reuses existing substitution and `TypeApplicationType` handling for both superclasses and instances. Cons: anonymous `Forall` cannot link two slots to the same variable (so `Pure<W, S, S, R, _, _>` keeps a generic factory `getMonadExcept<S>()`).
2. Named quantified variable syntax or JSDoc bindings - Pros: supports `Pure`'s linked `S, S` directly. Cons: more parsing/scoping complexity and outside standard TypeScript type expressions.
3. Derivation-only bridge or variadic kind parameter packs - Pros: avoids lifting member signatures. Cons: does not satisfy the chosen quantified superclass model.

**Decision:** Option 1.

**Rationale:** Smallest complete change that covers both quantified superclasses and unfixed extra channels (`R` in `IO`) with strict valid TypeScript.

#### Decision 2: Extend `inferFromTypeConstructors` for concrete-to-parameter decomposition and prefix peeling

**Context:** `matchingConstructorLayout` in `inference.go:300-313` rejects concrete `Either<string, _>` against parameter `F<E, _>` and rejects unequal `fixedArguments` lengths like `IO<R, string, _>` against `F<E, _>`. `constructorVariances` in `inference.go:322-324` returns `nil` when `t.targetSymbol == nil`.

**Options Considered:**
1. Extend `matchingConstructorLayout`, `constructorVariances`, and `inferFromTypeConstructors` in place - Pros: fixes all three gaps directly in the existing constructor inference path with no new structures. Cons: must handle `Forall` source slots carefully so they do not constrain target parameters.
2. Require explicit type arguments or duplicate helpers per arity - Pros: no inference change. Cons: breaks ergonomics for generic combinators and rules.

**Decision:** Option 1.

**Rationale:** Keeps constructor inference logic in one place and avoids affecting non-HKT inference.

#### Decision 3: Preserve `alias` only for transparent HKT type aliases

**Context:** `getTypeAliasInstantiation` in `checker.go:24859-24881` calls `instantiateTypeWithAlias`, which does not attach `alias` to `TypeReference` or `TypeApplicationType` results. `EitherT<Option, E, A>` expands to `Option<Either<E, A>>` with `alias == nil`, so `inferFromTypeApplication` sees arity 1 (`Option`) instead of arity 3 (`EitherT`).

**Options Considered:**
1. Attach `alias` in `instantiateTypeWithAlias` only when `experimentalHigherKindedTypes` is `true` and the alias declares at least one constructor type parameter - Pros: preserves `EitherT` identity without changing cache keys or behavior for ordinary non-HKT aliases. Cons: creates a distinct cached type object for `EitherT<Option, E, A>` versus `Option<Either<E, A>>`, so structural equality and `unifyHigherKindedUnion` need tests.
2. Attach `alias` on all type aliases globally - Pros: simpler condition. Cons: risks unnecessary cache growth and baseline diffs on ordinary TypeScript code.
3. Require converting `EitherT` to a nominal wrapper interface - Pros: zero compiler change. Cons: excluded by scope decision.

**Decision:** Option 1.

**Rationale:** Minimal blast radius while keeping `EitherT` transparent and structurally assignable to `Option<Either<E, A>>`.

#### Decision 4: Defer fixing provisional constructor parameters only when absent from callback parameter types

**Context:** In `catchJust(ioR1, (e) => Maybe.just(ioR2))`, fixing inference parameters before checking the callback locks `F` to `IO<R1, _, _>` before the callback returns `IO<R2, E, A>`, preventing `mergeConstructorCandidates` from intersecting `R1` and `R2`.

**Options Considered:**
1. Skip fixing `P` for a context-sensitive pass only when `c.isConstructorTypeParameter(P)`, all of `P`'s candidates have `InferencePriorityPartialConstructor`, and `P` is not referenced in the callback parameter types - Pros: lets `resolvePartialSites` and `mergeConstructorCandidates` intersect `R1 & R2` while preserving contextual typing when `F` appears in callback parameters. Cons: does not reopen `F` when `F` itself appears in a callback parameter type.
2. Reopen all constructor parameters across multiple passes - Pros: handles more complex nested cases. Cons: larger inference change and risk of contextual typing regressions.

**Decision:** Option 1.

**Rationale:** Solves the `catchJust` case with the smallest safe check and zero regression risk for callbacks whose parameter types depend on `F`.

### Components and Interfaces

1. `tsc/internal/checker/types.go` (`TypeParameter`, line 1525):
   - Add `quantified bool` to `TypeParameter` (alongside `kindParameters` and `kindVariance` at lines 1535-1536).

2. `tsc/internal/checker/hkt.go`:
   - Add `isForallMarkerNode(node *ast.Node) bool`: returns `true` when `c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()`, `node != nil`, `ast.IsTypeReferenceNode(node)`, `len(node.TypeArguments()) == 0`, `ast.IsIdentifier(node.AsTypeReferenceNode().TypeName)`, `node.AsTypeReferenceNode().TypeName.Text() == "Forall"`, and `c.resolveName(node, "Forall", ast.SymbolFlagsType, nil, false, false) == nil`.
   - Add `isQuantifiedTypeParameter(t *Type) bool`: returns `t != nil && t.flags&TypeFlagsTypeParameter != 0 && t.AsTypeParameter().quantified`.
   - In `getTypeConstructorFromTypeNodeWorker` (line 268): when a fixed slot node satisfies `c.isForallMarkerNode(arg)`, synthesize a `c.newTypeParameter(nil)` with `quantified = true` and set its `constraint` to the corresponding target parameter's constraint (if any).
   - In `checkConstructorTypeArgumentNode` (line 509): skip `c.checkSourceElement(arg)` when `c.isForallMarkerNode(arg)`.
   - In `validateTypeConstructorArgument` (line 608): treat a quantified fixed slot as valid against the target parameter's constraint (skipping ordinary error reporting for the synthetic parameter).

3. `tsc/internal/checker/checker.go`:
   - In `resolveObjectTypeMembers` (lines 19989-20030): collect all quantified `TypeParameter`s present in `typeArguments` or `instantiatedBaseTypes`. For each resolved property whose type is a function or callable object type, clone its call signatures and prepend any quantified `TypeParameter`s referenced by that signature to its type parameters. Do not mutate base interface symbols.
   - In `instantiateTypeWithAlias` (line 23156, called from `getTypeAliasInstantiation` at line 24859): when `c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()`, `alias != nil`, and the alias declares at least one constructor type parameter, if the result is a `TypeReference` or `TypeApplicationType` whose `alias` is `nil`, clone the type with `alias` attached so `links.instantiations[key]` caches the aliased type.
   - During context-sensitive fixing inside signature inference (around `inferTypeArguments` at line 9840 and the fixing helpers it drives): skip fixing a parameter `P` when `c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()`, `c.isConstructorTypeParameter(P)`, all candidates for `P` carry `InferencePriorityPartialConstructor`, and `P` is not referenced in the callback's parameter types.

4. `tsc/internal/checker/relater.go` (`structuredTypeRelatedToWorker`, lines 3489-3526):
   - When comparing fixed slot `i` of `TypeConstructorType` `s` against `t`:
     - If `r.c.isQuantifiedTypeParameter(s.fixedArguments[i])`, accept `t.fixedArguments[i]` when `t.fixedArguments[i]` is quantified or assignable to the quantified parameter's constraint.
     - If `r.c.isQuantifiedTypeParameter(t.fixedArguments[i])` and `!r.c.isQuantifiedTypeParameter(s.fixedArguments[i])`, return `TernaryFalse`.

5. `tsc/internal/checker/inference.go`:
   - In `constructorVariances` (lines 322-336): when `t.targetSymbol == nil && t.targetType != nil`, return `c.getKindParameterVariances(t.targetType)`.
   - In `matchingConstructorLayout` (lines 300-313) and `inferFromTypeConstructors` (lines 338-352): when `t.targetType != nil` and `len(s.fixedArguments) >= len(t.fixedArguments)` with matching open-slot positions in the trailing `len(t.fixedArguments)` slots:
     - Compute `prefix := len(s.fixedArguments) - len(t.fixedArguments)`.
     - If `prefix == 0`, infer `t.targetType` from `s.targetType` (if non-nil) or `getTypeConstructorType(s.targetSymbol, nil, nil, len(s.fixedArguments))`.
     - If `prefix > 0`, construct a partial `TypeConstructorType` fixing `s.fixedArguments[:prefix]` with the trailing `len(t.fixedArguments)` slots open, and infer `t.targetType` from it.
     - Infer each trailing fixed slot pair `(s.fixedArguments[prefix+i], t.fixedArguments[i])` using `variances`, skipping any slot where `c.isQuantifiedTypeParameter(s.fixedArguments[prefix+i])`.
   - In `inferFromTypeApplication` (lines 785-826): when `source.alias != nil && len(source.alias.typeArguments) != 0`, check the alias source first when the alias argument count is at least `arity`; otherwise fall back to the underlying `TypeApplicationType` or `TypeReference`.

6. `tsc/internal/checker/nodebuilderimpl.go` (lines 3597-3622):
   - When serializing a `TypeConstructorType` fixed argument that satisfies `b.ch.isQuantifiedTypeParameter(arg)`, emit `b.f.NewTypeReferenceNode(b.f.NewIdentifier("Forall"), nil)`.

7. `tsc/internal/checker/nodecopy.go` (line 86 and constructor argument copy paths):
   - Skip expandability checks and visiting on non-shadowed `Forall` nodes in constructor arguments (matching `isTypePlaceholderNode` handling).

8. `tsc/internal/ls/hover.go` (lines 604, 643, 952):
   - Render `Forall` for quantified `TypeParameter`s inside constructor types in hover tooltips (using an exported checker helper if needed).

### Affected Files Summary

Compiler files:
- `tsc/internal/checker/types.go`
- `tsc/internal/checker/hkt.go`
- `tsc/internal/checker/checker.go`
- `tsc/internal/checker/relater.go`
- `tsc/internal/checker/inference.go`
- `tsc/internal/checker/nodebuilderimpl.go`
- `tsc/internal/checker/nodecopy.go`
- `tsc/internal/ls/hover.go`

Test files:
- `tsc/testdata/tests/cases/compiler/hktQuantifiedConstraints.ts` (new, with baselines)
- `tsc/testdata/tests/cases/compiler/hktTransparentAlias.ts` (new, with baselines)
- `tsc/testdata/tests/cases/compiler/hktDeferredConstructorMerge.ts` (new, with baselines)
- `tsc/internal/tsplustest/hkt_test.go`
- `tsc/internal/ls/hkt_test.go`

### Error Handling

- Concrete constructor assigned to quantified target (for example `Monad<Either<string, _>>` to `Monad<Either<Forall, _>>`): rejected by `structuredTypeRelatedToWorker` with standard assignability diagnostics.
- Target slot type violates a quantified slot's constraint: rejected by `structuredTypeRelatedToWorker`.
- Shadowed `Forall` (declared or imported type named `Forall`): checked as an ordinary TypeScript type reference with zero HKT interference.
- `Forall` outside a constructor argument: checked as an ordinary identifier (reports TS2304 if undefined).
- Flag off (`experimentalHigherKindedTypes` false or omitted): standard TypeScript diagnostics with zero baseline diffs.

### Testing Strategy

1. `tsc/testdata/tests/cases/compiler/hktQuantifiedConstraints.ts` (`experimentalHigherKindedTypes: true`, `declaration: true`, `strict: true`):
   - `MonadExcept<F extends Kind<Out<_>, Out<_>>> extends Monad<F<Forall, _>>, ApplicativeExcept<F>`.
   - `MonadExcept<Either>.flatMap` inferring `Either<E | E1, B>` and `MonadExcept<IO<Forall, _, _>>.catchAll` inferring `IO<R1 & R2, E1, A | B>`.
   - Assignability: `MonadExcept<Either>` to `Monad<Either<E, _>>`, `Applicative<Either<E, _>>`, `Functor<Either<E, _>>`; `MonadExcept<IO<Forall, _, _>>` to `MonadExcept<IO<R, _, _>>` and `Monad<IO<R, E, _>>`; rejection of `Monad<Either<string, _>>` to `Monad<Either<Forall, _>>`.
   - Shadowing test with a user-declared `type Forall = ...`.
   - `inferFromTypeConstructors`: `Either<string, _>` to `F<E, _>`, `IO<R, string, _>` to `F<E, _>`, contravariant parameter variance, and `Forall` source slots leaving target parameters unconstrained.
   - `.d.ts` emit containing `Forall`, plus a flag-off control.
2. `tsc/testdata/tests/cases/compiler/hktTransparentAlias.ts`:
   - `type EitherT<F extends Kind<Out<_>>, E, A> = F<Either<E, A>>`.
   - Confirm `getAliasVariances` measures `E` and `A` as covariant so `EitherT<F, _, _>` satisfies `Kind<Out<_>, Out<_>>`.
   - Confirm `inferFromTypeApplication` infers `EitherT<Option, _, _>`, structural assignability to `Option<Either<E, A>>`, and interaction with `unifyHigherKindedUnion` on `EitherT<F, E, B> | EitherT<F, E1, B>`.
3. `tsc/testdata/tests/cases/compiler/hktDeferredConstructorMerge.ts`:
   - `catchJust(ioR1, (e) => Maybe.just(ioR2))` inferring `F = IO<R1 & R2, _, _>`.
   - Control case where `F` appears in the callback parameter type so contextual typing still works.
4. `tsc/internal/tsplustest/hkt_test.go`:
   - End-to-end `@tsplus auto` tests for `MonadExcept<Either>`, `MonadExcept<IO<Forall, _, _>>`, `MonadExcept<EitherT<Option, _, _>>`, `absolve`, `either`, and `catchJust`.
5. `tsc/internal/ls/hkt_test.go`:
   - Hover tests rendering `Forall` in `extends` clauses and instance types.

### Risks and Assumptions

- Dependency: This specification builds on the uncommitted `higher-kinded-types-kind-variance` changes in the `typescript-go` working tree (`Out`/`In`/`InOut` slot variance and `unifyHigherKindedUnion`).
- Risk: Lifting quantified `TypeParameter`s in `resolveObjectTypeMembers` interacts with property caching and recursive interface members. Clone lifted signatures cleanly without mutating cached base interface symbols.
- Risk: Preserving `alias` on `TypeReference` and `TypeApplicationType` creates a distinct cached type object for `EitherT<Option, E, A>` versus `Option<Either<E, A>>`. Verify structural equality in `relater.go` and alias preservation in `unifyHigherKindedUnion`.
- Risk: Deferring fixing of a provisional constructor parameter `F` across context-sensitive callbacks can degrade callback parameter contextual typing if `F` is referenced in those parameters. Gate strictly on `F` being absent from the callback parameter types.
- Risk: `getAliasVariances` on `EitherT<F extends Kind<Out<_>>, E, A> = F<Either<E, A>>` must measure `E` and `A` as covariant (not `VarianceFlagsUnmeasurable`) for `EitherT<F, _, _>` to pass `validateTypeConstructorArgument`. Test this explicitly in `hktTransparentAlias.ts`.
- Assumption: `Pure<W, S, S, R, _, _>` uses a generic factory `getMonadExcept<S>(): MonadExcept<Pure<Forall, S, S, Forall, _, _>>` because anonymous `Forall` does not link two slots to the same variable.
- Assumption: Migrating `fncts` to `Kind<Out<_>, Out<_>>` and `Forall` happens in a separate change after these compiler features land.

## 5. Implementation Tasks

Follow the test-first workflow in `AGENTS.md`: add minimal failing compiler tests first, confirm they fail, apply the minimal diff, re-run tests, and accept only intended baselines.

- [x] 1. Add minimal failing compiler tests
  - [x] 1.1 Create `tsc/testdata/tests/cases/compiler/hktQuantifiedConstraints.ts`, `tsc/testdata/tests/cases/compiler/hktTransparentAlias.ts`, and `tsc/testdata/tests/cases/compiler/hktDeferredConstructorMerge.ts`.
    - _Requirements: R1, R2, R3, R4, R5, R6.4_

- [x] 2. Implement `Forall` marker, lifting, and relation
  - [x] 2.1 Add `quantified bool` on `TypeParameter` in `tsc/internal/checker/types.go`.
    - _Requirements: R1.1_
  - [x] 2.2 Add `isForallMarkerNode` and `isQuantifiedTypeParameter`, synthesize quantified slots in `getTypeConstructorFromTypeNodeWorker`, skip `checkSourceElement` in `checkConstructorTypeArgumentNode`, and accept quantified slots in `validateTypeConstructorArgument` in `tsc/internal/checker/hkt.go`.
    - _Requirements: R1.1, R1.2, R1.3, R1.5_
  - [x] 2.3 Lift quantified `TypeParameter`s onto cloned callable member signatures in `resolveObjectTypeMembers` in `tsc/internal/checker/checker.go`.
    - _Requirements: R1.4_
  - [x] 2.4 Update `structuredTypeRelatedToWorker` in `tsc/internal/checker/relater.go` to allow universal instantiation from quantified source slots and reject concrete-to-quantified assignment.
    - _Requirements: R2.1, R2.2, R2.3_

- [x] 3. Implement `Forall` emit, nodecopy, and hover
  - [x] 3.1 Emit `Forall` for quantified `TypeParameter`s in `tsc/internal/checker/nodebuilderimpl.go`, skip non-shadowed `Forall` in `tsc/internal/checker/nodecopy.go`, and render `Forall` in `tsc/internal/ls/hover.go`.
    - _Requirements: R6.1, R6.2, R6.3_

- [x] 4. Implement inference, alias preservation, and deferred fixing
  - [x] 4.1 Update `constructorVariances`, `matchingConstructorLayout`, and `inferFromTypeConstructors` in `tsc/internal/checker/inference.go` for parameter-target variances, concrete-to-parameter decomposition, prefix peeling, and skipping `Forall` source slots.
    - _Requirements: R3.1, R3.2, R3.3, R3.4, R3.5_
  - [x] 4.2 Preserve `alias` on `TypeReference` and `TypeApplicationType` for HKT aliases in `instantiateTypeWithAlias` in `tsc/internal/checker/checker.go`, and add alias-first fallback in `inferFromTypeApplication` in `tsc/internal/checker/inference.go`.
    - _Requirements: R4.1, R4.2, R4.3_
  - [x] 4.3 Defer fixing provisional `InferencePriorityPartialConstructor` parameters absent from callback parameter types during context-sensitive signature inference in `tsc/internal/checker/checker.go`.
    - _Requirements: R5.1, R5.2, R5.3_

- [x] 5. Integration tests and verification
  - [x] 5.1 Add end-to-end `@tsplus auto` tests in `tsc/internal/tsplustest/hkt_test.go` and hover tests in `tsc/internal/ls/hkt_test.go`.
    - _Requirements: R2.3, R4.2, R5.3, R6.3, R6.4_
  - [x] 5.2 Run the verification commands below, inspect local baselines against reference baselines, and run `npx hereby baseline-accept` for intended HKT baseline changes only.
    - _Requirements: R1.5, R6.4_

### Verification Commands

```sh
go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
go -C ./tsc test ./internal/tsplustest ./internal/ls ./internal/checker
npx hereby lint
npx hereby test
```
