The design below allows direct string and identifier properties of inline `@@ auto` object parameters in `tsplus` to satisfy derivations in the function body, including `foldMap` in [Foldable.ts](file:///home/peter/dev/typescript-plus/fncts/packages/base/src/typeclass/Foldable.ts).

## 1. Goal and acceptance criteria

In `tsplus`, a function can group multiple derived dependencies into one inline `@@ auto` object parameter, such as `/** @@ auto */ _: { F: Foldable<F>, M: Monoid<M> }` in [Foldable.ts](file:///home/peter/dev/typescript-plus/fncts/packages/base/src/typeclass/Foldable.ts#L49-L58). Today, derivations inside the function body cannot use the properties of that parameter as local evidence, so `fa.foldLeft(...)` fails to derive `Foldable<F>`.

The implementation meets the goal when all of these conditions hold:

1. Inside a function with a required inline `@@ auto` object parameter, `Derive<T>()` and omitted `@@ auto` call arguments can derive `T` from a matching top-level property on that parameter.
2. Within the same block scope, direct parameters and `@@ implicit local` variables take precedence over members of `@@ auto` object parameters, while an inner scope still takes precedence over an outer scope.
3. Optional `@@ auto` parameters without a default value do not expose their members, and optional properties on a required `@@ auto` object parameter supply evidence only when their read type is assignable to the requested type.
4. Emitted JavaScript reads the selected property from the hygienically aliased parameter (for example, `implicit__.F` or `implicit__["my-key"]`), marks the parameter as referenced for unused-parameter diagnostics, and handles constructor parameter properties and direct `eval` scopes in the same way as direct local evidence.
5. The existing local edit in [Foldable.ts](file:///home/peter/dev/typescript-plus/fncts/packages/base/src/typeclass/Foldable.ts#L49-L58) compiles with `pnpm build`, and the `@fncts/base` test suite passes.

## 2. Agreed scope and explicit exclusions

This change updates local evidence lookup, plan representation, and JavaScript emit in `tsplus`, plus compiler tests and validation against [Foldable.ts](file:///home/peter/dev/typescript-plus/fncts/packages/base/src/typeclass/Foldable.ts).

The following items are out of scope for this change:

- Non-inline parameter types such as named interfaces, type aliases, or intersections do not expose their members as local evidence.
- Nested object properties (deeper than one level, such as `_.nested.F`) do not supply local evidence.
- Late-bound `unique symbol` property keys on `@@ auto` object parameters are skipped.
- Destructured `@@ auto` parameters (binding patterns such as `/** @@ auto */ { F, M }: { ... }`) are not changed.
- No other files in `packages/` are refactored beyond validating the existing local edit in [Foldable.ts](file:///home/peter/dev/typescript-plus/fncts/packages/base/src/typeclass/Foldable.ts).

## 3. Current behavior and relevant code references

Local evidence lookup runs in `tsPlusDeriver.evidence` in [tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L361-L420). That method walks enclosing block scopes from innermost to outermost, sorts symbols in each scope by declaration position, and matches only direct parameter declarations and `@@ implicit local` variables against the requested type `t`. When a local binding matches, it returns a `tsplus.Derivation` with `Kind: tsplus.DerivationLocal` and `Expression: decl.Name()`.

When the compiler synthesizes an omitted `@@ auto` argument at a call site, `tsPlusDeriver.deriveAuto` in [tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L174-L219) already distinguishes inline object type literals by unwrapping parenthesized type nodes and checking `ast.IsTypeLiteralNode(annotation)` alongside `c.tsPlusStructuralObject(target)`.

Downstream, three places consume `tsplus.DerivationLocal`:

- `PrepareTsPlusEmit` in [tsplus.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus.go#L386-L443) collects `d.Expression.Parent` into `localEvidence` so the parameter and all of its references receive a hygienic alias.
- `markTsPlusEvidenceReferences` in [tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L893-L942) marks the symbol of `d.Expression.Parent` as referenced so unused-parameter checks pass.
- `FluentTransformer.derivation` in [evidence.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/transformers/tsplustransforms/evidence.go#L86-L95) emits the aliased identifier (or calls it for constructor parameter properties), and `describeTsPlusDerivation` in [tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L943-L967) formats the explanation string for `Derive<T>("explain")`.

## 4. Selected approach, key decisions, and reasons

Extend `tsplus.Derivation` with a dedicated `Member string` field and add a second pass inside each scope loop of `tsPlusDeriver.evidence`. This approach reuses the existing `DerivationLocal` hygiene, unused-reference tracking, and `FluentTransformer.memberAccess` emit helper without adding a new derivation kind.

The design records five key decisions:

1. Use a new `Member string` field on `tsplus.Derivation` instead of reusing `Derivation.Property`. `deriveProperty` in [tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L593-L608) writes the target object property name into `child.Property`, so reusing `Property` for the source member name would overwrite the source member whenever a derived object literal contains a value from `_.F`.
2. Gate member inspection on inline object type literals only. Unwrap parenthesized type nodes on `decl.Type()`, require `ast.IsTypeLiteralNode(annotation)`, and require `c.tsPlusStructuralObject(paramType)`. This matches `deriveAuto` and prevents unpacking nominal typeclass interfaces such as `Foldable<F>`.
3. Search each scope in two passes. The first pass matches direct parameters and `@@ implicit local` variables in declaration order. If none match, the second pass inspects qualifying `@@ auto` inline object parameters in declaration order and inspects their top-level properties in `c.getPropertiesOfType(paramType)` order.
4. Skip uninitialized optional parameters (`ast.HasQuestionToken(decl) && decl.Initializer() == nil`), because reading a property from an omitted parameter throws at runtime. For properties on a required `@@ auto` object parameter, read their full type with `c.getTypeOfSymbol(property)` (applying `c.instantiatedBaseFor(propType, t)` when present) so optional properties match only when their type (such as `T | undefined` under `strictNullChecks`) is assignable to `t`.
5. Skip late-bound property names (`isLateBoundName(property.Name())`) so `unique symbol` keys are excluded, and emit property reads with `tx.memberAccess(expr, d.Member)` in [fluent.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/transformers/tsplustransforms/fluent.go#L116-L121), which already picks dot access for valid identifiers and bracket string access for other string keys.

## 5. Affected files, interfaces, and compatibility changes

This change is backwards-compatible for existing code. Existing direct local bindings keep priority within the same scope, and no external annotation syntax changes.

The change touches four files in `tsplus`:

- [plans.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/tsplus/plans.go#L82-L106): add `Member string` to `tsplus.Derivation` (`Clone()` already copies scalar fields by value).
- [tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L361-L420): extract the direct-`eval` and constructor parameter-property checks into a small local helper inside `evidence`, add the second-pass member lookup for qualifying `@@ auto` inline object parameters, and update `describeTsPlusDerivation` ([tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L943-L967)) to append `.` + `d.Member` when `d.Member != ""`.
- [evidence.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/transformers/tsplustransforms/evidence.go#L86-L95): in `case tsplus.DerivationLocal`, if `d.Member != ""`, wrap the resolved local expression with `tx.memberAccess(expr, d.Member)`.
- [derivation_test.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/tsplustest/derivation_test.go): add unit and emit tests for `@@ auto` object member evidence.

`PrepareTsPlusEmit` in [tsplus.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus.go#L386-L443) and `markTsPlusEvidenceReferences` in [tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L893-L942) inspect `d.Kind == tsplus.DerivationLocal && d.Expression != nil`, so they work without modification.

## 6. Implementation steps in order and a test plan

Follow these steps in order:

1. Add `Member string` to `tsplus.Derivation` in [plans.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/tsplus/plans.go#L82-L96).
2. Update `tsPlusDeriver.evidence` in [tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L361-L420) to check qualifying `@@ auto` inline object parameter members in a second pass per scope, reusing the direct-`eval` and parameter-property guards.
3. Update `describeTsPlusDerivation` in [tsplus_derivation.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/checker/tsplus_derivation.go#L943-L967) to include `d.Member` for `DerivationLocal`.
4. Update `FluentTransformer.derivation` in [evidence.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/transformers/tsplustransforms/evidence.go#L86-L95) to apply `tx.memberAccess(expr, d.Member)` when `d.Member != ""`.
5. Add tests in [derivation_test.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/tsplustest/derivation_test.go) for all acceptance criteria and edge cases listed below.
6. Run the compiler test suite, rebuild the `tsplus` binary, and run the `fncts` build and `@fncts/base` tests.

Test cases to add in [derivation_test.go](file:///home/peter/dev/typescript-plus/fncts/tsplus/tsc/internal/tsplustest/derivation_test.go):

- Basic derivation and omitted `@@ auto` call inside a function with `/** @@ auto */ _: { F: Foldable<F>, M: Monoid<M> }`, including HKT constructor-parameter matching and runtime execution.
- Precedence: direct parameter or `@@ implicit local` in the same scope beats an `@@ auto` object member, while an inner scope `@@ auto` object member beats an outer scope direct binding.
- Exclusions: named alias or interface `@@ auto` parameter does not unpack, nested object property does not unpack, optional `@@ auto` parameter without default does not unpack, and `unique symbol` property keys are skipped.
- Optional properties: `{ F?: Evidence }` fails to derive `Evidence` under `strictNullChecks`, and succeeds when deriving `Evidence | undefined`.
- Non-identifier string property keys (for example `{ "my-ev": Evidence }`) emit bracket string access.
- Derived object literal containing a value from `_.F` (for example `Derive<{ out: Evidence }>()`) preserves both the target key `out` and the source member `F`.
- Constructor parameter property (`constructor(/** @@ auto */ public _: { ev: Evidence })`) emits `implicit___().ev` in the body and reports the existing diagnostic in a constructor parameter initializer.
- Shadowing and hygiene: an inner `const _ = ...` does not shadow the derived `_.F`, direct `eval` reports the existing hygiene diagnostic, `noUnusedParameters` marks `_` as used, and `Derive<T>("explain")` reports `using local _.F`.

Commands to run during implementation:

- Go tests in `tsplus/tsc`: `go test ./internal/tsplustest/...`
- Rebuild the compiler binary in `tsplus`: `npx hereby typescript:build`
- Build and test `fncts` in the repository root: `pnpm build` followed by `pnpm build-pack && CI=1 pnpm --filter @fncts/base test run`

## 7. Risks, assumptions, dependencies, and unresolved questions

Two risks need attention during implementation:

- `tsplus` is a git submodule in this repository, so `pnpm build` uses the compiled binary under `tsplus/built/npm/typescript-linux-x64/lib/tsc`. If you skip `npx hereby typescript:build` after editing Go files, `pnpm build` runs the old compiler binary.
- When `strictNullChecks` is disabled, `c.getTypeOfSymbol(property)` for an optional property `{ F?: T }` is assignable to `T`, which matches standard TypeScript assignability under that compiler configuration.

There are no unresolved questions blocking implementation.
