# ts-plus port architecture and style review

## Scope and assessment

Reviewed port snapshot: **`85cc7b66d6`**, against pinned upstream **`6161772c1370bdd4a82f808e6823bd755eb1870d`**, the [original ts-plus specification](../../../tsplus/docs/tsplus/README.md), and the [port plan](../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md).

This is a read-only source-state review, not a record of fixes or a full compatibility certification. Line references describe the reviewed snapshot and will drift. Paths below are relative to the `typescript-go` repository root.

The port is **well separated physically, but less well integrated with typescript-go's cache lifetimes and demand-driven work model**.

The dedicated `tsplus*.go` files, program-owned annotation overlays, checker-local semantic state, and checker-free emit plans are good choices. The review does not recommend reorganizing the whole port or translating it more literally from TypeScript. The main improvements concern making those boundaries behave like native compiler boundaries, rather than adding another layer beside them.

## Highest-priority findings

### 1. P1: Semantic-plan publication does not honor the transient control-flow boundary

**Files:** `tsc/internal/checker/tsplus_replay.go:17–33`, `tsc/internal/checker/checker.go:8692–8699`.

Upstream deliberately avoids caching a resolved signature while `flowLoopStack` is nonempty: that signature may depend on temporary control-flow types.

The ts-plus wrapper checks cancellation and partially blocked inference, but not this condition. Even when upstream restores the old signature, the wrapper can still call `request.finish(true)` and publish the associated selections, conversions, evidence, or diagnostics. This gives ts-plus decisions a longer lifetime than the signature computation that justified them.

Normal-mode signature resolution during flow analysis is reachable through `getEffectsSignature` (`tsc/internal/checker/flow.go:2092–2097`). Avoiding a replay-cache write alone does not prevent pending results from being published or merged into an enclosing transaction.

**Recommended direction:** Make semantic-plan publication follow the same flow-stability rules as signature caching. Distinguish transient computations from stable provenance, rather than treating successful normal-mode resolution as sufficient for publication. Preserve independently stable descendant provenance for later normal replay.

**Validation needed:** Add a checker-level regression with a nonempty `flowLoopStack`, pending plans, and an uncached/restored signature; those plans must not publish. Then exercise an annotated predicate/overload inside a loop and compare pre-diagnostic querying, ordinary checking, and emit.

This is a source-level correctness concern. The review did not reproduce an erroneous emitted program from it.

### 2. P1: Replay caches duplicate entire descendant result sets

**Files:** `tsc/internal/checker/tsplus_replay.go:23–31,66–74`, `tsc/internal/checker/tsplus.go:152–179`.

Each enclosing signature or cached-expression request retains a cloned map of its pending descendant results. Completing nested transactions also clones results into their parents.

For nested fluent chains, each ancestor can retain the same descendant decisions again. This produces **quadratic retained provenance and cloning work**, unlike upstream's per-node type/signature slots. The copies can include recursively cloned derivation trees, not just small identifiers (`tsc/internal/tsplus/plans.go:160–198`).

The existing fluent memory benchmark uses independent calls (`tsc/internal/tsplustest/benchmark_test.go:47–49,102–103`), so it does not establish scaling for this topology.

**Recommended direction:** Store each immutable semantic result once and represent replay dependencies through shared references, deltas, or a provenance DAG. Keep defensive cloning at public detached-result boundaries, rather than at every internal transaction boundary.

**Validation needed:** Add nested-chain workloads at increasing depths, measuring retained result records, allocations, and replay correctness after outer rejection and signature-help probes.

### 3. P1: Negative input dependencies do not fully integrate with symlink identity

**Files:** `tsc/internal/compiler/tsplus_inputs.go:111–133`, `tsc/internal/compiler/tsplus_dependencies.go:59–75`, `tsc/internal/project/tsplus.go:43–58`.

A failed read records the logical filename and attempts `Realpath` on that missing leaf. The filesystem adapters return the original spelling when resolution fails (`tsc/internal/vfs/osvfs/os.go:142–151`, `tsc/internal/vfs/iovfs/iofs.go:183–190`).

Consequently, an initially missing input beneath a directory symlink may never acquire a physical-target dependency. For example:

```text
/p/link -> /shared
tsPlusConfig: "./link/maps.data"
```

If the file starts absent and is then created as `/shared/maps.data`, a physical-path creation event does not match the recorded `/p/link/maps.data` dependency. Retaining previous aliases cannot help when the alias was never successfully resolved. A nonstandard extension also avoids the session's ordinary relevant-extension fallback.

The existing physical-event regression begins with an existing symlink target (`tsc/internal/project/tsplus_test.go:205–216`), so it does not cover this initial-negative-lookup case.

**Recommended direction:** For negative lookups, canonicalize the nearest existing parent and append the unresolved suffix. Record both the physical negative dependency and logical alias. Preserve narrow matching rather than treating every descendant of a positive directory probe as relevant.

**Validation needed:** Add a mutation test beginning with a missing input under a directory symlink. Deliver the physical-target creation event and compare the reused project with a fresh session. This scenario is source-traced; the review did not execute a new regression for it.

**Follow-up:** Finding #3 is addressed by nearest-existing-parent canonicalization and negative-input mutation coverage; see [negative input dependencies beneath directory symlinks](implementation/negative-input-symlinks.md) for the implementation, validation, and remaining boundary.

## Architectural mismatches worth cleaning up

### 4. P2: Find References implements a second, eager search pipeline inside the checker

**Files:** `tsc/internal/checker/tsplus_services.go:189–246`, `tsc/internal/ls/findallreferences.go:1289–1290,2754–2757`.

Once a ts-plus reference family is recognized, `TsPlusReferenceNodes` checks every supplied source file and walks each complete AST.

Ordinary reference search first filters files through their name tables and then performs semantic verification. The ts-plus path bypasses that architecture, forcing unrelated semantic checking on cold requests and full AST traversal on subsequent requests. The review did not measure request latency.

**Recommended direction:** Keep candidate discovery in the language-service reference machinery. Use name/token filtering for named extensions and globals, specialized token enumeration for operators/indexers, and annotation identity as the final semantic check. The checker should answer semantic questions about candidates, not own a parallel whole-program search implementation.

Retain pre-diagnostic navigation and operator/index reference-symmetry regressions when changing this boundary.

**Follow-up:** Finding #4 is addressed by language-service candidate discovery and per-candidate checker verification; see [demand-driven ts-plus references](implementation/demand-driven-references.md) for the implementation, validation, and remaining boundaries.

### 5. P2: Single-file syntax diagnostics initialize the entire annotation world

**Files:** `tsc/internal/compiler/program.go:781–784`, `tsc/internal/compiler/tsplus.go:22–58`.

A cold `GetSyntacticDiagnostics` request for one file calls `TsPlusAnnotations()`. That loads maps, extracts annotations from every source file, discovers external metadata, and constructs/fingerprints the complete index.

The requested result only needs that file's source-annotation diagnostics. External-input diagnostics are returned separately through program diagnostics (`tsc/internal/compiler/program.go:858–869`).

This unnecessarily couples the cheap, per-file syntax boundary to program-wide filesystem and module-discovery work.

**Recommended direction:** Separate per-file source extraction/diagnostics from program overlay initialization. Reuse the immutable source records when constructing the ordered program index.

**Validation needed:** Add an instrumented-host test asserting that a cold single-file syntax request does not read maps/external metadata or extract unrelated files.

This finding concerns direct compiler API use. The project builder eagerly initializes the index, so it should not be described as repeated filesystem work on ordinary language-service syntax requests.

**Follow-up:** Finding #5 is addressed by program-local per-file source extraction shared by syntax diagnostics and index construction; see [demand-driven source-annotation syntax diagnostics](implementation/demand-driven-syntax-diagnostics.md) for the implementation, instrumented regression coverage, validation, and remaining boundaries.

### 6. P2: Declaration emit repeatedly reconstructs program-wide metadata indexes

**Files:** `tsc/internal/compiler/tsplus_emit.go:119–126`, `tsc/internal/transformers/tsplustransforms/declarations.go:39–68`.

Every emitted declaration file scans the complete annotation index. All program-wide auto/macro annotations are retained, and each metadata transformer rebuilds declaration maps and walks relevant source trees to recover variable-statement ownership.

That introduces `O(emitted files × annotations)` index examination, plus repeated source-tree traversal and allocation.

**Recommended direction:** Put declaration/source/variable-owner lookup tables in the immutable program index. Let declaration serialization query metadata by original declaration identity. Foreign auto/macro metadata must remain available for inferred cross-file signatures; simply filtering it out would be incorrect. Keep synthesized comments and imports in per-emission mutable state.

Retain inferred cross-file declaration-metadata and declaration round-trip regressions.

**Follow-up:** Finding #6 is addressed by immutable program-index source/declaration/variable-owner lookups and per-node declaration serialization queries; see [indexed declaration metadata](implementation/indexed-declaration-metadata.md) for the implementation, regression coverage, lookup benchmark, and remaining boundaries.

### 7. P2: Operator discovery changes the complexity of unrelated native expressions

**Files:** `tsc/internal/checker/tsplus_operators.go:123–190`, `tsc/internal/checker/checker.go:12651–12678`.

Once any registration matches an operator token, discovery checks operand trees with `SkipContextSensitive`. If no extension applies, normal fallback can check those trees again. Discovery operands are reused only when the original request already had `SkipContextSensitive`.

Thus including an unrelated annotated library changes a normal left-associated native operator chain from linear traversal to quadratic work.

This is already acknowledged in the [P14 performance record](implementation/step-14/performance.md). It remains an architectural integration cost, not merely a missing optimization within an extension implementation. The review did not rerun the performance measurements.

**Recommended direction:** Establish one operand-discovery/checking protocol that preserves contextual callback checking without recursively rediscovering native prefixes. Avoid solving it with a context-insensitive global type cache.

**Follow-up:** Finding #7 is addressed for normal/contextual native operands by coordinated discovery and native fallback, with request-scoped syntax classification rather than a persistent type cache; see [native operator operand discovery](implementation/native-operator-discovery.md) for regression coverage, before/after measurements, and the remaining contextual-completion and inferential boundaries.

## Stylistic inconsistency

### 8. P2: Distinct semantic errors use one generic diagnostic plus English strings

**Examples:** `tsc/internal/checker/tsplus_do.go:138`, `tsc/internal/checker/tsplus_operators.go:87–92`, `tsc/internal/checker/tsplus_tailrec.go:28`.

Many unrelated semantic restrictions use `Invalid_ts_plus_input_Colon_0` with hard-coded English text. That collapses distinct failures into diagnostic code `50100` and leaves their substantive messages outside the normal generated/localized diagnostic catalog.

A generic diagnostic is reasonable for some external-input failures. It fits less well for stable language errors such as unsupported `Do` shapes or illegal index-extension assignment targets.

**Recommended direction:** Give stable semantic failures dedicated generated messages and codes. Retain the generic wrapper for genuinely dynamic input errors.

**Follow-up:** Finding #8 is addressed with dedicated generated diagnostics TS50200–TS50255 for stable semantic and emit restrictions. TS50100 remains for external-input and import-map errors; see [dedicated semantic diagnostics](implementation/semantic-diagnostic-catalog.md) for code allocation, compatibility, and validation.

## Boundaries to preserve

- **Program-owned overlays**, rather than mutating shared parsed declarations.
- **Checker-local registries and signatures**, rather than sharing semantic state between checkers.
- Reuse of **ordinary inference and applicability machinery**.
- **Checker-free prepared emit plans**, materialized before deferred printing.
- Independent JavaScript and declaration preparation.
- The explicit rejection of incompatible Node transformer plugins.

Conservative incremental invalidation is intentional and safer than unsound reuse. However, disabling persisted-state reuse and forcing enabled solution projects to rebuild remains significant architectural debt, especially with default enablement (`tsc/internal/execute/incremental/incremental.go:45–48`, `tsc/internal/execute/build/buildtask.go:370–371`). It should eventually be replaced by a versioned semantic-world fingerprint, not merely have its guards removed.

## Recommended order

1. Fix transient-CFA publication and negative-input symlink tracking.
2. Replace flattened replay maps with shared immutable provenance.
3. Restore demand-driven work in references, syntax diagnostics, and declaration metadata.
4. Address native operator rediscovery and diagnostic catalog consistency.

## Validation performed

The following focused tests passed from the `typescript-go` repository root:

```sh
go test ./tsc/internal/tsplus -count=1
go test ./tsc/internal/checker -run TsPlus -count=1
```

The review did not run the full compiler/project/fourslash matrix, add regression tests, or run new benchmarks. The source-level findings above are not presented as newly executed end-to-end reproductions. No code files were modified during the review.
