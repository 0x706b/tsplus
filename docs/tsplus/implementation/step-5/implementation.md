# ts-plus port: P5 generic data-first fluent calls

## Scope and ownership

P5 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) connects a tagged `Box<A>` and a generic data-first implementation to `box.map(f)`, JavaScript execution, and independent declaration consumption. This is not the remaining P6 extension surface: getters, statics, callable extensions, operators, indexers, pipeables, and optional-chain lowering still require their own integration. The restricted single-file transpile opt-out from P3 remains in force.

Checking stays on original source nodes. Candidate signatures move the first parameter into synthetic `this`, keeping the implementation signature separate from the editor signature and preserving the normal checker inference and overload machinery. Native properties take precedence, and only a direct call callee enables fluent lookup. Selected calls publish checker-free operation provenance for emit rather than looking up the exposed member spelling again.

JavaScript lowering lives in `tsc/internal/transformers/tsplustransforms/fluent.go`. `compiler/tsplus_emit.go` resolves import mappings and reports missing mappings during transform. Its integration hook runs before type erasure, import elision, runtime syntax, JSX, downlevel, and module transforms. Generated imports use the normal namespace-import and generated-name infrastructure, survive elision, and are transformed for ESM/CommonJS. A script needing a generated dependency is rejected during emit with an explicit request to add `export {}`. Silently making a script a module would change its shared global scope, strictness, and top-level `this`; implicit script-to-module conversion is not supported.

Same-file operations use hoisted, uniquely named forwarding functions. These retain live implementation bindings, work before a function declaration's source position, preserve public exports/aliases, and avoid capturing call-site locals. Namespace-contained implementations use their namespace ownership path. Existing namespace imports remain intact, including their ordinary references and public re-exports. Imports in the leading import block can be reused through a uniquely named, hoisted namespace accessor; an emit-local referenced-alias flag keeps a binding used solely by lowering from being elided. The accessor has no evaluation-time alias initialization and is available during ESM cyclic dependency callbacks. Later imports are not reused, because CommonJS requires at that position may not have executed when an earlier initializer or hoisted function call reaches the fluent. Directive prologues precede generated statements.

## Declaration metadata

Declaration preparation runs independently of JavaScript emit. After the ordinary declaration transformer, `tsplustransforms/declarations.go` attaches required type/fluent/location annotations through the emit context. Parsed nodes, JSDoc caches, and shared source files are not mutated. Source locations override import mappings. Missing cross-file or declaration import locations report input diagnostics instead of producing invalid import paths.

With ordinary comments enabled, existing documentation and tags remain and only absent location/external metadata is added. With `removeComments`, ordinary documentation is removed while semantic type/fluent/location metadata is synthesized. The printer's semantic-comment support emits this metadata even when prose comments are disabled. Repeated emit does not accumulate annotations. Preservation of the remaining parameter, macro, pipeable, and evidence metadata belongs to P9 as those features land.

## Upstream integration boundaries

- `compiler/emitter.go` invokes the dedicated lowering hook before ordinary script transforms and declaration metadata attachment after declaration serialization.
- `printer/emitcontext.go` identifies semantic synthesized comments; `printer/printer.go` delegates their comment-disabled emission to `printer/semanticcomments.go`.
- `printer/emitflags.go` and `tstransforms/importelision.go` retain an existing alias when a transform introduces a reference. This is emit-local state, not a checker-cache or parsed-AST mutation.
- `checker/tsplus_fluent.go` owns adaptation, generic/predicate provenance, successful-applicability caches, and selected-call publication. Small hooks in `checker/checker.go` participate in property lookup, normal overload success, cached signature replay, candidate transactions, and signature cloning. These need unexported inference and signature machinery rather than a second call checker.
- `checker/flow.go` permits explicit dotted fluent assertion lookup but obtains the effects signature through normal call selection, including for lone non-generic fluents. The explicit un-narrowed type must not override a native method present on the flow-narrowed receiver.

## Validation

The P5 tests are grouped under `tsc/internal/tsplustest/fluent_*_test.go`. Runtime/round-trip cases use actual Node.js execution and declaration-only consumer programs, not snapshot acceptance. They cover ESM/CommonJS, checked/direct/noCheck/declaration-only emit, `removeComments`, repeated and parallel emit, export aliases, local shadowing, mutable variable implementations, namespace import reuse/re-exports/property names, namespace implementations, script-consumer diagnostics and explicit module opt-in, late imports and ESM dependency cycles, import/location mappings, missing-map diagnostics, and decoded source-map mappings. Checker cases cover generic inference, constraints, overloads, arity, receiver predicates, native-member precedence (including assertion flow), extraction rejection, unsuccessful selection, blocked-inference cache replay, and distinct parallel checkers. Successful applicability provenance is kept separately from publication: blocked-inference and signature-help probes cannot commit an emit plan, but later normal checking can recover a cached successful signature.

Executed with Go 1.27 and Node.js from `typescript-go/`:

```sh
go -C tsc test -count=1 ./internal/tsplus ./internal/checker ./internal/binder ./internal/compiler ./internal/tsplustest ./internal/parser ./internal/tsoptions ./internal/project ./internal/ls ./internal/transpile ./internal/printer
go -C tsc test ./internal/testrunner -run='TestLocal/tsplusOrdinaryBaseline' -count=1 -v
go -C tsc test ./internal/fourslash/tests -run='^TestTsPlusOrdinaryBaseline$' -count=1 -v
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race -count=1 ./internal/tsplus ./internal/checker ./internal/compiler ./internal/tsplustest ./internal/project ./internal/printer
```

Affected-package, ordinary compiler/editor baseline, and race runs passed. The ordinary compiler baselines executed with bundled libraries rather than skipping. Changed Go files were formatted with the repository's dprint; `git diff --check` passed. An initial instrumented build exceeded its timeout; the longer race invocation passed. No full compiler conformance or performance run is claimed.

Independent read-only reviews identified import/reference rewriting, namespace qualification, directive placement, script-scope conversion, late-import and cyclic alias initialization, blocked-inference cache replay, and native assertion-flow precedence issues. The fixes have focused regressions. Optional-chain fluents are rejected by ordinary member diagnostics rather than lowered unconditionally; script consumers needing implicit imports require explicit module opt-in. No remaining P6–P14 feature coverage is implied.
