# Inline `@@ auto` object members as local evidence

Status: Draft. Implementation is not part of this spec-writing task.

Source design: [Inline auto object derivations](../designs/inline-auto-object-derivations.md).

## Goal and scope

Allow a function body to use the direct properties of an inline `@@ auto` object parameter as evidence for derivation. Evidence is a value that the compiler selects to satisfy a requested type.

For example, the existing `foldMap` edit in `fncts/packages/base/src/typeclass/Foldable.ts` groups `Foldable<F>` and `Monoid<M>` in one parameter:

```ts
export function foldMap<F extends Kind<Out<_>>, A, M>(
  fa: F<A>,
  f: (a: A) => M,
  /** @@ auto */ _: {
    F: Foldable<F>,
    M: Monoid<M>,
  }
): M {
  return fa.foldLeft(_.M.nat, (b, a) => _.M.combine(f(a))(b));
}
```

The omitted auto argument for `foldLeft` must resolve to the parameter's `F` property. The emitted expression must refer to that parameter even if a nested binding shadows `_`.

Scope includes the derivation plan, local evidence lookup, explanation output, JavaScript emit, compiler tests, and validation against the existing `Foldable.ts` edit. It does not include changes to other `fncts/packages/` files or a refactor of `Foldable.ts`.

The following remain outside scope:

- Member lookup through named aliases, interfaces, or intersections used as parameter annotations.
- Recursive member lookup, such as `_.nested.F`.
- Late-bound `unique symbol` property keys.
- Changes to destructured parameters or their existing evidence behavior.
- New annotations, compiler options, dependencies, or derivation kinds.

## Requirements

### R1. Member evidence

As a library author, I want to group dependencies in one auto parameter so that derivations in the function body can reuse them.

- R1.1. WHEN derivation requests a type in a function body AND an eligible inline `@@ auto` object parameter has a matching direct property THEN the compiler SHALL make that property available to both `Derive<T>()` and omitted `@@ auto` call arguments.
- R1.2. WHEN the compiler determines member eligibility THEN it SHALL require an identifier parameter name, an `@@ auto` annotation, an inline object type literal after parentheses are removed, and the existing structural-object eligibility rules.
- R1.3. WHEN a member is considered THEN the compiler SHALL apply the existing implicit-tag and assignability rules to its read type, including the existing constructor-argument matching through `instantiatedBaseFor`.
- R1.4. WHEN a parameter annotation uses a named alias, interface, or intersection, or a requested value exists only in a nested property, THEN the compiler SHALL NOT expose that value through the new member lookup.
- R1.5. WHEN a property has a late-bound name THEN the compiler SHALL skip it as a member-evidence candidate.
- R1.6. WHEN `getPropertiesOfType` returns a property with a non-late-bound name THEN the compiler SHALL support that key as a member-evidence candidate, subject to the other eligibility rules. Supported keys include identifiers, strings (including `""`), numbers, and statically resolved computed keys.

### R2. Selection order

As a caller, I want local choices to remain predictable so that grouping dependencies does not replace an explicit local choice in the same scope.

- R2.1. WHEN the compiler searches local evidence THEN it SHALL search enclosing block scopes from innermost to outermost.
- R2.2. WHEN the compiler searches one scope THEN it SHALL try all eligible direct parameters and `@@ implicit local` variables before it tries any auto-object members in that scope.
- R2.3. WHEN multiple direct bindings match in one scope THEN the compiler SHALL retain their existing declaration-position order.
- R2.4. WHEN no direct binding matches in a scope THEN the compiler SHALL inspect eligible auto-object parameters in declaration-position order and their properties in `getPropertiesOfType` order, selecting the first match.
- R2.5. WHEN an inner scope has matching member evidence AND an outer scope has a matching direct binding THEN the compiler SHALL select the inner member evidence.

### R3. Availability and optional values

As a library author, I want evidence lookup to respect values that can be absent so that a derivation does not introduce an unsafe property read.

- R3.1. WHEN an auto-object parameter has `?` and no initializer THEN the compiler SHALL NOT expose its members through the new lookup, regardless of the `strictNullChecks` setting.
- R3.2. WHEN an otherwise eligible parameter has a default initializer THEN the compiler SHALL NOT exclude it merely because the caller can omit it.
- R3.3. WHEN a candidate property is optional THEN the compiler SHALL use its full read type and SHALL NOT remove `undefined` for member lookup.
- R3.4. WHEN strict null checks are enabled AND the read type is `Evidence | undefined` THEN the property SHALL NOT satisfy a request for `Evidence`, but SHALL be eligible for a request for `Evidence | undefined` if the other matching rules pass.
- R3.5. WHEN strict null checks are disabled THEN the compiler SHALL use ordinary TypeScript assignability for optional properties.
- R3.6. WHEN a parameter is being initialized or is unavailable under the existing declaration-before-use checks THEN its members SHALL NOT become available through this feature.

### R4. Emit, diagnostics, and compatibility

As a library author, I want generated reads to preserve the selected binding and property so that compiled code uses the evidence the checker selected.

- R4.1. WHEN the compiler emits selected member evidence THEN it SHALL resolve the parameter through the existing hygienic local-evidence machinery and apply a property read to that expression.
- R4.2. WHEN a selected property's resolved name is a valid identifier THEN emit SHALL use dot access. WHEN that name is not a valid identifier, including an empty string or a numeric name, THEN emit SHALL use bracket string access. These rules SHALL also apply to statically resolved computed keys through `memberAccess`.
- R4.3. WHEN selected member evidence supplies a field in a derived object THEN the plan SHALL preserve both the source member name and the destination field name.
- R4.4. WHEN a parameter is referenced only through member evidence THEN the compiler SHALL mark the parameter as referenced for unused-parameter diagnostics.
- R4.5. WHEN selected member evidence comes from a constructor parameter property in the constructor body THEN emit SHALL resolve the existing parameter-property accessor before reading the member.
- R4.6. WHEN member evidence is selected in a constructor parameter initializer or a scope where direct `eval` prevents hygienic renaming THEN the compiler SHALL report the corresponding existing local-evidence diagnostic.
- R4.7. WHEN `Derive<T>("explain")` selects member evidence THEN the explanation SHALL identify the source binding and member, for example `using local _.F`.
- R4.8. WHEN existing code uses direct evidence or auto-argument object construction THEN the compiler SHALL retain existing behavior except for the additional member candidates and selection rules in R1–R3.
- R4.9. WHEN the rebuilt compiler compiles the existing `Foldable.ts` edit THEN `pnpm build` and the `@fncts/base` tests SHALL pass without further package refactors.

## Design

All compiler paths below are relative to the `tsplus` root.

### Plan representation

Add `HasMember bool` and `Member string` to `Derivation` in `tsc/internal/tsplus/plans.go`. Keep `Kind: DerivationLocal` and `Expression: decl.Name()` for member evidence. Set `HasMember: true` for every member plan, including one whose `Member` is `""`. Direct evidence keeps `HasMember: false`. `Expression.Parent` must continue to identify the source parameter declaration.

Do not reuse `Property`. `deriveProperty` writes the destination object's field name into that field. A separate source-member field preserves plans such as `Derive<{ out: Evidence }>()` that select `_.F` for `out`. The existing scalar copy in `Clone()` also copies `HasMember` and `Member`.

This spec replaces the source design's empty-string sentinel with `HasMember`. Presence must not depend on `Member != ""`, because the empty string is a supported property name.

### Lookup algorithm

Extend `tsPlusDeriver.evidence` in `tsc/internal/checker/tsplus_derivation.go`:

1. Keep the existing collection and declaration-position sort of symbols for each enclosing scope.
2. Run the existing direct-binding pass first. Preserve its eligibility checks, matching rules, and failure behavior.
3. If no direct binding matches, run a member pass over the same symbols. Require a named parameter with the auto annotation. Preserve initialization and declaration-before-use checks. Skip an optional parameter without an initializer.
4. Unwrap parenthesized annotation nodes. Require `ast.IsTypeLiteralNode(annotation)` and `c.tsPlusStructuralObject(paramType)`.
5. Iterate `c.getPropertiesOfType(paramType)`. Skip late-bound names. Read each candidate's type with `c.getTypeOfSymbol(property)`, apply `c.instantiatedBaseFor(propType, t)` when available, and apply the same tag and assignability tests as direct evidence.
6. For the first match, apply the existing direct-`eval` and constructor parameter-property guards. Return a local plan with the source parameter name, `HasMember: true`, and the selected property's resolved name in `Member`.
7. If no member matches, continue to the next outer scope. Preserve the existing global evidence and rule lookup after local search ends.

Extract the shared direct-`eval` and parameter-property checks into a small local helper inside `evidence`. A guard failure remains a derivation error, not permission to try another candidate or optional fallback.

Member lookup reads an existing object. It must not copy the optional-field behavior of `deriveAuto`, which constructs an object and can derive an optional field's declared value type without its implicit `undefined`.

### Emit and explanations

In the `DerivationLocal` branch of `FluentTransformer.derivation` in `tsc/internal/transformers/tsplustransforms/evidence.go`, resolve the local expression as today. If the declaration is a constructor parameter property, call its accessor first. If `d.HasMember` is true, return `tx.memberAccess(expr, d.Member)`, even when `d.Member` is empty.

Reuse `memberAccess` for dot access and bracket string access. Do not construct a property expression in the checker or replace `Expression` with one.

Update `describeTsPlusDerivation` to use `HasMember` to identify member plans and append `.` and the member name, as specified by the source design. This is diagnostic text, not executable access syntax. Keep direct-local explanation output unchanged.

`PrepareTsPlusEmit` in `tsc/internal/checker/tsplus.go` and `markTsPlusEvidenceReferences` in `tsplus_derivation.go` need no planned changes. Both continue to see a local derivation whose expression identifies the source parameter. Tests must demonstrate that aliasing and reference tracking still work.

### Compatibility and errors

No public syntax changes. Direct bindings keep their existing priority within each scope. An inner member can take priority over an outer binding or global evidence, as required by lexical scope.

Named annotations do not gain member lookup. Defaulted parameters remain eligible when the existing checks allow them. Optional property reads follow the active null-checking configuration. Existing hygiene and constructor-initializer diagnostics remain errors.

## Implementation tasks

All tasks remain unchecked until implementation and their required validation are complete.

- [x] 1. Add minimal regression tests in `tsc/internal/tsplustest/derivation_test.go` before compiler edits. Demonstrate that direct derivation and omitted auto arguments cannot currently use member evidence.
  - Completion: The new positive cases fail for missing member evidence, and existing direct-evidence cases retain their results.
  - Requirements: R1.1–R1.3, R4.8.
- [x] 2. Add `HasMember bool` and `Member string` in `tsc/internal/tsplus/plans.go` and implement the two-pass lookup in `tsc/internal/checker/tsplus_derivation.go`. Reuse the local safety guards and preserve fatal errors.
  - Completion: Lookup tests cover matching, ordering, exclusions, optional reads, defaults, and unavailable parameters.
  - Requirements: R1.1–R1.6, R2.1–R2.5, R3.1–R3.6, R4.6.
- [x] 3. Update local-evidence emit and explanations. Retain the existing source-parameter expression for aliasing and reference tracking.
  - Completion: Emit and runtime tests cover bracket access, object-field source/destination separation, shadowing, parameter properties, unused parameters, and explanations.
  - Requirements: R4.1–R4.8.
- [x] 4. Complete the regression matrix below and run the compiler test suite. Rebuild the compiler binary used by `fncts`, then run the root build and affected package tests in the stated order. Record any blocked validation rather than marking this task complete.
  - Completion: All required commands pass and the existing `Foldable.ts` edit compiles without further package changes.
  - Requirements: R1–R4.

## Test plan

Use the existing test helpers in `tsc/internal/tsplustest/derivation_test.go`. For positive cases, assert emitted source or runtime results as appropriate. For negative cases, isolate the candidate so another provider or structural derivation cannot make the test pass accidentally.

| Area | Cases and expected results | Requirements |
| --- | --- | --- |
| Basic use | Derive from `{ F: Foldable<F>, M: Monoid<M> }` through both `Derive<T>()` and an omitted auto argument. Exercise constructor-argument matching and execute the generated code. | R1.1–R1.3 |
| Inline eligibility | Accept parenthesized inline annotations. Reject member unpacking through aliases, interfaces, intersections, nested objects, and parameters without `@@ auto`. Retain existing destructuring behavior. | R1.2, R1.4 |
| Ordering | A direct parameter or implicit-local variable in the same scope beats a member, even when declared later than the auto parameter. An inner member beats an outer direct binding. Multiple matching parameters and properties follow the specified order. | R2.1–R2.5 |
| Optional parameters and defaults | With `strictNullChecks: true` and again with `strictNullChecks: false`, `_?: { F: Evidence }` supplies no members. The non-strict case must fail if the explicit optional-parameter guard is removed. A safely defaulted inline parameter supplies matching members. Derivation during initialization does not gain premature access. | R3.1–R3.2, R3.6 |
| Optional properties | With strict null checks, `{ F?: Evidence }` does not supply `Evidence` but can supply `Evidence | undefined`. Repeat with `exactOptionalPropertyTypes` on and off. Without strict null checks, use ordinary assignability. | R3.3–R3.5 |
| Keys | An identifier emits dot access. `"my-ev"` emits bracket string access. `{ "": Evidence }` selects the member and emits `implicit__[""]`, not the wrapper object. `{ 0: Evidence }` emits `implicit__["0"]`. A statically resolved computed string or number key selects the member and uses access appropriate to its resolved name. Execute these reads and assert that they return the member value. Late-bound `unique symbol` and well-known symbol keys do not supply member evidence. | R1.5–R1.6, R4.1–R4.2 |
| Source and destination | `Derive<{ out: Evidence }>()` can emit a destination `out` whose value reads source member `F`. Neither name overwrites the other. | R4.3 |
| Hygiene | A nested `const _` does not capture the selected outer parameter. `noUnusedParameters` accepts a parameter used only through member evidence. Direct `eval` reports the existing diagnostic. | R4.1, R4.4, R4.6 |
| Parameter properties | In the constructor body, resolve the generated accessor and then `.ev`. In a constructor parameter initializer, report the existing parameter-property evidence diagnostic. | R4.5–R4.6 |
| Explanation and compatibility | Explain a selection as `using local _.F`. Retain direct-local explanations, direct-evidence behavior, and existing auto-object construction tests. | R4.7–R4.8 |
| Repository integration | Compile the existing `foldMap` edit and pass the affected base package tests with the rebuilt compiler. | R4.9 |

Run from the `tsplus` root:

```sh
go -C ./tsc test ./internal/tsplustest/...
npx hereby typescript:build
```

Then run from the `fncts` root, in this order:

```sh
pnpm build
pnpm build-pack && CI=1 pnpm --filter @fncts/base test run
```

The binary rebuild is required. The root build uses `tsplus/built/npm/typescript-linux-x64/lib/tsc`, so a successful build against a stale binary does not validate Go source changes.

## Risks and assumptions

The property-key decisions are settled in this spec: `HasMember` distinguishes direct evidence from all member reads, and all non-late-bound property names are supported. Tests must cover the empty-string key, numeric keys, and statically resolved computed keys. The late-bound-name exclusion also skips well-known symbol keys.

The parameter rules assume runtime values conform to their declared types. They do not add runtime checks for `null` or other invalid values supplied through `any`.

`tsplus` is a submodule. Keep compiler changes in that checkout and preserve the existing `fncts` package edit. This draft does not implement the feature.
