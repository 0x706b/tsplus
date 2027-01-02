# Spec: Higher-Kinded Types Review Fixes (Items 11–14)

**Status:** Specification for resolving Should-fix items 11 through 13 and Nice-to-have item 14 in [higher-kinded-types-review.md](../higher-kinded-types-review.md).

## 1. Goal and Acceptance Criteria

This specification resolves the remaining four review findings (items 11 through 14) in the experimental higher-kinded types (HKT) implementation on branch `feat/higher-kinded-types`. Items 1 through 10 were already completed in commit `3d49bbb1df`. All changes stay inside `tsc/internal/binder`, `tsc/internal/checker`, `tsc/internal/ls/hkt_test.go`, and compiler baseline tests with no AST, parser, or CLI flag changes.

Acceptance criteria:

1. Hovering or emitting declarations for functions containing constructor type parameter defaults (such as `<F extends Kind<_> = Box>` or `<F extends Kind<_> = Either<string, _>>`) produces zero diagnostics before and after declaration emit and hover.
2. Removing the unreachable `ast.KindTypeParameter` parent branch in `binder.go`, the unreachable `typeKindTypeConstructor` branch in `nodebuilderimpl.go`, and the stale comment in `types.go` leaves all HKT compiler and language server tests passing with no behavioral change.
3. Merging an interface declaration without a `Kind` constraint (`interface Foo<F> { a: F }`) and one with a `Kind` constraint (`interface Foo<F extends Kind<_>> { b: F<number> }`) reports `TS2428` for the mismatched type parameters without reporting a bogus zero-arity error (`requires 0 type argument(s)`).
4. Replaying fixed slots in `resolvePartialSites` when direct evidence selects a partial constructor layout infers contravariant fixed slots contravariantly (producing a subtype/intersection rather than a supertype/union).

### Scope and Explicit Exclusions

In scope:
- Items 11, 12, 13, and 14 of [higher-kinded-types-review.md](../higher-kinded-types-review.md).
- Language-server hover and declaration-emit diagnostic tests in `tsc/internal/ls/hkt_test.go`.
- Compiler golden tests in `tsc/testdata/tests/cases/compiler/` and accepted baselines in `tsc/testdata/baselines/reference/`.

Explicitly excluded:
- Items 1 through 10 of [higher-kinded-types-review.md](../higher-kinded-types-review.md) (already implemented).
- Adding `ImportTypeNode` handling to `visitConstructorTypeArgument` in `nodecopy.go` (non-`TypeReferenceNode` defaults already mark an error and fall back cleanly to `typeToTypeNode`).
- Unrelated cleanup or refactoring outside these four items.

---

## 2. Phase 1: Requirements (EARS Format)

### R11. Constructor Type Parameter Defaults in `nodecopy.go` (Item 11)

**User Story:** As an editor user and library author, I want hovering over or emitting `.d.ts` files for generic functions with constructor defaults (like `F extends Kind<_> = Box`) to work without injecting false `TS2314` diagnostics.

1. **R11.1** WHEN `NodeBuilderImpl.walkNodeForExpandability` visits an `ast.TypeParameterDeclaration` AND `isKindConstraintNode(tp.Constraint)` is true THEN it SHALL walk `tp.Constraint` with `walkNodeForExpandability`, walk `tp.Expression` if non-nil, walk `tp.DefaultType` with `walkConstructorArgForExpandability`, and return without calling `node.ForEachChild`.
2. **R11.2** WHEN `getExistingNodeTreeVisitor` visits an `ast.TypeParameterDeclaration` AND `isKindConstraintNode(constraint)` is true AND `DefaultType != nil` THEN it SHALL visit `DefaultType` with `visitConstructorTypeArgument` instead of `visitor.VisitNode`.
3. **R11.3** WHEN `ProvideDiagnostics` runs before and after declaration emit and `ProvideHover` on exported functions containing bare (`= Box`) and partial (`= Either<string, _>`) constructor defaults THEN the language server SHALL report zero diagnostics.

### R12. Dead Code Removal from Deleted `F<_>` AST Syntax (Item 12)

**User Story:** As a compiler maintainer, I want unreachable branches and stale comments left over from the deleted `F<_>` syntax removed so the codebase stays clean and easy to rebase onto upstream.

1. **R12.1** WHEN `Binder.bindTypeParameter` binds a `TypeParameterDeclaration` THEN it SHALL NOT contain the unreachable `node.Parent.Kind == ast.KindTypeParameter` branch.
2. **R12.2** WHEN `NodeBuilderImpl.typeToTypeNodeHelper` serializes a `typeKindTypeApplication` THEN it SHALL NOT contain the unreachable `at.target.flags&TypeFlagsHigherKinded != 0 && at.target.kind == typeKindTypeConstructor` branch.
3. **R12.3** The comment on `TypeApplicationType.target` in `tsc/internal/checker/types.go` SHALL accurately state `// constructor TypeParameter` without mentioning unresolved `TypeConstructorType`.

### R13. Consistent Kind Constraint Declaration Lookup (Item 13)

**User Story:** As a TypeScript user, I want merged declarations with mismatched `Kind` constraints to produce clear merge errors without confusing secondary zero-arity errors.

1. **R13.1** WHEN `isConstructorTypeParameter`, `getKindParameterArity`, or `getKindParametersOfTypeParameter` resolves a `Kind<...>` constraint from `t.symbol` THEN all three helpers SHALL call a single shared helper `getKindConstraintOfSymbol(symbol *ast.Symbol) *ast.Node`.
2. **R13.2** WHEN `getKindConstraintOfSymbol` inspects `symbol.Declarations()` THEN it SHALL scan all declarations in order and return the first non-nil result from `getKindConstraintNode(d)` (or `nil` if none matches), matching `getConstraintDeclaration`.
3. **R13.3** WHEN an interface has two merged declarations where the first declares `F` without a `Kind` constraint and the second declares `F extends Kind<_>` THEN `isConstructorTypeParameter(F)` SHALL be true, `getKindParameterArity(F)` SHALL be `1`, and checking `F<number>` SHALL NOT report a zero-arity error (`requires 0 type argument(s)`).

### R14. Slot Variance in `resolvePartialSites` Fixed-Slot Inference (Item 14)

**User Story:** As a library author, I want partial constructor inference to respect contravariant fixed slots (such as the input parameter `R` of `Reader<R, _>`) when replaying deferred sites against a chosen layout.

1. **R14.1** WHEN `resolvePartialSites` replays a deferred `partialInferenceSite` AND `layout != site.ctor` THEN it SHALL compute `variances := c.constructorVariances(t)` once before iterating `t.fixedArguments`.
2. **R14.2** WHEN `resolvePartialSites` infers a non-nil `fixed` slot at index `i` AND `layout != site.ctor` THEN it SHALL call `c.inferFromTypeArguments(n, site.args[i:i+1], t.fixedArguments[i:i+1], variances[min(i, len(variances)):])` instead of `c.inferFromTypes(n, site.args[i], fixed)`.
3. **R14.3** WHEN `resolvePartialSites` runs with `layout == site.ctor` THEN it SHALL NOT call `c.constructorVariances(t)`.
4. **R14.4** WHEN a generic call infers a fixed contravariant parameter `R` of a partial constructor layout selected by direct evidence (for example `Reader<R, _>` matched against `Reader<A, number>` and `Reader<B, number>`) THEN the inferred type for `R` SHALL be contravariant (`A & B` rather than `A | B`).

---

## 3. Phase 2: Design

### Overview and Architecture

All four fixes are localized to existing helpers and reuse patterns already established in the checker:

- **AST reuse and expandability probing (`nodecopy.go`):** Extend the existing `isKindConstraintNode` handling in `walkNodeForExpandability` and `getExistingNodeTreeVisitor` to cover `TypeParameterDeclaration.DefaultType`.
- **Binder and node builder cleanup (`binder.go`, `nodebuilderimpl.go`, `types.go`):** Remove dead code whose preconditions can no longer hold after removing child `KindParameters` from `TypeParameterDeclaration` and ensuring every `getTypeApplicationType` caller passes a constructor `TypeParameter`.
- **HKT declaration lookup (`hkt.go`):** Centralize symbol-to-`Kind`-node lookup in `getKindConstraintOfSymbol`, mirroring `Checker.getConstraintDeclaration` in `checker.go`.
- **Partial constructor inference (`inference.go`):** Reuse `c.constructorVariances(t)` and `c.inferFromTypeArguments` with `variances[min(i, len(variances)):]` in `resolvePartialSites`, mirroring `inferFromTypeConstructors`.

### Component Details

#### 1. `tsc/internal/checker/nodecopy.go` (Item 11)

In `walkNodeForExpandability(node *ast.Node)`:

```go
if ast.IsTypeParameterDeclaration(node) {
	tp := node.AsTypeParameterDeclaration()
	if b.ch.isKindConstraintNode(tp.Constraint) {
		b.walkNodeForExpandability(tp.Constraint)
		if b.ctx.canIncreaseExpansionDepth {
			return
		}
		if tp.Expression != nil {
			b.walkNodeForExpandability(tp.Expression)
			if b.ctx.canIncreaseExpansionDepth {
				return
			}
		}
		if tp.DefaultType != nil {
			b.walkConstructorArgForExpandability(tp.DefaultType)
		}
		return
	}
}
```

In `getExistingNodeTreeVisitor`:

```go
if ast.IsTypeParameterDeclaration(node) {
	_, newName, _ := trackExistingEntityName(node.Name(), nil)
	tp := node.AsTypeParameterDeclaration()
	constraint := tp.Constraint
	isKindConstraint := b.ch.isKindConstraintNode(constraint)
	if isKindConstraint {
		// Only slot bounds are type names to resolve, not Kind or _.
		...
	} else {
		constraint = visitor.VisitNode(constraint)
	}
	defaultType := tp.DefaultType
	if isKindConstraint && defaultType != nil {
		defaultType = visitConstructorTypeArgument(defaultType)
	} else {
		defaultType = visitor.VisitNode(defaultType)
	}
	return factory.UpdateTypeParameterDeclaration(
		tp,
		visitor.VisitModifiers(node.Modifiers()),
		newName,
		constraint,
		visitor.VisitNode(tp.Expression),
		defaultType,
	)
}
```

#### 2. `tsc/internal/binder/binder.go`, `tsc/internal/checker/nodebuilderimpl.go`, `tsc/internal/checker/types.go` (Item 12)

- Delete lines 1282–1285 in `binder.go` (`if node.Parent.Kind == ast.KindTypeParameter { ... }`).
- Delete lines 3624–3626 in `nodebuilderimpl.go` (`if at.target.flags&TypeFlagsHigherKinded != 0 && at.target.kind == typeKindTypeConstructor { ... }`).
- Update line 1554 in `types.go` from `target *Type // constructor TypeParameter (or unresolved TypeConstructorType)` to `target *Type // constructor TypeParameter`.

#### 3. `tsc/internal/checker/hkt.go` (Item 13)

Add:

```go
func (c *Checker) getKindConstraintOfSymbol(symbol *ast.Symbol) *ast.Node {
	if symbol != nil {
		for _, d := range symbol.Declarations() {
			if kind := c.getKindConstraintNode(d); kind != nil {
				return kind
			}
		}
	}
	return nil
}
```

Update `isConstructorTypeParameter`, `getKindParameterArity`, and `getKindParametersOfTypeParameter` to replace their `t.symbol != nil` blocks with `c.getKindConstraintOfSymbol(t.symbol)`.

#### 4. `tsc/internal/checker/inference.go` (Item 14)

In `resolvePartialSites`:

```go
var variances []VarianceFlags
if layout != site.ctor {
	variances = c.constructorVariances(t)
}
var open []*Type
for i, fixed := range t.fixedArguments {
	if fixed == nil {
		open = append(open, site.args[i])
	} else if layout != site.ctor {
		c.inferFromTypeArguments(n, site.args[i:i+1], t.fixedArguments[i:i+1], variances[min(i, len(variances)):])
	}
}
```

### Decision Documentation

#### Decision: Declaration scanning order in `getKindConstraintOfSymbol`

- **Context:** When merged declarations disagree on whether a type parameter `F` has a `Kind<...>` constraint (`interface Foo<F>` + `interface Foo<F extends Kind<_>>`), `isConstructorTypeParameter` currently scans all declarations while `getKindParameterArity` and `getKindParametersOfTypeParameter` inspect only the first declaration.
- **Options Considered:**
  1. Scan all declarations in `symbol.Declarations()` and return the first non-nil `getKindConstraintNode(d)` — Pros: matches `Checker.getConstraintDeclaration` (`checker.go:30710`), preserves `isConstructorTypeParameter`'s existing behavior, and avoids bogus zero-arity errors on `F<number>` while still reporting `TS2428`. Cons: treats `F` as a constructor parameter even when declaration 1 lacked `Kind`.
  2. Restrict all three helpers to `ast.GetDeclarationOfKind(symbol, ast.KindTypeParameter)` — Pros: gives declaration 1 precedence. Cons: diverges from `getConstraintDeclaration` and turns `F<number>` in declaration 2 into a `TS2315: Type 'F' is not generic` error.
- **Decision:** Option 1 (scan all declarations).
- **Rationale:** Consistent with TypeScript's own `getConstraintDeclaration` convention and eliminates spurious zero-arity diagnostics while keeping the `TS2428` merge diagnostic intact.

### Error Handling and Edge Cases

- `nodecopy.go`: If a constructor default is not a `TypeReferenceNode` (for example, an `ImportTypeNode` or invalid syntax), `visitConstructorTypeArgument` calls `bound.markError(nil)` so `reuseNode` falls back cleanly to `typeToTypeNode`.
- `hkt.go`: When `symbol` is `nil` or has no `Kind` constraint on any declaration, `getKindConstraintOfSymbol` returns `nil`, so `isConstructorTypeParameter` returns `false`, `getKindParameterArity` returns `0`, and `getKindParametersOfTypeParameter` returns `nil`.
- `inference.go`: `variances[min(i, len(variances)):]` safely handles `nil` or shorter variance slices (falling back to default covariant behavior inside `inferFromTypeArguments` without out-of-bounds panics).

### Testing Strategy

- **LSP integration test (`tsc/internal/ls/hkt_test.go`):** Extend `TestHigherKindedTypesDiagnosticsAfterDeclarationAndHover` with functions having bare (`= Box`) and partial (`= Either<string, _>`) constructor defaults and assert zero diagnostics before and after declaration emit and hover.
- **Compiler golden tests (`tsc/testdata/tests/cases/compiler/`):**
  - `hktMergedKindDeclaration.ts`: merged interface where declaration 1 has `<F>` and declaration 2 has `<F extends Kind<_>>`, verifying `TS2428` is reported and no `requires 0 type argument(s)` error appears.
  - `hktPartialInferenceVariance.ts`: generic function where direct evidence selects a partial constructor layout `Reader<R, _>` with a contravariant fixed slot `R`, verifying `R` is inferred contravariantly (`A & B`) when replayed across multiple deferred sites.
- **Regression suite:** Run all HKT compiler tests (`TestLocal/hkt`), LS tests (`TestHigherKindedTypes`), and full `npx hereby test` + `npx hereby lint`.

---

## 4. Phase 3: Task Plan

Follow the repository test-first workflow from [AGENTS.md](../../../AGENTS.md): add minimal failing tests first, implement each fix, run tests, accept baselines, and inspect `git diff`.

- [x] 1. Constructor Defaults in `nodecopy.go` (Item 11)
  - [x] 1.1 Extend `TestHigherKindedTypesDiagnosticsAfterDeclarationAndHover` with exported functions containing bare (`<F extends Kind<_> = Box>`) and partial (`<F extends Kind<_> = Either<string, _>>`) constructor defaults, and run the test to observe the current `TS2314` diagnostic failure.
    - Files: `tsc/internal/ls/hkt_test.go`
    - _Requirements: R11.3_
  - [x] 1.2 Handle `TypeParameterDeclaration` with `isKindConstraintNode(tp.Constraint)` in `walkNodeForExpandability` and `getExistingNodeTreeVisitor` so `DefaultType` is walked with `walkConstructorArgForExpandability` and visited with `visitConstructorTypeArgument`.
    - Files: `tsc/internal/checker/nodecopy.go`
    - _Requirements: R11.1, R11.2, R11.3_

- [x] 2. Dead Code Removal from Deleted `F<_>` AST Syntax (Item 12)
  - [x] 2.1 Delete the `node.Parent.Kind == ast.KindTypeParameter` branch in `bindTypeParameter`, delete the `typeKindTypeConstructor` branch in `typeToTypeNodeHelper`, and update the comment on `TypeApplicationType.target`.
    - Files: `tsc/internal/binder/binder.go`, `tsc/internal/checker/nodebuilderimpl.go`, `tsc/internal/checker/types.go`
    - _Requirements: R12.1, R12.2, R12.3_

- [x] 3. Consistent Kind Constraint Declaration Lookup (Item 13)
  - [x] 3.1 Add compiler test `hktMergedKindDeclaration.ts` with `interface Foo<F> { a: F }` merged with `interface Foo<F extends Kind<_>> { b: F<number> }` and verify it currently produces a bogus zero-arity error.
    - Files: `tsc/testdata/tests/cases/compiler/hktMergedKindDeclaration.ts` (new)
    - _Requirements: R13.3_
  - [x] 3.2 Add `getKindConstraintOfSymbol(symbol *ast.Symbol) *ast.Node` in `hkt.go` and use it in `isConstructorTypeParameter`, `getKindParameterArity`, and `getKindParametersOfTypeParameter`.
    - Files: `tsc/internal/checker/hkt.go`
    - _Requirements: R13.1, R13.2, R13.3_

- [x] 4. Slot Variance in `resolvePartialSites` Fixed-Slot Inference (Item 14)
  - [x] 4.1 Add compiler test `hktPartialInferenceVariance.ts` exercising partial-site replay where direct evidence chooses `Reader<R, _>` (contravariant `R`) across multiple deferred arguments so the inferred type distinguishes `A & B` from `A | B`.
    - Files: `tsc/testdata/tests/cases/compiler/hktPartialInferenceVariance.ts` (new)
    - _Requirements: R14.4_
  - [x] 4.2 Compute `variances := c.constructorVariances(t)` when `layout != site.ctor` in `resolvePartialSites` and infer fixed slots via `c.inferFromTypeArguments(n, site.args[i:i+1], t.fixedArguments[i:i+1], variances[min(i, len(variances)):])`.
    - Files: `tsc/internal/checker/inference.go`
    - _Requirements: R14.1, R14.2, R14.3, R14.4_

- [x] 5. Full Verification and Baseline Audit
  - [x] 5.1 Run targeted LS and compiler tests, accept baselines, inspect `git diff` on all generated baselines, and run formatting and linting.
    - Commands:
      ```sh
      go -C ./tsc test -run=TestHigherKindedTypes ./internal/ls
      go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
      npx hereby baseline-accept
      npx hereby test
      npx hereby lint
      ```
    - _Requirements: R11–R14_
