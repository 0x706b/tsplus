# Tasks: Close tsplus derivation gaps 1–3

Status: Implementation plan prepared for review. No implementation task is complete. This plan does not authorize compiler source edits, commits, or history rewriting.

Related documents: [Requirements](./requirements.md) and [Design](./design.md).

## Execution rules

Work in the order below. Each behavior-changing task starts with a minimal regression test, records the expected failure, implements its slice, and reruns the affected tests. Keep all task boxes unchecked until their completion criteria pass. Do not mark a test-first task complete merely because its new test fails as expected.

All paths and commands are relative to this compiler checkout. Use the existing Go test harness and Node runtime assertions. Do not add dependencies or a new testing framework. The Go test command compiles the affected packages before running them.

Before editing source, reread `AGENTS.md`, `CONTRIBUTING.md`, and [rebasing.md](../../rebasing.md), and inspect the working tree. Preserve existing user edits. No commit or history operation is part of this plan unless the user separately requests it. If commits are requested, functional changes must remain below the two fork-identity tip commits.

The route policy is fixed: ordinary runtime imports take precedence. Fallback requires `@@ location` or a matching `importMap` plus a proven non-barrel consumer route. Type-only-export and unknown routes cannot use fallback. Unknown provenance is a supported rejection, not an invitation to extend general type inference.

## 1. Literal synthesis

- [x] 1.1 Implement typed literal plans and emission.
  - Add focused tests in `tsc/internal/tsplustest/derivation_literals_test.go` for direct `true`, `false`, `null`, `1n`, `-1n`, `0n`, `42`, and `-42`, plus the mixed object from R1. Run them under CommonJS and ESNext and establish the current failures.
  - In `tsc/internal/tsplus/plans.go`, replace `Number bool` with the five-kind `DerivationLiteralKind`. Update all callers rather than retain a compatibility flag.
  - Update `tsc/internal/checker/tsplus_derivation.go` to read literal values, including boolean `Value().(bool)`, and bigint spelling with its `n` suffix. Keep the existing evidence/rule search ahead of structural cases.
  - Update `tsc/internal/transformers/tsplustransforms/evidence.go` to emit the five kinds, with minus-unary nodes around nonnegative number/bigint literals.
  - Test string/positive-number compatibility and in-scope implicit-null precedence. Parse emitted JavaScript for the negative-literal shape and return booleans from bigint runtime comparisons.
  - Complete when the new literal tests and existing structural derivation tests pass in both module modes and no `Derivation.Number` caller remains.
  - _Design: Sections 3–4, 10. Requirements: R1.1–R1.5, R7.1._

## 2. Symbol plan representation and local values

- [x] 2.1 Add owned property-key descriptors and operation traversal.
  - Add `PropertyKeyKind`, `DerivationPropertyKey`, and `Derivation.PropertyKey` in `tsc/internal/tsplus/plans.go` as specified in Design Section 3.
  - Clone descriptor values and member slices recursively. Extend `TestPreparedFileOwnsPlans` in `tsc/internal/tsplus/metadata_test.go` for both original-plan and retrieved-plan mutations in nested evidence and auto arguments.
  - Extend `NodePlan.ReferencedOperations` for exported keys with `AnnotationDerive`. Test local/well-known non-operations, nested/auto exported keys, coexistence with rule/lazy operations, and immediate iterator termination.
  - Complete when the plan tests pass and no mutable descriptor/member storage is shared across prepared plan reads.
  - _Depends on: 1.1. Design: Sections 3, 6.5. Requirements: R4.2–R4.4._

- [x] 2.2 Derive local constant and well-known symbol keys end to end.
  - Add `tsc/internal/tsplustest/derivation_symbol_keys_test.go` with lexical/module constants, `Symbol.iterator`, mixed string/symbol properties, and `noUnusedLocals`. Establish failures before source changes.
  - Add `tsc/internal/checker/tsplus_property_keys.go` for key identity and scope resolution. Reuse the existing property name-type machinery and fallback-free name resolver.
  - Integrate the helper into object synthesis in `tsplus_derivation.go`; resolve the key before deriving its value and attach the descriptor to the child plan. Keep the no-index guard.
  - Add computed-key emission in `evidence.go`. For local keys, visit the original validated root identifier so any already-selected `LocalAlias` is honored. Do not create `implementation` thunks or new aliases merely for keys. Preserve the string-key and computed `"__proto__"` paths.
  - Add a function-local implicit-key regression combining `Derive<typeof key>()` with `Derive<{ [key]: "x" }>()` in both request orders. The generated key and the renamed declaration must still refer to the same symbol.
  - Extend selected-plan reference marking for local key roots, including auto evidence. Do not mark speculative candidates or enroll key roots as implicit-evidence aliases.
  - Add root/dependency failures for shadowed constants, shadowed global `Symbol`, escaped local keys, direct before-declaration use, initialization-time use, and same-file `declare const`. Use the key-specific eager-initialization check from Design Section 5.3, not the ancestry-only `tsPlusInitializing` helper. Include a success case where the key is a completed earlier constant in the same variable statement.
  - Replace the old `TestTsPlusDerivationFailures/symbol-property` expectation only after its supported case has a runtime success test.
  - Complete when both module modes preserve actual symbol identity, `noUnusedLocals` passes, and negative cases report only the expected derivation errors.
  - _Depends on: 2.1. Design: Sections 5, 7, 9. Requirements: R2.1, R2.5–R2.7, R3.1–R3.5, R3.9, R3.12, R4.4, R7.1–R7.3._

- [x] 2.3 Support same-file namespace and class roots.
  - Add tests first for exported namespace chains and static readonly class keys, both directly named from an enclosing scope and accessed through a lexical root.
  - Extend the key helper to reconstruct namespace/class ownership, record actual runtime export names, and validate each member. Use symbol identity, not spelling or an `ExportValue` flag on the wrong symbol.
  - Apply silent accessibility checks and reject unsupported private identifiers, nonstatic/inaccessible members, unexported namespace segments, shadowed roots, and ambient namespace/class paths. Use the existing declaration-order check and the key-specific eager-initialization check.
  - Add a success test for `C.key` derivation inside an ordinary class method, alongside rejection of direct eager class/static-key initialization use. Cover deferred instance-field use and eager immediately invoked functions without treating every class descendant as initialization.
  - Test `noUnusedLocals` for namespace/class roots. Preserve deferred-function semantics and do not add whole-program initialization analysis.
  - Complete when same-file paths preserve identity in both module modes and root/dependency negative fixtures have no unrelated diagnostics.
  - _Depends on: 2.2. Design: Sections 5.3–5.4, 7. Requirements: R2.3–R2.4, R3.2–R3.6, R3.9, R3.12, R4.4, R7.1, R7.3._

## 3. Cross-file symbol values and route policy

- [x] 3.1 Support exported constants through ordinary runtime imports.
  - Add multi-file CommonJS/ESNext tests for a relative-imported exported constant without `@@ location` or `tsPlusConfig`, a renamed export, a module-scope alias export, and an existing namespace import. Confirm current failures.
  - Classify actual import declarations and binding meanings from `file.Imports()`. Do not treat `import type`, type-only bindings, import-type nodes, or export declarations as ordinary runtime routes. Permit side-effect and non-type-only namespace imports.
  - Resolve the candidate module, validate runtime export identity with the key-specific predicate, and create an `AnnotationDerive` operation with its actual exported name and nonempty consumer module specifier.
  - Visit exported key operations in `prepareTsPlusExportReferences`. Add runtime-only matching for keys while preserving the existing permissive matching of unrelated operations. Do not rely on export preparation to validate a missing export.
  - Emit exported computed keys through `tx.namespace(op.Location)` plus the actual export name. Use bracket access for nonidentifier names. Reuse a small member-access helper in `fluent.go` without extracting a new general external-reference abstraction.
  - Test an unexported cross-file key and a module that exposes the key only through a type-only alias. Confirm that ordinary extension import behavior does not change.
  - Complete when generated imports load the correct runtime symbol in both module modes, prepared operations retain the chosen route, and the existing relevant derivation/extension tests pass.
  - _Depends on: 2.3. Design: Sections 6.1–6.2, 6.5, 7. Requirements: R2.2, R2.4, R3.7, R3.12, R4.1–R4.2, R4.5, R7.1, R7.3._

- [x] 3.2 Implement the conservative consumer-route proof with annotated fallback.
  - Add fixtures first for explicit `Derive<T>()` from a defining module, a direct `import type`, and named/star/transitive type-only barrels, all with a candidate `@@ location`. Include barrels that export only `T`, not the key itself.
  - Implement the `clear`, `type-only-export`, and `unknown` result locally in `tsplus_property_keys.go`. Recover only exact explicit type origins through direct references and non-transforming nongeneric aliases. Inspect consumer-side alias/export edges before they collapse to the defining symbol.
  - Distinguish import-only edges from type-only re-export barriers. Return unknown for untraced generic/mapped transformations, inferred targets, unresolved/cyclic alias paths, and dependencies without an exact syntax origin.
  - Do not scan unrelated imports as a blanket veto. Test that an unrelated imported type-only barrel does not block a clear direct route.
  - For a clear route, validate the root's `@@ location` against an existing program module and matching runtime export, then create the key operation. Make the proof observable through a successful annotated fallback, not only through rejection tests that already pass without fallback support.
  - Test that a separate ordinary runtime import permits derivation even when the type route is blocked or unknown. Blocked/unknown cases without that route must reject before attempting a fallback.
  - Complete when clear annotated fallback succeeds, blocked/unknown annotated fallback fails, and the three-state policy is covered without adding provenance fields to general checker types or changing inference.
  - _Depends on: 3.1. Design: Sections 6.3–6.4. Requirements: R2.2, R3.8, R3.10, R3.12–R3.13, R4.2, R4.5–R4.6, R7.3._

- [x] 3.3 Add import-map fallback and complete location failure coverage.
  - Add fixtures first for a matching `importMap`, a missing map entry, no mapping configuration, an unresolved annotated location, and a location that exports only a type alias for the key.
  - For clear consumer routes with no annotated root location, call the existing host mapping API under the enabled-tsplus and nonempty-`TsPlusConfig` guards. Reuse the module/runtime-export validation from 3.2 before creating the operation.
  - Keep a valid explicit mapping even if its output text equals the input path. Reject an unconfigured raw path rather than comparing strings to guess provenance.
  - Add assertions that `@@ location` and `importMap` do not bypass either a type-only barrel or unknown transformed request. Cover root `TS60000` and dependency `TS60001` failures without leaking mapping diagnostics into these fixtures.
  - Leave `Program.TsPlusImportLocation` and its unrelated callers unchanged. Resolve only existing program modules through the established resolver/host APIs.
  - Complete when valid direct fallback requests succeed, all blocked/unknown/missing routes fail as specified, and a separate runtime import still permits the same symbol identity.
  - _Depends on: 3.2. Design: Sections 6.3–6.5, 9. Requirements: R2.2, R3.8, R3.10, R3.12–R3.13, R4.2, R4.5–R4.6, R7.3._

- [x] 3.4 Complete cross-file member paths and declaration consumers.
  - Add tests first for imported namespace chains and static readonly class keys, renamed barrel exports of their roots, and a namespace member re-exported directly as a top-level value.
  - Extend root/leaf export selection and retain only the remaining validated `Members`. Do not add syntactic `namespacePath` a second time during emission.
  - Test same-file/cross-file runtime namespace exports and failure of unexported namespace segments or inaccessible class members. Include renamed/string-literal exported names where supported by the source syntax.
  - Add declaration emit and consumer round-trip tests, with `RemoveComments` both disabled and enabled. Permit external `.d.ts` value contracts while retaining rejection of same-file ambient bindings.
  - Assert computed key syntax, runtime identity, selected export names, and operation/import tracking rather than merely successful compilation.
  - Complete when all supported constant/namespace/class paths and declaration consumers pass in both module formats and no invalid member path reaches emit.
  - _Depends on: 3.3. Design: Sections 5.3, 6–7, 10. Requirements: R2.2–R2.4, R3.6–R3.7, R3.9, R3.11–R3.12, R4.2–R4.3, R7.1, R7.3._

## 4. Index rule action

- [x] 4.1 Transform index signatures into required key/value tuple entries.
  - Add `tsc/internal/tsplustest/derivation_index_test.go` with an `Evidence<index>` provider and independent key/value evidence. Establish the current failure of the new action.
  - Add `case "index"` in the existing action switch in `tsplus_derivation.go`. Use `getIndexInfosOfType`, required `key`/`value` property symbols with resolved types, `newAnonymousType`, and `createTupleType` as specified in Design Section 8.
  - Test template literal, string, number, and multiple index signatures. Distinguish key evidence so that widening a template literal key to `string` fails the test. Test entry count, key/value pairing, and required properties, not only invocation of a provider returning `any`.
  - Test a no-index target with another applicable fallback so that nonmatching `index` behavior is observable independently of derivation failure.
  - Complete when both module formats receive the expected tuple shape and the rule does not match types without index information.
  - _Depends on: 1.1. Design: Section 8. Requirements: R5.1–R5.5, R7.1, R7.4._

- [x] 4.2 Verify index failures and preserve rule-selection behavior.
  - Add tests for absent key/value evidence, a higher-priority existing provider/rule, and an unassignable provider return. Preserve the existing inference fallback and diagnostics rather than add special index behavior.
  - Test the required template-index object without an applicable rule at the root and as a dependency. Keep the structural object no-index guard unchanged.
  - Rerun existing `_`, `[]`, `|`, and `&` action tests. Make sure mixed named/indexed types do not acquire an invented merge or key-wrapper policy.
  - Complete when the new failures produce the expected diagnostic sets and existing rule action, priority, dependency, and assignability tests remain green.
  - _Depends on: 4.1. Design: Sections 8–10. Requirements: R5.6–R5.7, R6.1–R6.3, R7.4._

## 5. Reference and final verification

- [x] 5.1 Document the feature and finish focused regression verification.
  - Update `docs/tsplus/reference.md` with `index`, its required key/value tuple input, nonmatching behavior, and the need for independent key/value evidence. State that object synthesis still rejects index-bearing types without an applicable provider or rule.
  - Document the five literal kinds and supported symbol roots, runtime-export restrictions, same-file ambient rejection, direct type-only import distinction, explicit route requirement, and fail-closed unknown-provenance limit. Do not claim arbitrary mapped/inferred fallback support.
  - Audit the matrix in Design Section 10 against test names. Fill only missing cases within this scope, including both module formats, `noUnusedLocals`, root/dependency failures, declaration `RemoveComments`, `__proto__`, export aliases, and iterator/clone coverage.
  - Run the commands below, inspect failures, and rerun after in-scope fixes. Do not mark this task complete while required checks are blocked or failing.
  - Complete when the targeted suites and format check pass, every requirement has test or reference coverage, and the diff contains no excluded fncts or general-inference work. Record any checks that could not run instead of reporting them as passed.
  - _Depends on: 3.4, 4.2. Design: Sections 9–12. Requirements: R1–R7._

```sh
go -C ./tsc test ./internal/tsplus/... ./internal/tsplustest/...
npx hereby check:format
```

If validation needs a compiler binary, run `npx hereby build` separately. The Go tests do not require that binary. No downstream fncts/schema/typelevel build is part of this scoped change.

## Requirement coverage

| Requirement group | Main tasks |
| --- | --- |
| R1: Literals and precedence | 1.1, 5.1 |
| R2: Symbol identities and key compatibility | 2.2–2.3, 3.1, 3.3–3.4, 5.1 |
| R3: Unavailable keys, route limits, and diagnostics | 2.2–2.3, 3.1–3.4, 5.1 |
| R4: Imports, declarations, reference tracking, compatibility | 2.1–2.3, 3.1–3.4, 5.1 |
| R5: Index rule input and selection | 4.1–4.2, 5.1 |
| R6: Structural rejection and old rule actions | 4.2, 5.1 |
| R7: Regression coverage, reference, branch discipline | Execution rules and 1.1–5.1 |

## Planning validation

The plan sequences testable slices rather than require a single large checker rewrite. Sections 3 and 4 can be implemented independently after their stated prerequisites, but they touch the same derivation file and must not be assigned to concurrent writers in one checkout.

Read-only design and coverage reviews completed. The plan includes the alias-handling and deferred-initialization regressions identified during review. A follow-up review of the corrections found no remaining issues.

No implementation, build, test, commit, or branch-history operation ran during task preparation. All implementation boxes remain unchecked.
