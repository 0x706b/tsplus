# Requirements: Close tsplus derivation gaps 1–3

Status: Accepted as the basis for design and task planning. Implementation is not authorized.

Related documents: [Design](./design.md) and [Tasks](./tasks.md).
Source: [Derivation fixes design](../../../../../fncts/doc/design/25-12-2026.tsplus-derivation-fixes.md).
Background: [Observed derivation gaps](../../../../../fncts/doc/design/25-12-2026.tsplus-derivation-gaps.md).

The source and background links refer to the sibling fncts checkout. This requirements document defines the scope without requiring that checkout.

## Goal and scope

Extend the Go compiler in this checkout so that derivation supports boolean, bigint, and null literals, preserves supported `unique symbol` property keys, and exposes index signatures to an explicit `index` derivation rule.

The source design establishes the scope. Its proposed structs, helper functions, and AST construction belong to the design phase, not to the behavioral requirements below. The original design remains unchanged.

## Terms and users

- An application author calls `Derive<T>()` and uses the generated value.
- A rule author registers evidence providers with `@@ implicit` or derivation rules with `@@ derive`.
- A compiler maintainer maintains checking, emitted JavaScript, tests, and the compiler reference.
- Structural synthesis constructs a value from the requested type when existing evidence and applicable rules do not provide it.
- A root failure occurs while deriving the requested type itself. A dependency failure occurs while deriving a value required by that request.
- A runtime export is a value export, not an `export type` alias or a value reached only through a type-only export chain.

## R1. Literal values

As an application author, I want derivation to construct supported literal values so that I do not need a provider for each literal.

### Acceptance criteria

1. WHEN structural synthesis requests a string, number, bigint, or boolean literal type, or `null`, THEN the compiler SHALL accept the request and emit JavaScript that evaluates to the requested value.
2. WHEN a supported literal is an object property value or another derivation dependency, THEN the compiler SHALL synthesize the same value as it does for a direct request.
3. WHEN structural synthesis emits a negative number or bigint, THEN the compiler SHALL represent the sign with a unary minus expression applied to the nonnegative literal.
4. WHEN existing evidence or an existing rule takes precedence over structural synthesis, THEN the compiler SHALL retain that precedence, including an in-scope `@@ implicit` for `null`.
5. WHEN existing code derives a string literal or a nonnegative number literal, THEN the compiler SHALL preserve its runtime result.

Required direct cases include `true`, `false`, `null`, `1n`, `-1n`, `0n`, `42`, and `-42`. The required mixed-object case is `Derive<{ a: true; b: false; c: null; d: 1n; e: -2n; f: -3 }>()`.

## R2. Supported unique symbol keys

As an application author, I want a derived object to retain its symbol keys so that I can access its properties with the original symbols.

### Acceptance criteria

1. WHEN an object property uses a reachable, initialized lexical or module-level `const` of type `unique symbol`, AND its value can be derived, THEN the compiler SHALL derive the property with that exact runtime symbol as its key.
2. WHEN an object property uses an exported `unique symbol` value from another module, AND a supported runtime export and module path are available, THEN the compiler SHALL derive the property with the exported value's runtime identity.
3. WHEN the key is an exported namespace member or an accessible static readonly class member, AND the root binding and each required member are available at runtime, THEN the compiler SHALL preserve the member chain and symbol identity for same-file and cross-file requests.
4. WHEN a runtime export renames a key or its namespace/class root, THEN the compiler SHALL use the exported name that resolves to the original value.
5. WHEN the key is a well-known symbol such as `Symbol.iterator`, AND `Symbol` resolves to the global constructor at the derivation call, THEN the compiler SHALL emit the property with that well-known symbol as its key.
6. WHEN the requested object contains both string keys and supported symbol keys, THEN the compiler SHALL preserve both kinds of keys and their derived values.
7. WHEN an existing object uses a string property named `"__proto__"`, THEN the compiler SHALL retain the current own-property behavior rather than change the object's prototype.

The supported paths include lexical constants, module constants, exported constants reached through ordinary imports, namespace member chains, class static readonly members, and well-known `Symbol.*` members. This feature does not require renaming a shadowed binding to make it reachable.

## R3. Unavailable symbol keys and diagnostics

As an application author, I want unavailable keys to fail during compilation so that derivation does not silently emit an incorrect key or an invalid reference.

### Acceptance criteria

1. WHEN structural synthesis cannot identify a property's key as a supported `unique symbol`, THEN the compiler SHALL reject that synthesis instead of converting the key to a string or omitting the property.
2. WHEN a key's binding or namespace/class root is out of scope at the derivation call, THEN the compiler SHALL reject that synthesis. This includes a function-local symbol whose type escapes the function.
3. WHEN a different value shadows the key's binding or required root at the derivation call, THEN the compiler SHALL reject that synthesis rather than reference the shadowing value.
4. WHEN a local value shadows the global `Symbol` constructor at a call that needs a well-known symbol key, THEN the compiler SHALL reject that synthesis.
5. WHEN a required same-file block-scoped binding is used before its declaration or during its initialization, THEN the compiler SHALL reject that synthesis.
6. WHEN a namespace path needs an unexported member, OR a class path needs a nonstatic or inaccessible member, THEN the compiler SHALL reject that synthesis.
7. WHEN a key is an unexported value from another file, THEN the compiler SHALL reject that synthesis rather than emit a nonexistent runtime export.
8. WHEN a consumer reaches a key through a type-only barrel, AND no separate ordinary runtime import supplies a valid route to the value, THEN the compiler SHALL reject that synthesis. It SHALL NOT bypass the barrel through a defining-module fallback, including `@@ location` or `importMap`.
9. WHEN a same-file declaration is ambient and has no runtime binding, THEN the compiler SHALL reject that synthesis. This includes `declare const`, `declare class`, and `declare namespace` paths.
10. WHEN a cross-file key has no valid module route from an ordinary runtime import, `@@ location`, or a matching `importMap` entry, THEN the compiler SHALL reject that synthesis. The resolver's raw source filename alone SHALL NOT qualify as a route.
11. WHEN a cross-file library describes a runtime export in a `.d.ts` file, THEN the compiler SHALL NOT reject the key solely because its declaration is ambient. As with ordinary imports, this relies on the library's declaration contract and does not require inspecting or executing its JavaScript implementation.
12. WHEN an unavailable key causes a root derivation failure, THEN the compiler SHALL report `TS60000`. WHEN it causes a dependency failure, THEN the compiler SHALL report `TS60001`.
13. WHEN the compiler cannot recover whether the consumer's type route crosses a type-only barrel, THEN symbol-key synthesis SHALL reject `@@ location` and `importMap` fallback routes unless a separate ordinary runtime import supplies a valid route. This conservative rule can reject otherwise valid inferred, mapped, or dependency requests.

Negative fixtures must avoid unrelated TypeScript errors so that the expected derivation diagnostic identifies the failure.

## R4. Imports, declaration output, and reference tracking

As a compiler maintainer, I want synthesized key references to participate in existing compiler processing so that imported symbols remain usable and unused-local checks remain accurate.

### Acceptance criteria

1. WHEN a key module is already available through an ordinary relative runtime import, THEN derivation SHALL work without requiring `@@ location` or `tsPlusConfig`.
2. WHEN derivation adds a cross-file key reference, THEN the compiler SHALL include it in runtime import generation, exported-name resolution, and import-location mapping.
3. WHEN a supported exported key is consumed through emitted declarations, including declaration output with `RemoveComments`, THEN derivation SHALL preserve its runtime identity.
4. WHEN a local or module-level symbol is used as a synthesized key, THEN `noUnusedLocals` SHALL treat the required value binding as referenced.
5. WHEN resolving a symbol key requires additional runtime-export or module-path checks, THEN those checks SHALL NOT change unrelated extension import behavior.
6. WHEN a consumer uses a type-only import directly from a module that exports the key as a runtime value, THEN that import alone SHALL NOT disqualify the key. Derivation still requires a valid runtime route under R3.10 and must obey the type-only-barrel restriction in R3.8.

The design phase must specify how existing `@@ location` and `tsPlusConfig` mappings supply fallback paths without bypassing a type-only barrel or accepting an unconfigured raw source filename.

## R5. Index signatures as rule inputs

As a rule author, I want an `index` action to expose index key and value types so that my rule can provide domain-specific evidence without the compiler inventing a key wrapper.

### Acceptance criteria

1. WHEN a rule uses `@@ derive Tag<index> <priority>`, AND its target type argument has one or more index signatures reported by the checker, THEN the compiler SHALL supply a fixed tuple with one entry per reported index signature.
2. WHEN the compiler creates an entry for an index signature with key type `K` and value type `V`, THEN that entry SHALL have the type `{ key: K; value: V }` with both properties required.
3. WHEN the key type is a template literal type such as `` `foo${string}` ``, THEN the compiler SHALL preserve that key type instead of widening it to `string`.
4. WHEN the target has multiple reported index signatures, including string and number signatures, THEN the compiler SHALL retain each signature as a separate tuple entry with its corresponding key and value types.
5. WHEN the target type argument has no index signatures, THEN an `index` rule SHALL NOT match it.
6. WHEN an `index` rule is considered, THEN the compiler SHALL retain existing priority, dependency derivation, inference, and return-type assignability behavior.
7. WHEN an index entry requires key or value evidence that no provider or rule can derive, THEN the compiler SHALL report the existing dependency failure rather than invent that evidence.

This action exposes types to rules. It does not define a runtime schema or add synthesis for general `string`, `number`, `symbol`, or template literal key types.

## R6. Index rejection and compatibility

As an application author, I want unsupported index-bearing types to keep failing explicitly so that the new rule action does not change object construction silently.

### Acceptance criteria

1. WHEN a requested type has index signatures, AND no existing evidence or applicable rule provides it, THEN object synthesis SHALL continue to reject it.
2. WHEN an index-bearing type fails at the root, THEN the compiler SHALL report `TS60000`. WHEN it fails as a dependency, THEN the compiler SHALL report `TS60001`.
3. WHEN existing code uses `_`, `[]`, `|`, or `&` rule actions, THEN the compiler SHALL preserve their current behavior.

Required rejection case: ``Derive<{ [k: `foo${string}`]: { v: 1 } }>()`` without an applicable provider or `index` rule.

## R7. Verification and reference documentation

As a compiler maintainer, I want focused regression coverage and an accurate reference so that the behavior can be maintained without changing downstream packages.

### Acceptance criteria

1. WHEN the implementation is verified, THEN the tests SHALL cover literal values, symbol identity, unavailable-key diagnostics, and index rule inputs under CommonJS and ESNext output.
2. WHEN the symbol-key tests are updated, THEN the former `TestTsPlusDerivationFailures/symbol-property` case SHALL reflect the new supported behavior rather than continue to expect rejection of an ordinary reachable key.
3. WHEN the symbol-key tests run, THEN they SHALL include renamed exports, same-file and cross-file namespace/class paths, declaration output with `RemoveComments`, type-only export chains, shadowing, declaration order, unavailable bindings, and `noUnusedLocals`.
4. WHEN index rules are tested, THEN the tests SHALL include template literal keys, string keys, multiple index signatures, a no-index nonmatch, and root/dependency failures without an applicable rule.
5. WHEN the implementation is accepted, THEN the targeted Go suites in `tsc/internal/tsplus` and `tsc/internal/tsplustest` SHALL pass.
6. WHEN the compiler reference describes derivation, THEN it SHALL document `index` beside the existing actions and state the supported literal and symbol-key behavior and its limits.
7. IF implementation commits are requested, THEN they SHALL follow [the branch maintenance instructions](../../rebasing.md) and remain below the two fork-identity tip commits. Preparing this spec does not authorize commits, history rewriting, or compiler source edits.

## Explicit exclusions

- Gap 4: Optional mapped tuples that introduce unions with `undefined`.
- Gap 5: Recursive optional tuple `TS5114` errors and computed tuple aliases that collapse to objects.
- Gap 6: Variadic tuple derivation and rule dependency support.
- Changes to `packages/schema` or `packages/typelevel`, including `deriveStruct`, `Check.IsLiteral`, and schema rules for template literal keys.
- Hygienic renaming or generated aliases to rescue shadowed symbol-key bindings.
- New dependencies, a new module-resolution system, or broader changes to extension behavior.

## Confirmed scope decisions

The user resolved the following ambiguities during requirements and design preparation:

1. Reject a type-only barrel route. Do not silently bypass it through a defining-module fallback. A separate ordinary runtime import can supply a valid route.
2. Require an explicit module route from an ordinary runtime import, `@@ location`, or `importMap`. Do not accept the location resolver's raw source filename alone.
3. If the consumer's type route is unknown after alias resolution or inference, fail closed for `@@ location` and `importMap`. A separate ordinary runtime import can still supply a route. Keep this analysis local to tsplus rather than extend provenance tracking throughout the checker.

These decisions refine symbol-key resolution only. They do not authorize a broader change to the shared resolver or unrelated extensions. No remaining requirements questions are identified.

## Validation status

These requirements derive their scope from the source design and read-only code inspection, including separate checks of literal/index behavior and symbol-key references. The inspected compiler is at `ecdd93f70c2c84a53c038011a3db755253e7df4e`. Its two fork-identity commits currently occupy the required branch-tip positions.

A read-only requirements review found no issues. The user then directed preparation of the design and tasks in this checkout. No compiler source changed, and no builds or tests ran during requirements preparation.
