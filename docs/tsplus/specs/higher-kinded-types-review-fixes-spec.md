# Spec: Higher-Kinded Types Review Fixes (Items 1–10)

**Status:** Specification for resolving Must-fix items 1 through 10 in [higher-kinded-types-review.md](../higher-kinded-types-review.md), based on the reviewed design in [higher-kinded-types-review-fixes-design.md](../higher-kinded-types-review-fixes-design.md).

## 1. Goal and Acceptance Criteria

This specification resolves all ten must-fix correctness bugs in the experimental higher-kinded types (HKT) implementation on branch `feat/higher-kinded-types`. All changes remain inside `tsc/internal/checker`, `tsc/internal/ls/hkt_test.go`, and compiler test suites with zero parser, AST, or CLI flag changes.

Acceptance criteria:

1. Matching recursive generic types (including types whose open argument grows deeper on every pass) against a higher-kinded target in `resolvePartialSites` terminates cleanly while ordinary and finite multi-pass partial inference still infers exact types.
2. Assigning one generic function to another rejects incompatible kind slot variances and slot bounds, and combining or comparing generic call signatures with incompatible kind parameters rejects or keeps them distinct.
3. Emitting `.d.ts` files and LSP hover tooltips for signatures with lifted `Forall` parameters prints valid unique type parameter names derived from the target slot name (with collision renaming in both `.d.ts` and hover), while `Forall` inside a `TypeConstructorType` slot still prints as `Forall`.
4. Assigning a `Forall`-quantified interface to a concrete instantiation succeeds only when no unlifted data property, hybrid callable-with-field property, or index signature references a quantified parameter; unsafe quantified-to-concrete assignments are rejected definitively while equivalent quantified-to-quantified assignments succeed.
5. Passing `Forall` in a constructor-typed slot (such as `F` in `EitherT<F extends Kind<Out<_>>, E, A>`) reports a type error instead of producing `any`.
6. Using `Forall` in a slot whose constraint depends on concrete fixed slots substitutes those concrete types into the `Forall` constraint; using `Forall` in a slot whose constraint still depends on an open (`_`) slot or another `Forall` slot reports a type error.
7. `liftQuantifiedMembers` lifts nested `Forall` parameters (such as `EitherT<IO<Forall, string, _>, number, _>`) and lifts direct call and construct signatures without erasing lifted named properties.
8. Failed overloaded calls and invalid instantiation expressions report errors on missing or invalid type arguments (including unsupported constructor syntax like `MissingType[]` and non-callable values like `42`) without reporting false `TS2314` errors on valid constructor arguments.
9. Subtypes of constructor-parameterized interfaces and plain anonymous object types (such as `const anon: { value: Box<number> }`) assign cleanly where structurally valid.
10. Constructor arguments inside `import("...").SomeType<...>` do not report false `TS2314` arity errors during checking or declaration emit.

### Scope and Explicit Exclusions

In scope:
- Items 1 through 10 of [higher-kinded-types-review.md](../higher-kinded-types-review.md).
- Compiler golden tests in `tsc/testdata/tests/cases/compiler/` and accepted baselines in `tsc/testdata/baselines/reference/`.
- Language-server hover tests in `tsc/internal/ls/hkt_test.go`.

Explicitly excluded:
- Items 11 through 14 ("Should fix" and "Nice to have") in [higher-kinded-types-review.md](../higher-kinded-types-review.md).
- Transitive lifting for `Forall`-to-`Forall` dependent constraints (such as `Dep<Forall, Forall, _>`).
- Unrelated checker refactors or performance tuning outside these ten fixes.

---

## 2. Phase 1: Requirements (EARS Format)

### R1. Bounded Recursive Partial Constructor Inference (Item 1)

**User Story:** As a TypeScript user and editor user, I want recursive generic types matched against higher-kinded targets to terminate without hanging `tsc` or the language server while preserving normal partial constructor inference.

1. **R1.1** WHEN `resolvePartialSites` processes a queued `partialInferenceSite` THEN the checker SHALL skip expanding any `(site.original, site.target, layout, site.contravariant, site.bivariant)` tuple that was already expanded in the current `resolvePartialSites` call.
2. **R1.2** WHEN `inferFromTypeApplication` enqueues a `partialInferenceSite` THEN the checker SHALL capture independent copies (`slices.Clone`) of `n.sourceStack` and `n.targetStack` along with `n.expandingFlags` so saved slices do not share backing storage with the pooled `InferenceState`.
3. **R1.3** WHEN `resolvePartialSites` expands a queued `partialInferenceSite` THEN the checker SHALL restore the saved `sourceStack`, `targetStack`, and `expandingFlags` onto the new `InferenceState` without re-appending `site.original` and `&site.target.Type`, allowing subsequent `invokeOnce` calls to detect growing recursive nesting and stop when `expandingFlags == ExpandingFlagsBoth`.
4. **R1.4** WHEN a non-recursive or finite multi-pass generic call (such as `extract<F, A>(fa: F<A>): A` called with `Either<string, number>`) is inferred THEN the checker SHALL infer the expected concrete types with zero regressions on existing partial-constructor inference baselines.

### R2. Generic Signature Compatibility and Kind Identity (Item 2)

**User Story:** As a library author, I want generic function assignments and signature identity checks to enforce kind slot variances and slot bounds so callers cannot bypass `Out`/`In` or slot constraints without casts.

1. **R2.1** WHEN `compareSignaturesRelated` instantiates a generic `source` signature in the context of `target` THEN the checker SHALL save `source.TypeParameters()` before calling `instantiateSignatureInContextOf`, obtain each inferred argument through `source.mapper`, and test each constructor parameter with `isValidTypeConstructorArgument(arg, param, source.mapper)`.
2. **R2.2** IF any inferred constructor argument fails `isValidTypeConstructorArgument` in `compareSignaturesRelated` THEN the relater SHALL return `TernaryFalse`.
3. **R2.3** WHEN `compareSignaturesIdentical` or `compareTypeParametersIdentical` compares two type parameters where either is a constructor type parameter THEN the relater SHALL compare constructor status, kind arity, slot variances (`kindVariance`), and instantiated slot constraints, returning false when any differs.

### R3. Unique Lifted `Forall` Naming in `.d.ts` Emit and LSP Hover (Item 3)

**User Story:** As a library author and editor user, I want exported methods and hover tooltips on multi-`Forall` instances to use distinct, readable type parameter names that compile cleanly in `.d.ts` files.

1. **R3.1** WHEN `getTypeConstructorFromTypeNodeWorker` creates a quantified `TypeParameter` for `Forall` in slot `params[i]` THEN the checker SHALL create a fresh `ast.SymbolFlagsTypeParameter` symbol named after `params[i].symbol` (falling back to `"Forall"` if `params[i].symbol == nil`).
2. **R3.2** WHEN `NodeBuilderImpl.typeToTypeNode` prints a `TypeConstructorType` whose fixed slot `arg` is a quantified `TypeParameter` THEN it SHALL emit the identifier `Forall`.
3. **R3.3** WHEN `NodeBuilderImpl.typeParameterToName` and `enterNewScope` format a signature containing lifted quantified `TypeParameter`s THEN they SHALL treat those parameters like ordinary type parameters for collision renaming (producing names such as `R`, `E`, or `E_1` on collision).
4. **R3.4** WHEN `enterNewScope` enters a scope whose `typeParameters` contains any quantified `TypeParameter` THEN it SHALL temporarily enable `nodebuilder.FlagsGenerateNamesForShadowedTypeParams` (restoring prior flags in cleanup) so hover tooltips and `TypeToString` also rename colliding parameters (for example `run<E, E_1>` instead of `run<E, E>`).

### R4. Soundness of `Forall` Specialization on Unlifted Members (Item 4)

**User Story:** As a TypeScript user, I want `Forall`-quantified interfaces with mutable data properties, hybrid callable-with-field properties, or index signatures to reject unsound specialization to concrete types.

1. **R4.1** WHEN a `TypeReference` contains quantified parameters in its type arguments or instantiated base types THEN the checker SHALL determine whether any unlifted data property, hybrid callable property with extra data properties or index signatures, or index signature on the type references a quantified parameter.
2. **R4.2** WHEN `structuredTypeRelatedToWorker` relates a `source` (or its `instantiatedBaseFor` base) to a `target` AND `source` has unlifted quantified member references AND any quantified slot on `source` is matched against a non-quantified slot on `target` THEN the relater SHALL return `TernaryFalse` definitively before `relateVariances`, `acceptsQuantifiedSlot`, or structural fallback runs.
3. **R4.3** WHEN `source` has unlifted quantified member references AND no quantified slot is specialized to a concrete type (for example `Cell<Box<Forall, _>>` assigned to `Cell<Box<Forall, _>>`) THEN the relater SHALL preserve assignability.
4. **R4.4** WHEN all members referencing a quantified parameter are lifted callable signatures (such as `Monad<Either<Forall, _>>`) THEN `specializeQuantifiedConstructor` SHALL continue to specialize `source` to `target` as a fast path.

### R5. Rejecting `Forall` in Constructor-Typed Slots (Item 5)

**User Story:** As a library author, I want passing `Forall` into a higher-kinded slot to report a compile-time error rather than silently turning applied types into `any`.

1. **R5.1** WHEN `getTypeConstructorFromTypeNodeWorker` encounters `Forall` in slot `params[i]` AND `isConstructorTypeParameter(params[i])` is true THEN the checker SHALL return `c.errorType` (matching the `_` placeholder check).

### R6. Dependent Constraints on `Forall` Slots (Item 6)

**User Story:** As a library author, I want `Forall` slots whose constraints depend on concrete fixed slots to inherit the substituted concrete bound, while rejecting unresolved dependencies on open or other `Forall` slots.

1. **R6.1** WHEN `getTypeConstructorFromTypeNodeWorker` builds a partial constructor containing `Forall` slots THEN the checker SHALL build a mapper from all concrete (non-`Forall`, non-open) fixed slots after collecting all fixed arguments and instantiate each `Forall` slot's constraint with that mapper.
2. **R6.2** IF a `Forall` slot's instantiated constraint still references any parameter in `params` (an open `_` slot or another `Forall` slot) THEN `getTypeConstructorFromTypeNodeWorker` SHALL return `c.errorType`.

### R7. Nested `Forall` Lifting and Direct Call/Construct Signatures (Item 7)

**User Story:** As a library author, I want `Forall` lifting to work on stacked monad transformers (nested constructors) and on interfaces with direct call or construct signatures, without losing lifted named methods.

1. **R7.1** WHEN `liftQuantifiedMembers` collects quantified parameters from `args` and `bases` THEN it SHALL skip `nil` open slots (`if arg == nil { continue }`) and recurse into nested `TypeConstructorType.fixedArguments`.
2. **R7.2** WHEN `liftQuantifiedMembers` lifts `t`'s own call signatures or construct signatures THEN it SHALL install the lifted signatures using `setStructuredTypeSignatures` (not `setStructuredTypeMembers`) so `t.properties` stays intact.
3. **R7.3** WHEN `liftQuantifiedMembers` replaces a property symbol `properties[i]` AND `t.AsStructuredType().members != nil` THEN it SHALL also update `t.AsStructuredType().members.Set(clone.Name(), clone)`.

### R8. Type-Argument Diagnostics on Failed Overloads and Invalid Instantiation Expressions (Item 8)

**User Story:** As a TypeScript user, I want failed overloaded calls and invalid instantiation expressions under `experimentalHigherKindedTypes: true` to report missing or invalid type arguments without reporting false `TS2314` errors on valid constructor arguments.

1. **R8.1** WHEN `checkConstructorTypeArgumentNode` receives a node that is neither a `TypeReferenceNode` nor a non-`typeof` `ImportTypeNode` (such as `MissingType[]`, unions, or tuples) THEN it SHALL call `c.checkSourceElement(node)`.
2. **R8.2** WHEN `resolveCall` fails to select an overload (`result == nil`) AND `reportErrors` is true AND `ExperimentalHigherKindedTypes` is true AND `len(signatures) > 1` AND `len(s.typeArguments) > 0` THEN the checker SHALL check `s.typeArguments` using: (a) `s.candidateForTypeArgumentError` if non-nil, else (b) the original generic signature of `s.candidatesForArgumentError[0]` if non-empty, else (c) the original generic signature of `s.candidateForArgumentArityError` if non-nil, else (d) position-by-position across all `s.candidates` that have a parameter at position `i` (`checkConstructorTypeArgumentNode` if any such candidate expects a constructor at position `i`, `checkSourceElement` otherwise).
3. **R8.3** WHEN `getInstantiationExpressionType` returns early on an error `exprType` AND `ExperimentalHigherKindedTypes` is true AND `typeArguments != nil` THEN it SHALL call `c.checkSourceElements(typeArguments.Nodes)`.
4. **R8.4** WHEN `getInstantiationExpressionType` finishes with `!hasSomeApplicableSignature` (including when `exprType` has no call or construct signatures) AND `ExperimentalHigherKindedTypes` is true AND `typeArguments != nil` THEN it SHALL inspect each argument at position `i` with `checkConstructorTypeArgumentNode` if any call or construct signature on `exprType` expects a constructor at position `i`, and `checkSourceElement` otherwise.

### R9. Subtype and Anonymous Object Assignability for Constructor-Parameterized Interfaces (Item 9)

**User Story:** As a TypeScript user, I want subtypes of constructor-parameterized interfaces and plain anonymous object types to behave transitively and consistently with inline object literals.

1. **R9.1** WHEN `structuredTypeRelatedToWorker` handles `hasConstructorArgument(target)` with `getTargetType(source) != target.Target()` THEN it SHALL allow plain anonymous object types (`source.objectFlags&ObjectFlagsAnonymous != 0` with no class or interface symbol) to fall through to structural comparison instead of only `ObjectFlagsObjectLiteral`.
2. **R9.2** WHEN `instantiatedBaseFor(source, target)` returns a non-nil `base` THEN `structuredTypeRelatedToWorker` SHALL preserve the empty-variance guard (`len(variances) == 0` returning `TernaryUnknown`) and delegate to `r.relateVariances` using `base`'s type arguments so subtypes receive the same structural fallback as same-target references.

### R10. Constructor Arguments Inside `import(...)` Types (Item 10)

**User Story:** As a library consumer, I want `.d.ts` files that emit `import("...").EitherT<Option, string, _>` to compile without false `TS2314` errors.

1. **R10.1** WHEN `getTypeReferenceTypeParametersForCheck` receives a non-`typeof` `ImportTypeNode` THEN it SHALL resolve its symbol (reusing `c.symbolNodeLinks.Get(node).resolvedSymbol` or calling `c.resolveSymbol(c.getSymbolFromImportTypeNode(node))`) and return `c.getConstructorParameters(symbol)`.

---

## 3. Phase 2: Design

### Overview and Architecture

All ten fixes operate within the existing checker and node-builder pipeline without adding new AST node kinds, parser rules, or external dependencies:

```mermaid
flowchart TD
  subgraph Inference["inference.go (Item 1)"]
    ITA["inferFromTypeApplication\nsave cloned stacks + expandingFlags"] --> RPS["resolvePartialSites\nseen set + restore stacks"]
  end
  subgraph HKT["hkt.go (Items 2, 3, 4, 5, 6, 8, 10)"]
    GTW["getTypeConstructorFromTypeNodeWorker\nreject ctor Forall, fresh symbol,\nconcrete-slot constraint mapper"]
    CheckArg["checkConstructorTypeArgumentNode\nfallback checkSourceElement"]
    ImportParams["getTypeReferenceTypeParametersForCheck\nhandle ImportTypeNode"]
  end
  subgraph Checker["checker.go (Items 4, 7, 8)"]
    Lift["liftQuantifiedMembers\nrecurse nested ctors,\nsetStructuredTypeSignatures,\ntrack unlifted quantified refs"]
    Calls["resolveCall & getInstantiationExpressionType\nposition-based recovery checking"]
  end
  subgraph Relater["relater.go (Items 2, 4, 9)"]
    Sig["compareSignaturesRelated / Identical\nsave sourceTypeParams + validate ctors\ncompareKindParametersIdentical"]
    Struct["structuredTypeRelatedToWorker\ndefinitive reject on unlifted Forall,\nrelateVariances for base, anon fallback"]
  end
  subgraph Emit["nodebuilderimpl.go & nodebuilderscopes.go (Item 3)"]
    Scope["enterNewScope\nenable shadowed renaming for Forall"] --> Print["typeToTypeNode / typeParameterToName\nForall in ctor slot; unique names lifted"]
  end
```

### Key Decisions

#### Decision 1: Lifted `Forall` Naming Strategy (Item 3)
- **Context:** Multiple lifted `Forall` parameters emitted duplicate `Forall` identifiers in `.d.ts` and hover.
- **Options Considered:**
  1. Keep `"Forall"` with `Forall_1` collision renaming — Pros: smallest diff. Cons: less readable signatures in `.d.ts` and hover.
  2. Fresh `ast.SymbolFlagsTypeParameter` symbol named after `params[i].symbol` (defaulting to `"Forall"`), `"Forall"` printed inside `TypeConstructorType` slots, and `FlagsGenerateNamesForShadowedTypeParams` temporarily enabled in `enterNewScope` whenever `typeParameters` contains a quantified parameter — Pros: readable `<R, E, A>` signatures, unique symbol identity distinct from `params[i].symbol`, collision-safe in both `.d.ts` and hover. Cons: updates existing HKT baselines where lifted signatures previously printed `Forall`.
- **Decision:** Option 2.
- **Rationale:** Produces idiomatic `.d.ts` and hover tooltips while guaranteeing no duplicate identifiers across declaration emit and LSP hover.

#### Decision 2: Definitive Rejection of Unsafe Quantified-to-Concrete Assignments (Item 4)
- **Context:** `Cell<Either<Forall, _>>` and bounded `Cell<Box<Forall, _>>` assigned unsafely to concrete `Cell<...>` types via `specializeQuantifiedConstructor`, `acceptsQuantifiedSlot`, or structural fallback.
- **Options Considered:**
  1. Always fall through to structural comparison — Pros: simplest. Cons: loses fast path and still fails to reject bounded covariant/invariant cases if structural comparison accepts `Forall <: string`.
  2. Keep `specializeQuantifiedConstructor` as a fast path for safe interfaces, and definitively return `TernaryFalse` in `structuredTypeRelatedToWorker` whenever `source` (or `base`) has unlifted quantified member references and any quantified slot on `source` is matched against a non-quantified slot on `target` — Pros: 100% sound for mutable fields, bounded fields, index signatures, and hybrid callable properties; preserves fast path for `Monad<Either<Forall, _>>` and preserves quantified-to-quantified assignments. Cons: requires checking unlifted quantified references on the source object type.
- **Decision:** Option 2.
- **Rationale:** Blocks all bypass paths (`specializeQuantifiedConstructor`, `acceptsQuantifiedSlot`, and structural fallback) while keeping valid typeclass specialization fast.

#### Decision 3: Dependent `Forall` Constraints Limited to Concrete Fixed Slots (Item 6)
- **Context:** `Forall` copied `params[i]`'s raw constraint, leaking unbound parameters like `A` in `Dep<string, Forall, _>`.
- **Options Considered:**
  1. Substitute concrete (non-`Forall`, non-open) fixed slots into each `Forall` constraint and reject if any parameter from `params` remains referenced — Pros: clean, bounded, handles `Dep<string, Forall, _>` without transitive lifting. Cons: does not support `Dep<Forall, Forall, _>`.
  2. Also support `Forall`-to-`Forall` constraints via transitive lifting in `liftQuantifiedMembers` — Pros: more expressive. Cons: significantly more moving parts and edge cases.
- **Decision:** Option 1.
- **Rationale:** Solves real-world concrete dependent bounds cleanly without complicating member lifting.

### Component Details and Interfaces

1. **`tsc/internal/checker/inference.go` (Item 1):**
   - Add `sourceStack []*Type`, `targetStack []*Type`, and `expandingFlags ExpandingFlags` to `partialInferenceSite`.
   - In `inferFromTypeApplication`, set `sourceStack: slices.Clone(n.sourceStack)`, `targetStack: slices.Clone(n.targetStack)`, `expandingFlags: n.expandingFlags`.
   - In `resolvePartialSites`, maintain a `seen` map keyed by `struct{ original *Type; target *TypeApplicationType; layout *Type; contravariant, bivariant bool }`. When processing an unseen site, restore `n.sourceStack = slices.Clone(site.sourceStack)`, `n.targetStack = slices.Clone(site.targetStack)`, and `n.expandingFlags = site.expandingFlags` without appending `site.original` or `&site.target.Type`.

2. **`tsc/internal/checker/hkt.go` (Items 2, 3, 4, 5, 6, 8, 10):**
   - `getTypeConstructorFromTypeNodeWorker`:
     - On `c.isForallMarkerNode(arg)`: if `c.isConstructorTypeParameter(params[i])`, return `c.errorType`. Create `name := "Forall"`; if `params[i].symbol != nil`, `name = params[i].symbol.Name()`. Create `p := c.newTypeParameter(c.newSymbol(ast.SymbolFlagsTypeParameter, name))` with `p.AsTypeParameter().quantified = true`.
     - After the loop builds all `fixed` slots, build `concreteMapper` over all `i` where `fixed[i] != nil && !c.isQuantifiedTypeParameter(fixed[i])`. For each `i` where `c.isQuantifiedTypeParameter(fixed[i])`, compute `rawConstraint := c.getConstraintOfTypeParameter(params[i])`. If `rawConstraint != nil`, instantiate it with `concreteMapper`, then verify it no longer references any `params` (e.g., by checking whether instantiating with a probe mapper mapping every `params[j]` to `c.errorType` / sentinel changes the type); if it still references an open or `Forall` param, return `c.errorType`. Set `fixed[i].AsTypeParameter().constraint = core.OrElse(instantiatedConstraint, c.noConstraintType)`.
   - `checkConstructorTypeArgumentNode`: change `if ast.IsTypeReferenceNode(node) || ast.IsImportTypeNode(node)` to `if ast.IsTypeReferenceNode(node) || ast.IsImportTypeNode(node) && !node.AsImportTypeNode().IsTypeOf` and add `else { c.checkSourceElement(node) }`.
   - `getTypeReferenceTypeParametersForCheck`: handle `ast.IsImportTypeNode(node) && !node.AsImportTypeNode().IsTypeOf` by resolving `symbol` (checking `c.symbolNodeLinks.Get(node).resolvedSymbol` first, else `c.resolveSymbol(c.getSymbolFromImportTypeNode(node))`) and returning `c.getConstructorParameters(symbol)`.
   - Add `compareKindParametersIdentical(first, second *Type, mapper *TypeMapper, compareTypes func(s, t *Type) Ternary) bool`: instantiates `first`'s slot constraints through `mapper` into `second`'s parameter space and compares constructor status, kind arity, slot variances (`kindVariance`), and instantiated slot constraints.
   - Add `hasUnliftedQuantifiedMembers(t *Type) bool` and `specializesQuantifiedConstructorArgs(sources, targets []*Type) bool`.

3. **`tsc/internal/checker/checker.go` (Items 4, 7, 8):**
   - `liftQuantifiedMembers`:
     - Make `collect` skip `nil` open slots (`if arg == nil { continue }`) before inspecting `arg.kind` and recurse into nested `TypeConstructorType.fixedArguments`.
     - Lift `t`'s own call and construct signatures and install them via `c.setStructuredTypeSignatures(t.AsStructuredType(), liftedCalls, liftedConstructs, t.AsStructuredType().getIndexInfos())`.
     - When replacing `properties[i] = clone`, if `t.AsStructuredType().members != nil`, call `t.AsStructuredType().members.Set(clone.Name(), clone)`.
     - Detect and record whether any non-callable property, hybrid callable property (having nested properties or index infos referencing a quantified param), or index signature on `t` still references any `p` in `quantified` (stored on `t.AsTypeReference().lazy` or via `hasUnliftedQuantifiedMembers`).
   - `resolveCall`: on `result == nil && reportErrors && c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue() && len(signatures) > 1 && len(s.typeArguments) > 0`, pick the candidate (`candidateForTypeArgumentError` -> original target of `candidatesForArgumentError[0]` -> original target of `candidateForArgumentArityError`), or fall back to position-based inspection across all `s.candidates` having a type parameter at index `i`.
   - `getInstantiationExpressionType`: on early return for error `exprType` (when `ExperimentalHigherKindedTypes` is true and `typeArguments != nil`), call `c.checkSourceElements(typeArguments.Nodes)`. After `getInstantiatedType`, if `!hasSomeApplicableSignature && c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()`, inspect each `typeArguments.Nodes[i]` using `checkConstructorTypeArgumentNode` if any call/construct signature of `exprType` expects a constructor parameter at index `i`, and `checkSourceElement` otherwise.

4. **`tsc/internal/checker/relater.go` (Items 2, 4, 9):**
   - `compareSignaturesRelated`: save `sourceTypeParams := source.TypeParameters()` before `instantiateSignatureInContextOf`; after instantiation, validate every constructor parameter `param` in `sourceTypeParams` by getting `arg := c.instantiateType(param, source.mapper)` and checking `c.isValidTypeConstructorArgument(arg, param, source.mapper)` (handling uninferred params consistently with `checkInferredConstructors`). Return `TernaryFalse` if invalid.
   - `compareSignaturesIdentical` & `compareTypeParametersIdentical`: call `compareKindParametersIdentical` when `c.isConstructorTypeParameter(s) || c.isConstructorTypeParameter(t)`, respecting each caller's mapper direction: `compareSignaturesIdentical` (source -> target mapper) passes `(s, t, mapper, compareTypes)`, while `compareTypeParametersIdentical` (target -> source mapper) passes `(target, source, mapper, c.compareTypesIdentical)`.
   - `structuredTypeRelatedToWorker`:
     - Before `relateVariances` on both `instantiatedBaseFor` (`base != nil`) and same-target `TypeReference`s: if `r.c.hasUnliftedQuantifiedMembers(sourceOrBase) && r.c.specializesQuantifiedConstructorArgs(srcArgs, dstArgs)`, return `TernaryFalse` immediately.
     - On `instantiatedBaseFor`: exclude plain anonymous object types (`source.objectFlags&ObjectFlagsAnonymous != 0 && (source.symbol == nil || source.symbol.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) == 0)`) so they fall through to structural comparison; when `base != nil`, check `len(variances) == 0` returning `TernaryUnknown`, then call `r.relateVariances(...)`.

5. **`tsc/internal/checker/nodebuilderimpl.go` & `tsc/internal/checker/nodebuilderscopes.go` (Item 3):**
   - `nodebuilderimpl.go`: in `typeToTypeNode` for `TypeConstructorType`, emit `"Forall"` when `b.ch.isQuantifiedTypeParameter(arg)`. In `typeParameterToName`, remove the early `if b.ch.isQuantifiedTypeParameter(typeParameter) { return "Forall" }`.
   - `nodebuilderscopes.go`: in `enterNewScope`, if `core.Some(typeParameters, b.ch.isQuantifiedTypeParameter)`, save `oldFlags := b.ctx.flags`, set `b.ctx.flags |= nodebuilder.FlagsGenerateNamesForShadowedTypeParams`, and restore `b.ctx.flags = oldFlags` in cleanup. Remove `|| b.ch.isQuantifiedTypeParameter(typeParam)` from the loop registering type parameter names.

---

## 4. Phase 3: Task Plan

Follow the repository test-first workflow from [AGENTS.md](../../../AGENTS.md): add minimal failing tests first, accept baselines where applicable (skip baseline acceptance for infinite-loop hang tests until fixed), implement the fix, then re-run tests and inspect baseline diffs.

- [x] 1. Bounded Recursive Partial Constructor Inference (Item 1)
  - [x] 1.1 Add compiler tests for recursive `Self<E, Self<E, A>>`, growing `Self<E, Self<E, Self<E, A>>>`, non-recursive `extract(value)` (`Either<string, number>` -> `number`), and a finite multi-pass nested case.
    - Files: `tsc/testdata/tests/cases/compiler/hktPartialInferenceRecursion.ts` (new)
    - _Requirements: R1.1, R1.2, R1.3, R1.4_
  - [x] 1.2 Save cloned `sourceStack`, `targetStack`, and `expandingFlags` on `partialInferenceSite` in `inferFromTypeApplication`, add the `seen` guard and restore stacks (without re-appending) in `resolvePartialSites`.
    - Files: `tsc/internal/checker/inference.go`
    - _Requirements: R1.1, R1.2, R1.3, R1.4_

- [x] 2. `Forall` in Constructor Slots and Dependent Constraints (Items 5 & 6)
  - [x] 2.1 Add `@declaration: true` compiler tests for `Monad<EitherT<Forall, string, _>>`, `Functor<Dep<string, Forall, _>>` (specializing `d` to `Functor<Dep<string, "hi", _>>` as valid, specializing to `Functor<Dep<string, number, _>>` as invalid, and exporting `export const map = d.map` to verify the emitted `.d.ts` constrains the lifted parameter to `string` rather than unbound `A`), `Binary<Dep<_, Forall, _>>` (`interface Binary<F extends Kind<_, _>> {}`), and `Functor<Dep<Forall, Forall, _>>`.
    - Files: `tsc/testdata/tests/cases/compiler/hktForallConstraints.ts` (new)
    - _Requirements: R5.1, R6.1, R6.2_
  - [x] 2.2 Reject `Forall` in constructor-typed slots and instantiate `Forall` constraints with concrete fixed slots in `getTypeConstructorFromTypeNodeWorker`, rejecting constraints that still reference open or `Forall` slots.
    - Files: `tsc/internal/checker/hkt.go`
    - _Requirements: R5.1, R6.1, R6.2_

- [x] 3. Unique Lifted `Forall` Naming in `.d.ts` Emit and LSP Hover (Item 3)
  - [x] 3.1 Add `@declaration: true` compiler test with `export declare const io: MonadExcept<IO<Forall, _, _>>; export const ioFlatMap = io.flatMap` plus a nested collision case, and add LSP hover tests for `io.flatMap` and colliding `Runner<Either<Forall, _>>` (`run<E>(input: F<E>): E`).
    - Files: `tsc/testdata/tests/cases/compiler/hktForallEmitNames.ts` (new), `tsc/internal/ls/hkt_test.go`
    - _Requirements: R3.1, R3.2, R3.3, R3.4_
  - [x] 3.2 Give quantified parameters fresh target-named symbols in `hkt.go`, print `"Forall"` in `TypeConstructorType` slots, remove the `"Forall"` override in `typeParameterToName`, and enable `FlagsGenerateNamesForShadowedTypeParams` in `enterNewScope` when `typeParameters` contains a quantified parameter.
    - Files: `tsc/internal/checker/hkt.go`, `tsc/internal/checker/nodebuilderimpl.go`, `tsc/internal/checker/nodebuilderscopes.go`
    - _Requirements: R3.1, R3.2, R3.3, R3.4_

- [x] 4. Nested `Forall` Lifting, Direct Call/Construct Signatures, and Quantified Specialization Soundness (Items 7 & 4)
  - [x] 4.1 Add compiler tests for nested `Functor<EitherT<IO<Forall, string, _>, number, _>>`, callable+method `Runner<F>`, construct signature `new <A>(fa: F<A>): Box<A>`, mutable `Cell<Either<Forall, _>>`, bounded `Cell<Box<Forall, _>>` (concrete rejected, quantified-to-quantified accepted), inherited unsafe subtype `Derived<Box<Forall, _>> extends Cell<Box<Forall, _>>` assigned to `Cell<Box<string, _>>` (rejected), safe method-only subtype `SubMonad<Either<Forall, _>> extends Monad<Either<Forall, _>>` assigned to `Monad<Either<string, _>>` (accepted), index signature `{ [key: string]: F<number> }`, and hybrid callable property with mutable field.
    - Files: `tsc/testdata/tests/cases/compiler/hktForallLiftingAndSoundness.ts` (new)
    - _Requirements: R4.1, R4.2, R4.3, R4.4, R7.1, R7.2, R7.3_
  - [x] 4.2 Skip `nil` open slots and recurse `collect` in `liftQuantifiedMembers`, lift call and construct signatures via `setStructuredTypeSignatures`, update `t.members` when non-nil, track unlifted quantified member references, and definitively return `TernaryFalse` in `structuredTypeRelatedToWorker` on unsafe quantified-to-concrete assignments (for both same-target and `instantiatedBaseFor` paths).
    - Files: `tsc/internal/checker/checker.go`, `tsc/internal/checker/hkt.go`, `tsc/internal/checker/relater.go`, `tsc/internal/checker/types.go`
    - _Requirements: R4.1, R4.2, R4.3, R4.4, R7.1, R7.2, R7.3_

- [x] 5. Generic Function Assignment and Signature Identity (Item 2)
  - [x] 5.1 Add compiler tests for assigning `<F extends Kind<Out<_>>>` to `<F extends Kind<_>>`, assigning incompatible slot bounds, combining/comparing generic call signatures via a union of callable types with `Kind<Out<_>>` vs `Kind<In<_>>`, and a positive identity test with renamed parameters and equivalent dependent kind bounds (`<T, F extends Kind<T>>(x: F<T>) => void` vs `<U, G extends Kind<U>>(x: G<U>) => void`).
    - Files: `tsc/testdata/tests/cases/compiler/hktSignatureCompatibility.ts` (new)
    - _Requirements: R2.1, R2.2, R2.3_
  - [x] 5.2 Save `source.TypeParameters()` before `instantiateSignatureInContextOf` in `compareSignaturesRelated` and validate inferred constructor args via `source.mapper`; add `compareKindParametersIdentical` (instantiating its first argument's constraints into its second argument's parameter space) and call it with `(s, t, mapper, compareTypes)` from `compareSignaturesIdentical` and `(target, source, mapper, c.compareTypesIdentical)` from `compareTypeParametersIdentical`.
    - Files: `tsc/internal/checker/relater.go`, `tsc/internal/checker/hkt.go`
    - _Requirements: R2.1, R2.2, R2.3_

- [x] 6. Subtypes and Anonymous Objects for Constructor-Parameterized Interfaces (Item 9)
  - [x] 6.1 Add compiler tests for `SubWitness<Either<"a", _>> extends Witness<Either<"a", _>>` assigned to `Witness<Either<string, _>>` and `const anon: { value: Box<number> }` assigned to `Witness<Box>`.
    - Files: `tsc/testdata/tests/cases/compiler/hktSubtypeAndAnonymousAssignability.ts` (new)
    - _Requirements: R9.1, R9.2_
  - [x] 6.2 Allow plain anonymous object types to fall through to structural comparison and route `instantiatedBaseFor` through `relateVariances` (preserving empty-variance `TernaryUnknown` handling).
    - Files: `tsc/internal/checker/relater.go`
    - _Requirements: R9.1, R9.2_

- [x] 7. Type-Argument Diagnostics on Failed Overloads and Invalid Instantiation Expressions (Item 8)
  - [x] 7.1 Add compiler tests for `foo<NonExistent1, NonExistent2>(true)`, `foo<Box>(true)` (no false `TS2314`), `foo<Box, MissingType>(true)` (no false `TS2314`), `foo<MissingType[], Extra>(true)` (`TS2304` on both), `bar<NonExistent2, Extra>`, `bar<Box, Extra>`, `const value = 42; const invalid = value<MissingType>`, and `const invalid = MissingFunction<MissingType>` (`TS2304` on both `MissingFunction` and `MissingType` to cover R8.3's error-type early return).
    - Files: `tsc/testdata/tests/cases/compiler/hktFailedCallTypeArgErrors.ts` (new)
    - _Requirements: R8.1, R8.2, R8.3, R8.4_
  - [x] 7.2 Add `checkSourceElement` fallback for non-constructor nodes in `checkConstructorTypeArgumentNode`, and restore position-based constructor-aware type-argument checking in `resolveCall` and `getInstantiationExpressionType`.
    - Files: `tsc/internal/checker/hkt.go`, `tsc/internal/checker/checker.go`
    - _Requirements: R8.1, R8.2, R8.3, R8.4_

- [x] 8. Constructor Arguments Inside `import(...)` Types (Item 10)
  - [x] 8.1 Add a multi-file `@declaration: true` test with `Witness<import("./lib").EitherT<Option, string, _>>`.
    - Files: `tsc/testdata/tests/cases/compiler/hktImportTypeConstructorArg.ts` (new)
    - _Requirements: R10.1_
  - [x] 8.2 Handle non-`typeof` `ast.KindImportType` in `getTypeReferenceTypeParametersForCheck`.
    - Files: `tsc/internal/checker/hkt.go`
    - _Requirements: R10.1_

- [x] 9. Full Verification and Baseline Audit
  - [x] 9.1 Run targeted compiler tests, LSP tests, accept baselines, inspect `git diff` on all changed baselines (confirming existing partial-inference baselines stay unchanged and only expected lifted-`Forall` signatures change), and run full test suite and linter.
    - Commands:
      ```sh
      go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
      go -C ./tsc test -run=TestHigherKindedTypes ./internal/ls
      npx hereby baseline-accept
      npx hereby test
      npx hereby lint
      ```
    - _Requirements: R1–R10_
