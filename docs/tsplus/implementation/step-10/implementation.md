# P10: validated tail-recursion lowering

## Implemented behavior

P10 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) lowers validated direct self-recursion to a labeled loop. The source compiler's bare-parameter redirection bug is not reproduced.

- Only the exact `@tsplus tailRec` annotation participates. A shared checker-free declaration recognizer accepts named function declarations with bodies and identifier-named `const` variables initialized by arrows. Parameters must be required identifiers, without defaults, destructuring, rest, or an explicit `this` parameter. Recursive calls must directly return an identifier resolving to the declaration's own symbol, with exactly one nonspread argument per parameter. Parenthesized/indirect/optional recursive calls and conditional recursive returns are not accepted.
- The checker validates the entire function after ordinary checking and deferred ts-plus checking. It records all recursive calls and resolves parameter references by symbol, including bare expression roots, shorthand properties, assignment targets, and references in source loop conditions. Inner lexical bindings are not confused with parameters. No partial function plan is published after a validation failure.
- A checker-free emit plan retains the original declaration, parameters, reference-to-parameter mappings, and ordered tail-call arguments. It contains no checker-owned types or symbols. Public plan copies own their mutable slices.
- JavaScript preparation runs during full-program emit even without prior diagnostics and with `noCheck`. The new tail-recursion pass runs after ts-plus expression lowering and before ordinary TypeScript/downlevel/module transforms. It follows emit-context original-node links through earlier rewrites; it never reselects recursion by function type or spelling.
- Each parameter receives a generated live binding. A tail call first evaluates every next argument into a separate temporary in source order, then updates all live bindings, then continues to a generated unique loop label. This preserves dependent/parallel argument updates and once-only argument side effects. Tail calls inside supported source loops continue to the generated function loop rather than the innermost source loop. Source directives remain function prologues.
- `tsPlusEnabled: false` disables both validation and lowering. Unannotated declarations and nonexact annotations retain ordinary TypeScript behavior. Declaration-only preparation is independent, and declarations retain the original public function signatures rather than exposing loop implementation details.

## Conservative safety boundary

Unsupported forms are diagnosed and **not transformed**, including when emit proceeds despite semantic errors. `noEmitOnError` blocks invalid checked programs; direct/`noCheck` emit still validates before deciding whether to lower, rather than assuming prior semantic diagnostics populated a plan.

The accepted subset excludes:

- Non-tail self references/calls, aliases of self, recursion across nested functions, unsupported declaration shapes, and overloaded/merged/redeclared recursive bindings.
- Async/generator functions, suspension, ternaries, protected `try`/`catch`/`finally` regions, and `with` statements.
- `for…of` (including asynchronous iteration) and resource-management declarations. Iterator closing/disposal is observable during recursive unwinding; a nonlocal loop continuation would perform it before the recursive computation rather than afterward. Ordinary `for`, `while`, `do`, and `for…in` retain their native body behavior.
- Direct `eval`, including parentheses and runtime-erased assertion/non-null wrappers. Direct eval elsewhere in the containing file is rejected too, since it can mutate a function binding without an assignment AST node.
- Call-frame-sensitive `arguments`, including shorthand `{ arguments }`, `this`, `super`, and `new.target` uses.
- Nested functions/classes, even nonescaping ones, until capture equivalence is established. Function-scoped `var` locals are rejected rather than leaking initialization or bindings across iterations. Block-scoped locals are recreated by each loop-body entry.
- Evidence/auto plans, lazy conversion, Do continuations, generated pipeables, and injected traces within an annotated body. These can introduce additional captures/references and need a separate per-call equivalence proof. Ordinary ts-plus expression lowering, including identity macros, can precede tail lowering.
- Reassignment of the recursive binding anywhere in the program. Script-global function declarations are rejected because global-object writes can replace their recursive binding without an identifier assignment. Use an explicit module or a `const` arrow instead.
- Possible body fallthrough. Termination is proven structurally by a final return/throw, or final `if` with terminating branches; a loop or labeled block is not assumed exhaustive. A final return after a supported source loop is sufficient.

TS50000–50003 preserve the source's non-tail, cross-function, destructuring, and declaration diagnostics. Other safety rejections use the existing generated TS50100 invalid-input message with a `tailRec` explanation. No diagnostics generator changes are necessary.

These restrictions deliberately accept less than arbitrary JavaScript recursion. They are not claims of support for mutual recursion, trampolines, iterator-unwind reconstruction, or general closure conversion.

## Ownership and integration

- `tsc/internal/tsplus/tailrec.go`: shared declaration recognition and detached reference/parameter contract; `plans.go` clones it with the prepared plan.
- `tsc/internal/checker/tsplus_tailrec.go`: symbol-based whole-function validation and transactional publication. The only ordinary checker change is a small source-file validation hook after deferred ts-plus checks in `checker.go`.
- `tsc/internal/transformers/tsplustransforms/tailrec.go`: plan-driven lowering, hygienic labels/bindings, and original-node tracking. All generated nodes and metadata belong to the emit context; parsed nodes are not mutated.
- `tsc/internal/compiler/tsplus_emit.go`: orders tail lowering immediately after existing ts-plus lowering. Printing remains checker-free.

The checker must own validation because recursion and reference identity require bound symbols. The transformer consumes detached plans rather than exporting checker internals or duplicating the recognizer. Editor integrations and project invalidation remain P11/P12.

## Tests and validation

`tsc/internal/tsplustest/tailrec_test.go` covers:

- CommonJS/ESM × checked/direct/`noCheck`/declaration-only preparation, repeated emit, and declaration-only consumers.
- 100,000-deep recursion, bare `const x = n` and `if (n)` roots, dependent argument swapping, source-order side effects, parameter shadowing, shorthand properties, nested source loops, and lowering after an identity macro.
- ES2015-target runtime-syntax downleveling and generated-label collisions with source labels. The target compiler no longer accepts ES5 as a configured target.
- Unsupported declarations/parameters/arguments, non-tail/cross-function recursion, fallthrough, protected regions, eval and wrappers, frame-sensitive uses, escaping closures, `var`, rebinding, and iterator cleanup. Negative cases also use direct `noCheck` emit and assert no tail loop is generated.
- An executable iterator-cleanup regression verifies an invalid-but-emitted function returns `0`, not `3`, and closes its iterators only during unwinding.
- The complete disable gate, exact annotation recognition, and `noEmitOnError`.

The two P0 tail-recursion contracts are now ordinary default `TestSemanticRegressions` coverage, alongside the P6/P7 pipeable/lazy contracts. The opt-in test flag was removed. `tsplus/metadata_test.go` also checks detached tail-plan ownership.

Validation uses Go 1.27, embedded libraries, Node.js, and explicitly multi-threaded programs with multiple files:

```sh
go -C tsc test ./internal/tsplustest ./internal/tsplus ./internal/transformers/tsplustransforms ./internal/checker ./internal/compiler ./internal/parser ./internal/printer ./internal/transpile ./internal/project
go -C tsc test -race -count=1 ./internal/tsplustest -run 'Test(TailRec|SemanticRegressions)'
go -C tsc test ./internal/testrunner -run 'TestLocal/tsplusOrdinaryBaseline' -count=1
go -C tsc test ./internal/fourslash/tests -run 'TestTsPlusOrdinaryBaseline$' -count=1
go -C tsc build -o /tmp/tsgo-p10 ./cmd/tsc
```

All listed tests and the standalone CLI build passed, as did dprint checks on the changed Go files and Git whitespace checks. The final expanded package suite completed in about 115 seconds and the focused race suite in about 22 seconds. A combined formatter/baseline/build invocation timed out during the binary build after both baseline tests passed; the standalone build retry succeeded. Independent review identified the iterator-cleanup, parenthesized-eval, and shorthand-arguments hazards; each was rejected and covered by regressions. Full upstream-suite, distribution, watch-invalidation, and performance results are not claimed here.
