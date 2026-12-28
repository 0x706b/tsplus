# Namespace-qualified companion lookup

Status: Implemented and validated. All eight implementation tasks are complete.

Source design: [Namespace-qualified companion lookup](../designs/namespace-qualified-companions.md).

## Goal and scope

Allow dot-qualified expressions to resolve synthetic companions through namespaces without making erased types into runtime exports. A synthetic companion is an interface or type alias with an `@@ companion` tag and no runtime value. Its supported static accesses and calls resolve to registered operations.

For example, these expressions must work when the corresponding operations are registered:

```ts
import * as P from "./typeclass.js";

const sum = P.Monoid<number>({
  combine: (x, y) => x + y,
  nat: 0,
});
const operation = P.Monoid.someStatic;
const nestedOperation = P.Nested.Monoid.someStatic;
```

Scope includes qualified lookup, compatibility with named companions, reference tracking, existing operation selection and emission, compiler regression tests, and reference documentation. Explicit type-only imports and re-exports follow the existing named-companion policy. Validation includes the existing call in the containing fncts repository at `packages/base/src/data/number/instances.ts:9`, without changing fncts sources.

The following remain outside scope:

- Creating runtime companion objects or permitting bare companions as first-class values.
- Adding bracket access, optional-chain support, writes, updates, or deletes as companion operations.
- Adding editor completions, public annotations, compiler options, dependencies, or runtime APIs.
- Changing global expression lookup to include type-only members.
- Changing the annotation registry, operation-plan representation, emitter architecture, or overload scratch-map lifecycle.
- Editing unrelated compiler behavior or existing fncts package changes.

All compiler paths below are relative to the `tsplus` root unless stated otherwise.

## Requirements

### R1. Qualified lookup

As a library author, I want namespace imports to expose companion operations so that callers do not need separate named imports.

- R1.1. WHEN a supported dot-qualified static access or call identifies a tagged interface or type alias with no runtime value THEN the compiler SHALL resolve its synthetic companion.
- R1.2. WHEN that path uses direct exports, ordinary barrels, namespace aliases, named export aliases, or nested namespaces THEN the compiler SHALL resolve the same terminal companion symbol as the corresponding named-companion use.
- R1.3. WHEN a container has both local namespace exports and a re-export alias THEN the compiler SHALL prefer its own matching export and follow the alias only if that export is absent.
- R1.4. WHEN a path contains a missing name, an unknown alias target, or an intermediate symbol without namespace meaning THEN the compiler SHALL leave the expression to ordinary checking without caching a synthetic companion symbol.

### R2. Types and operation selection

As a caller, I want qualified operations to retain their types so that generic inference and callback typing work as they do for named companions.

- R2.1. WHEN a qualified companion call supplies explicit type arguments THEN the compiler SHALL preserve those arguments during operation selection.
- R2.2. WHEN a qualified companion call relies on inference or contextual callback types THEN the compiler SHALL use the existing companion call-signature machinery to infer those types without spurious implicit-`any` diagnostics.
- R2.3. WHEN a qualified static value or function is read or called THEN the compiler SHALL select the registered operation through the existing static-selection machinery with no runtime companion receiver.
- R2.4. WHEN a static member is missing or arguments do not match an applicable signature THEN the compiler SHALL report an error and SHALL NOT leave a committed rewrite for a rejected operation.

### R3. Type-only paths

As a library author, I want erased companion operations to work through explicit type-only paths without allowing ordinary runtime value uses through those paths.

- R3.1. WHEN a supported qualified companion use originates from `import type * as P` THEN the compiler SHALL resolve it without reporting a type-only value-use error for the namespace receiver.
- R3.2. WHEN a supported path crosses named, star, or namespace type-only re-exports THEN the compiler SHALL apply the same companion behavior as for named type-only imports.
- R3.3. WHEN an expression uses an ordinary runtime value through a type-only path, including a class or a runtime property that collides with a companion export, THEN the compiler SHALL retain ordinary type-only diagnostics.
- R3.4. WHEN a namespace is used only as an intermediate container on a successful companion path THEN the compiler SHALL NOT require that namespace to exist as a runtime receiver.

### R4. Runtime and lexical precedence

As an existing user, I want real values and lexical bindings to retain precedence so that this feature does not change runtime behavior.

- R4.1. WHEN a local runtime binding shadows an outer namespace or companion THEN the compiler SHALL use the local binding and SHALL NOT skip it to find a namespace of the same name.
- R4.2. WHEN a root or intermediate container exposes a runtime property with the requested next name THEN the compiler SHALL abandon companion fallback and retain ordinary property lookup.
- R4.3. WHEN a container merges a variable, function, or class with a namespace THEN the compiler SHALL preserve R4.2 even if the runtime properties exist only on the value's type or the symbol also has `ValueModule` meaning.
- R4.4. WHEN an external module has an `export =` runtime target and separate type exports THEN the compiler SHALL preserve the runtime target's property precedence while retaining access to the original module's type exports.
- R4.5. WHEN the effective runtime container has type `any` or the internal `silentNeverType` THEN the compiler SHALL abandon companion fallback. An ordinary `any` access SHALL retain type `any` without selecting a companion operation.
- R4.6. WHEN the terminal symbol has a runtime value THEN the compiler SHALL leave it to ordinary checking rather than treat it as a synthetic companion.

### R5. Unsupported uses and compatibility

As a caller, I want unsupported expressions to remain errors rather than gain accidental runtime semantics.

- R5.1. WHEN an expression uses an untagged type or stores or passes a bare synthetic companion THEN the compiler SHALL retain ordinary diagnostics.
- R5.2. WHEN a companion use involves bracket access, optional chaining, a write, an update, or a delete THEN the compiler SHALL NOT enable that operation through companion fallback.
- R5.3. WHEN an optional static access or call encloses either a named or qualified companion reference THEN the compiler SHALL reject fallback for that reference without caching a synthetic companion symbol.
- R5.4. WHEN tsplus is disabled THEN the compiler SHALL retain ordinary TypeScript behavior.
- R5.5. WHEN existing property-key resolution uses the generalized name helper THEN the compiler SHALL preserve its existing value-only lookup behavior.

### R6. Semantic consistency and reference tracking

As a tooling user, I want semantic queries and diagnostics to agree so that query order does not change the selected companion or emitted operation.

- R6.1. WHEN a silent symbol query precedes diagnostics or an expression is checked repeatedly THEN the compiler SHALL consistently identify the same terminal companion symbol without circular resolution or stale synthetic symbols.
- R6.2. WHEN a complete supported qualified companion path resolves THEN the compiler SHALL mark its original root as a namespace reference so that `noUnusedLocals` recognizes the use.
- R6.3. WHEN a speculative resolver probe fails THEN the probe SHALL NOT mark references or cache synthetic companion symbols. Ordinary checking after that probe SHALL retain its existing reference behavior.
- R6.4. WHEN overload selection fails THEN the compiler SHALL NOT leave a committed rewrite in `results[node]`. This requirement SHALL NOT require clearing the existing `callReceivers` or `callFluent` scratch maps.

### R7. Emission and downstream validation

As a library consumer, I want generated JavaScript to call the selected implementation without evaluating erased paths.

- R7.1. WHEN a supported qualified companion operation is emitted THEN the output SHALL reference the selected operation and SHALL NOT evaluate the erased companion or its namespace path.
- R7.2. WHEN checked, direct, `noCheck`, or declaration emission processes supported uses THEN the compiler SHALL preserve the existing operation semantics. Representative CommonJS and ES module output SHALL execute correctly, and declarations SHALL support a consumer round trip.
- R7.3. WHEN a file also uses real runtime namespace members or explicit side-effect imports THEN emission SHALL retain their existing behavior.
- R7.4. WHEN the rebuilt compiler compiles the containing fncts repository THEN the existing `number/instances.ts:9` call SHALL compile without the missing `Monoid` property error or the resulting implicit-`any` parameter errors, without fncts source edits.

## Design

### Entry point and existing components

Add a narrow resolver in `tsc/internal/checker/tsplus_names.go`. Call it from `checkPropertyAccessExpression` in `checker.go` before the receiver is checked as a runtime expression. Preserve the entry point's existing optional-chain branch. This ordering avoids premature errors on an erased namespace path, including an explicit type-only namespace import.

Return the existing synthetic type from `getTsPlusCompanionType` after the full path resolves. Keep `tsPlusCompanionReference` symbol-based. Do not recognize structurally compatible runtime objects as companions. Reuse `tsPlusCompanionStatic`, `getTsPlusCallSignatures`, emit preparation, and transformer handling for nil-receiver operations.

The resolver supplies a companion identity, not an accepted operation. The enclosing static access or call still performs member and signature selection. Missing members and invalid calls remain errors.

### Supported-use predicate and silent name resolution

Tighten `tsPlusCompanionUse` with `&& !ast.IsOptionalChain(parent)` in addition to the existing expression-path optional-chain guards. This excludes both named and qualified references whose enclosing static access or call is optional. Unsupported contexts return to ordinary checking without synthetic-symbol caching.

Rename and generalize `resolveTsPlusValueNameNoFallback` in `tsplus_property_keys.go` to `resolveTsPlusNameNoFallback(location, name, meaning)`. Preserve both disabled fallback hooks, both disabled resolution callbacks, `nameNotFoundMessage = nil`, and `isUse = false`. Update both existing property-key callers to pass `ast.SymbolFlagsValue` explicitly. Leave the separate ordinary-name probe in `tsplus_names.go` unchanged, including its all-meanings lookup and `excludeGlobals` behavior.

### Qualified lookup algorithm

1. Require a supported dot-qualified path and a supported companion-use context. Do not check prefixes as runtime expressions during the probe.
2. Resolve the root through the generalized helper with `ast.SymbolFlagsValue | ast.SymbolFlagsNamespace`. Reject missing or unknown symbols. Require `c.getSymbolFlags(root)&ast.SymbolFlagsNamespace != 0`. Keep the original root symbol for reference marking. A namespace-only root lookup is not permitted because it can skip a shadowing runtime binding.
3. For each container, apply `c.getMergedSymbol` without replacing it with an alias target. Apply the runtime-property guard below before taking the next export step.
4. Look up the next name with raw `exports.Get(name)` on `c.getExportsOfSymbol(container)` and merge-normalize the result. Do not use `c.getSymbol` filtered to namespace meaning: a local value-only export must stop alias fallback and reach the namespace check in Step 5. If and only if this lookup returns `nil` and the container has `ast.SymbolFlagsAlias`, resolve the alias. Reject `c.unknownSymbol`, merge-normalize the target, apply its runtime-property guard, and try its exports. Use this own-exports-first order at every segment and through ordinary and type-only paths, as in `resolveQualifiedName`.
5. Require namespace meaning for every intermediate result. Continue until the terminal name resolves.
6. Merge-normalize and resolve terminal aliases. Require an `@@ companion` interface or type alias without runtime value meaning. Otherwise, leave the expression to ordinary checking.
7. Only after the complete supported path succeeds, call `c.symbolReferenced(root, ast.SymbolFlagsNamespace)`, cache the terminal symbol on the qualified expression, and return its existing synthetic companion type.

Failed probes do not mark the root or cache synthetic symbols. The ordinary checker remains responsible for diagnostics after a rejected probe. Repeated checking and semantic queries must reuse the same terminal identity without entering circular resolution.

### Runtime-property guard

Before each export-table step, inspect the container's effective runtime target. This includes alias targets and the `export =` target from `c.resolveExternalModuleSymbol`. Keep this inspection separate from export traversal. Resolving an alias for the guard must not discard the original container's own exports, and examining `export =` must not discard the original external module's type exports.

Apply the guard when the effective target satisfies:

```go
container.Flags()&(ast.SymbolFlagsValue&^ast.SymbolFlagsValueModule) != 0
```

This test includes merged functions and classes even when `ValueModule` is also set. Apply it at roots and intermediate containers, regardless of type-only imports or re-exports.

Compute `t := c.getTypeOfSymbol(container)`. If `IsTypeAny(t)` or `t == c.silentNeverType`, abandon fallback. Otherwise, use `c.getPropertyOfTypeEx(t, name, false, false)` for the next segment. If the property exists, abandon fallback for the whole expression and let ordinary checking preserve runtime precedence and type-only diagnostics.

### Operation state, emission, and errors

No new plan type or cache is planned. Use the existing symbol cache only after full qualified resolution succeeds. Operation selection remains transactional through the existing `results[node]` handling. Failed selection must not commit a rewrite.

The existing `callReceivers` scratch map can remain set after a failed probe, and `callFluent` can change outside rollback. Tests must inspect committed results rather than require these scratch maps to clear. Changing their lifecycle is outside scope.

The selected operation has no runtime companion receiver. Existing emit preparation and transformation must remove the erased qualified receiver while preserving real runtime uses and side-effect imports. If actual emission or execution shows that existing nil-receiver plans are insufficient, stop and request approval before expanding the emitter scope.

### Decisions and compatibility

Use a narrow pre-receiver resolver rather than global type-only member inclusion. Global inclusion can expose erased types as ordinary expression properties and does not preserve the type-only boundary.

Reuse the no-fallback resolver rather than duplicate its setup. This keeps speculative lookup free of diagnostics and reference marking, and preserves the existing property-key lookup policy.

Keep type-only behavior equal to named companions, as selected in the source design. This does not permit runtime classes or ordinary values through type-only paths. No migration, stored-data change, runtime API, or dependency change is required.

### Affected files

| File | Planned responsibility |
| --- | --- |
| `tsc/internal/checker/tsplus_names.go` | Tighten the optional-parent predicate and add qualified resolution. |
| `tsc/internal/checker/tsplus_members.go` | Preserve runtime value identity when resolving companion aliases. |
| `tsc/internal/checker/tsplus_property_keys.go` | Generalize the silent resolver and update its two value-only callers. |
| `tsc/internal/checker/checker.go` | Invoke the resolver before ordinary receiver checking. |
| `tsc/internal/checker/emitresolver.go` | Skip runtime import-reference marking for committed erased static receivers. |
| `tsc/internal/checker/tsplus_registry_test.go` | Assert that failed qualified probes do not cache symbols or mark root references. |
| `tsc/internal/tsplustest/companion_test.go` | Cover path resolution, precedence, shadowing, and rejection. |
| `tsc/internal/tsplustest/members_check_test.go` | Assert types, symbol identity, selected operations, and absent runtime receivers. |
| `tsc/internal/tsplustest/extension_emit_test.go` | Cover output, execution, emission modes, and declaration round trips. |
| `tsc/testdata/tests/cases/compiler/tsplusCompanionQualified.ts` | Add the compiler regression fixture. |
| `tsc/testdata/baselines/reference/` | Add only reviewed reference outputs for the fixture. |
| `docs/tsplus/reference.md` | Document qualified syntax, supported paths, and type-only boundaries. |

## Test plan

Use existing compiler test helpers and runtime execution patterns. Add failing regression cases before checker changes. A successful compile alone is insufficient for selection, precedence, cache, and emission cases.

| Area | Cases and required assertions | Requirements |
| --- | --- | --- |
| Basic resolution | Direct and nested namespace imports, namespace aliases, named export aliases, and ordinary barrels resolve the terminal companion. | R1.1–R1.2 |
| Type-only paths | Explicit type-only namespace imports and named, star, and namespace type-only re-exports support statics and calls. Ordinary runtime values and classes still produce type-only diagnostics. | R3.1–R3.4 |
| Merges and aliases | A merged re-export alias plus local namespace prefers a matching local companion, falls back to the alias target for a missing local name, and rejects unknown targets without synthetic caching. | R1.3–R1.4, R6.3 |
| Types and selection | Explicit and inferred generic arguments, contextual callback parameters, and static value/function reads select the expected operation without a runtime receiver. Missing statics and invalid arguments remain errors. | R2.1–R2.4 |
| Lexical precedence | Local runtime bindings shadow outer namespaces and companions. Value-bearing terminal declarations use ordinary checking. | R4.1, R4.6 |
| Runtime properties | Native members and merged variable/namespace object properties beat companion exports. Include merged function and class namespaces with both runtime flags and `ValueModule`, including a companion named `name` that collides with the function's runtime `name`. | R4.2–R4.3 |
| External runtime targets | CommonJS `export =` objects with companion typedef exports preserve runtime properties through ordinary and type-only paths. Exercise both root and intermediate containers, such as `P.X.someStatic` and `P.Sub.X.someStatic`. | R3.3, R4.2–R4.4 |
| Any-like containers | An `any`-typed merged value retains `any` for `P.X.someStatic` and selects no companion operation. Cover `silentNeverType` in a focused checker test if reachable, or record why it is not reachable in the fixture. | R4.5 |
| Unsupported uses | Untagged types, bare companion values, bracket access, writes, updates, deletes, and unsupported chains do not gain companion operations. Disabled tsplus retains ordinary behavior. | R5.1–R5.4 |
| Optional parents | Test `P.Monoid?.someStatic` and `P.Monoid?.()` with ordinary and type-only namespace imports, plus named `Monoid?.someStatic` and `Monoid?.()`. Assert ordinary diagnostics and no cached synthetic symbol. | R5.2–R5.3 |
| Semantic consistency | Query symbols silently before diagnostics, repeat checking, and fail overload selection. Assert stable companion identity, no circular resolution, and no committed failed rewrite in `results[node]`. | R6.1, R6.4 |
| References and helper compatibility | With `noUnusedLocals: true`, successful qualified uses reference the original root. Failed probes do not themselves reference it. Existing property-key tests retain their value-only behavior. | R5.5, R6.2–R6.3 |
| Emit and runtime | Exercise checked, direct, `noCheck`, and declaration modes. Execute representative CommonJS and ES module output, consume emitted declarations, and assert operation references without erased receiver evaluation. Preserve runtime namespace uses and explicit side-effect imports. | R7.1–R7.3 |
| Downstream | Compile the original fncts `number/instances.ts:9` call with the rebuilt compiler, without changing its namespace import or other fncts sources. | R7.4 |

## Implementation tasks

Work in order. Keep every box unchecked until its completion criteria and required validation pass. Preserve existing user edits in both repositories. If implementation requires excluded changes, stop and request scope approval.

- [x] 1. Add failing qualified-companion regressions before checker edits.
  - Add a minimal direct namespace call, nested static access, explicit type-only namespace use, and compiler fixture in the listed test files. Include generic inference and contextual callback types.
  - Run the focused tests and establish that failures demonstrate missing qualified lookup rather than unrelated fixture errors. Record the pre-fix result, but do not accept incorrect output as the final baseline.
  - Completion: The intended failures are established and named-companion control cases retain their behavior.
  - Requirements: R1.1–R1.2, R2.1–R2.3, R3.1.
- [x] 2. Tighten supported-use checks and generalize silent name resolution.
  - Add optional-parent regression cases for named and qualified companions before changing `tsPlusCompanionUse`.
  - Reject optional parents, retain expression-path guards, rename the no-fallback helper, and update both property-key callers with value meaning.
  - Completion: Optional uses retain ordinary diagnostics without synthetic caching, and existing property-key tests pass unchanged in behavior.
  - Requirements: R5.2–R5.3, R5.5, R6.3.
- [x] 3. Implement qualified path resolution and the checker entry point.
  - Resolve the root with combined value/namespace meaning, traverse merged own exports before aliases, and require a pure tagged terminal type. Add the hook before ordinary receiver checking.
  - Add regression cases for all ordinary and type-only export forms, lexical shadowing, merged aliases with local namespaces, and unknown targets.
  - Mark the original root and cache the terminal only after complete supported resolution.
  - Completion: The path and type tests pass, type-only runtime values remain errors, and terminal symbols match named-companion identity.
  - Requirements: R1.1–R1.4, R2.1–R2.4, R3.1–R3.4, R4.1, R4.6, R6.2–R6.3.
- [x] 4. Complete runtime-precedence guards and adversarial cases.
  - Inspect effective alias and `export =` runtime targets without discarding own exports or original-module type exports. Guard every root and intermediate export step, including type-only paths.
  - Add merged object, function, class, native-property, `any`, and CommonJS collision cases before completing each guard. Cover `silentNeverType` if reachable, or record the fixture limitation.
  - Completion: Runtime members win, ordinary type-only diagnostics survive collisions, and `any` accesses select no companion operation.
  - Requirements: R3.3, R4.2–R4.5.
- [x] 5. Complete semantic-state and rejection coverage.
  - Test silent queries before diagnostics, repeated checking, unused roots, failed probes, and failed overload selection. Inspect committed `results[node]`, not scratch-map cleanup.
  - Complete unsupported-use and disabled-tsplus cases from the matrix.
  - Completion: Query order does not change symbols or committed operations, failed probes leave no synthetic cache or probe-only reference, and unsupported forms retain ordinary behavior.
  - Requirements: R2.4, R5.1–R5.4, R6.1–R6.4.
- [x] 6. Complete emission, runtime, and declaration tests.
  - Extend existing checked, direct, `noCheck`, and declaration test patterns. Execute representative CommonJS and ES module output and declaration consumers.
  - Assert selected operation references, absent erased receiver evaluation, and retained runtime namespace and side-effect import behavior.
  - Completion: The emission matrix passes using existing nil-receiver plans without emitter architecture changes. Request approval if that assumption fails.
  - Requirements: R2.3, R7.1–R7.3.
- [x] 7. Document syntax and review compiler regression output.
  - Update `docs/tsplus/reference.md` with qualified statics/calls, nested paths, type-only parity, runtime precedence, and unsupported forms.
  - Run the focused checker, selection, emit, and compiler fixture tests. Compare local and reference baselines and accept only intended fixture changes. Audit requirement coverage against the test matrix.
  - Completion: Focused tests pass, reference documentation matches behavior, and all baseline changes are reviewed.
  - Requirements: R1–R6, R7.1–R7.3.
- [x] 8. Rebuild and validate against fncts without source changes.
  - Build the local compiler, explicitly select its binary, then run the containing repository's required build and affected-package tests in the order below.
  - Make sure that the original `number/instances.ts:9` call compiles without its missing-property or resulting implicit-`any` errors. Preserve the existing fncts edits.
  - Completion: Required commands pass with the rebuilt binary. If unrelated existing failures block validation, record them separately and leave this task incomplete rather than expand scope.
  - Requirements: R7.4.

## Validation commands

During implementation, run these focused tests from the containing fncts repository root:

```sh
go -C tsplus/tsc test ./internal/tsplustest
go -C tsplus/tsc test -run='TestLocal/tsplusCompanionQualified' ./internal/testrunner
```

Review generated files under `tsc/testdata/baselines/local/` against `tsc/testdata/baselines/reference/`. Do not accept unrelated baseline changes.

From the `tsplus` root, rebuild the compiler:

```sh
npx hereby build
```

From the containing fncts repository root, run the build before building test packages and running tests. Select the rebuilt binary explicitly so validation cannot silently use an older compiler:

```sh
FNCTS_TSC="$PWD/tsplus/built/local/tsc" pnpm build
FNCTS_TSC="$PWD/tsplus/built/local/tsc" pnpm build-pack && CI=1 pnpm --filter @fncts/base test run
```

## Risks and completion boundary

The main risks are bypassed runtime shadowing, ordinary values admitted through type-only paths, circular symbol resolution, stale synthetic caches, and committed rewrites after failed selection. The tests above target each boundary. The no-fallback helper must remain silent and free of reference marking for existing property-key callers.

The design assumes that existing synthetic types and nil-receiver operation plans can represent qualified companions without emitter changes. Actual output, execution, and declaration round trips must establish that assumption. Any required expansion beyond the listed scope needs user approval.

The compiler is a submodule, and existing fncts edits are not part of this work. No implementation tests, compiler rebuild, or fncts validation are complete merely because this spec exists.
