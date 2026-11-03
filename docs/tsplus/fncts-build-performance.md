# fncts forced-build slowdown investigation

## Result

**Resolved in the current compiler working tree.** Completed operator selections now
retain their checked signatures and descendant provenance, and active candidate
lookups use a bounded index. The original base tests check in 0.61 seconds; an
isolated forced workspace build including Tag-ID postprocessing completes in
8.63 seconds, with all 64 runtime test files / 2,015 tests passing. See
[Implemented durable fix](#implemented-durable-fix) for the cache contract and
validation details. The investigation and prototype results below describe the
previous compiler revision.

The installed native compiler at revision `27a9aba69bca422f55723359cc3c17fea72026b3`
exhibits a severe type-checking slowdown on long overloaded binary-operator chains.
In fncts, the blocking project is `packages/base/tsconfig.test.json`, specifically
assertion chains in `collection/immutable/sortedMap.test.ts` and
`collection/immutable/hashSet.test.ts`.

This is CPU-bound compiler work, not an idle process, an exhausted-memory condition,
or the wrapper's Tag-ID postprocessing. Three compiler invocations were already
running concurrently when inspected; each consumed approximately 2–3 CPU cores.
They were not interrupted during this investigation.

The normal build wrapper makes the problem harder to observe:
`fncts/scripts/tsc.mjs:54–74` uses `spawnSync` with piped stdout/stderr and only
prints compiler output after completion. Consequently `--verbose` does not provide
live project progress through `pnpm build`.

## Isolation evidence

Checks used the installed compiler directly, `--noEmit`, and separate temporary
build-info files. Timings include process startup and were collected while the
pre-existing compiler processes were running; they are not benchmark-grade results.

| Check | Observed result |
| --- | --- |
| Base source project | Passed in approximately 1.24 seconds |
| IO source project | Passed in approximately 10.09 seconds |
| IO test project | Passed in approximately 5.90 seconds |
| Base test project | Still running at 25 seconds; captured worker stacks |
| Base tests excluding SortedMap and HashSet test files | Passed in 3.09 seconds |
| SortedMap test file plus test globals | Still running after 20 seconds |
| HashSet test file plus test globals | Still running after 20 seconds |
| Temporary SortedMap copy with its one long return chain split | Passed in 0.48 seconds |
| Temporary HashSet copy with ten long return chains split | Passed in 1.37 seconds |

The split-copy experiment replaced return expressions containing at least five
`&&` operands with successive local initializers, each containing only one binary
operation, followed by a return of the final local. It was a no-emit diagnostic
experiment, not an approved source workaround or runtime-equivalence test. Neither
original test file was modified.

Concrete chain sites include:

- `fncts/packages/base/test/collection/immutable/sortedMap.test.ts:62`: nine assertion
  operands joined with `&&` in the duplicate-key test.
- `fncts/packages/base/test/collection/immutable/hashSet.test.ts:352`: seven assertion
  operands joined with `&&`; additional chains occur around lines 170, 245, 338,
  and 462.

These assertions return custom types with registered `&&` operations, rather than
ordinary booleans. Registrations include
`fncts/packages/test/src/data/FreeBooleanAlgebra/api.ts` and the test library's
pipeable-operator declarations.

## Compiler hot path

A SIGQUIT stack dump from an investigation-owned base-test compiler showed two
active workers in:

```text
visitTsPlusProvenance
  tsPlusCandidate.get
  currentTsPlusResult
  selectTsPlusOperation
  checkTsPlusBinary
  isSignatureApplicable / inferTypeArguments
  checkTsPlusBinary
  ... repeated nested operator checks ...
```

Relevant implementation points:

- `tsc/internal/checker/tsplus_operators.go:140–171`: discovery checks the left
  operand, then candidate checking performs generic instantiation and applicability
  checks in both skip-context-sensitive and normal modes. Each of these paths can
  recursively recheck nested binary operands.
- `tsc/internal/checker/tsplus.go:145–183`: candidate result lookup walks the
  provenance DAG, allocating a visited set for each lookup. Repeated checks and
  repeated provenance searches compound the cost of long chains.
- `tsc/internal/checker/tsplus_replay.go`: successful request provenance is retained
  and joined into later requests for cached types/signatures.

Commit `957cf8219e` replaced candidate/result maps with immutable shared provenance
DAGs. That change is relevant to the observed lookup hot path, but this investigation
has **not** bisected the regression or established that reverting that commit fixes
it. Recursive operator rechecking is independently visible in the stacks.

A standalone no-emit reproducer also demonstrates sharply increasing cost without
fncts or its wrapper:

```ts
export {};
/** @tsplus type Box */
export interface Box { readonly value: number }
/** @tsplus operator Box + */
export function add(left: Box, right: Box): Box {
  return { value: left.value + right.value };
}
declare const a: Box;
export const result = a + a + a + a + a + a + a;
```

With the final expression expanded to different operand counts, direct checks using
`--noEmit --strict --target esnext --module esnext` took approximately 0.20 seconds
for 3–9 operands, 0.34 seconds for 11, and 2.31 seconds for 13. The 15-operand check
was still running at its 15-second limit. These measurements establish pathological
chain scaling, not a formally determined complexity bound.

## Follow-up

A compiler fix should avoid repeated semantic work over overlapping operator
subtrees while preserving contextual generic inference, overload rejection isolation,
and replay/publication correctness. Candidate lookup indexing or memoization should
also be evaluated without reintroducing the descendant-map copying that provenance
sharing was intended to remove.

Add an overloaded-operator-chain regression/performance test: the existing fluent
chain benchmark does not exercise this path. Validate both standalone chains and
fncts's original SortedMap/HashSet tests before attempting a full forced build.

Separately, streaming compiler diagnostics/progress in the fncts wrapper would make
slow projects visible, but would not fix this compiler slowdown.

No compiler or fncts source fix was made during the initial investigation. The previous
successful-build compatibility record should not be read as evidence that this
installed revision completes a forced build in reasonable time.

## Mitigation research

### CPU profile

An isolated compiler built from the same revision captured an eight-second CPU
profile while checking the original SortedMap test plus globals. The temporary
profiling change stopped the profiler after eight seconds so the investigation
could terminate its own compiler without losing the profile. It did not change
semantic checking. Of 11.10 seconds of sampled CPU time, `visitTsPlusProvenance`
accounted for 39.55% flat and 67.39% cumulative time. Map operations and GC were
also prominent. This quantifies provenance traversal's importance in that sampling
window; it does not establish that provenance indexing alone fixes chain scaling.

All experimental compiler changes in the mitigation research below were confined
to a temporary archived checkout. Production compiler and fncts sources were left
unchanged during that research phase. Fresh Go
build caches were session-local and removed after the experiments.

### 1. Immediate workaround: make the operation explicit

For these tests, `TestResult` is a `FreeBooleanAlgebra<FailureDetailsResult>`, and
its `&&` registration is the ordinary exported `and_` function in
`@fncts/test/data/FreeBooleanAlgebra/api`. Replacing only long assertion return
chains in temporary copies with nested ordinary calls, preserving left association,
removed the blocking operator-resolution path:

```ts
import { and_ } from "@fncts/test/data/FreeBooleanAlgebra/api";

// Same association as a && b && c for this registered operation.
return and_(and_(a, b), c);
```

| Original test file, temporary explicit-call version | Check result |
| --- | --- |
| SortedMap, one long chain rewritten | Passed in 0.456 seconds |
| HashSet, ten long chains rewritten | Passed in 1.100 seconds |

Successive local initializers retaining one overloaded binary operation per
initializer are another measured workaround (0.48 and 1.37 seconds respectively,
as recorded above). Explicit calls are preferable when the implementation identity
is known: they avoid overloaded binary resolution altogether without changing the
library operation. Neither rewrite was runtime-tested here. Do not apply a blanket
rewrite to native boolean `&&`, lazy operands, different registered operations, or
mixed operator trees; short-circuit behavior, evaluation order, association and
automatic/lazy/trace arguments require separate validation.

### 2. Small compiler optimization: avoid an identical second check mode

`checkTsPlusBinary` currently performs preliminary inference/applicability using
`mode | CheckModeSkipContextSensitive`, followed by full inference/applicability
using `mode`. When the incoming mode already contains `CheckModeSkipContextSensitive`,
those two mode expressions are identical. An isolated prototype guarded the second
phase with:

```go
if mode&CheckModeSkipContextSensitive == 0 {
    // Existing second instantiation/applicability phase.
}
```

No provenance changes or general expression caches were included in this variant.

| Check | Unmodified compiler | Duplicate-phase prototype |
| --- | --- | --- |
| Standalone 15-operand overloaded `+` chain | Exceeded 20 seconds | Passed in 0.344 seconds |
| Original HashSet test plus globals | Exceeded 20 seconds | Passed in 17.434 seconds |
| Original SortedMap test plus globals | Exceeded 20 seconds | Exceeded 25 seconds |
| Original complete base test project | Exceeded its earlier limit | Exceeded 25 seconds |

This is a promising partial mitigation, not a complete fix. A second identical-mode
check can still encounter changed inference/cache state, so semantic equivalence
must be tested rather than inferred solely from equal mode bits. No checker
regression suite, emit comparison, full workspace build, or runtime suite was run
for this research prototype. The guard should also be assessed for the analogous
indexer path, but that path was not changed or measured here.

### 3. Supporting optimization: improve provenance lookup

Keep the immutable DAG for retained snapshots and replay, but investigate a bounded
request/candidate lookup index or memo. Preserve newest-write-wins traversal and
child-before-parent lookup precedence. Negative lookup entries must be invalidated
or versioned when `set`, successful-child merge, or replay creates a newer root.
Avoid cloning an entire descendant map into each nested request: that reintroduces
the retained-memory problem that sharing was designed to solve.

A conservative isolated experiment added a 256-bit source-position membership
summary to each DAG node, combined summaries with bitwise OR on joins, and skipped
subtrees that could not contain the queried node. Exact node identity and newest-first
ordering still determined matches. This prototype did **not** unblock either
SortedMap or HashSet within 20 seconds. Position collisions and repeated writes for
the same source nodes limit this strategy; the negative result does not rule out
an exact index or a more effective bounded memo.

Scratch-buffer reuse or compact visited sets may reduce allocations, but do not
remove the repeated semantic checks that generate provenance. Measure both CPU and
retained memory before selecting a lookup design.

### 4. Structural compiler fix: reuse checked operands with valid provenance

The durable target is to avoid repeatedly checking overlapping operator subtrees
through discovery, generic inference, and applicability. Possible designs are:

- A request-scoped operand memo that retains both the checked type and descendant
  provenance, replaying that provenance only into the active transaction.
- A carefully bounded bottom-up fast path for operator chains, using prechecked
  operands through shared inference/applicability interfaces rather than duplicating
  ordinary checker semantics.

Neither is safe as an unconditional AST-node-to-Type cache. Contextual type, check
mode, mutable inference state, flow narrowing, diagnostics and selected extension
plans can differ between attempts. `checkExpressionCachedEx` deliberately bypasses
its normal cache for non-normal modes, and contextual operand checks call
`checkExpressionEx` with contextual/inferential flags. Merely routing those calls
through the ordinary cache does not establish valid reuse.

Start with audited context-independent cases and measure hit rates on the actual
assertion chains. A restriction to identifier/literal operands can improve the
standalone reproducer while missing fncts's assertion calls entirely. The ordinary
`isContextSensitive` predicate detects particular contextual function forms, not
all context dependence of generic calls or overloaded binary expressions; it is
not a sufficient standalone cache-eligibility test.

Required coverage includes contextual generic right operands, overloaded callbacks,
right-side registration discovery, native fallback, losing candidates followed by
winners, blocked inference and transient flow, repeated requests, cancellation,
lazy/auto/macro/trace behavior, and checked/direct/noCheck emit. Cached types must
not suppress needed diagnostics or lose descendant operation/import plans.

### 5. Operational improvements

- Avoid launching concurrent forced builds against the same outputs; they add CPU
  contention and can race on emitted files/build-info. Existing user processes were
  not stopped during this research.
- Stream compiler output in `scripts/tsc.mjs` while continuing to collect `TSFILE:`
  records for successful-build postprocessing. This improves observability, not
  compiler throughput.
- Check cancellation periodically in long provenance traversals/operator work.
  The investigation's own profiled compiler did not exit within 15 seconds of
  SIGINT in one experiment; responsiveness is a separate concern from throughput.
- Add increasing-depth overloaded-operator benchmarks, not only fluent-chain
  benchmarks. Count repeated checks/lookup visits as well as measuring time and
  allocations; avoid fragile wall-clock pass/fail thresholds.

Recommended sequence: use explicit operations only if an immediate source workaround
is acceptable; validate the duplicate-phase guard as a small independent change;
then address operand rechecking and lookup indexing with semantic and emit regressions.
A generic node-only cache, removal of transaction isolation, global `noCheck`, or
an unverified rollback of provenance sharing is not an appropriate correctness-preserving
fix.

## Implemented durable fix

### Completed operator resolution, not an expression-type cache

`tsplus_operators.go` now treats a successful operator application like an ordinary
resolved call: after ordered discovery and preliminary applicability, a normal
transaction completes operand inference/applicability in normal argument mode.
`tsplus_replay.go` retains the resulting signature and the exact provenance delta
from that operator's own request. A later check returns the signature's raw return
type and replays the delta into the active transaction. The ordinary enclosing
`checkExpressionEx` post-processing still runs.

An outer losing overload can discard publication without destroying independently
completed descendant checks. A later winning overload replays those checks without
rechecking the entire nested operator tree. Cache snapshots never include unrelated
pending work from the enclosing candidate, and native fallback, failed candidates,
recovery, error/silent-never results, and incomplete checks are not retained as
successful operator entries.

Signature-help/type-only/probe transactions, partially blocked inference, and
transient loop-flow checking neither consume nor replace normal operator entries.
`SkipGenericFunctions` can reuse a completed non-function result, but generic
function-returning candidates retain mode-aware deferral rather than being forced
through the complete normal phase. Function-valued cached results are bypassed in
that mode. This distinction is necessary because the flag also occurs on normal
outer generic inference: excluding every such request would miss the assertion
chains that need the optimization.

Operand checking strips inherited contextual/inferential flags before supplying
its own contextual type and inference context, matching the ownership used by
ordinary call applicability. A new generic-function-operand regression exposed a
pre-existing panic when a nil operand inference context inherited an outer
inferential flag. The installed old compiler reproduced that panic; the corrected
operand modes pass both checking and emitted execution.

### Bounded transaction lookup indexes

Each active candidate lazily indexes its pending provenance. Unchanged roots allow
constant-time positive and negative lookups. New right-hand append subtrees are
applied in chronological order, preserving newest-write-wins semantics. Replacing a
root rebuilds its index. Snapshots remain immutable DAGs and never retain indexes.

A checker-wide budget limits candidate indexes to 8,192 result entries in total.
Exhaustion discards an index and uses ordered traversal; unchanged declined roots
are not repeatedly reindexed. Rebuild, cancellation, rejection and successful
completion reclaim the accounted entries. Candidate-context cancellation is polled
during indexing and direct candidate lookup. The budget bounds retained lookup
entries, not transient traversal scratch memory or every possible fallback cost.

### Validation

All original fncts sources were unchanged. The final binary was built with
`go build -pgo=off`; Go commands used a temporary session-specific build cache,
removed after validation.

| Final check | Result |
| --- | --- |
| Original SortedMap test plus globals, no emit | Passed in 0.274 seconds |
| Original HashSet test plus globals, no emit | Passed in 0.271 seconds |
| Original complete base test project, no emit | Passed in 0.610 seconds |
| Forced fncts workspace build script, including Tag-ID postprocessing | Passed in 8.63 seconds, zero TypeScript diagnostics |
| Fresh emitted-JavaScript fncts runtime suite | 64 files / 2,015 tests passed in 26.55 seconds |
| Generic-call-operand `+` chains of 15 / 100 / 1,000 operands | Passed in 0.191 / 0.261 / 0.915 seconds |

The forced build and runtime suite used an isolated archive of the clean fncts
checkout so the three pre-existing compiler processes could not race on validation
outputs. Dependencies were linked to the installed external packages, with workspace
package links redirected to the archive. `pnpm build --force` initially tried to
reinstall dependencies because the checkout location changed, and aborted its
modules-directory prompt without a TTY. Validation therefore invoked the exact
package build script directly:

```sh
FNCTS_TSC=/path/to/rebuilt/tsc node ./scripts/tsc.mjs -b --verbose --force
node node_modules/vitest/vitest.mjs run
```

The final Go validation command passed:

```sh
go test -p 2 ./tsc/internal/checker ./tsc/internal/tsplustest \
  ./tsc/internal/compiler ./tsc/internal/execute/tsctests \
  -run TsPlus -count=1 -timeout=180s
```

The complete checker and tsplustest packages also passed before the final additional
generic-operand/logical-context regressions. Coverage includes large generic-call
and fluent-operand chains, contextual callbacks and generic right operands,
rejected outer overloads, logical `&&`/`||`/`??` contexts, generic function results
and operands, loop flow, blocked inference, probes, cancellation, bounded index
retention, generated imports, CommonJS/ESNext execution, direct/noCheck/checked
emit, and repeated emit. Independent source review found no outstanding issues.

`BenchmarkTsPlusCheck/operator-chain` now exercises assertion-shaped nested operands
at depths 10 and 100. A single final iteration measured 0.215 and
0.181 seconds respectively, including program/library construction; these are
smoke measurements, not statistically meaningful timing comparisons.

`built/local/tsc` was refreshed for local use. The npm-installed native compiler was
not replaced, and pre-existing compiler processes were not stopped. After stopping
stale builds, fncts can explicitly use the rebuilt binary with:

```sh
FNCTS_TSC=../typescript-go/built/local/tsc pnpm build --force
```

Refresh the local npm compiler packages/install separately to change the default
compiler used without `FNCTS_TSC`.
