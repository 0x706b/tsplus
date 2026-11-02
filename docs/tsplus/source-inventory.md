# P0 source inventory and compatibility/test mapping

Inventory of `tsplus` git diff `87aa917bef..bfd90645cf`: 174 files, including 34 `src/`, 94 `effect/`, 20 `testing/`, and 26 other files. No upstream `tests/` changes. All paths in the tables are relative to the source `tsplus/` checkout. Step numbers refer to the [port plan](../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md).

This is the implementation/test obligation ledger, **not a claim that all assigned features are implemented**. [P0 results and commands](implementation/step-0/implementation.md), [P1 metadata/result ownership contracts](implementation/step-1/implementation.md), and [P2 annotation extraction/validation](implementation/step-2/implementation.md) distinguish executed checks from future language-feature work. Source behavior is specified in the [overview](../../../tsplus/docs/tsplus/README.md) and chapters 01–05.

## Every production source file assigned

Paths below relative to `tsplus/`; semicolons separate files. Multiple steps indicate shared hooks, not independent implementations.

| Source patch files | Assignment and test obligation |
|---|---|
| `src/compiler/parser.ts` | P1/P2 annotation records, validation, ownership; P3 external injection; P12 reusable parse state. Parser diagnostics, multiple comments/declarators, namespaces, repeat parse and project overlays. |
| `src/compiler/commandLineParser.ts` | P3 options, libs, config; P13 reject transformer option. Unset/false/empty lib, inheritance, noLib, opt-in config. Source appends tsplus to config lib unconditionally; intentionally do not copy. |
| `src/compiler/program.ts` | P1/P3/P5/P9/P12 program inputs and emit lifecycle; P13 reject Node plugins. Direct/noCheck/declaration-only emit and metadata isolation. |
| `src/compiler/checker.ts` | P1/P4–P8/P10–P12 checker semantics and selections; test each feature matrix row below, including cancellation and independent checkers. |
| `src/compiler/types.ts` | P1 semantic records and checker APIs; P2/P3 metadata/options; P4–P11 feature contracts; P12 isolation. Verify provenance, signatures and no shared checker-owned types. |
| `src/compiler/diagnosticMessages.json` | P2 generated registration, feature diagnostics P6–P8/P10 (individual ledger below). |
| `src/compiler/builderState.ts`; `src/compiler/watch.ts`; `src/compiler/utilitiesPublic.ts`; `src/services/documentRegistry.ts` | P12 invalidation/watch, options-aware parse reuse; compare reused with fresh snapshots after source/metadata/options/package changes; check distinct projects. |
| `src/compiler/utilities.ts` | P1/P2 annotation helpers, P4 globals/name resolution, P5/P9 emitted imports; P11 navigation. Test globals shadowing and declaration retention. |
| `src/compiler/factory/nodeFactory.ts`; `src/compiler/factory/utilities.ts` | P1/P5/P6/P8/P9/P10 synthetic AST/signatures and emit support; test provenance, import survival and source maps, no shared AST mutation. |
| `src/compiler/transformers/tsplus.ts` | P5–P8 selected-operation, derivation and macro JS lowering. Runtime order, once-only evaluation, optional chaining, macros and traces. |
| `src/compiler/transformers/tsplusDeclaration.ts`; `src/compiler/transformers/declarations.ts` | P9 declaration metadata and independent declaration-only emit. Producer/consumer, removeComments, repeat/parallel emit. |
| `src/compiler/transformers/tailRec.ts` | P10 validated tail recursion; runtime bare-parameter, parallel assignment, nested loop and rejected unsafe forms. |
| `src/compiler/transformers/utilities.ts`; `src/compiler/transformers/module/module.ts` | P5/P6/P8/P9 generated names, imports, module and declaration transforms. ESM/CJS, collisions, local aliases, import elision. |
| `src/compiler/executeCommandLine.ts` | P2 explicit safe JSDoc extraction; source changes CLI to ParseAll, target need not mirror global mode. Ordinary TS parser regressions and diagnostic collection. |
| `src/compiler/hashing.ts` | P13 explicitly excluded: no compiler callers, not a port dependency. |
| `src/compiler/tsconfig.json` | Exclude formatting-only trailing comma; target build managed independently. |
| `src/lib/libs.json`; `src/lib/tsplus.d.ts` | P3 library loading, P13 bundled assets; test enabled/disabled, noLib, duplicate and explicit-empty. |
| `src/services/completions.ts`; `src/services/documentHighlights.ts`; `src/services/findAllReferences.ts`; `src/services/goToDefinition.ts`; `src/services/services.ts`; `src/services/signatureHelp.ts`; `src/services/symbolDisplay.ts` | P11 LS implementations, P1 provenance and P12 checker lifetime; fourslash/API completion, signature, hover, definition, references/highlights, safe rename before diagnostics and after edits. |
| `src/server/protocol.ts` | P13 exclude unused `TransformerImport` import; no separate source diagnostic transport; P11 use Go LS/LSP rather than TS protocol. |
| `src/tsc/_namespaces/ts.ts`; `src/tsc/tsconfig.json` | P13 target build integration rather than copying TS namespace/project references; include generated assets, exclude obsolete build layout. |

Other changes: `effect/` and `testing/` are unverified example inputs (not production or conformance tests); `Herebyfile.mjs`, package files, `scripts/configurePrerelease.mjs`, `pack.sh` are P13 target-build/attribution considerations, not copied TS build scripts; `.github/`, `.vscode/`, `.gitignore`, `.gitpod.yml`, `.npmignore`, `utils/rebase.sh` are excluded fork maintenance/editor/packaging policy. Distribution naming deferred.

## 37 source diagnostics: target mapping and minimum negative test

All 37 messages are registered through P2's normal generator with the source IDs, after a collision check. Annotation-form/export/auto-order producers are implemented in P2; the remaining semantic producers stay assigned below. Recheck collisions when updating the target. Source wording is retained (50024 has an unmatched quote). Target-only message 50025 describes the `tsPlusEnabled` option in help; it is not an error. P3 adds error 50100 for invalid/missing external inputs, unsupported maps, missing import mappings, and the restricted-transpile boundary, plus help messages 50101–50102 for the input options.

| Code | Meaning | Owner; negative test |
|---|---|---|
| 50000 | recursive call not tail position | P10 non-tail self-call |
| 50001 | recursion crosses function boundary | P10 nested-function call |
| 50002 | tailRec parameter destructuring | P10 destructured parameter |
| 50003 | invalid tailRec declaration | P10 unsupported declaration |
| 50004 | any/never lazy value | P7 eager any and never arguments |
| 50005 | Pipeable macro outside variable declaration | P8 macro invalid placement |
| 50006 | malformed static annotation | P2 missing target/name |
| 50007 | malformed fluent annotation | P2 missing target/name or priority syntax |
| 50008 | malformed getter annotation | P2 missing target/name |
| 50009 | malformed operator annotation | P2 missing target/symbol |
| 50010 | malformed type annotation | P2 missing target |
| 50011 | malformed unify annotation | P2 missing target |
| 50012 | malformed index annotation | P2 missing target |
| 50013 | malformed companion annotation | P2 missing target |
| 50014 | malformed macro annotation | P2 missing name |
| 50015 | identity macro spread | P8 spread argument |
| 50016 | invalid pipeable declaration | P6 invalid curried shape including multiple/rest self parameters |
| 50017 | malformed pipeable annotation | P2 missing target/name |
| 50018 | pipeable/fluent disagreement | P6 incompatible corresponding declarations |
| 50019 | fluent receiver rest | P6 rest receiver |
| 50020 | pipeable first parameter rest | P6 rest self parameter |
| 50021 | extension not exported | P2 unexported declaration, later export-list does not count |
| 50022 | relative global import | P4 relative module path |
| 50023 | invalid nominal derive tag | P2 invalid derive type payload |
| 50024 | malformed no-inherit tag | P2 missing typename |
| 51000 | Bind outside Do | P8 standalone bind |
| 51001 | source bound-value extraction's misleading flatMap message | Retained message, deliberately superseded by accurate map error 51002; composition flatMap failure uses 51004. P14 coverage records both tests. |
| 51002 | no map | P8 Do missing suitable map |
| 51003 | Do without bound value | P8 empty/plain Do |
| 51004 | operation cannot handle all types | P8 incompatible effect types |
| 51005 | Do argument not arrow | P8 non-arrow callback |
| 60000 | no derivation rule | P7 missing evidence |
| 60001 | missing implicit suggestion | P7 unsatisfied dependency |
| 60002 | cyclic derivation requires lazy rule | P7 cycle without lazy fixed point |
| 60003 | derivation failed | P7 failed derivation explanation chain |
| 60004 | derivation explanation | P7 nested derivation chain |
| 60005 | non-derived parameter follows derived | P2/P7 invalid auto ordering |

P3 implements malformed external JSON/unsupported mapping diagnostics, missing mapping diagnostics (for P5 emitter consumers), and enabled/omitted restricted-transpile diagnostics (moved forward from P5). P6 implements invalid getter arity and unsupported extension reference/optional-chain diagnostics using ordinary arity/read-only/member errors and the generated invalid-input message; it also produces the source pipeable/rest/agreement diagnostics. P7 implements invalid instantiated regular/lazy rule results and unsafe lazy/parameter-property-initializer captures through TS50100, as well as the source lazy/derivation messages. P8 implements unsupported macro/Do/continuation/trace forms through TS50100, plus TS50005/50015 and the Do diagnostic family; bound-value extraction reports the accurate map diagnostic TS51002 instead of the source's misleading flatMap message. P10 implements the tail-recursion source diagnostic family and uses TS50100 for unsupported frame/capture/cleanup/declaration/control-flow forms; see its [implementation record](implementation/step-10/implementation.md). P11 rejects unsafe rename through the existing LS/LSP rename error, rather than adding a compiler diagnostic. [P13](implementation/step-13/implementation.md) adds target-only TS50104 for configured Node transformers and TS50103 for option help, through the normal diagnostic generator. Nonempty lists block checked/direct/noCheck/forced/declaration-only emit and both transpile APIs; no plugin bridge is provided.

## Feature matrix: compatibility and tests

Each entry also needs P1 selection/provenance and P12 fresh-vs-reused validation; P14 integrates execution and measures regressions. [P6's implementation record](implementation/step-6/implementation.md) maps the completed member/call/index/operator/pipeable/unification checking and lowering to executable checker, runtime, declaration-consumer, cache-replay, and race tests. [P8's implementation record](implementation/step-8/implementation.md) covers macro generation/optimization, Do/Bind, traces, and macro import hygiene. [P11's implementation record](implementation/step-11/implementation.md) covers editor preparation, completions/display, original definitions, semantic references/highlights, and rename safety. Project mutation/invalidation validation retains P12 ownership.

* Tags/primitives/inheritance/no-inherit, companions and global imports: P2–P4, P6, P9/P11. Test file-outer/category-inner registration, priorities and insertion ties, union common/intersection combined tags, local shadowing, last global alias wins, relative global rejection. Include unimported program files. Source specs 01:101-161, 02:23-84.
* Fluent/getter/static/call: P5–P6, P9/P11. Test native property/call precedence, direct-callee-only fluents, receiver generic inference and predicates, getter arity, backing declarations and emitted alias. Two-package JS/declaration runtime with no producer source. `02-extension-resolution.md:85-121`.
* Index/operator: P6, P9/P11. Test first-index probe then native fallback, left then right operator priority without swapping, diagnostics corrected, references/highlights symmetric. Diagnose extension-backed writes/delete/update including loop/destructuring targets; native writes remain native. `02-extension-resolution.md:122-135`.
* Pipeable signatures/generation and union unification: P6/P8/P9; check generic constraints, fluent agreement and data-first priority; reject multi-self and rest rather than snapshot's forwarding bug; test selected constituent/reentrancy and do not unify all unions. `02-extension-resolution.md:136-190`.
* Implicits/rules/Derive, auto, lazy: [P7 implemented](implementation/step-7/implementation.md), with diagnosed safety boundaries; macro interactions are covered by [P8](implementation/step-8/implementation.md), with comprehensive declaration coverage in [P9](implementation/step-9/implementation.md). Default tests cover nearest/first eligible local/exported evidence, priorities, nominal keys, structural and recursive derivation, lazy cycles, omitted trailing args after instantiated successful overload, any/never, and validated rule results. Rejected overloads leave no lazy conversion. `03-derivation-and-control-flow.md:21-223`.
* Do/Bind, pipe/identity/remove, trace: [P8 implemented](implementation/step-8/implementation.md), with comprehensive declaration coverage in [P9](implementation/step-9/implementation.md). Tests cover declaration identity, straight-line sequencing and accumulated inference, unsafe nested/scope diagnostics, identity spread, remove erasure, trace mapping/propagation, generated pipeable dependencies/defaults/receivers, optimization order, and import hygiene. `03-derivation-and-control-flow.md:224-268`, `04-transform-and-emit.md:82-153`.
* TailRec: P10; source snapshot misses bare root references. Test `const x = n` / `if (n)` regression returning 0 rather than 3, stack safety, argument parallel assignment and nested-loop label. Reject protected regions, eval/frame-sensitive uses, captures and var locals unless proven equivalent. `04-transform-and-emit.md:166-212`.
* Declaration metadata: [P9 implemented](implementation/step-9/implementation.md), extending P5–P8 round trips with global imports, inferred nested metadata, external locations, aliases/re-exports, maps, and project references. Preserve required tags under removeComments, not ordinary comments; declaration-only and repeated/parallel emit must work independently. `04-transform-and-emit.md:154-165`.
* External transformer loading: [P13 implemented](implementation/step-13/implementation.md) as an explicit diagnostic/emit rejection, with config/incremental/transpile and packaged-binary tests; no Node plugin bridge. Editor: P11 original docs and source identity, safe rename only; no general macro classification or derivation-tree hover promised. `05-language-services.md:19-78`.

P14's [entry-to-test coverage map](implementation/step-14/coverage.md) identifies executable tests for these feature obligations and the source diagnostic assertions, including the intentional TS51001 producer correction.

Cross-cutting tests: ordinary TS enabled-without-annotations and explicitly disabled; optional-chain nullish guards; runtime source-order/once-only evaluation with temporaries, no hoisting across await/yield; mapped imports and JS replacement subset; explicit false required for restricted single-file transpile APIs; emit without prior diagnostics/noCheck. These are approved deviations from snapshot, not claims of source behavior.

## Source caveats

The [fixture catalog and observed results](README.md#fixture-classification) separate inspected examples, minimized executable contracts, and unverified seeds. Program membership and order, not arbitrary installed packages, define registration scope. Source config loading is opt-in; source enablement is inconsistent between subsystems, corrected by the target's disabled-mode requirement. Source behavior is not normative for the three prohibited bugs or approved compatibility deviations.
