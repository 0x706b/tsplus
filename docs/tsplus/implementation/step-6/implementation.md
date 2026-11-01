# ts-plus port: P6 extension checking and lowering

## Scope and ownership

P6 extends the P5 original-node selection/emit contract to members, callable extensions, indexers, operators, pipeables, and eligible union unification. Semantic implementation remains in dedicated `checker/tsplus*.go` files. Narrow hooks in the ordinary checker participate in native property/call precedence, inference, operator checking, reference positions, and union construction; they reuse compiler internals rather than implementing a separate type system.

JavaScript lowering consumes detached `tsplus.Operation` plans. `transformers/tsplustransforms/extensions.go` dispatches on the original syntax and selected operation; it does not resolve exposed names again. Runtime receiver expressions on static accesses are evaluated and discarded rather than erased. Synthetic type-only companion references have no runtime receiver. Same-file implementations are referenced through hoisted accessors, which preserve live variable bindings as well as functions and avoid capturing same-spelled locals at use sites.

Curried calls capture the receiver/left operand and implementation in expression-local arrow parameters before evaluating remaining arguments. The original argument expressions stay outside the generated arrows, so direct `eval`, `await`, and `yield` retain their execution environment and conditional boundaries. Per-evaluation captures avoid shared field-initializer temporaries during reentrant construction and do not relocate default parameters into function bodies or change function length. This uses short-lived closures rather than optimizing allocation before correctness is established. Both operands of overloaded logical operators are function arguments; they do not inherit native short circuit behavior. Lazy timing is a P7 concern.

Declaration metadata preparation includes the extension families, companion/exclusion tags, and unifiers independently of JavaScript emit. Required tags and locations survive `removeComments`, and repeated emit does not mutate parsed annotations. This supports P6 declaration-consumer tests; broader P9 evidence/global/nested-annotation preservation is not implied.

## Checking and safety boundaries

- Named members retain real-property precedence, then companion static, direct-callee fluent, getter, and static lookup. Invalid fluent families stop lookup. Synthetic type-only companions do not expose erased instance properties; runtime class companions retain native properties. Two P4 fixtures were corrected to register real companion statics rather than depending on erased instance reads.
- Native call signatures win. Static `__call` does not receive self; fluent and pipeable `__call` use receiver inference and preserve self/argument predicates and assertions. Getter declarations must accept the supplied receiver without additional required arguments, except an injected final `__tsplusTrace`. Getter traces use mapped filenames and one-based UTF-16 end positions; general trace propagation remains P8.
- Index reads probe only the first selected extension and signature; failure returns to native indexing rather than trying every slot. Valid native reference positions remain native. Extension-backed assignments, compound/logical assignments, destructuring/loop targets, updates, and deletes are diagnosed without publishing a target-lowering plan.
- Unsupported optional-chain extension accesses/calls are diagnosed rather than lowered unconditionally. No setter/delete protocol, unary operator extensions, or compound-assignment operator extensions were added.
- Operator candidates retain left-tag-before-right-tag order without swapping operands, stable local priorities, generic inference, operand contextual types, and no native fallback after a custom candidate was attempted. Applicability diagnostics identify the actual failing operand.
- Pipeable signatures flatten a single non-rest returned self parameter, retaining inner/outer generics, constraints, defaults, predicates, and outer rest parameters. Invalid returned-parameter shapes are rejected even in explicit call-signature types or unused declarations. Data-first fluent families suppress pipeable-derived families; agreement validation retains eligible backing provenance for P8 optimization.
- Union unification is limited to newly constructed reduced multi-member unions without explicit aliases, using first-constituent declaration tags and the first registered unifier. Initialization/reentrancy and result-growth guards remain in place. Tests distinguish explicit named aliases from unaliased union construction; this is not universal union normalization.

## Cache and flow integration

`checker/tsplus_replay.go` retains successful descendant-selection provenance alongside an exact cached call signature. A rejected enclosing overload discards publication, not this cache provenance; a later successful attempt replays it into its own transaction. Signature-help and other nonnormal probes restore descendant signature caches as well as the requested call, so normal checking cannot skip arguments whose probe-only selections were discarded. Regression tests execute cached-wrapper cases for operator/index/getter/static/fluent/callable forms in diagnostics-first, direct, `noCheck`, and signature-help-first modes. Blocked-inference and distinct-checker tests remain covered.

`binder/tsplus.go` conservatively retains condition flow for a syntactically narrowable call callee, enabling fluent `__call` self predicates even on zero-argument calls. Binding is shared across checkers/options, so this extra flow retention is unconditional; option-dependent bound AST state would be unsafe. The checker consumes it only for selected callable extensions. Enabled/disabled ordinary-call regression tests cover unchanged native meaning. Small hooks in `checker/flow.go` connect that receiver to effects/predicate targets.

## Validation

P6 tests live in `tsc/internal/tsplustest/` alongside P5 tests. Runtime tests use Node.js and emitted ESM/CommonJS, including direct and `noCheck` emit and independent declaration consumers. `extension_emit_test.go` exercises getter/static/call/index/operator composition, live local static values, receiver side effects, curried evaluation order, generator suspension, conditional suppression, and repeated declaration emit.

Executed with Go 1.27 and Node.js from `typescript-go/`:

```sh
go -C tsc test -count=1 ./internal/tsplustest ./internal/checker ./internal/compiler ./internal/binder ./internal/tsplus ./internal/parser ./internal/tsoptions ./internal/project ./internal/ls ./internal/transpile ./internal/printer
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race -count=1 ./internal/checker ./internal/compiler ./internal/tsplustest ./internal/project ./internal/printer
go -C tsc test ./internal/testrunner -run='TestLocal/tsplusOrdinaryBaseline' -count=1 -v
go -C tsc test ./internal/fourslash/tests -run='^TestTsPlusOrdinaryBaseline$' -count=1 -v
go -C tsc test ./internal/tsplustest -run='^TestSemanticRegressions/pipeable-multiple-self$' -tsplus-regressions -count=1 -v
npx hereby test:codegen
```

Affected-package, compiler/editor ordinary baselines, the prohibited multi-self pipeable regression, all 59 code-generation checks, and multi-checker race runs passed. The initial race invocation exceeded a 200-second timeout; the 600-second invocation completed, with the runtime test package taking about 327 seconds. The compiler baselines ran with embedded libraries, not a skipped runner. Changed Go files were formatted with dprint and `git diff --check` passed.

Independent read-only reviews identified reentrant-field/default-parameter capture scope, extra iterator forwarding, imported outer-function call receiver, rejected-overload descendant replay, and signature-help descendant-cache issues. These have fixes and focused regressions. Curried spread forwarding uses the compiler's conventional `apply` strategy, avoiding a second array-iterator execution; nonspread calls forward explicit parameters. Imported curried implementations retain their namespace call receiver, while local implementations retain unbound-call behavior. No full upstream conformance, performance, or P7–P14 completion is claimed.
