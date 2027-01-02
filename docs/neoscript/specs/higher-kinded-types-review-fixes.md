# Higher-kinded types review fixes

**Status:** Specification for resolving all 21 findings (18 must-fix, 3 should-fix) in [higher-kinded-types-review.md](../higher-kinded-types-review.md). Retains the existing HKT compiler architecture and closes integration and soundness gaps across AST/protocol, parser, checker, relater, inference, derivation, emit, tests, and specs.

## 1. Requirements

### R1. Type soundness and constraints (Findings 1, 4, 14)

**User story:** As a TypeScript user, I want higher-kinded type checking to reject unsound variance widening, dependent-constraint bypasses, and nominal identity bypasses so generic HKT code cannot introduce runtime type errors without casts.

1. **R1.1** WHEN relating two deferred `TypeApplicationType` values with the same unknown constructor parameter `F` THEN the relater SHALL compare their type arguments invariantly, rejecting widening such as `F<"foo">` to `F<string>`.
2. **R1.2** WHEN validating a type constructor argument against a kind parameter THEN the checker SHALL NOT treat substituted open kind bounds as proof of dependent constraints (`B extends A`). IF a target parameter's constraint still references any open parameter of the target constructor after substituting concrete fixed slots THEN the checker SHALL reject the constructor argument.
3. **R1.3** WHEN validating a partially applied constructor with concrete fixed slots THEN the checker SHALL verify each fixed slot satisfies its instantiated constraint and each open slot's instantiated kind bound satisfies its instantiated constraint.
4. **R1.4** WHEN relating two object types whose target contains constructor arguments (such as assigning `Monad<A>` to `Functor<B>`) THEN the relater SHALL compare the matching instantiated base before structural member comparison and SHALL reject distinct constructor declarations even when their members match structurally.

### R2. Constructor resolution, defaults, inheritance, merging, and cloned kinds (Findings 3, 5, 9, 10, 18)

**User story:** As a library author, I want constructor defaults, class inheritance, cross-module import types, generic methods on generic interfaces, and declaration merging to work consistently in constructor mode.

1. **R2.1** WHEN a constructor type parameter declares a default (`type Use<F<_> = Box> = F<number>`) THEN the checker SHALL resolve, validate, and instantiate that default in constructor mode rather than as an ordinary type.
2. **R2.2** WHEN a class extends a generic base class with constructor arguments (including constructors with default type arguments or partial applications) THEN the checker SHALL check heritage type arguments in constructor mode and resolve inherited default construct signatures against each base signature's type parameters in constructor mode.
3. **R2.3** WHEN a constructor argument is an `ImportTypeNode` (such as `import("./lib2").Box` or `import("./lib2").Either<string, _>`) THEN the checker SHALL resolve the imported symbol in constructor mode without applying ordinary generic defaults and SHALL check non-placeholder type arguments while skipping `_` placeholders.
4. **R2.4** WHEN a type parameter with kind parameters is cloned during instantiation (such as a generic method `<F<_ extends T>>()` on `Wrap<number>`) THEN the checker SHALL instantiate the cloned kind parameters through the clone's mapper so both call validation and emitted declarations use the concrete bound (`number`), not the out-of-scope enclosing parameter (`T`).
5. **R2.5** WHEN merging interface or declaration type parameter lists THEN `areTypeParametersIdentical` SHALL compare kind parameter arity and corresponding kind constraints and report the existing declaration-merging diagnostic when they differ.

### R3. Inference, overloads, and escaping constructors (Findings 2, 11, 12, 13)

**User story:** As a caller, I want constructor inference and overload resolution to enforce the same kind constraints as explicit arguments, produce order-independent results, and never emit uncompilable `.d.ts` files.

1. **R3.1** WHEN a call infers a constructor type argument THEN the checker SHALL validate the inferred constructor against the fully instantiated parameter list (including kind constraints) before accepting the signature, so invalid inferred constructors fail like explicit arguments and cannot beat a valid fallback overload.
2. **R3.2** WHEN a constructor type parameter remains uninferred at final call selection (outside a valid enclosing scope) OR a bare `TypeConstructorType` appears in an ordinary value type position THEN the checker SHALL report a diagnostic and substitute `errorType` or `unknownType` so emitted `.d.ts` files never contain unbound `F<...>` or invalid `_` placeholders. Speculative overload checking SHALL remain unaffected.
3. **R3.3** WHEN nested partial inference sites (such as `F<G<T>>`) exist THEN `resolvePartialSites` SHALL iterate to a fixpoint so inferred types do not depend on type parameter declaration order, while preserving priority, recursion guards, and single-processing per site.
4. **R3.4** WHEN checking type argument nodes on an overloaded call or instantiation expression THEN the checker SHALL apply constructor-mode vs ordinary checking according to the selected signature so an HKT overload never suppresses ordinary type errors in a winning non-HKT overload.

### R4. Tsplus derivation and flag-off compatibility (Findings 6, 7, 15)

**User story:** As a project maintainer, I want implicit factory derivation to respect `this` receivers and type parameter constraints, and I want projects with `experimentalHigherKindedTypes` disabled to see zero behavior changes.

1. **R4.1** WHEN evaluating an implicit factory signature for derivation THEN the deriver SHALL check `getThisTypeOfSignature` on the instantiated signature and skip any factory that cannot accept a bare call with no receiver.
2. **R4.2** WHEN inferring arguments for a derivation provider (`inferProvider`) THEN the deriver SHALL run inference with `InferenceFlagsNoConstraintChecks` so `validRuleArguments` inspects the original inferred candidates and rejects constraint violations even when the constrained type parameter is unused in the return type structure.
3. **R4.3** WHEN `experimentalHigherKindedTypes` is disabled THEN the parser SHALL NOT register generic `@tsplus implicit` function declarations as implicit providers.
4. **R4.4** WHEN emitting declarations THEN the compiler SHALL NOT require tsplus import metadata for generic `@tsplus implicit` function declarations whose return type does not contain a constructor argument.

### R5. AST protocol compatibility and parser correctness (Findings 8, 16, 17)

**User story:** As a TypeScript API consumer and TSX author, I want the version 10 AST binary protocol and JS factory signatures to remain backward-compatible, HKT arrow functions to parse in `.tsx` files, and malformed kind constraints to report syntax errors.

1. **R5.1** WHEN decoding version 10 AST payloads encoded by the pre-HKT compiler THEN the decoder SHALL preserve `Constraint`, `Expression`, and `DefaultType` without loss, AND existing JS callers of `factory.createTypeParameterDeclaration` / `updateTypeParameterDeclaration` SHALL keep their existing positional argument meaning.
2. **R5.2** WHEN `experimentalHigherKindedTypes` is enabled in a `.tsx` file THEN generic arrow functions with kind parameters (such as `<F<_>, A>(x: F<A>) => x`) SHALL parse as arrow functions while ordinary JSX elements continue to parse as JSX.
3. **R5.3** WHEN a kind parameter contains a malformed constraint that triggers expression recovery (such as `F<_ extends +1>`) THEN the compiler SHALL report `Type_expected` instead of silently discarding the constraint.

### R6. Verification, code hygiene, and spec alignment (Findings 19, 20, 21)

**User story:** As a compiler maintainer, I want automated `.d.ts` consumer verification, shared constructor identity/variance helpers, and consistent HKT specifications.

1. **R6.1** A two-program integration test SHALL compile a producer module with imported constructors, partial applications, and an instantiated generic method, pass only its emitted `.d.ts` files to a fresh consumer program with `skipLibCheck: false`, and assert zero diagnostics.
2. **R6.2** The relater SHALL reuse `sameConstructorTarget` and `constructorVariances` from inference instead of duplicating target and variance lookup logic.
3. **R6.3** [higher-kinded-types.md](higher-kinded-types.md) and [higher-kinded-types-inference.md](higher-kinded-types-inference.md) SHALL agree that partial constructor inference is supported and that the inference spec is authoritative.

### Scope and explicit exclusions

All 21 review findings are in scope. Explicitly excluded:
- Higher-order kinds (`T<_<_>, _`), inline type lambdas, and declaration-site slot annotations.
- Structural assignability between distinct constructor symbols.
- Dedicated language server features beyond existing parse-option plumbing and `NodeBuilder` rendering.
- Large-repo performance benchmarking.

## 2. Design

The design keeps existing checker-owned caches, `TypeConstructorType`, `TypeApplicationType`, and `instantiatedBaseFor` intact. No new AST node kinds or external dependencies are introduced.

### Key decisions

1. **Include all 21 findings in one cohesive pass.** Fixing the 18 correctness bugs alongside the `.d.ts` consumer test (19), helper deduplication (20), and spec alignment (21) verifies declaration usability immediately and removes drift.
2. **Support constructor-mode defaults (Finding 5).** Resolve and validate `DefaultType` on constructor parameters with `getTypeConstructorFromTypeNode` and `checkTypeConstructorArgument` rather than banning defaults. Matches standard TypeScript ergonomics and prevents silent `errorType` fallback.
3. **Append `KindParameters` to `TypeParameterDeclaration` in [ast.json](../../../tools/scripts/tsc/ast.json) (Finding 8).** Placing `KindParameters` last preserves protocol version 10 bit positions 0–4 (`Modifiers`, `Name`, `Constraint`, `Expression`, `DefaultType`), preserves JS `createTypeParameterDeclaration` / `updateTypeParameterDeclaration` parameter positions, and keeps Go `NewTypeParameterDeclaration` aligned with upstream TypeScript for clean rebasing.
4. **Reject escaping constructors with a diagnostic + `errorType`/`unknownType` (Finding 11).** Failing loudly at final call selection and value-position checks prevents uncompilable `.d.ts` emit while leaving speculative overload selection untouched. Reuse `TS50260` (`Type_0_is_not_a_valid_type_constructor_for_kind_parameter_1`) where it fits; add `TS50262` in [diagnosticMessages.json](../../../tsc/internal/diagnostics/diagnosticMessages.json) only if uninferred constructor escape needs distinct wording (`50257`–`50261` already sit outside the `50200`–`50255` range checked in [tsplus_test.go](../../../tsc/internal/diagnostics/tsplus_test.go)).

### D1. AST protocol and parser (R4.3, R4.4, R5)

- **[ast.json](../../../tools/scripts/tsc/ast.json) (Finding 8):** Move `KindParameters` after `DefaultType` in `TypeParameterDeclaration.members`. Regenerate Go/TS AST, encoder, decoder, and factory files. Update all Go callers of `NewTypeParameterDeclaration` and `UpdateTypeParameterDeclaration` (in `ast/utilities.go`, `checker/nodebuilderimpl.go`, `checker/nodecopy.go`, `ls/codeactions_missingmemberfixer.go`, `parser/jsdoc.go`, `parser/parser.go`, `parser/reparser.go`, `printer/printer_test.go`, `transformers/declarations/transform.go`).
- **[parser.go](../../../tsc/internal/parser/parser.go) (Finding 16):** In TSX generic arrow lookahead (`isStartOfTypeParameters` / `isUnambiguouslyStartOfTypeParameters`), when `HigherKindedTypes` is enabled, skip a nested `<...>` kind parameter list after the first type parameter identifier before checking `,`, `extends`, or `=`.
- **[parser.go](../../../tsc/internal/parser/parser.go) / [checker.go](../../../tsc/internal/checker/checker.go) (Finding 17):** Either emit `Type_expected` when `parseKindParameter` takes the expression-recovery branch, or run the existing `Expression != nil` check in `checkTypeParameter` for nested `KindParameters`. Prefer reporting in `checkTypeParameter` if it matches how ordinary type parameters report recovery expressions.
- **[tsplus.go](../../../tsc/internal/parser/tsplus.go) & [tsplus_emit.go](../../../tsc/internal/compiler/tsplus_emit.go) (Finding 7):** Gate `@tsplus implicit` function registration in `tsplus.go` on `e.file.ParseOptions().HigherKindedTypes`. In `tsplus_emit.go`, skip declaration import metadata requirements for generic `@tsplus implicit` function declarations whose return type does not contain a constructor argument.

### D2. Constructor resolution, defaults, cloned kinds, merging, and inheritance (R2)

- **Constructor defaults (Finding 5):** In [checker.go](../../../tsc/internal/checker/checker.go), update `getResolvedTypeParameterDefault` to call `c.getTypeConstructorFromTypeNode(defaultDeclaration)` when `c.isConstructorTypeParameter(t)` is true, and update `checkTypeParameter` to check `DefaultType` with `checkConstructorTypeArgumentNode` + `checkTypeConstructorArgument` instead of ordinary type checking.
- **Import types as constructors (Finding 9):** Extract `getSymbolFromImportTypeNode(node *ast.Node) *ast.Symbol` from `getTypeFromImportTypeNode` in [checker.go](../../../tsc/internal/checker/checker.go) to resolve module + qualifier symbols for non-`typeof` import types without calling `resolveImportSymbolType`. Use it in `getTypeConstructorFromTypeNodeWorker` ([hkt.go](../../../tsc/internal/checker/hkt.go)) and walk non-placeholder `TypeArguments()` of `ImportTypeNode` in `checkConstructorTypeArgumentNode`.
- **Cloned kind parameters (Finding 10):** In `getKindParametersOfTypeParameter` ([hkt.go](../../../tsc/internal/checker/hkt.go)), when `tp.target != nil`, clone each target kind parameter with `c.cloneTypeParameter(kp)`, attach `tp.mapper` (combining with `kp`'s mapper if present), and cache the slice on `tp.kindParameters`—mirroring `getConstraintFromTypeParameter` in `checker.go`.
- **Declaration merging (Finding 18):** In `areTypeParametersIdentical` ([checker.go](../../../tsc/internal/checker/checker.go)), compare `getKindParametersOfTypeParameter` lengths and verify each corresponding kind parameter constraint is identical using the existing mapper.
- **Class heritage and inherited constructors (Finding 3):** In [checker.go](../../../tsc/internal/checker/checker.go), replace ordinary `checkSourceElements(baseTypeNode.TypeArguments())` in `checkClassLikeDeclaration` with constructor-aware argument checking against the base class/constructor type parameters, and replace `c.getTypeArgumentsFromNode(baseTypeNode)` in `getDefaultConstructSignatures` with `c.getTypeArgumentsFromNodeForParameters(baseTypeNode, baseSig.TypeParameters())` inside the `baseSignatures` loop.

### D3. Relation soundness, dependent constraints, and helper reuse (R1, R6.2)

- **Invariant deferred applications (Finding 1):** In [relater.go](../../../tsc/internal/checker/relater.go), when relating two `TypeApplicationType` values with the same unknown constructor target, pass a slice of `VarianceFlagsInvariant` (length `len(sourceArgs)`) to `typeArgumentsRelatedTo` instead of `nil`. Update [hktStage2.ts](../../../tsc/testdata/tests/cases/compiler/hktStage2.ts) baseline accordingly.
- **Dependent constraints (Finding 4):** In `validateTypeConstructorArgument` ([hkt.go](../../../tsc/internal/checker/hkt.go)), build `fixedMapper` from concrete `fixedArguments` only (never open kind bounds). Instantiate each target parameter's constraint with `fixedMapper`. If the instantiated constraint still references any open parameter in `params`, reject the constructor argument (reporting `TS50261` when `reportErrors` is true). Otherwise, check `fixed[i] <: constraint` for fixed slots and `instantiatedKindBound <: constraint` for open slots.
- **Nominal base comparison (Finding 14):** In [relater.go](../../../tsc/internal/checker/relater.go), when relating different object/interface targets and `c.hasConstructorArgument(target)` is true, look up `c.instantiatedBaseFor(source, target)`. If found, compare the instantiated base's type arguments (enforcing nominal constructor identity) before structural fallback; if no matching base exists, reject rather than falling back to structural comparison on constructor-parameterized targets.
- **Deduplicate helpers (Finding 20):** Reuse `sameConstructorTarget` and `constructorVariances` from [inference.go](../../../tsc/internal/checker/inference.go) inside [relater.go](../../../tsc/internal/checker/relater.go), removing the duplicated alias/class/interface target and variance lookup (~18 lines).

### D4. Inference, overloads, and escaping constructors (R3)

- **Inferred constructor constraint checks (Finding 2):** During candidate selection and final call checking ([checker.go](../../../tsc/internal/checker/checker.go) / [inference.go](../../../tsc/internal/checker/inference.go)), validate each inferred constructor argument with `isValidTypeConstructorArgument` against the instantiated parameter mapper. Reject invalid candidates during speculative overload checks and report the constraint diagnostic when no candidate succeeds.
- **Escaping uninferred constructors & bare constructors in value positions (Finding 11):** After final signature selection, if a constructor type parameter has no inferred candidate (and is not in an enclosing scope), report a diagnostic and substitute `c.errorType` or `c.unknownType` so it cannot leak into the return type. If a bare `TypeConstructorType` lands in a value type position (e.g., return type `F` where `F` is a constructor parameter), report a diagnostic and substitute `c.errorType` / `c.unknownType`.
- **Fixpoint partial-site resolution (Finding 12):** Convert `resolvePartialSites` ([inference.go](../../../tsc/internal/checker/inference.go)) from a single pass over `context.inferences` to a fixpoint loop that continues while any inference has unprocessed partial sites, draining each site once per pass while keeping priority and recursion guards intact.
- **Per-signature type argument node checking (Finding 13):** Stop using `core.Some(signatures, ...)` in `checkSignatureTypeArgumentNodes` ([hkt.go](../../../tsc/internal/checker/hkt.go)) to suppress ordinary checking globally. Check each type argument node in constructor mode only if the winning signature (or sole candidate) has a constructor parameter at that index; otherwise check with `checkSourceElement`.

### D5. Tsplus derivation fixes (R4.1, R4.2)

- **`this` receiver check (Finding 6):** In [tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go), after instantiating a candidate factory signature, check `thisType := c.getThisTypeOfSignature(instantiated)`. If `thisType != nil && !c.isTypeAssignableTo(c.voidType, thisType)` (matching ordinary bare-call checks in `checker.go:9632–9655`), skip the factory.
- **Constraint check before substitution (Finding 15):** In `inferProvider` ([tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go)), pass `InferenceFlagsNoConstraintChecks` to `newInferenceContext` so `validRuleArguments` validates the raw inferred candidates before constraint substitution can mask a violation. Keep the full instantiated-return assignability check.

### D6. Error handling, edge cases, and risks

- **`ForEachChild` traversal order (Finding 8 + Finding 5):** Moving `KindParameters` after `DefaultType` changes `ForEachChild` visitation order when a parameter has both (`F<_> = Box`). Verify position-based lookups (hover/diagnostics on both `KindParameters` and `DefaultType`) still resolve accurately.
- **Overload failure diagnostics (Findings 2 & 13):** When all overloads fail, ensure diagnostics remain clear for both ordinary-overload failures and HKT-overload failures.
- **Consumer `.d.ts` compilation (Finding 19):** Compile producer with `--declaration`, extract emitted `.d.ts` files only into a fresh consumer program with `SkipLibCheck: core.TSFalse`, and assert zero diagnostics.

## 3. Implementation tasks and verification

Follow [AGENTS.md](../../../AGENTS.md): add minimal failing tests first for each task, verify failure, implement the fix, re-run tests, and inspect diffs before running `npx hereby baseline-accept`.

- [x] **T1. AST protocol compatibility and parser fixes** (R4.3, R4.4, R5; D1)
  - Add a version 10 binary decoder compatibility test in `tsc/internal/api/encoder/`, a TSX generic arrow test (`hktTsxArrow.tsx`, positive + ordinary JSX negative), a malformed kind constraint test (`F<_ extends +1>`), and a flag-off `--tsPlusEnabled --declaration` regression test in `tsc/internal/tsplustest/hkt_test.go`.
  - Move `KindParameters` to the end of `TypeParameterDeclaration` in [ast.json](../../../tools/scripts/tsc/ast.json), regenerate AST/encoder/decoder/factory outputs, and update Go callers of `NewTypeParameterDeclaration` and `UpdateTypeParameterDeclaration`.
  - Extend flag-gated TSX arrow lookahead in [parser.go](../../../tsc/internal/parser/parser.go), report `Type_expected` for nested kind-parameter recovery expressions, gate `@tsplus implicit` function registration in [tsplus.go](../../../tsc/internal/parser/tsplus.go), and skip non-HKT function metadata in [tsplus_emit.go](../../../tsc/internal/compiler/tsplus_emit.go).
  - Verify `npx hereby validate --api` and `go -C ./tsc test ./internal/api/encoder ./internal/parser ./internal/tsplustest`.

- [x] **T2. Constructor defaults, import types, cloned kinds, merging, and inheritance** (R2; D2)
  - Add compiler tests covering constructor defaults (`type Use<F<_> = Box> = F<number>`), cross-module `ImportTypeNode` constructors (`import("./lib2").Box` and `Either<string, _>`), generic method kind constraints referencing enclosing type parameters (`Wrap<number>.make<NumBox>()` and `export const m = a.make`), merged interfaces with conflicting kind arity/constraints, and class inheritance (`class Sub extends Base<Box>` with/without defaults and partial applications).
  - Implement constructor-mode default resolution/checking in [checker.go](../../../tsc/internal/checker/checker.go), `getSymbolFromImportTypeNode` + `ImportTypeNode` support in [checker.go](../../../tsc/internal/checker/checker.go) and [hkt.go](../../../tsc/internal/checker/hkt.go), mapper-cloned kind parameters in `getKindParametersOfTypeParameter`, kind-parameter checks in `areTypeParametersIdentical`, and constructor-aware heritage + `getDefaultConstructSignatures` in [checker.go](../../../tsc/internal/checker/checker.go).
  - Verify `go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner`.

- [x] **T3. Relation soundness, dependent constraints, nominal inheritance, and helper reuse** (R1, R6.2; D3)
  - Add failing tests for covariant widening of `F<"foo">` to `F<string>` (and update [hktStage2.ts](../../../tsc/testdata/tests/cases/compiler/hktStage2.ts)), dependent constraints (`Pair<A, B extends A>` via `Apply<Pair>` and `ApplyOne<Pair<_, string>>`), and nominal identity through inheritance (`Monad<A>` to `Functor<B>`).
  - Enforce `VarianceFlagsInvariant` for unknown-constructor `TypeApplicationType` comparisons, fix `validateTypeConstructorArgument` to use fixed-only substitution and reject open-parameter-dependent constraints, compare `instantiatedBaseFor` before structural fallback in [relater.go](../../../tsc/internal/checker/relater.go), and reuse `sameConstructorTarget` and `constructorVariances`.
  - Verify `go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner` and `go -C ./tsc test ./internal/checker`.

- [x] **T4. Inference constraints, escaping constructors, fixpoint partial sites, and overload checking** (R3; D4)
  - Add compiler tests for inferred constructor kind-constraint rejection (including fallback overload selection), uninferred escaping constructors (`create()` and returning bare constructor `F`), order-independent nested partial inference (`first<F<_>, G<_>, T>` vs `second<G<_>, F<_>, T>`), and HKT overload not suppressing errors in a winning ordinary overload.
  - Validate inferred constructors with `isValidTypeConstructorArgument`, reject escaping uninferred/bare constructors at final selection with diagnostic + `errorType`/`unknownType`, convert `resolvePartialSites` to a fixpoint loop in [inference.go](../../../tsc/internal/checker/inference.go), and tie constructor-mode type-argument node checking to the selected signature.
  - Verify `go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner`.

- [x] **T5. Tsplus derivation `this`-receiver and constraint-check fixes** (R4.1, R4.2; D5)
  - Add integration tests in [hkt_test.go](../../../tsc/internal/tsplustest/hkt_test.go) for an implicit factory requiring an incompatible `this` receiver (skipped in favor of fallback) and a constrained factory with an unused type parameter (`Either<E, A>` without `E` in members, `E extends number` rejected for `Either<string, _>`).
  - Add `getThisTypeOfSignature` check and `InferenceFlagsNoConstraintChecks` in [tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go).
  - Verify `go -C ./tsc test ./internal/tsplustest`.

- [x] **T6. Consumer `.d.ts` round-trip test and spec alignment** (R6.1, R6.3; D6)
  - Add a two-program `.d.ts` consumer test to [hkt_test.go](../../../tsc/internal/tsplustest/hkt_test.go) (`SkipLibCheck: core.TSFalse`, zero diagnostics) exercising imported constructors, partial applications, and an instantiated generic method.
  - Update [higher-kinded-types.md](higher-kinded-types.md) (Decision 3, inference design, task list) and [higher-kinded-types-inference.md](higher-kinded-types-inference.md) (status) so partial constructor inference is authoritative without contradictions.
  - Run full verification and accept only intended baselines.

### Verification commands

```sh
# Focused compiler baselines
go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner

# Focused Go suites
go -C ./tsc test ./internal/tsplustest ./internal/api/encoder ./internal/parser ./internal/checker

# TypeScript API & factory contract validation
npx hereby validate --api

# Baseline acceptance, formatting, and lint
npx hereby baseline-accept
npx hereby format
npx hereby lint
```
