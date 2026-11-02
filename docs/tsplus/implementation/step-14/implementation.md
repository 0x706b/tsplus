# P14 integrated validation

## Scope

This step integrates the P0–P13 feature tests, adds reviewed compiler snapshots, makes native runtime/round-trip validation an explicit required CI job, and supplies repeatable performance workloads. It does not define a release or remove the documented safety exclusions. See the [compatibility coverage map](coverage.md).

## Added validation

- `tsc/testdata/tests/cases/compiler/tsplusIntegrated.ts` checks generic fluent/getter inference, lazy evaluation, auto evidence, identity erasure, structural Derive and deep tail recursion together, in CommonJS and ESM. The reviewed `.js` snapshots include declarations; `.types` and `.symbols` retain inferred results and original provenance. `tsplusIntegratedErrors.ts` records five expected diagnostics: invalid multi-self pipeable, read-only getter assignment, unavailable invalid extension, missing numeric evidence and non-tail recursion. Its invalid JavaScript is not a successful runtime fixture.
- `TestTsPlusIntegratedCompilerFixture` executes the **same positive compiler fixture**, rather than a separately maintained approximation. It exercises checked/direct/noCheck/declaration-only preparation and checks/executes a consumer with only producer declarations and JavaScript.
- Ordinary round trips and fresh-vs-reused project controls now exercise unset, explicit true and explicit false. Project mutations cover getter/static/call/index/operator/pipeable/unifier registration and macro/Do/tailRec annotation removal/restoration, in addition to P12's input/priority/evidence/global matrix.
- Targeted numeric assertions cover previously implicit lazy any/never, rest receiver, no-bind Do, missing composition flatMap and nested derivation-related diagnostics. Source TS51001 is intentionally superseded by the accurate map diagnostic and composition error, not counted as an untested supported producer.
- The compiler baseline harness isolates inherited fixtures from the intentionally different ambient-library environment, as the P11/P12 editor/CLI harnesses do. Explicit ts-plus directives and parsed config options retain product meaning. This is harness-only: no product default, emitted code, diagnostics or enabled-mode semantic comparison is projected.

## Correctness fixes found by integration/review

1. Foreign global **value** references now participate in JavaScript's script/module safety guard. A script cannot silently acquire a generated import; checked/direct/noCheck ESM/CommonJS tests require the explicit-module-opt-in diagnostic.
2. Erased global types and type queries are excluded from JavaScript plans, including qualified namespace types, while independent declaration plans retain inline import types. Name-accessibility probes whose location is a containing declaration do not acquire runtime identifier provenance.
3. Macro identity and pipeable-backing selection use the callee's already-resolved symbol instead of rechecking a property expression during active flow analysis. Identifier-only metadata fallback supports pre-diagnostic named-callable Do requests without re-entering property checking. A minimized ordinary loop regression covers both enablement states.
4. Metadata-only alias/declaration inspection uses non-marking identifier lookup. Merely emitting must not turn write-only locals into reads or remove unused diagnostics; explicit enabled/disabled stability tests cover this boundary.
5. Per-file preparation success is independent of the aggregate `EmitSkipped` result. A blocked JavaScript output (for example, one that would overwrite an input) must not suppress valid declarations or unrelated outputs. Five inherited compiler variations exposed this; all now pass without baseline changes, and an enabled/disabled two-file regression directly covers the boundary.
6. Ordinary compiler-fixture benchmarking exposed exponential operand rechecking in operator discovery even with a macro-only default library. The immutable annotation index now excludes unregistered tokens before semantic probing. Where an unrelated same-token operator exists, skipped-mode native fallback reuses already-checked operands through the native binary worker; normal fallback still visits callbacks, preserving TS7006 and flow diagnostics. The native worker's post-operand logic is unchanged. Macro-only/same-token 64-link regressions and 10/100-size fallback benchmarks cover this boundary. The same-token normal path remains quadratic rather than exponential; the fast path for absent tokens remains native. On an already-invalid callback arithmetic expression with an unrelated same-token registration, discovery and native fallback can report different-message TS2365 variants at the same location. The regression asserts the native diagnostic-code set and TS7006 retention, not identical multiplicities/messages. Exact negative-diagnostic parity in that annotated case is not claimed.

These fixes stay in dedicated ts-plus checker/compiler files. The first full validation exposed a stack overflow and real pre-/post-emit diagnostic drift; those failures are not acceptable baseline updates. Entries reported as unknown after the crash are aborted tests, not independent fixture failures.

## CI and prerequisites

`tsplus-runtime` is a required native job with Node.js, embedded libraries, uncached ESM/CommonJS runtime/declaration tests and focused compiler/checker/project/LS race coverage. The workflow also runs on the `tsplus` branch.

`tsplustest.TestMain` fails for missing prerequisites. The standalone Go/no-Node lane, `--noembed` task and WASI task explicitly set `TSPLUS_SKIP_INTEGRATION=1`, because they cannot execute this package's native Node round trips. The required native job sets `TSPLUS_REQUIRE_INTEGRATION=1`; conflicting skip/require settings fail. These explicit incompatible-lane opt-outs do not claim runtime coverage. Full WASI execution remains a distinct validation gate.

## Performance workloads

See the [performance record](performance.md) for baseline provenance, discovered regressions and measurement disposition.

`BenchmarkTsPlusCheck` constructs/checks fresh programs with real embedded libraries: identical ordinary sources disabled/enabled, same-token native operator fallback disabled/enabled, annotated generic fluents, structural derivation, recursive lazy evidence and guarded union construction at 10/100 operations. Setup source generation is untimed; program creation, parsing, library inclusion, binding and checking are timed. Every iteration checks its diagnostic oracle.

`BenchmarkTsPlusCheckerMemory/{1,2,4}` binds one shared program before the first heap sample, creates/checks every requested checker, forces GC and samples retained semantic heap while keeping the program alive. `retained-B/checker` includes pool/bookkeeping overhead and is a noisy average, not an exact attribution of every allocation. `B/op` measures allocation traffic and is not retained memory.

`BenchmarkTsPlusWatch` alternates real mock watcher updates through checking and emit and checks the new JS/declaration value. Ordinary enabled/disabled, annotated-source and mapping-file mutations are separate. The mock ts-plus library contains macro annotations so the enabled case does not incorrectly use an empty-index fast path. These timings exclude OS event delivery/debounce and use small mock default libraries; they are not end-to-end OS watch latency.

P0 recorded no timing/allocation samples or thresholds. Its pinned upstream `6161772c1370bdd4a82f808e6823bd755eb1870d` is therefore reconstructed in a detached worktree for the existing ordinary checker benchmarks; annotated features establish a new integrated baseline and cannot be compared as equivalent programs on a compiler that does not implement them. No statistical regression threshold is invented from smoke samples.

```sh
GOMAXPROCS=1 go -C tsc test ./internal/checker -run '^$' \
  -bench '^(BenchmarkNewChecker|BenchmarkCheck|BenchmarkCheckFreshProgram)$' \
  -benchmem -benchtime=3x -count=3 -cpu=1
GOMAXPROCS=1 go -C tsc test ./internal/tsplustest ./internal/execute/tsctests \
  -run '^$' -bench '^BenchmarkTsPlus' -benchmem -benchtime=3x -count=3 -cpu=1
```

Use longer repetitions and an idle host for performance decisions. Do not run timing benchmarks under `-race`.

## Separation review

An independent read-only review compared pinned upstream to P13 and then reviewed the P14 changes. Annotation/input contracts remain in `internal/tsplus`, semantic algorithms in `checker/tsplus*.go`, and lowering in `transformers/tsplustransforms`. Detached plans contain no checker-owned types/signatures. Program overlays, checker caches and request/emit ownership remain separate.

Unavoidable upstream hooks are successful binder/name fallback, native inference/flow/union entry points, declaration serialization/provenance and semantic comment printing, emitter/import elision, and project/watch/reuse publication. A preprocessor cannot preserve these contracts. No plugin framework or second inference algorithm was introduced. Three feature-specific registry inspection exports remain for external white-box tests; moving those tests into the checker package is a non-blocking API-surface cleanup, not a reason to export additional upstream internals.

## Executed validation and remaining gates

**P14 remains open: native functional validation, measurements and core/tools lint pass; the final full validation matrix remains outstanding.**

The initial `npm ci`, `npx hereby build`, and `npx hereby test:codegen` passed (59 codegen tests). Generation was rerun without changes to generated artifacts. The source inventory checker was rerun and verified all 174 changed files, 34 production assignments and 37 diagnostic assignments. The focused embedded compiler fixtures ran, with zero skips, and passed after their ten new snapshots were reviewed; no inherited compiler baselines were accepted.

The initial `npx hereby validate --all` exposed the ordinary compiler crash/diagnostic drift described above. Its native binary also stalled in the compiler smoke fixture and was forcibly stopped after approximately 18 minutes. A subsequent benchmark of the checker with the initial flow fixes still stalled; its captured stack identified exponential operator fallback, leading to fix 6. Neither stalled run is accepted as performance evidence. The aggregate run is **not** a passing P14 result.

After the fixes, the complete compiler runner passed (exit 0; 136,586 pass events including nested cases; 1,729 inherited harness skips, predominantly unsupported ES5/System/UMD and legacy option configurations). The new integrated fixtures have no skips. Focused global value/type-only script emission, ordinary-loop, unused-diagnostic stability, blocked-JavaScript/declaration and first-hover named-Do tests passed. A full native feature suite passed after the checker fixes; the final required-capability full native rerun also passed after the operator fix. The integrated fixture matrix has zero skips. The feature package retains one pre-existing explicit exclusion for CommonJS combined with verbatim ESM imports; no missing-Node/library prerequisite is silently skipped.

Final post-operator-fix checks:

| Validation | Result |
|---|---|
| `TSPLUS_REQUIRE_INTEGRATION=1 go -C tsc test -count=1 ./...` | Passed: 71 tested packages, 38 packages without tests; includes complete compiler, fourslash, CLI/watch, project and native feature suites. Feature package: 103.3s. |
| `go -C tools test -count=1 ./...` | Passed, including the corrected protocol generator assertion. |
| Focused `-race` across compiler/checker/project/LS/annotation-index/feature packages | Passed, including ordinary binary/callback/flow, globals, blocked JS/declarations, ownership and isolation. The earlier broad project-mutation race run also passed. |
| Rebuilt noembed native executable; compiler smoke fixture with and without `--singleThreaded` | Both passed, with bounded timeouts; this rerun includes operator-discovery fixes. |
| Existing ordinary checker and integrated feature/memory/watch benchmarks | Passed diagnostic/fresh-output oracles; [results and raw samples](performance.md) recorded. |
| `npx dprint check`; CRLF-aware `git diff --check` | Passed. `Herebyfile.mjs` retains its existing CRLF format. |
| Explicit noembed opt-out and skip/require conflict | Opt-out succeeds; conflicting required/skip settings fail as intended. |
| WASI feature-package opt-out via real Node WASI runner | Passed; this is not a claim that the full WASI suite ran. |

Local full-run logs are under ignored `built/p14/` paths. Representative benchmark samples are included in this documentation directory.

The first aggregate run also exposed a tooling assertion that required `allowJs` to be the first raw compiler option. The updated assertion verifies the four intentional ts-plus options followed by `allowJs`, matching the already-generated API rather than discarding those options.

### Lint baseline and remediation

The first aggregate linter reported 392 issues; the saved post-implementation core run reported 378 (269 `paralleltest`, 38 `modernize`, 29 custom rules, and smaller groups), while tools lint passed. A separate execution on `6161772c1370bdd4a82f808e6823bd755eb1870d`, the parent of step 0, reports **zero core and tools issues** with the same custom linter binary and unchanged configuration. The findings were introduced during the port, not inherited lint debt. In particular, the shadow warning on an upstream-authored `snapshot` declaration is activated by the step-12 use of the outer snapshot, illustrating why line blame alone is not causal attribution.

Remediation preserves the configured rules rather than disabling them:

- Independent tests and subtests explicitly schedule parallel execution. Ordered watcher/config and project-mutation sequences remain synchronous stages; parallel annotation tests allocate separate programs/checkers inside each child. Indirect helper scheduling is moved into the test callback.
- Transform ownership comes from immutable source-tree indexing before lowering, including annotation provenance from foreign files and parameter-property ownership. Namespace lookup uses original parsed operation declarations through the AST ancestry accessor, not emit-local parents.
- Typed-path constructors validate stored path invariants; watch reconciliation retains original dependency spellings instead of reconstructing filesystem paths from case-folded keys.
- Input fingerprints use the internal JSON implementation with deterministic serialization and checked errors. Syntax validation preserves duplicate-name and permissive Unicode acceptance from the previous validator. Regression tests cover malformed JSON, lone surrogates/invalid UTF-8, stable options fingerprints and mixed-case watch dependencies.
- Remaining changes apply modern Go idioms, name interface parameters, avoid built-in/shadowed identifiers and non-copyable options snapshots, and use wrapped-error-aware comparisons.

Both configured lint invocations now report **zero issues**. The complete required-integration native Go suite passes after combining the source/test fixes; focused race checks across compiler/checker/parser/project/LS/watch/projection/annotation/feature packages also pass. Raw local logs are under ignored `built/lint-baseline/` and `built/lint-fixes/`.

**Remaining gates:** the native Go/tools, focused race, native smoke and benchmark checks recorded above do not replace a fresh complete `validate --all` or the full WASI/API/platform matrix. Those remain required before marking P14 complete. The annotated same-token negative-diagnostic multiplicity and quadratic-path limitations described above remain explicit; no exact parity or release performance budget is claimed.
