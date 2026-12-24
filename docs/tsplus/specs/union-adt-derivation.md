# Union ADT derivation

**Status:** Specification for supporting union algebraic data types (`type Option<A> = Some<A> | None`, `type Either<E, A> = Left<E> | Right<A>`) in `tsplus` derivation with minimal changes across the parser, checker, and tests.

## 1. Requirements

### R1. Nominal tag support on type aliases

**User story:** As a library author, I want `@tsplus derive nominal` to work on union, intersection, and non-union type aliases so nominal ADT instances do not collide structurally during implicit lookup.

1. **R1.1** WHEN a type alias declaration carries `@tsplus derive nominal` THEN the parser SHALL accept the annotation and declaration emit SHALL preserve it in `.d.ts` output.
2. **R1.2** WHEN a type alias declaration carries an invalid `@tsplus derive` annotation (such as `@tsplus derive structural`) THEN the parser SHALL report `TS50023`.
3. **R1.3** WHEN `tsPlusImplicitTags` inspects a type whose alias symbol carries `@tsplus derive nominal` THEN it SHALL NOT split a union or intersection into member types and SHALL emit `Alias.Arg` tags when `t.alias.typeArguments` is non-empty or `Alias` when empty.

### R2. Aliased outer type rule dispatch

**User story:** As a library author, I want `Derive<Alias<...>>()` and aliased typeclasses to dispatch `@tsplus derive` rules registered on the alias symbol.

1. **R2.1** WHEN `d.derive` checks a type that is not an `ObjectFlagsReference` with a non-nil `t.symbol` AND `t.alias` has a non-nil symbol THEN `d.derive` SHALL pass `t.alias.symbol` and `t.alias.typeArguments` to `d.rules`.
2. **R2.2** WHEN a type is both an `ObjectFlagsReference` with a non-nil `t.symbol` AND an instantiated type alias (such as `type MyEq<A> = Eq<A>`) THEN `d.derive` SHALL prefer `t.symbol` and `c.getTypeArguments(t)` over `t.alias`.

### R3. Return-type inference fallback for derive rules

**User story:** As a library author, I want `@tsplus derive` rules written with natural type parameters (such as `deriveOptionEq<A>(...args: [Eq<A>]): Eq<Option<A>>` or `deriveEitherEq<E, A>(...args: [Eq<E>, Eq<A>]): Eq<Either<E, A>>`) to work without HKT or structural workarounds.

1. **R3.1** WHEN positional rule instantiation in `d.derive` has an arity or constraint mismatch OR produces a valid rest-tuple signature whose return type is not assignable to the requested type THEN `d.derive` SHALL fall back to `d.inferProvider(t, signature)` regardless of `ExperimentalHigherKindedTypes`.
2. **R3.2** WHEN positional rule instantiation produces a valid rest-tuple signature whose return type is not assignable to the requested type AND `d.inferProvider(t, signature)` returns `nil` THEN the checker SHALL still report `TS50221`.

### R4. Supertype matching for concrete and local implicits

**User story:** As a library author, I want concrete and local `@tsplus implicit` values (such as `Monad<Option>` or `Ord<number>`) to satisfy supertype requests (`Functor<Option>` or `Eq<number>`) without redundant bridge aliases.

1. **R4.1** WHEN `eligible` evaluates a concrete or local `@tsplus implicit` value against a requested type `t` THEN it SHALL check `c.instantiatedBaseFor(typ, t)` before `matchesTags(typ) && c.isTypeAssignableTo(typ, t)` for both HKT and non-HKT hierarchies.
2. **R4.2** WHEN `instantiatedBaseFor(source, target)` is called with a `target` that lacks `ObjectFlagsClassOrInterface|ObjectFlagsReference` THEN it SHALL return `nil` without panicking, and it SHALL compare `head == c.getTargetType(target)` so non-generic interfaces match.

### Scope and explicit exclusions

In scope: the four requirements above across [tsplus.go](../../../tsc/internal/parser/tsplus.go), [inference.go](../../../tsc/internal/checker/inference.go), [tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go), and their tests.

Explicitly excluded:
- Narrowed union branches such as `Some<number>` after `if (opt._tag === "Some")` do not carry the `Option` alias. Constructors keep `Option<A>` by returning `Option<A>`.
- Untagged unions that collapse to a single member during TypeScript union reduction (such as `type Nullable<A> = A | null` with `A = null`) lose `t.alias` and cannot be recovered by HKT inference.
- New compiler flags, AST nodes, diagnostic codes, or derivation abstractions.

## 2. Design

The smallest complete diff reuses existing helpers in place: `tsPlusAliasSymbol`, `inferProvider`, `instantiatedBaseFor`, `getTargetType`, and `prepareTsPlusDeclarations`. No new flags, AST nodes, or data structures are added.

### Key decisions

1. **Delete the parser early return for type aliases.** Removing `if node.Kind == ast.KindTypeAliasDeclaration { return }` in [tsplus.go](../../../tsc/internal/parser/tsplus.go#L346-L352) aligns type aliases with classes and interfaces, enables `TS50023` for malformed tags, and gets `.d.ts` preservation for free via [tsplus_emit.go](../../../tsc/internal/compiler/tsplus_emit.go#L110-L120).
2. **Keep `ObjectFlagsReference` first in `d.derive`.** Preferring `t.symbol` when `t` is a non-tuple `ObjectFlagsReference` preserves existing rule dispatch when a type alias wraps a generic interface (`type MyEq<A> = Eq<A>`).
3. **Run `inferProvider` fallback unconditionally, keeping `TS50221`.** Falling back on all `@tsplus derive` rules regardless of `ExperimentalHigherKindedTypes` fixes natural `Option`/`Either` rule signatures for both HKT and plain derivation while leaving the existing `"wrong-result"` diagnostic (`TS50221`) intact.
4. **Apply `instantiatedBaseFor` in `eligible` for both HKT and non-HKT hierarchies, with an entry guard.** Guarding `instantiatedBaseFor` against non-object/non-generic targets makes it safe for every target type `t` that `eligible` sees without duplicating a separate supertype walker.

### D1. Parser support on type aliases (R1.1, R1.2)

- **[tsc/internal/parser/tsplus.go](../../../tsc/internal/parser/tsplus.go#L346-L352):** Delete the three-line `if node.Kind == ast.KindTypeAliasDeclaration { return }` guard in `case "derive"`.
- **[tsc/internal/parser/tsplus_test.go](../../../tsc/internal/parser/tsplus_test.go#L133):** Change the expected diagnostic for `{"derive structural", "type T = {};", ...}` from `0` to `50023`, and add a valid `@tsplus derive nominal` type alias case.

### D2. Nominal alias preservation in `tsPlusImplicitTags` (R1.3)

- **[tsc/internal/checker/tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go#L206):** Extract the existing declaration-loop check into a small local helper `isNominal(symbol *ast.Symbol) bool`.
- Before the `t.flags&TypeFlagsUnionOrIntersection != 0` split, check `alias := tsPlusAliasSymbol(t)`. If `alias != nil && isNominal(alias)`:
  - If `len(t.alias.typeArguments) > 0`, build `name := alias.Name()` (with `prefix + "."` when `prefix != ""`) and recurse over `t.alias.typeArguments`.
  - Otherwise, call `add(alias.Name())`.
  - Return without splitting the union or intersection.
- Otherwise, keep the existing union/intersection split and `t.symbol` handling.

### D3. Aliased rule dispatch and inference fallback (R2, R3)

- **[tsc/internal/checker/tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go#L452):** Change `d.rules` from `(t *Type, args []*Type)` to `(targetSymbol *ast.Symbol, args []*Type)` and read `c.tsPlus.registry.tags[targetSymbol]`.
- **[tsc/internal/checker/tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go#L525):** Resolve `(targetSymbol, args)` before rule lookup: use `(t.symbol, c.getTypeArguments(t))` when `t` is a non-tuple `ObjectFlagsReference` with `t.symbol != nil`; otherwise use `(t.alias.symbol, t.alias.typeArguments)` when `t.alias != nil && t.alias.symbol != nil`.
- **[tsc/internal/checker/tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go#L558-L590):** Keep the HKT `hasConstructorArgument(t)` path first. Otherwise try positional instantiation when `len(parameters) == len(transformed) && d.validRuleArguments(parameters, transformed)`. If positional instantiation did not run, call `d.inferProvider(t, signature)`. If positional instantiation produced a valid rest-tuple signature whose return type is not assignable to `t`, call `d.inferProvider(t, signature)` before failing with `TS50221`. If the fallback returns a valid rest-tuple signature, use it.

### D4. Safe supertype implicit matching (R4)

- **[tsc/internal/checker/inference.go](../../../tsc/internal/checker/inference.go#L891-L914):** In `instantiatedBaseFor`, return `nil` at entry when `target.objectFlags&(ObjectFlagsClassOrInterface|ObjectFlagsReference) == 0`, and compare `head == c.getTargetType(target)` instead of `head == target.Target()` (which panics in [types.go](../../../tsc/internal/checker/types.go#L975-L988) for non-object/non-reference targets and misses non-generic interfaces).
- **[tsc/internal/checker/tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go#L283):** Inside `eligible`, before `matchesTags(typ) && c.isTypeAssignableTo(typ, t)`, add `if base := c.instantiatedBaseFor(typ, t); base != nil { typ = base }`.

### Error handling and risks

- **Compatibility (`TS50023`):** Code with invalid `@tsplus derive` annotations on type aliases previously got no diagnostic; it now reports `TS50023` to match classes and interfaces.
- **Unassignable rules (`TS50221`):** Preserved when both positional instantiation and `d.inferProvider` fail. Adds one extra `inferProvider` pass only on rules whose positional result fails assignability.
- **Existing subtype implicit tests:** Running `tsc/internal/tsplustest` after T4 will catch any existing test that assumes a concrete subtype implicit does not match a supertype request.
- **Non-generic outer aliases:** When `len(t.alias.typeArguments) == 0`, existing `@tsplus derive Target<...>` rules require at least one action in `<...>`, so `len(rule.actions) != len(args)` skips them and falls through to structural derivation.

## 3. Implementation tasks and verification

Follow [AGENTS.md](../../../AGENTS.md): add minimal failing tests first where behavior changes, verify failure, apply the minimal diff, and re-run tests.

- [x] **T1. Allow `@tsplus derive nominal` on type aliases**
  - Update [tsc/internal/parser/tsplus_test.go](../../../tsc/internal/parser/tsplus_test.go#L133) (`derive structural` on `type T = {};` expects `50023`) and add a valid `@tsplus derive nominal` type alias case.
  - Delete the `ast.KindTypeAliasDeclaration` early return in [tsc/internal/parser/tsplus.go](../../../tsc/internal/parser/tsplus.go#L346-L352).
  - Verify `go -C ./tsc test ./internal/parser`.
  - _Requirements: R1.1, R1.2_

- [x] **T2. Guard `instantiatedBaseFor` and match supertype implicits**
  - Guard `instantiatedBaseFor` in [tsc/internal/checker/inference.go](../../../tsc/internal/checker/inference.go#L891-L914) and switch `target.Target()` to `c.getTargetType(target)`.
  - Add the `instantiatedBaseFor` check inside `eligible` in [tsc/internal/checker/tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go#L283).
  - Add tests in [tsc/internal/tsplustest/hkt_test.go](../../../tsc/internal/tsplustest/hkt_test.go) for concrete `Monad<Option>` satisfying `Functor<Option>`, local `M: Monad<F>` satisfying `Functor<F>`, and non-HKT `Ord<number>` satisfying `Eq<number>`.
  - _Requirements: R4.1, R4.2_

- [x] **T3. Preserve nominal aliases, dispatch aliased rules, and fall back to `inferProvider`**
  - Update `tsPlusImplicitTags`, `d.rules`, and `d.derive` in [tsc/internal/checker/tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go) per D2 and D3.
  - Add tests in [tsc/internal/tsplustest/derivation_rules_test.go](../../../tsc/internal/tsplustest/derivation_rules_test.go) covering:
    - Two structurally identical nominal union aliases (`Option<number>` vs `Maybe<number>`) not cross-matching implicits, while non-nominal union aliases still derive structurally.
    - Non-union nominal type aliases (generic and non-generic, such as `type UserId = string`).
    - Direct outer alias derivation (`Derive<Option<number>>()` and `type MyEq<A> = ...`).
    - Natural rules (`deriveOptionEq<A>` and `deriveEitherEq<E, A>`) with `ExperimentalHigherKindedTypes` both false and true, plus confirmation that `bad<A>(...args: []): string` still reports `50221`.
    - Declaration emit round-trip (`.d.ts`) for a union ADT marked `@tsplus derive nominal`.
  - _Requirements: R1.1, R1.3, R2.1, R2.2, R3.1, R3.2_

- [x] **T4. Verify full suites and lint**
  - Run the verification commands below and confirm zero regressions.
  - _Requirements: R1, R2, R3, R4_

### Verification commands

```sh
go -C ./tsc test ./internal/parser ./internal/tsplustest
npx hereby test
npx hereby lint
```
