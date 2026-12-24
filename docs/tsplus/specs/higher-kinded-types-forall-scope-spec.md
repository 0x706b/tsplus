# Spec: Preserve `Forall` scope in higher-kinded types

## 1. Goal and scope

`Forall` marks a constructor slot whose type the caller chooses. A signature binds that type when it declares a parameter such as `<E>`. A reference to `E` outside its binding is free. The compiler must preserve the caller's choice and prevent free parameters from escaping into source code or generated declarations.

This specification covers all five findings in the HKT review and the subsequent design revisions. The [design and worked examples](../higher-kinded-types-forall-scope-design.md) remain the reference for the language decisions. This specification adds acceptance criteria, implementation steps, and tests.

The rules apply with `experimentalHigherKindedTypes` enabled. They cover classes, interfaces, direct object literal aliases, and inline objects in unions and intersections. They do not introduce syntax, runtime behavior, compiler options, dependencies, universally quantified data fields, or hidden types. Do not replace a free parameter with `unknown` or change unrelated inference rules.

### Examples used in the requirements

```ts
interface Duo<E, A> { err: E; val: A }
interface Box<E extends string, A> { error: E; value: A }
interface Dep<A, B extends A, C> { key: B; value: C }
interface Functor<F extends Kind<_>> {
    map<X, Y>(x: F<X>, f: (x: X) => Y): F<Y>
}
type My<T> = Functor<Dep<T, Forall, _>>
type Cell<F extends Kind<_>> = { value: F<number>; label: string }
type Whole = Cell<Duo<Forall, _>>
type Value<T extends { value: unknown }> = T["value"]
type TaggedOps<F extends Kind<_>> = { run(x: F<number>): void } & { tag: string }
type MaybeCell<F extends Kind<_>> = { value: F<number>; label: string } | null
interface Hybrid<F extends Kind<_>> {
    run: { <A>(x: F<A>): A; value: F<number> }
    maker: { new (x: F<number>): object; value: F<number> }
}
declare const cell: Whole
declare const input: Duo<string, number>
declare const hybrid: Hybrid<Duo<Forall, _>>
```

## 2. Phase 1: Requirements

### R1. Substitute bounds without changing other instantiations

As a library author, I want a generic alias to enforce the same bounds as its concrete expansion.

1. WHEN a caller uses `My<string>.map` THEN the compiler SHALL constrain `B` to `string`, accept a string key, and reject a numeric key. The extracted signature SHALL declare `<B extends string, X, Y>` without a free `T`.
2. WHEN the same program uses `My<number>` and `My<string>` in either order THEN the compiler SHALL preserve each bound independently.
3. WHEN the same original parameter receives the same substituted bound repeatedly in one checker THEN the checker SHALL reuse its replacement and the constructor identity for otherwise identical arguments. IF the bound or original parameter differs THEN the checker SHALL keep the replacements distinct.
4. IF a quantified bound still depends on an open or another quantified slot THEN the compiler SHALL retain its existing rejection.

### R2. Bind every signature use

As an API author, I want to extract a function or constructor without losing its generic parameters.

1. WHEN a call or construct signature uses a quantified parameter in `this`, a parameter, a result, a predicate, an assertion target, a constraint, or a default THEN the compiler SHALL declare it once before the signature's existing type parameters.
2. WHEN a member has overloads or both call and construct signatures THEN the compiler SHALL bind each signature independently, preserve order, and leave signatures with no free occurrence unchanged.
3. WHEN a member is optional THEN the compiler SHALL lift its present signatures and preserve its original absence and assignment rules. Under `strictNullChecks`, an optional call SHALL work and an unguarded call on a possibly absent member SHALL retain its normal diagnostic.
4. WHEN a signature already binds a parameter or returns a whole constructor-bearing object such as `Cell<F>` THEN the compiler SHALL NOT introduce a redundant parameter for that binding.

### R3. Preserve whole objects across representations

As a library author, I want to change an interface to an equivalent alias or add a tag or nullable branch without changing how `Forall` works.

1. WHEN a program declares, annotates, returns, or copies a reference to `Whole` THEN the compiler SHALL accept the whole value. WHEN it reads `cell.label` THEN the compiler SHALL return `string`.
2. WHEN `Outer<F>` stores `nested: Cell<F>` or returns `wrap(): Cell<F>` THEN the compiler SHALL allow access to the whole nested object without adding `<E>` to `wrap`. Selecting its `value` SHALL still fail.
3. WHEN an inline object belongs to a union or intersection THEN the compiler SHALL preserve its bindings independently of the outer alias. For `TaggedOps<Duo<Forall, _>>`, `run` SHALL have type `<E>(x: Duo<E, number>) => void` and `tag` SHALL remain `string`.
4. WHEN a program narrows `MaybeCell<Duo<Forall, _>>` to its object branch THEN the compiler SHALL preserve the same access restrictions as before narrowing. Under strict null checks, `maybe?.label` SHALL have type `string | undefined` and both `maybe?.value` and the narrowed `maybe.value` SHALL fail.

### R4. Prevent unsafe specialization

As a caller, I want the compiler to reject assignments that choose a concrete type for a quantified data field.

1. WHEN a target specializes a quantified constructor slot and the source has an unlifted quantified member THEN the compiler SHALL reject the assignment even if structural comparison of the fields succeeds. In particular, `Cell<Box<Forall, _>>` SHALL NOT be assignable to `Cell<Box<string, _>>`.
2. WHEN the same comparison involves an interface, inherited member, direct object alias, or corresponding inline object in a compound alias THEN the compiler SHALL enforce the same restriction, including before the first property read and after narrowing.
3. IF no slot is specialized or all quantified uses are safely bound by signatures THEN the compiler SHALL continue normal comparison. Identical quantified cells and otherwise compatible specializations of fully lifted methods SHALL remain assignable.

### R5. Reject unbound member access and copies

As a programmer, I want an error at the operation that exposes an unbound parameter, even without declaration emit.

1. WHEN a read, write, destructuring binding, or assignment selects a member with a free quantified parameter THEN the compiler SHALL report the offending access. This includes dot, bracket, index signature, optional, and chained access. `cell.value.val` SHALL fail at `cell.value`.
2. WHEN a caller uses a generic accessor `get(): F<number>` with `F` set to `Duo<Forall, _>` THEN the compiler SHALL allow `get<string>()` and `get<number>()` with their respective results.
3. WHEN spread or rest copies a field or index signature with a free parameter THEN the compiler SHALL reject the copy at the spread element, rest binding, or rest assignment. Both `{ ...cell }` and `const { label, ...rest } = cell` SHALL fail.
4. IF a copy excludes all unsafe members THEN the compiler SHALL NOT report a copy error. A separate explicit read of an excluded member SHALL still receive its own diagnostic if unsafe.

### R6. Allow only safe direct invocations of hybrid members

As a caller, I want to invoke a safe signature without obtaining a function object whose other fields expose a free type.

1. WHEN a direct call selects a lifted call signature or a direct construction selects a lifted construct signature that binds all its uses THEN the compiler SHALL allow the invocation subject to ordinary argument checks. This includes `hybrid.run(input)`, `hybrid["run"](input)`, and `new hybrid.maker(input)`.
2. WHEN parentheses or optional chaining preserve the direct invocation THEN the compiler SHALL apply the same rule.
3. IF the required signature kind is absent or the selected signature leaves a free parameter THEN the compiler SHALL reject the unsafe access. `cell.value()`, `new hybrid.run(input)`, and `hybrid.maker(input)` SHALL receive the unbound `Forall` diagnostic.
4. WHEN code extracts, passes, destructures, or reads a field of the unsafe hybrid object THEN the compiler SHALL reject the access. Another safe overload SHALL NOT grant an exemption.

### R7. Report concrete type lookups at the source

As a generic library user, I want errors on my invalid lookup, not on a reusable alias or an unrelated overload.

1. WHEN `Value<T>` remains deferred THEN the compiler SHALL allow its definition. WHEN `Whole["value"]` or `Value<Whole>` resolves to `Duo<E, number>` with a free `E` THEN the compiler SHALL report the concrete use.
2. WHEN an indexed access, alias, or import resolves to a safe field, concrete type, or whole container THEN the compiler SHALL accept the result. Examples include `Whole["label"]` and `Value<Cell<Duo<string, _>>>`.
3. WHEN two invalid references share a cached result THEN the compiler SHALL report one diagnostic per source use. IF a speculative comparison resolves the same lookup without a source use THEN the compiler SHALL NOT report an access error there.

### R8. Preserve declaration and compiler compatibility

As a package consumer, I want to compile the library's declarations without access to its original source.

1. WHEN a valid producer emits declarations THEN a separate strict consumer with `skipLibCheck: false` SHALL compile and use the exported signatures and whole values without undeclared type names.
2. WHEN the HKT option is disabled THEN the compiler SHALL retain ordinary TypeScript behavior. WHEN no quantified constructor is present THEN the checker SHALL skip the new lifting and member analysis.
3. WHEN the checker reports an unsafe operation THEN the diagnostic SHALL identify that operation without presenting an internal parameter name as a declared type. Recovery SHALL NOT corrupt cached types or produce duplicate reports for the same operation.

## 3. Phase 2: Technical design

Paths in this section are relative to `tsc/internal/`. Keep the work in the checker. No parser, JavaScript emit, or public API change is required.

### 3.1. Constructor instantiation (R1)

In `checker/hkt.go`, keep the initial bound validation in `getTypeConstructorFromTypeNodeWorker`. In `instantiateHigherKindedType`, instantiate each quantified argument's constraint with the enclosing mapper. Reuse an unchanged parameter. For a changed bound, retain the original name and quantified status on a fresh parameter without mutating the original.

Use a lazily allocated, checker-local cache in `checker/checker.go` keyed by `(originalParam.id, newConstraint.id)`. Reuse the replacement before calling `getTypeConstructorType`. Its existing key includes fixed argument IDs, so allocating a new parameter on every visit defeats constructor reuse. Never share replacements across checkers.

### 3.2. Recover bindings and detect free occurrences (R2, R3, R5, R7)

Use one effective-argument lookup for lifting, whole-object detection, and specialization:

| Object form | Where the checker finds the binding |
|---|---|
| Class or interface | Reference arguments and instantiated base arguments. |
| Direct anonymous object alias | The object's own `t.alias.typeArguments`. |
| Inline object without an alias | The outer parameters recorded by `getObjectTypeInstantiation` on the declaration's type-node links, mapped in order through the constituent's effective `d.mapper`. |

For inline objects, reuse the existing filtering of outer parameters. Do not enumerate unrelated mapper entries or copy the outer alias onto each constituent. A tag-only sibling must not acquire a binding. Preserve the constituent's binding after narrowing.

Replace the `instantiateType` substitution probes in `liftQuantifiedMembers` and `signatureUsesQuantifiedParameter` with a shared, scope-aware traversal. Substitution changes a constructor even when it still owns its slot, so changed identity alone cannot prove escape.

1. Compare parameters by identity. For lifting, find free uses of a candidate. For access, find any free quantified parameter. Guard recursive visits by type and binding context.
2. Treat a quantified fixed slot of `TypeConstructorType` as a binding. Inspect other arguments for independent free uses. For whole references and anonymous containers with quantified constructors, inspect the effective arguments without descending into their own fields. This rule also applies to each eligible inline object in a compound alias.
3. Inspect selected members separately. Outside a binding boundary, follow applications, unions, intersections, anonymous fields, index signatures, and signature parts. Skip a candidate inside a signature that declares it. Do not extend that scope to other overloads or attached fields.
4. Use the whole-object rule only for the resolved container. The syntax of a type alias alone is not a boundary. A projected result such as `Duo<E, number>` still exposes its free argument.

### 3.3. Lift signatures once per instantiated object (R2, R3, R8)

In `checker/checker.go`, run the shared lifting step after `resolveObjectTypeMembers` installs members and after `resolveAnonymousTypeMembers` installs instantiated members in its `d.target != nil` branch. Skip objects without relevant constructors. Do not change a template, a base symbol, or a cached signature in place.

Collect parameters from effective constructor arguments and bases. Use one operation for calls and constructs on the object and on its properties. Inspect `this`, ordinary parameters, return types, type parameter constraints and defaults, and `predicate.t` from `getTypePredicateOfSignature` when both the predicate and target exist. An assertion without a target needs no extra parameter.

For optional members, separate the absent part before signature lookup using the existing helpers, including `getNonUndefinedType`. Restore exactly the original absence semantics, optional flag, fields, and index signatures. Clone only changed signatures. Prepend the required parameters once, preserve overload order, and rebuild a changed property once with both signature sets.

Move `unliftedQuantified` from `TypeReference.lazy` to shared `StructuredType` storage or its optional extra data in `checker/types.go`. Update `liftQuantifiedMembers` and `hasUnliftedQuantifiedMembers` in `checker/hkt.go` to support both representations. The flag summarizes the object for comparison. It cannot decide which individual member is unsafe. Compare size and alignment before and after the change. Prefer existing padding or optional storage with no new allocation for ordinary types.

### 3.4. Guard assignment before successful shortcuts (R4)

In `checker/relater.go`, preserve the existing reference and inherited-member guards. In `structuredTypeRelatedToWorker`, handle anonymous objects before the same-alias variance shortcut and before structural fallback. Keep the HKT option gate and the exclusion for internal variance markers.

For matching non-nil alias symbols, compare the source and target alias arguments with `specializesQuantifiedConstructorArgs`. For corresponding inline objects with the same anonymous template, compare their effective arguments. If a slot specializes, resolve the source members before reading `hasUnliftedQuantifiedMembers`. Return `TernaryFalse` when the flag is set. Otherwise continue normal comparison. Do not force unrelated templates or non-object branches through the guard. A flag on the outer compound alias alone cannot protect a narrowed constituent.

### 3.5. Access, invocation, and copying (R5, R6, R8)

Use the shared free-occurrence test in the source-aware paths of `checkPropertyAccessExpressionOrQualifiedName`, `checkElementAccessExpression`, `getPropertyTypeForIndexType`, and the destructuring and assignment paths in `checker/checker.go`. Include write-only operations. Inspect the selected member, not every sibling.

For a direct invocation, follow parentheses and optional chains to determine the actual target. `isMethodAccessForCall` alone is insufficient. Require a lifted signature of `SignatureKindCall` for a call or `SignatureKindConstruct` for `new`. If the kind is absent, report the unsafe access before ordinary invocation diagnostics expose a free name. Otherwise use normal overload selection and validate the chosen signature, not just the existence of a safe candidate. Keep ordinary argument errors for valid signatures.

Apply the selection rules of `getSpreadType` and `getRestType` before the result loses source metadata. Inspect retained fields and index signatures, including union branches. Respect exclusions and non-spreadable members. Keep detection independent of reporting because internal type combinations have no user operation. Report at the requesting spread or rest syntax, not during speculative type construction.

### 3.6. Concrete lookups and diagnostics (R7, R8)

Keep `instantiateTypeWorker` and `getIndexedAccessTypeEx` free of access diagnostics when `accessNode == nil`. Do not cache a reported flag or replace a shared alias result with the error type. In `checkIndexedAccessType` and `checkTypeReferenceOrImport`, inspect each resolved concrete result at its own node, including cache hits. Defer unresolved lookups and respect the whole-container boundary in section 3.2.

Add the diagnostic to `diagnostics/diagnosticMessages.json` and regenerate the repository's diagnostic outputs. For named properties, use the proposed wording:

> Cannot access property '{0}' because its type contains an unbound 'Forall' parameter. Use a generic accessor instead.

For copies and unnamed lookups, identify the operation without inventing a property name. Recover at the offending site with the existing error type. Avoid secondary diagnostics from the same access.

### 3.7. Decisions and trade-offs

| Decision | Reason |
|---|---|
| Require a generic accessor instead of projecting a mutable field to `unknown`. | The caller chooses the type. A writable `unknown` field permits writes that the binding does not justify. This also rules out chained reads through the unsafe field. |
| Allow direct invocation but not extraction of an unsafe hybrid. | The signature binds its own parameters. Its attached data fields do not share that scope. |
| Inspect concrete uses instead of reporting inside instantiation. | A cached result can have many source uses. A speculative comparison can have none. |
| Support inline compound constituents instead of restricting aliases to direct object bodies. | Adding a tag or a nullable branch must not change binding behavior. |

## 4. Phase 3: Implementation tasks

Work in order. Each task includes its own regression case and completion condition. Add the smallest failing example before changing checker behavior. Run the focused test, inspect the initial output, implement the change, then rerun and review the baseline diff. Accept only intended outputs. Keep all tasks unchecked until their evidence is available.

Compiler case paths below are relative to `tsc/testdata/tests/cases/compiler/`. Checker paths are relative to `tsc/internal/checker/`.

- [x] 1. Preserve substituted constraints and parameter identity.
  - Extend `hktForallConstraints.ts` with string and numeric aliases in both orders, valid and invalid keys, and an extracted method. Keep the existing dependent-slot failures.
  - Update `hkt.go` and the `Checker` cache in `checker.go`. Add a focused Go test in the checker package for repeated replacement and constructor identity, distinct bounds, and distinct originals with the same bound.
  - Finish when the signature uses the concrete bound and repeated substitutions reuse identities without changing earlier results.
  - _Requirements: R1.1–R1.4._
- [x] 2. Distinguish constructor bindings from free occurrences.
  - Add `Outer<F>` cases to `hktForallLiftingAndSoundness.ts`. Include nested constructors, already-bound signatures, and a recursive type.
  - Implement the scope-aware traversal in `hkt.go` and replace both substitution probes in `checker.go`.
  - Finish when `nested` and `wrap()` preserve the whole container, `wrap` has no extra parameter, and genuine free signature uses still lift.
  - _Requirements: R2.4, R3.1–R3.2, R8.2._
- [x] 3. Share call and construct lifting.
  - Extend `hktForallLiftingAndSoundness.ts` with explicit `this`, constraints, defaults, predicates, assertions with and without targets, construct-only members, dual signatures, inherited methods, and mixed overloads.
  - Update `signatureUsesQuantifiedParameter` and `liftQuantifiedMembers`. Test optional methods under strict null checks with both settings of `exactOptionalPropertyTypes`.
  - Finish when each signature binds only its own uses and required and optional members retain their original presence rules.
  - _Requirements: R2.1–R2.4, R8.2._
- [x] 4. Lift direct and compound object aliases.
  - Add interface and alias equivalents, inline callable intersections, and nullable callable branches. Test method extraction after narrowing and unrelated siblings.
  - Recover effective arguments in `getObjectTypeInstantiation`'s existing parameter order. Integrate lifting in `resolveAnonymousTypeMembers`. Update `types.go` and the shared flag reader. Record the layout comparison for the affected Go structures.
  - Finish when alias and interface signatures match, a tag remains unchanged, and ordinary objects do not allocate HKT metadata.
  - _Requirements: R2.1–R2.4, R3.1–R3.4, R8.2._
- [x] 5. Block unsafe specialization before variance and structural comparison.
  - Add bounded `Box` assignments to `hktForallLiftingAndSoundness.ts` for direct aliases, inherited interfaces, inline intersections, and nullable objects before and after narrowing. Vary whether a member is read first.
  - Update `structuredTypeRelatedToWorker` in `relater.go`. Test identical quantified types and safe callable-only specialization as controls.
  - Finish when bounded data specialization fails in all representations without blocking the controls.
  - _Requirements: R4.1–R4.3._
- [x] 6. Diagnose unsafe member reads and writes.
  - Create `hktForallMemberAccess.ts`. Cover dot, bracket, index signatures, optional access, chaining, destructuring, inherited fields, and `cell.value = { err: "oops", val: 1 }`. Include a safe label, whole object, generic accessor, and nested container.
  - Add and regenerate diagnostics. Connect the member test to read, write, and binding paths. Include direct and compound aliases.
  - Finish when errors point to the first unsafe access with no duplicate, including with declaration emit disabled.
  - _Requirements: R3.1–R3.4, R5.1–R5.2, R8.3._
- [x] 7. Restrict the hybrid exception to the selected invocation.
  - Extend `hktForallMemberAccess.ts` with the R6 calls, constructors, invalid signature kinds, extraction, argument passing, destructuring, optional calls, parentheses, and overloads.
  - Connect the direct-target test to normal signature selection in `checker.go`. Include constructor inference and an ordinary invalid argument as controls.
  - Finish when only safe direct invocations receive the exception and invalid invocation kinds report the access error.
  - _Requirements: R2.3, R6.1–R6.4, R8.3._
- [x] 8. Protect spread and rest copies.
  - Extend `hktForallMemberAccess.ts` with exported and local spreads, rest bindings and assignments, index signatures, union branches, and copies that exclude the unsafe member. Distinguish a separate unsafe read from a copy error.
  - Apply the retained-member test in the spread and rest paths. Report only at the source operation.
  - Finish when unsafe copies fail even if unused, safe copies pass, and internal type combinations produce no access diagnostics.
  - _Requirements: R5.3–R5.4, R8.3._
- [x] 9. Diagnose resolved type lookups per use.
  - Test direct and deferred lookups, imported aliases, identical invalid references on separate lines, and speculative overload comparison in `hktForallMemberAccess.ts`. Include `Whole`, `declare const cell: Whole`, and safe projections as controls for interfaces and aliases.
  - Update `checkIndexedAccessType` and `checkTypeReferenceOrImport`. Keep node-free instantiation free of diagnostics.
  - Finish when both invalid references receive one diagnostic each and the definition, whole containers, safe uses, and speculative comparisons receive none.
  - _Requirements: R3.1–R3.4, R7.1–R7.3, R8.3._
- [x] 10. Compile and use the emitted declarations.
  - Extend `TestHigherKindedDeclarationConsumer` in `tsc/internal/tsplustest/hkt_test.go`. Keep the strict consumer separate from producer sources and set `SkipLibCheck` to false.
  - Exercise the substituted method, `this`, constraints, predicates, an explicitly annotated assertion receiver, an optional method, `new ops.maker(input)`, and both signatures of `ops.both`. Call an extracted `TaggedOps` method with two error types. Read the safe label from an exported whole `MaybeCell` and use the nested constructor result.
  - Finish when both programs compile without diagnostics and the consumer needs no undeclared type names or producer source files.
  - _Requirements: R1.1, R2.1–R2.4, R3.1–R3.4, R6.1, R8.1._
- [x] 11. Validate regressions and compatibility.
  - Run the commands below and inspect the affected baselines. Include existing flag-off, assignment, and language-server cases. Confirm that the diagnostic generator produces no unrelated changes.
  - Finish when the focused and broader tests pass, the layout comparison is recorded, and all baseline differences match the specified behavior.
  - _Requirements: R1–R8._

### Validation commands

Run the diagnostic generator after editing its input:

```sh
npx hereby generate:diagnostics
```

Run the focused compiler cases, checker tests, and declaration consumer:

```sh
go -C ./tsc test -run='TestLocal/hktForall' ./internal/testrunner
go -C ./tsc test ./internal/checker
go -C ./tsc test -run='TestHigherKindedDeclarationConsumer' ./internal/tsplustest
```

Run the broader compiler and language-server regressions:

```sh
go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
go -C ./tsc test -run='TestHigherKindedTypes' ./internal/ls
```

Compare generated files in `tsc/testdata/baselines/local` with `tsc/testdata/baselines/reference`. If the local outputs contain only intended changes, run `npx hereby baseline-accept`, inspect the diff, and rerun the affected tests. Existing language-server tests do not establish new hover or completion behavior for every error case. This specification does not change those interfaces.
