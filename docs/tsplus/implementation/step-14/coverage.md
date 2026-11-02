# P14 compatibility coverage

Paths in the tables are relative to `tsc/internal/`. This is an entry-to-test map, not a claim that a fixture's existence proves a passing run. Executed validation and outstanding gates are recorded in [implementation.md](implementation.md). The source inventory remains the exhaustive production-file/diagnostic assignment list.

## Implemented feature obligations

| Compatibility obligation | Executable evidence |
|---|---|
| File-outer/category-inner registration, priority/insertion ties, last global alias wins | `tsplustest/registration_test.go`: `TestTsPlusRegistrationOrder`, `TestTsPlusNames` |
| Tagged unions/intersections, heritage, exclusions, primitives and tuples | `tsplustest/registration_test.go`: `TestTsPlusRelevantTags`; extension checks in `members_check_test.go` and `pipeable_receiver_test.go` |
| Native members/calls win; fluent direct-callee restriction, receiver inference and predicates | `tsplustest/fluent_check_test.go`, `fluent_flow_test.go`, `companion_test.go`; `TestTsPlusFluentPrecedenceAndRejectedCalls`, `TestTsPlusFluentGenericSelection` |
| Getter arity, static/call forms, first index probe/native fallback, left/right operator selection without swapping | `tsplustest/members_check_test.go`, `members_edges_test.go`, `index_check_test.go`, `operators_check_test.go` |
| Reject extension-backed assignment/update/delete and unsafe optional chains; native writes unchanged | `tsplustest/members_edges_test.go`, `index_check_test.go`, `extension_emit_test.go` |
| Pipeable constraints, agreement and data-first precedence; reject multiple/rest self parameters | `tsplustest/pipeable_check_test.go`, `pipeable_diagnostics_test.go`; `TestSemanticRegressions/pipeable-multiple-self` |
| Guarded first-constituent union unification, aliases and recursion/growth | `tsplustest/unification_check_test.go`: `TestTsPlusUnionUnificationAndAliasEligibility`, `TestTsPlusUnionUnifierFirstConstituentOnly`, `TestTsPlusUnionUnificationGrowthAndRecursionGuards` |
| Source order/once-only evaluation, curried spread iteration, suspension/capture boundaries | `tsplustest/extension_emit_test.go`, `extension_replay_test.go`, `fluent_edges_test.go`, `pipeable_receiver_test.go` |
| Nearest/first evidence, nominal keys, rule priorities/actions, validated rule results, structural and recursive derivation | `tsplustest/derivation_test.go`, `derivation_rules_test.go`, `lazy_auto_test.go` |
| Auto after successful generic instantiation, explicit arguments, tuple spreads; unsafe variable-length spreads diagnosed | `tsplustest/lazy_auto_test.go`, `derivation_test.go` |
| Lazy thunk-or-value, any/never errors, transactional rejected-overload/probe/cancellation behavior | `tsplustest/lazy_auto_test.go`, `extension_replay_test.go`, `diagnostic_coverage_test.go`; `TestSemanticRegressions/lazy-{selected,rejected}-overload` |
| Declaration-based macro identity, pipe folding/data-first capture order, identity spread rejection, remove erasure | `tsplustest/macros_trace_test.go`, `macro_integration_test.go`, `macro_imports_test.go`, `macro_variable_test.go` |
| Pipeable generated type constraints/defaults, safe positional forwarding | `tsplustest/pipeable_macro_test.go`, `macro_named_types_test.go` |
| Straight-line Do/Bind, accumulated effect inference and sequencing; unsafe continuation shapes rejected | `tsplustest/do_test.go`, `macro_integration_test.go` |
| Final-parameter trace injection/propagation, mapped end positions, auto/lazy interactions | `tsplustest/macros_trace_test.go`, `trace_positions_test.go` |
| Whole-function tail-recursion validation, bare roots, parallel updates, labeled-loop continuation and deep recursion | `tsplustest/tailrec_test.go`; `TestSemanticRegressions/tailrec-{bare-reference,deep}` |
| Tail recursion rejects frame-sensitive/capture/cleanup/var/unsupported forms; disabled means disabled | `tsplustest/tailrec_test.go`: `TestTailRecRejectedForms`, `TestTailRecIteratorCleanup`, `TestTailRecGateAndExactAnnotation` |
| Source/external declaration metadata survives comment removal; public aliases/re-exports; independent declaration-only emit | `tsplustest/declarations_test.go`, `declaration_edges_test.go`, `declaration_project_test.go` |
| Producer declarations + JavaScript only, ESM/CommonJS runtime, checked/direct/noCheck paths | `tsplustest/*_emit_test.go`, `derivation_test.go`, `pipeable_macro_test.go`, `integrated_test.go` |
| Repeated/parallel emit does not mutate parsed metadata or depend on checker assignment | `tsplustest/metadata_test.go`, `declaration_edges_test.go`, `global_emit_test.go` |
| Globals: local shadowing, alias identity, type-only script imports, runtime script/module boundary | `tsplustest/registration_test.go`, `declarations_test.go`, `declaration_edges_test.go`, `global_emit_test.go` |
| External metadata isolation/discovery/precedence, maps and supported replacement subset | `compiler/tsplus_inputs_test.go`, `tsplus/maps_test.go`, `project/tsplus_test.go` |
| Restricted transpilation requires explicit false; Node transformers are diagnosed and cannot silently emit | `transpile/tsplus_test.go`, `compiler/tsplus_plugins_test.go`, `execute/tsctests/tsplus_plugins_test.go` |
| Library/default/empty/noLib/disabled options, inherited options, package assets and attribution | `compiler/tsplus_inputs_test.go`, `tsoptions/tsplus_defaults_test.go`, `execute/tsctests/tsplus_defaults_test.go`; P13 package smoke tests |
| Pre-diagnostic completion/hover/signatures/navigation, semantic references/highlights, conservative rename, cancellation | `fourslash/tests/tsplus{Environment,Navigation,Presentation,NamedMacro}_test.go`, `ls/tsplus_navigation_test.go` |
| Fresh-vs-reused diagnostics, hover, JS and declarations after source/metadata/maps/package/options changes | `project/tsplus_test.go`, `project/tsplus_isolation_test.go`, `execute/tsctests/tsplus_invalidation_test.go`; P14 adds all extension families and macro/Do/tailRec annotation mutations |
| Emitting metadata does not change unused-read/write diagnostics; blocked JS does not suppress declarations | `tsplustest/ordinary_flow_test.go`: `TestTsPlusEmitDiagnosticStability`; `blocked_emit_test.go` |
| Operator discovery bypasses absent tokens and avoids exponential same-token native fallback; retains callback diagnostics and flow | `tsplus/metadata_test.go`: `TestOperatorPresence`; `tsplustest/ordinary_binary_test.go` |
| Ordinary TypeScript with unset/enabled/disabled options | `tsplustest/compiler_test.go`: `TestOrdinaryRoundTrip`; `project_test.go`: `TestProjectMatchesFreshProgram`; `ordinary_flow_test.go`: `TestTsPlusOrdinaryLoopCallFlow`; inherited ordinary compiler/editor/CLI suites |

## Source diagnostic assertions

Diagnostic registration alone is not negative semantic coverage. Tests below assert numeric codes; nested derivation failures also inspect related information. Source TS51001 is deliberately not produced: bound-value extraction correctly reports **map** (TS51002), not the source's misleading **flatMap** diagnostic. Failure to choose a composition operation reports TS51004. Its message remains registered for source inventory compatibility.

| Codes | Tests / assertions |
|---|---|
| 50000–50003 | `tsplustest/tailrec_test.go`: `TestTailRecRejectedForms` |
| 50004 | `tsplustest/diagnostic_coverage_test.go`: eager `any` and `never` |
| 50005 | `tsplustest/pipeable_macro_test.go` |
| 50006–50014, 50017, 50023–50024 | `parser/tsplus_test.go`: `TestTsPlusMalformedAnnotations` |
| 50015 | `tsplustest/macro_imports_test.go` |
| 50016, 50018, 50020 | `tsplustest/pipeable_diagnostics_test.go`; multi-self default regression |
| 50019 | `tsplustest/diagnostic_coverage_test.go`: rest receiver |
| 50021 | `parser/tsplus_test.go`: collection/export boundaries, later export-list rejection |
| 50022 | `tsplustest/registration_test.go`: relative global import |
| 51000, 51002, 51004–51005 | `tsplustest/do_test.go`; `diagnostic_coverage_test.go` explicitly checks missing composition flatMap as 51004 |
| 51001 | Retained source diagnostic; corrected producer behavior covered by 51002/51004, not an unfinished feature |
| 51003 | `tsplustest/diagnostic_coverage_test.go`: Do without binds |
| 60000–60002, 60004 | `tsplustest/derivation_rules_test.go` |
| 60003 | `tsplustest/diagnostic_coverage_test.go`: nested failure's related diagnostic |
| 60005 | `parser/tsplus_test.go`: `TestTsPlusParametersSignaturesAndGlobals` |

Target-only TS50100 safety/input boundaries and TS50104 deferred plugins are covered in the feature tests above. No general plugin bridge, annotation-editing rename, arbitrary control-flow Do transform, unsafe tail-recursion form, or unsupported optional chain is claimed as supported.
