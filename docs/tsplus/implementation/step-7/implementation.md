# P7: derivation, auto arguments, and lazy conversion

## Implemented behavior

P7 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) now has checking and runtime coverage. Macro support here is limited to declaration-tagged `Derive`; the remaining macro/Do/trace work is P8. Broader declaration/editor/project work remains P9/P11/P12.

### Evidence selection and construction

- Named parameters and exactly annotated, preceding `implicit local` declarations are searched from the nearest block-scope container outwards. Binding patterns and a declaration's own initialization are excluded. Local order is declaration order, and the first eligible candidate wins.
- Exported variable implicits and exported function/variable rules are searched across program files, independent of consumer imports. Top-level export collection and program order are preserved; namespaces are not recursively searched for world evidence.
- Nominal evidence keys affect candidate indexing/filtering only. Ordinary TypeScript assignability is unchanged. Every candidate still needs both compatible evidence keys and an assignable type.
- Rules preserve target tags, specialized argument-family keys, `_`/`[]`/`|`/`&` actions, ascending numeric priorities with stable ties, instantiated generic constraints, and fixed rest-tuple dependencies. Numeric-prefix priority parsing follows the source. Implicit declarations do not also enter the rule lane.
- The instantiated regular-rule result must be assignable to the requested type. Lazy rules actually used for recursion must accept the generated fixed-point callback and return the requested type. Invalid rules receive TS50100 rather than producing an unsound construction.
- Construction plans cover empty objects, local/exported evidence, string/number literals, fixed tuples, object-only intersections, properties, rule applications, recursive references, and invalid results. Active assignable rule references precede ordinary evidence search. Lazy fixed points are emitted only when referenced; `no-recursion` disables the candidate's recursive scope. Repeated structural types and rule applications without fixed-point support produce cycle diagnostics rather than unbounded recursion. A depth bound also stops indefinitely growing derivations.
- Missing evidence, dependencies, cycles, and successful `Derive("explain")` requests use the source TS60000–60004 diagnostic family. Failures include related dependency steps; explanations identify rule/implicit/local/literal/recursive construction choices. Failed dependency search stops rather than exhaustively backtracking into later rules.

### Auto and lazy call adaptation

- Auto annotations reduce required arity, but only missing trailing arguments are derived, after successful applicability and generic instantiation. Both explicit and inferred generic arguments use the instantiated signature. Supplied arguments are checked normally, and evidence failure does not choose another overload.
- Ordinary calls/constructors and fluent/static/callable/pipeable/getter/index/operator paths consume the same evidence plans. Auto plans retain the effective supplied count, so tuple-expanded spreads do not introduce erroneous `undefined` padding.
- Lazy recognition requires the first type annotation on the type symbol's first declaration to be exactly `tsplus/LazyArgument`. Structurally equivalent callables and later tags do not opt in.
- Lazy arguments receive thunk-or-value contextual types and inference. Already callable thunks remain unchanged; eager values become zero-argument arrows and are evaluated anew on each invocation, not memoized. Eager `any`/`never` are diagnosed with TS50004. Synthetic fluent receivers and custom operands use the same checks, without changing native explicit-`this` semantics.
- Lazy, evidence, auto, and derivation diagnostics participate in the existing nested applicability/request transactions. Rejected overloads, canceled requests, blocked inference, and signature-help probes cannot publish conversion/evidence plans. Cached enclosing signatures replay successful descendant provenance into the current transaction. Blocked-inference and signature-help requests restore descendant signature caches, so normal checking cannot bypass an adaptation that the probe deliberately did not publish. Operator diagnostic recovery also discards its applicability conversions.

## Emit and declaration ownership

`tsplus_derivation.go` and `tsplus_lazy.go` own the checker algorithms. Shared checker changes are narrow hooks for arity, successful overload selection, call-result macro dispatch, contextual/inferential argument checking, and unused-evidence references. Existing extension files pass selections through without replacing staged auto/evidence plans.

`tsplus.NodePlan` remains checker-free. Evidence dependencies and lazy fixed-point implementations participate in import preparation, including script-scope safety checks, location metadata, mapping diagnostics, namespace reuse, and same-file live accessors. `evidence.go` renders the plan; it never searches for evidence or rechecks a rule.

Selected local bindings and their resolved references receive hygienic emit-local names. Shorthand properties preserve their public key and assignment defaults; lazy wrapping still applies to aliased identifier arguments. Source-file evidence uses live accessors so exports are not renamed. Constructor parameter properties instead use body-local accessors, preserving both their public property names and ordinary lexical reads. Selected evidence counts as a reference for `noUnusedLocals`/`noUnusedParameters`.

Invalid derivations lower to a throwing IIFE when `noEmitOnError` is off. With it on, diagnostics prevent output. JavaScript preparation is independent of previous diagnostics and runs for direct/noCheck emit. Declaration-only preparation is also independent: implicit/rule/nominal/macro/auto metadata and implementation locations survive declaration emission, including `removeComments`, without modifying shared parsed nodes.

## Diagnosed safety boundaries

- Converting eager spread elements to thunks is rejected, for both tuple and non-tuple iterables. Put explicit thunks in the iterable instead; already-thunk spreads work. This avoids silently losing conversion plans on synthetic effective arguments, producing an arrow with a spread body, or changing iterable evaluation counts.
- Appending omitted auto evidence after a spread requires a fixed-length tuple with no optional elements. Optional/variable-length iterables are diagnosed rather than shifting evidence into the wrong runtime parameter. Omitted auto arguments on invocation forms without lowering support (including tagged templates, JSX, and decorators) are also diagnosed; explicit supplied arguments remain ordinary arguments.
- An implicit thunk cannot capture `await` or `yield` across its new function boundary. Such conversions are diagnosed; write an explicit, appropriately typed thunk instead.
- Locals/ordinary parameters needing hygienic renaming are rejected when their scope contains direct `eval`, including nested uses: textual references cannot be renamed safely. Source-file live accessors and constructor parameter-property accessors do not rename the original binding.
- Constructor parameter-property evidence can be captured from the constructor body, including nested functions. Requests in constructor parameter initializers are diagnosed because a body-local hygienic accessor is not yet available. Ordinary named-parameter/default-initializer evidence does not have that restriction.
- Variadic structural/dependency tuples are not intrinsic construction plans. General unions, primitive generators, boolean/bigint literals, and callable structures still need suitable evidence/rules. Structural objects with index signatures are conservatively rejected rather than inventing entries.
- The existing P5/P6 optional-chain extension and script-import restrictions remain. This step does not add P8 Do, trace propagation, Pipeable macro generation, or other macros.

## Tests and validation

New default suites:

- `derivation_test.go`: structural runtime construction; rule/implicit/auto producer-to-declaration-only-consumer round trips; ESM/CommonJS, checked/direct/noCheck/declaration-only preparation, and both comment modes; local evidence order/shadowing; lazy timing and rejected-overload behavior.
- `derivation_rules_test.go`: recursive fixed points, all argument actions, specialization, priority ties, constraints, declaration identity/contextual requests, repeated emit, failed dependencies/cycles, invalid instantiated results, explanations, no-recursion rules, self-initialization, no overload backtracking on auto failure, and both `noEmitOnError` modes.
- `lazy_auto_test.go`: lazy receivers/operands and auto arguments for fluent/getter/index/operator/pipeable forms; already-thunk/contextual callbacks; any/never and recognition boundaries; tuple-spread auto positioning; aliases/defaults/parameter properties/export identity/unused checks; cache replay/signature-help/cancellation; root-order evidence selection and two simultaneous distinct checkers sharing parsed files.

The P0 lazy-positive/lazy-rejected and pipeable-shape contracts now run by default. Tail-recursion contracts remain opt-in for P10.

Validated from `typescript-go/`:

```sh
go -C tsc test ./internal/tsplustest ./internal/checker ./internal/compiler ./internal/tsplus ./internal/parser ./internal/transpile ./internal/project
go -C tsc test ./internal/tsplustest -run 'TestSemanticRegressions/(lazy|pipeable)' -tsplus-regressions -count=1
go -C tsc test -race ./internal/tsplustest ./internal/checker ./internal/compiler
# Repeat the feature-focused race gate after final review fixes:
go -C tsc test -race ./internal/tsplustest -run 'TestTsPlus(Adaptation|Lazy|Evidence|Auto|RejectedOperand|Recursive|Derivation)' -count=1
go -C tsc test ./internal/testrunner -run='TestLocal/tsplusOrdinaryBaseline' -count=1
go -C tsc test ./internal/fourslash/tests -run='TestTsPlusOrdinaryBaseline$' -count=1
go -C tsc build -o /tmp/tsgo-p7 ./cmd/tsc
```

The race run passed with the harness's explicit multithreaded programs. Its initial 200-second command timed out; the rerun with a larger budget passed (about 505 seconds for `tsplustest`). The ordinary compiler/editor baselines and native binary build also passed; an initial combined build command timed out and the standalone rerun completed. Changed Go files pass the repository's dprint/gofumpt formatter. No distribution build, full upstream suite, or performance threshold is claimed.
