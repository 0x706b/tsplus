# ts-plus port: P0 compatibility and test foundation

## Scope and status

P0 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) establishes compatibility obligations and executable test infrastructure. It adds **no language implementation or compiler integration hooks**. P1–P14 remain separate work.

- Source patch: `bfd90645cf`, parent `87aa917bef`.
- Target baseline: `6161772c1370bdd4a82f808e6823bd755eb1870d`.
- [Source-file, diagnostic, and feature ledger](../../source-inventory.md): all 34 production files assigned to steps or explicit exclusions, all 37 added diagnostics assigned to negative tests, all feature-matrix rows assigned to checking/runtime/declaration/editor/project tests.
- The three prohibited source bugs have minimized executable regression contracts, with positive controls for lazy conversion and stack-safe tail recursion. They began as opt-in contracts at P0. P6/P7/P10 have now promoted all of them into default coverage; the opt-in flag has been removed. See [P10](../step-10/implementation.md) for the completed tail-recursion subset.

## Compatibility contract

Selection must preserve the source's ordering unless the plan approves a correction:

1. Real properties and native call signatures win. Fluent members are direct-call callees, not automatically first-class bound methods.
2. Register every program file, not only explicitly imported implementation files. Visit files in stable program order and categories within each file. Preserve declaration order, priority ordering within a target, and insertion-order ties.
3. Global aliases are last-write-wins; real local bindings shadow them. Implicit search selects the nearest/first eligible value, rather than inventing global ambiguity resolution.
4. Macro identity comes from resolved declaration tags, not spelling. Renamed annotated imports remain macros; unrelated same-spelled functions do not.
5. Checking selects implementations once; emit and services consume that selection and provenance. Do not re-resolve a name during emit.

All compatibility decisions at the end of the port plan apply: normal/default libraries and complete disabled mode; getter/rule-result validation; source-order once-only runtime evaluation; validated mapping syntax; rejection of extension writes; explicit single-file transpile opt-out; semantic declaration comments even under `removeComments`; optional-chain guards; conservative tail-recursion validation; rejection of Node transformers; safe rename only; symmetric operator references. The ledger identifies their test obligations. Excluded source maintenance/build churn is not part of compatibility.

## Executable infrastructure

Paths below are relative to `typescript-go/`.

| Layer | Tests/assets | Assertions |
|---|---|---|
| Compiler snapshots | `tsc/testdata/tests/cases/compiler/tsplusOrdinaryBaseline.ts` and six reference baselines | Ordinary generic inference, symbols, JavaScript and consumable declarations in CommonJS/ESM; an expected assignment error verifies `Box<number>` does not degrade to `any`. |
| Full-program runtime and declarations | `tsc/internal/tsplustest/compiler_test.go`, `TestOrdinaryRoundTrip` | Eight combinations: CommonJS/ESM × checked/direct/noCheck/declaration-only. Execute emitted JS, assert result and evaluation count, then check a consumer with only producer `.d.ts` files. No producer `.ts` is available to the consumer. |
| Editor | `tsc/internal/fourslash/tests/tsplusOrdinaryBaseline_test.go` | Contextual callback parameter and instantiated result hover **before** requesting diagnostics, then no errors. |
| Virtual project filesystem | `tsc/internal/tsplustest/project_test.go` | Dependency type mutation/restoration and option-only mutation. Compare expected diagnostic codes and emitted JS/declarations with a fresh session after each mutation. |
| Semantic regression contracts | `tsc/internal/tsplustest/testdata/`, `TestSemanticRegressions` | Diagnostic/runtime expectations below; all run by default after P6/P7/P10. |
| Source observations | `tools/scripts/tsplus/source-observations.mjs` | Compile isolated fixtures with an explicitly supplied source compiler; collect types, diagnostics, runtime and declaration-consumer diagnostics. Observations are not target goldens. |
| Inventory validation | `tools/scripts/tsplus/check-inventory.mjs` | Compare documented production files and diagnostic IDs with the pinned source git diff. |

The full-program harness explicitly sets `SingleThreaded: false`, uses two producer files, protects parallel emit writes, and fails if embedded libraries or Node.js are unavailable. This is infrastructure, **not yet proof of ts-plus checker isolation**: P1/P12 must add simultaneous distinct checker acquisitions and feature-specific invalidation/cancellation tests. The source observer has bounded child-process execution and cleans temporary files; it deliberately reports source bugs instead of asserting them as correct.

### Fixture classification

The larger source workspaces mix runnable examples, type-only examples, negative tests, incomplete implementations and reproductions. Do not compile a whole workspace and treat its output as a golden. Representative inspected seeds:

| Source paths (relative to `tsplus/`) | Classification and use |
|---|---|
| `effect/packages/package1/src/prelude/pipeable/pipeable-overload.ts` | Valid type-check candidate; ambient `t` makes it unsuitable as a runtime oracle. Minimize overload declarations and supply runtime values. |
| `effect/packages/package1/src/prelude/pipeable/pipeable-dep-arg.ts` | Dependent generic constraint / Pipeable macro seed; requires the ts-plus library. Not independently runtime-verified. |
| `effect/packages/package1/src/lazy.ts` (final two calls); `src/index.ts` (annotated errors); `src/union-inheritance.ts` (annotated errors) | Expected-error examples. Preserve `@ts-expect-error` or isolate diagnostics. The latter two paths are within the same package1 directory. |
| `effect/packages/package2/src/globals.ts` | External global positive and expected-error examples together; depends on the configured project/library. |
| `effect/packages/package2/src/derivation/auto.ts` (final expected-error calls) | Expected-error auto derivation seeds; do not turn them into zero-diagnostic requirements. |
| `effect/packages/package2/src/derivation/{refinement,show,guard}.ts` | Incomplete runtime implementations containing `throw new Error("Not Implemented")`; type-oriented seeds only. |
| `testing/packages/demo/src/{pipeable-type-node,operator-repro,bug-constant}.ts` | External-library-dependent examples/reproductions; ambient/global dependencies prevent standalone runtime use. Names alone are not verified source failures. |
| `effect/packages/package1/src/{export-bug,import-bug,symbol-bug}/` and `rename-bug.ts` | Reproduction seeds needing individual verification; not accepted positive runtime oracles. |

Only the following minimized fixtures have been executed in isolation. Other examples remain **unverified**, not implicitly valid. The minimized snippets come from the documented pipeable, lazy-overload and tail-recursion counterexamples, rather than copying entire dependency-heavy workspaces.

| Fixture under `tsc/internal/tsplustest/testdata/` | Classification | Intended target result | Owner |
|---|---|---|---|
| `ordinary.ts` | Valid control | `Box<number>`, runtime `{ value: 3 }`, consumable declaration | P0 |
| `pipeable-multiple-self.ts` | Prohibited source bug; target expected error | TS50016 for a returned call signature with two parameters; an unrelated missing-property error does not satisfy the contract | P6 |
| `lazy-rejected-overload.ts` | Prohibited source bug | No diagnostics, runtime `"number"`; rejected lazy candidate leaves no conversion | P7 |
| `lazy-selected-overload.ts` | Valid positive control | No diagnostics, runtime `"function"`; a selected lazy candidate still wraps | P7 |
| `tailrec-bare-reference.ts` | Prohibited source bug | No diagnostics, runtime `0`, not `3` | P10 |
| `tailrec-deep.ts` | Valid positive control | No diagnostics, 100,000 tail calls return `0` without stack overflow | P10 |

### Source execution evidence

Source checkout HEAD was `f2c271eec1e265ed2f35b5b8515d5ea36e0e61ff`; its `src/` tree has no diff from `bfd90645cf`. Rebuilt with `node_modules/.bin/hereby local` (not an assumed pre-existing artifact), compiler version `6.0.0-dev`. The observer supplies an explicit temporary mapping config because annotated declaration emission otherwise throws on unmapped paths. This verifies the pinned **compiler source tree**, not identity of the entire repository commit.

Observed results with that build:

| Fixture | Source diagnostics | Source result type | Source runtime | Declaration consumer diagnostics |
|---|---|---|---|---|
| ordinary | none | `Box<number>` | `{ "value": 3 }` | none |
| pipeable-multiple-self | none | `number` | `NaN` | none |
| lazy-rejected-overload | none | `string` | `"function"` | none |
| lazy-selected-overload | none | `string` | `"function"` | none |
| tailrec-bare-reference | none | `number` | `3` | none |
| tailrec-deep | none | `number` | `0` | none |

The source observer serializes `NaN` as `{ "nonFinite": "NaN" }`, not JSON's ambiguous `null`. Correct target behavior differs intentionally in the three prohibited cases. Existing upstream Go behavior can already satisfy the shallow tail/lazy-negative outcomes without implementing either feature; the lazy-positive and deep-recursion controls prevent mistaking that for feature support.

## Commands and validation

Run from `typescript-go/`. The target selects Go 1.27 automatically with `GOTOOLCHAIN=auto`; Node.js is required for runtime tests. No npm dependencies are needed for these focused commands.

```sh
# Verify the compatibility inventory against the sibling source checkout.
node tools/scripts/tsplus/check-inventory.mjs --source ../tsplus

# Ordinary TS foundation: runtime, declaration consumers and virtual projects.
go -C tsc test ./internal/tsplustest -count=1 -v

# Compiler/type/symbol/declaration snapshots and editor requests.
go -C tsc test ./internal/testrunner -run='TestLocal/tsplusOrdinaryBaseline' -count=1
go -C tsc test ./internal/fourslash/tests -run='TestTsPlusOrdinaryBaseline$' -count=1

# Run with race instrumentation, including the explicitly multithreaded harness.
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race ./internal/tsplustest -count=1

# Semantic regression contracts, promoted to default coverage by P6/P7/P10.
go -C tsc test ./internal/tsplustest -run TestSemanticRegressions -count=1

# Observe a freshly built source compiler; not a target success gate.
(cd ../tsplus && node_modules/.bin/hereby local)
node tools/scripts/tsplus/source-observations.mjs --compiler ../tsplus/built/local/typescript.js
```

Compiler baselines were generated by the normal Go compiler runner and reviewed before copying only the six `tsplusOrdinaryBaseline*` files from `baselines/local/compiler` to `baselines/reference/compiler`. Regenerate/review through that runner; do not hand-maintain emitted output. Runtime assertions compare semantics rather than generated names or whitespace.

Focused baseline, runtime/declaration, editor and project checks pass on the pinned target, as does the race-instrumented foundation suite. Target `dprint` formatting checks pass for the added Go and tool files (after `npm ci --ignore-scripts` for formatter dependencies). At P0, semantic contracts were deliberately skipped by default and the explicit feature-gate run failed on missing pipeable/lazy support and the deep-recursion control. P6/P7/P10 have since implemented and enabled these contracts by default. No full compiler suite, distribution build, performance threshold, or feature-specific race/cancellation coverage is claimed by P0. Extend the baseline suite rather than replacing ordinary TypeScript behavior as implementation proceeds.
