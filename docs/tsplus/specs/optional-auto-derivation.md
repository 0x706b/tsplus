# Optional `@@ auto` derivation

## Goal and example

When a caller omits an optional `@@ auto` parameter, the compiler tries to derive its value. If no evidence exists, the compiler leaves the argument out. The same rule applies to optional fields when the compiler builds an inline object for an `@@ auto` parameter.

```ts
function example<F>(
  /** @@ auto */ a: {
    F: Functor<F>
    A: Applicative<F>
    M?: Monad<F>
  }
) {}
```

If the compiler can derive all three instances, it emits:

```js
example({ F: functor, A: applicative, M: monad })
```

If it cannot derive `Monad<F>` because evidence is missing, it emits:

```js
example({ F: functor, A: applicative })
```

In the second case, `a.M` reads as `undefined` and `"M" in a` is false. The compiler does not emit `M: undefined` or `M: null`.

## Requirements

### R1. Optional parameters

As a caller, I want the compiler to supply an available instance and let the function handle its absence.

- R1.1. WHEN a caller omits an optional `@@ auto` parameter AND derivation succeeds THEN the compiler SHALL pass the derived value at the declared position.
- R1.2. WHEN evidence is missing for an omitted optional `@@ auto` parameter AND no later argument needs its slot THEN the compiler SHALL omit the argument.
- R1.3. WHEN a later auto argument or trace follows a missing optional auto argument THEN the compiler SHALL fill the gap with `void 0` and preserve the later argument's position.
- R1.4. WHEN a caller supplies an argument, including explicit `undefined`, THEN the compiler SHALL leave it unchanged and apply ordinary type checking.

### R2. Inline objects

As a library author, I want to group required and optional instances in one parameter so that callers do not need to assemble the object.

- R2.1. WHEN a caller omits an inline `@@ auto` object AND its instantiated type has no call, construct, or index signatures THEN the compiler SHALL try individual fields before whole-object evidence. IF any such signature exists THEN the compiler SHALL use ordinary whole-object derivation instead.
- R2.2. WHEN field-first derivation supplies at least one field AND all required fields succeed THEN the compiler SHALL create a fresh object with all required fields and every successfully derived optional field, even if a matching whole object exists.
- R2.3. WHEN an optional field lacks evidence during object construction THEN the compiler SHALL omit the property, not assign `undefined` or `null` to it.
- R2.4. WHEN a required field lacks evidence AND a matching whole object exists THEN the compiler SHALL pass that object unchanged.
- R2.5. WHEN a required field lacks evidence AND no matching whole object exists THEN the compiler SHALL treat the whole parameter as missing evidence under R1.2, R1.3, or R3.1.
- R2.6. WHEN an eligible object has at least one optional field, no required fields, and no derived fields THEN the compiler SHALL use matching whole-object evidence unchanged. IF none exists THEN the compiler SHALL omit an optional parameter under R1.2–R1.3 or pass `{}` for a required parameter.

### R3. Diagnostics and compatibility

As a library author, I want the compiler to distinguish absent instances from broken derivations so that optional parameters do not hide errors.

- R3.1. WHEN an omitted required `@@ auto` parameter lacks evidence THEN the compiler SHALL report a derivation error.
- R3.2. WHEN a search fails only because an instance or one of its dependencies is missing THEN the compiler SHALL allow optional omission or whole-object fallback without a diagnostic or generated imports from the discarded search.
- R3.3. WHEN a search encounters an invalid rule, an unsupported cycle, or any checker error staged directly during derivation THEN the compiler SHALL report the error and SHALL NOT treat the failure as missing evidence for omission or fallback.
- R3.4. WHEN the compiler derives an optional parameter or an optional inline field THEN it SHALL apply type arguments from both the enclosing type and the method and disregard only the `undefined` introduced by `?`, regardless of `exactOptionalPropertyTypes`.
- R3.5. WHEN the target is a named type or interface, or the caller uses `Derive<T>()` directly, THEN the compiler SHALL retain the existing field lookup order and structural derivation rules.

## Design

### Behavior summary (R1–R3)

The following table applies when the caller omits an `@@ auto` argument. For inline objects without call, construct, or index signatures, the compiler tries individual fields first. If a required field lacks evidence, the compiler looks for evidence for the whole object before it applies the fallback in the table.

| Parameter | Result when evidence is missing |
| --- | --- |
| `a: A` | Report a derivation error. |
| `a?: A` | Omit the argument. |
| `a: { A: A, B?: B }` | Omit `B` if unavailable. Report an error if `A` is unavailable. |
| `a?: { A: A, B?: B }` | Omit `B` if unavailable. Omit the entire argument if `A` is unavailable. |

An explicit argument always takes precedence. The compiler does not fill missing fields in an object that the caller supplies.

If no later argument needs the slot, the compiler leaves a missing optional argument out of the call. This preserves `arguments.length`. If a later auto argument or trace needs its original position, the compiler fills the gap with `void 0`.

If no field of `{ M?: Monad<F> }` succeeds, the compiler first looks for an existing object to forward. Without one, it passes `{}` for a required parameter and omits an optional parameter. This rule does not apply to the empty type `{}`.

Only missing evidence, including a missing dependency, permits omission. Invalid rules, unsupported cycles, and directly staged checker errors remain errors.

The new field precedence and optional-field behavior apply only to inline object types on `@@ auto` parameters. Named types and interfaces keep their existing derivation behavior. Direct `Derive<T>()` calls do not change.

### Current behavior

In `tsc/internal/checker/tsplus_derivation.go`, `deriveTsPlusAuto` derives each omitted auto argument after signature selection. It reports a diagnostic if the search fails. `tsPlusDeriver.derive` looks for whole-object evidence before it attempts structural derivation. Its structural object path uses each field's full type and shares one failure across the search.

`tsc/internal/tsplus/plans.go` defines `DerivationObject`, which represents an object and its derived fields. In `tsc/internal/transformers/tsplustransforms/evidence.go`, `FluentTransformer.autoArguments` already fills gaps before later auto arguments with `void 0`.

In `tsc/internal/checker/tsplus_trace.go`, `traceTsPlusCall` skips trace insertion if the supplied and derived arguments stop short of the trace position. In `tsc/internal/transformers/tsplustransforms/macros.go`, `traceArguments` appends the trace without filling gaps.

### Derivation algorithm (R1–R3)

Keep the new behavior in the auto-argument path. Reuse the existing derivation engine and `DerivationObject` representation.

Use the mapper on each instantiated symbol. In `checker.go`, `instantiateSignatureEx` can clone method type parameters and stores only the current mapping on the signature. `instantiateSymbol` combines the mappings across instantiations, so the symbol's mapper resolves both enclosing and method type parameters from the original declaration.

1. Read `?` from the parameter declaration. For an annotated optional parameter, resolve its declared type node with `getTypeFromTypeNode` and instantiate the result with `c.valueSymbolLinks.Get(parameter).mapper`, where `parameter` comes from the selected signature. Do not strip `undefined` from `getTypeAtPosition`. That type can already combine optionality with an explicit union or a type argument that includes `undefined`. Keep ordinary type resolution when no type node exists. Only use field-first construction for an inline object annotation whose instantiated type has no call, construct, or index signatures. Use the same signature checks as `tsPlusDeriver.derive`.
2. For other shapes, including the empty object type, use ordinary whole-value derivation. If evidence is missing, apply the parameter's fallback from the table.
3. Derive each eligible field independently. For an optional property with a declared type node, resolve the node with `getTypeFromTypeNode` and instantiate the result with `c.valueSymbolLinks.Get(property).mapper`. Use the property symbol from the instantiated object type, not the original declaration or the parameter's mapper. Do not remove `undefined` from `getTypeOfSymbol`. For members without a property type node, retain the instantiated member type. Keep successful fields and omit optional fields that lack evidence.
4. If at least one field succeeds and no required field is missing, use the resulting `DerivationObject`. If the object has only optional fields and none succeeds, look up whole-object evidence without repeating structural construction. Forward a match unchanged. If none exists, omit an optional argument or emit `{}` for a required argument.
5. If a required field lacks evidence, discard the partial object and look for evidence for the whole object. Use a matching object as is. Do not merge fields into it. If none exists, omit the optional parameter or report a derivation error for the required parameter.
6. Treat directly staged checker errors, invalid rules, and unsupported cycles as fatal to the search. In particular, `evidence()` can stage an error before calling `d.fail(t, nil, false)`. Preserve that error rather than interpreting the later failure as missing evidence. Do not suppress those errors or let an unsuccessful optional search leave a diagnostic for missing evidence, an invalid emission plan, or unused imports.

### Argument positions (R1.2–R1.3)

Record successful auto arguments at their original positions. If only skipped optional auto parameters separate the last supplied or derived argument from a trace, let `traceTsPlusCall` schedule the trace. Stage `plan.SuppliedArguments = len(args)` with the trace even when `plan.Auto` is empty. The checker counts expanded tuple elements. The emitter sees one syntax node for an entire spread, so it cannot use `len(args)` to recover that count.

Pass the same receiver `offset` to `traceArguments` and `autoArguments`. Use zero for ordinary calls and pipeable stages. Forward the offset from `extensionCallOffset`, including one when getters, indexers, binary operators, or `Do` steps exclude the receiver. Let `autoArguments` fill gaps before successful auto arguments. For trace padding, start with the greater of `plan.SuppliedArguments` and the last emitted auto position plus one, then subtract `offset`. Append `void 0` until that count reaches `trace.Position - offset`. Append the trace once. Preserve the existing restrictions on unrelated gaps and unsupported spreads.

## Implementation tasks

- [x] 1. Add regression tests before changing the compiler. Use `tsc/internal/tsplustest/derivation_test.go` for object construction and search failures. Use `tsc/internal/tsplustest/lazy_auto_test.go` for call positions and explicit arguments. Run the test plan below and record which cases fail under the current behavior.
  - Requirements: R1.1–R1.4, R2.1–R2.6, R3.1–R3.5.
- [x] 2. In `tsc/internal/checker/tsplus_derivation.go`, distinguish missing evidence from invalid rules, unsupported cycles, and directly staged checker errors. Cover both errors from `evidence()`: local evidence in a scope with direct `eval` and parameter-property evidence in a constructor parameter initializer. Make sure that a discarded search leaves no diagnostic or import for missing evidence and cannot hide an error from another field. Run the diagnostic tests.
  - Requirements: R3.1–R3.3.
- [x] 3. Update `deriveTsPlusAuto` to instantiate declared optional parameter types with the selected parameter symbol's combined mapper and skip unavailable values. Test trailing omission, explicit arguments, and gaps before later auto arguments.
  - Requirements: R1.1–R1.4, R3.1–R3.4.
- [x] 4. Guard field-first derivation in `tsplus_derivation.go` against call, construct, and index signatures. Instantiate each optional property's declared type with its own instantiated symbol's combined mapper. Reuse `DerivationObject` and preserve whole-object identity on fallback, including when no optional field succeeds. Run the object tests with both settings of `exactOptionalPropertyTypes` and compare named and direct derivations with their previous results.
  - Requirements: R2.1–R2.6, R3.1–R3.5.
- [x] 5. Stage `plan.SuppliedArguments = len(args)` in `traceTsPlusCall` in `tsplus_trace.go`. Add `offset` to `traceArguments` in `tsc/internal/transformers/tsplustransforms/macros.go` and update `fluent.go`, `pipeable_macro.go`, and `extensions.go` to pass it. Make sure that `Do` steps retain the supplied count and auto positions. Test tuple spreads, receiver offsets, unrelated gaps, and unsupported spreads.
  - Requirements: R1.2–R1.3.
- [x] 6. Document omission, precedence, and errors in `docs/tsplus/reference.md`. Run the full test plan and compare the documented examples with the emitted JavaScript.
  - Requirements: R1.1–R1.4, R2.1–R2.6, R3.1–R3.5.

## Test plan

Run the tsplus integration tests:

```sh
go -C ./tsc test ./internal/tsplustest
```

Cover these cases:

- Test optional parameters with and without evidence. Assert that a missing trailing argument does not increase `arguments.length`.
- Define `interface Box<F> { example<G>(/** @@ auto */ a?: { F: Functor<F>; G?: Monad<G> }): void }`. Call `box.example<OptionHKT>()` on a `Box<ListHKT>` with only `Functor<ListHKT>` and `Monad<OptionHKT>` evidence. Assert that the emitted object contains both instances in the correct fields. Remove the monad and assert that the object still contains `F` but not `G`. Run both cases with `exactOptionalPropertyTypes` on and off.
- Test the generic example with all instances, without `Monad<F>`, and without a required instance. Run with `exactOptionalPropertyTypes` on and off. Assert that a missing optional field is absent.
- Test an optional inline object with a missing required field. Make sure that the compiler omits the entire argument when no whole object matches.
- Provide both a matching whole object without `M` and separate instances for all fields. Make sure that the compiler includes `M`. Then remove a required standalone instance and make sure that the compiler uses the whole object unchanged.
- Pass an explicit object without `M` and an explicit `undefined` in separate calls. Make sure that the compiler leaves each argument unchanged.
- For `{ M?: Monad<F> }`, test both required and optional parameters without standalone evidence. With an outer object, assert identity and preservation of `M`. Without one, assert `{}` for the required parameter and zero arguments for the optional parameter. Add standalone evidence and assert that a fresh object wins.
- Test inline call, construct, and index signatures with and without matching evidence. Invoke the callable, construct an instance, and read an indexed value. Without evidence, expect an error for a required parameter and omission for an optional one, never a fabricated object.
- With strict null checks and each setting of `exactOptionalPropertyTypes`, compare the search targets for `a?: A`, `a?: A | undefined`, and `a?: T` with `T = A | undefined`. Expect `A` only in the first case. Repeat for optional properties. Make sure that `a: A | undefined` alone does not permit omission.
- Omit an optional auto argument before a later auto argument and before a trace. For `f(...pair)` with a two-element tuple, no successful auto arguments, and one skipped slot, expect `f(...pair, void 0, trace)`. Repeat with an earlier successful auto argument to detect double padding.
- Test getters, indexers, binary operators, and `Do` steps with one skipped slot before a trace. Assert exactly one padding value and the trace at its declared position after receiver insertion.
- Trigger both local evidence errors from `evidence()` with an optional target. Assert that each reports its original diagnostic without omission or fallback.
- Test a missing dependency, an unsupported cycle, and an invalid rule. Only the missing dependency permits omission. Include a missing optional field followed by a field with an invalid rule. Make sure that the compiler reports the invalid rule.
- Use an imported instance in a partial object that the compiler discards. Make sure that the emitted JavaScript contains no import solely for that instance.
- Make sure that named types, interfaces, and direct `Derive<T>()` calls retain their existing behavior.

## Compatibility

When individual fields succeed, the compiler creates a fresh object even if a matching whole object exists. This can change object identity and which instances the function receives. The design requires no new annotation syntax, compiler options, or dependencies.
