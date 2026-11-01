# P8: macros, generated pipeables, Do/Bind, and traces

## Implemented behavior

P8 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) has checker, JavaScript/runtime, declaration-consumer, and checker-isolation coverage. Broader declaration preservation, editor integration, project invalidation, and tail recursion retain their P9–P12 ownership.

### Declaration-based dispatch and imports

- Macro recognition follows the selected signature's declaration and adapted-signature provenance. Function declarations, variable arrow/function initializers, and inline or named callable variable types are supported. A tag on a variable with a named callable type applies to that value declaration, not unrelated values sharing the type. Renamed imports keep their meaning; unrelated equal-spelled functions remain ordinary functions.
- JavaScript dispatch preserves the source order: pipe, identity, remove, Derive evidence, eligible pipeable optimization, Do, selected callable/fluent operations, then ordinary calls. Super calls remain ordinary. Pipeable generation is validated variable-initializer handling, not a runtime currying helper. Unsupported macro names have no plugin behavior.
- `identity` erases exactly one non-spread argument; other arities retain ordinary calls. A single spread is diagnosed with TS50015 and retains ordinary call lowering when emitting despite errors. Getter identity returns its receiver. `remove` intentionally erases its callee and every argument, including their side effects.
- Pipe calls, fluent pipes, and pipe operators fold their stages without a runtime macro reference. Input and stage-factory expressions are captured once in source order before any stage application. This corrects the source transform's evaluation-order changes rather than reproducing them.
- Import cleanup uses resolved alias identity, not identifier text. Erased macro references no longer leave missing ambient named exports in ESM imports. Live value uses, re-exports, namespace bindings reused by generated operations, mixed imports, and shadowed names are distinguished. Verbatim module syntax preserves module evaluation through a side-effect import when all its macro bindings disappear. Explicit side-effect imports are untouched.
- Prepared emit traverses only the source children used by a lowering. For example, removed arguments do not request evidence/extension imports or import mappings. Alias-liveness metadata is detached from checker types and does not mutate parsed files or normal alias-reference state.

### Generated `Pipeable` types and lowering

- The macro requires an identifier variable initializer in a single-declarator statement, one non-spread callable argument, a discoverable single signature with self, no rest parameters, no explicit `this` parameter, and no type predicate. Unsupported placement uses TS50005; the other unsupported forms use TS50100. Multiple declarations are diagnosed without discarding their sibling declarations.
- Type parameters referenced by non-self parameters move to the outer signature. The partition closes transitively over constraints and defaults by resolved type-parameter symbol identity. Remaining parameters belong to the inner self signature. Return-only parameters stay inner; outer instantiation still substitutes dependencies in the inner callable.
- Emit captures the data-first expression once at initialization and creates positional forwarding arrows. Defaults and destructuring execute in the original callable at self application, not at stage creation. Defaults may reference self. Native member/element callable expressions retain their captured receiver, member lookup, and computed-key order. This avoids the source transform's copied-default and destructuring-forwarding hazards.
- Direct references to annotated backing declarations supply generated pipeable declaration metadata. Signature resemblance alone, such as a factory returning a compatible callable, does not establish annotation identity. Generated metadata survives declaration-only emit and `removeComments`, and consumers work without the producer's TypeScript files.
- Eligible generated stages retain the actual data-first operation. Generated-stage optimization is limited to direct identifier references to that backing declaration; receiver-bearing/factory expressions retain their captured callable instead. Annotated ordinary pipeable stages use P6's agreement/backing selection.
- Both `stage(extra)(self)` and `pipe(self, stage(extra))` use this provenance. The original stage callee read is retained, extras and self remain once-only and in their source positions, and a pipe captures all stage inputs before applying any stage. Lazy, auto, and trace plans still apply. Standalone or unsupported stage shapes do not request an unused backing import or mapping. Optional-chain/spread stage shapes stay in their native curried form rather than being optimized unsafely.

### Do checking and sequencing

- An unambiguous resolved Do candidate opens callback context before contextual inference. Bind calls use the selected generic map signature to infer their bound value type. The callback's ordinary return inference then sees those values, rather than their effects.
- Supported callbacks are synchronous, block-bodied arrows with one simple Bind parameter. Binds must be direct single-`const` initializers, expression statements, or a terminal direct `return Bind(effect)`. Identifier, object, and array destructuring, defaults, holes, and rest bindings are supported.
- Ordered fluent/pipeable map and flatMap lookup selects implementations accepting all bound effect types. Backwards inference instantiates the selected signatures at every composition, preserving accumulated environment/error/value types. A plain final value uses map; earlier steps use flatMap. A terminal bound effect is already the result and receives no final map. Both operation families must be available, as in the source protocol.
- The checker publishes detached Do steps and selected implementation provenance transactionally. JavaScript lowering walks those steps backwards into continuations. Non-bind statements retain their order; prefix statements execute before the initial effect, while later statements execute in the corresponding effect continuation. Nested Do calls prepare and lower independently.
- Generated calls share ordinary auto-evidence, lazy-effect-expression, and final-trace preparation. Do operation/evidence imports are prepared before printing. Renamed ambient Do imports are erased without losing unrelated imports.

### Trace arguments

- After successful applicability and instantiated auto arguments, a final parameter named exactly `__tsplusTrace` receives a trace only when the effective argument count is exactly one short. Explicit arguments are preserved. The source spelling is used directly; `___tsplusTrace` is a different parameter.
- Calls, constructors, fluent/static/callable operations, getters, indexers, operators, optimized pipeables, and generated Do calls consume the same trace plans. Ordinary calls must still pass normal arity checking; the convention does not make an arbitrary required parameter optional. The P6 getter-specific arity allowance remains.
- An enclosing function declaration whose final parameter has the trace name propagates that parameter. Arrows and function expressions do not establish their own propagation scope. Propagated bindings and their references use hygienic emit-local names, so nested same-spelled parameters cannot capture them, and successful uses count for unused-parameter checking.
- Otherwise emit inserts a mapped filename with one-based end-position line and UTF-16 column. Filename mapping applies to Do steps as well as ordinary operations. Preparation and transform state are per checker/file; no trace scope or filename constant leaks into another file.

## Diagnosed safety boundaries

- Do does not rewrite Bind calls nested in conditionals, loops, other expressions, or unrelated callbacks. Let-bound/multi-declarator binds, escaped/first-class Bind values, missing operations, incompatible effects, no-bind blocks, concise callbacks, nonterminal/nested returns, async/suspension, and optional-chain Do/Bind calls are diagnosed.
- Continuation splitting cannot preserve arbitrary hoisting or forward captures. Do callbacks reject `var` and hoisted function declarations (ordinary nested function bodies remain separate), direct eval, and references to later callback declarations across a Bind boundary, including closures capturing those declarations. Same-segment forward captures and references to earlier bindings remain supported. Binding-pattern defaults execute inside their continuation.
- Pipe requires a starting value and non-spread stages. Optional-chain pipe/identity macros are diagnosed rather than losing nullish guards. Remove keeps its intentional complete erasure. Optional extension-chain restrictions from P5/P6 remain.
- Trace insertion after a spread requires a fixed-length tuple without optional elements when insertion would otherwise apply. Trace propagation in a scope with direct eval is diagnosed because hygienic renaming cannot update textual references safely.
- Invalid generated Pipeable and Do results lower to a throwing evidence expression when `noEmitOnError` is off. With it on, diagnostics suppress output. Unsupported syntax is not silently emitted as a valid ambient macro invocation.
- Source diagnostic TS51001 refers to flatMap during bound-value extraction, although that extraction actually uses map. The port reports the accurate map diagnostic TS51002 there and TS51004 for failed common map/flatMap selection. Unsupported target-only forms use the existing generated TS50100 diagnostic; no new diagnostic generator output was necessary.

## Ownership and upstream-facing hooks

Checker algorithms live in dedicated `tsplus_macros.go`, `tsplus_macro_imports.go`, `tsplus_pipeable_macro.go`, `tsplus_pipe_optimization.go`, `tsplus_do.go`, and `tsplus_trace.go`. Existing ts-plus files retain the shared annotation lookup, transactions, auto/lazy adaptations, extension selection, and emit preparation. `checker.go` has only call-result dispatch and the early Do-context hook.

Checker-free `tsplus.NodePlan` adds macro identity, alias-liveness identity, generated pipeable metadata/backing operations, and complete Do steps. Deep clones cover all newly introduced slices and pointer records. The dedicated macro/Do/pipeable/import transform files consume those records without searching for a different implementation. Shared extension lowering exposes an argument-offset helper for generated Do calls. Compiler emit adds generated declaration annotations and maps detached Do trace records; the printer never calls the checker for these decisions.

## Tests and validation

Default tests added:

- `macros_trace_test.go` and `trace_positions_test.go`: renamed declaration dispatch, same-spelled ordinary functions, pipe evaluation order, remove erasure, extension macro forms, mapped/propagated traces, UTF-16 columns, parallel multi-file trace isolation, and lazy/auto/extension interactions.
- `macro_imports_test.go`, `macro_variable_test.go`, and `macro_named_types_test.go`: ambient named/namespace/mixed/shadowed/re-exported imports, verbatim side-effect retention, variable/inline-signature macro declarations, disabled mode, identity spread and pipe-shape diagnostics.
- `pipeable_macro_test.go` and `pipeable_receiver_test.go`: generic/constraint/default dependency partition, initializer/receiver capture, positional/default/destructuring forwarding, invalid shapes, ESM/CommonJS, direct/noCheck/declaration-only preparation, comment modes, declaration-consumer round trips, and repeated declaration emit.
- `do_test.go`: effect sequencing, terminal effects/plain returns, nested Do/destructuring, accumulated type inference, pipeable operations, auto/lazy interaction, negative shapes and unsafe scopes, renamed declaration identity, rejected-overload cache replay, signature-help rollback, and two distinct simultaneous checkers sharing multiple program files.
- `macro_integration_test.go`: direct and pipe-stage data-first optimization, once-only operand/stage order, trace forwarding through optimized/Do calls, unused backing-import suppression, defaults referring to self, and invalid emit with both `noEmitOnError` settings.

Validated from `typescript-go/` with the required Go 1.27 toolchain:

```sh
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test ./internal/tsplustest ./internal/checker ./internal/compiler ./internal/tsplus ./internal/parser ./internal/transpile ./internal/project
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test ./internal/testrunner -run='TestLocal/tsplusOrdinaryBaseline' -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test ./internal/fourslash/tests -run='TestTsPlusOrdinaryBaseline$' -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race ./internal/tsplustest -run='TestTsPlus(Do|PipeableMacro|PipeableCaptured|PipeDataFirst|UnappliedPipeable|PipeableDefaults|Macro|VariableMacro|AmbientMacro|Trace|PipeSpread)' -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race ./internal/tsplustest -run='TestTsPlusTrace' -count=1
go -C tsc build -o /tmp/tsgo-p8 ./cmd/tsc
# Run the repository's dprint/gofumpt formatter and check on changed Go files.
```

All listed checks passed. The final feature-focused race suite ran for about 287 seconds and includes the explicit two-checker/multiple-source-file Do fixture. The first combined validation command timed out during the binary build after its tests had passed; the standalone build retry completed successfully. No distribution build, full upstream suite, or performance threshold is claimed.
