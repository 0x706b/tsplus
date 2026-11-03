# Replay provenance

Signature and cached-expression replay retain immutable ordered provenance DAGs. A candidate adds a detached result once and successful children join their roots into the parent; cached roots remain valid even if an enclosing candidate is rejected. Replay joins the cached root into the current candidate. At publication, newest writes win per source node; public results and prepared emit plans remain detached copies. Probe, cancellation, blocked-inference and transient-flow transactions retain their existing isolation rules.

## Candidate lookup indexes

Active candidates lazily index pending results. An unchanged root supports constant-time positive and negative lookups; appended subtrees update the index in chronological order. Replacing a root rebuilds the index. A checker-wide budget caps the total number of indexed entries at 8,192. Candidates that cannot fit use ordered traversal instead, and do not retry the same declined root. Index entries are released on rebuild, cancellation, rejection and completion. Retained DAG snapshots never retain indexes. This bounds lookup-entry retention across nested candidates, not traversal scratch memory or every fallback cost.

## Operator resolution replay

Successful operators retain a fully checked signature together with the exact provenance delta of their own request. Reuse joins that delta into the active candidate rather than publishing directly. As with ordinary call resolution, normal transactions finish candidate operand checks in normal argument mode even when discovery originated in a skip-context-sensitive check. The enclosing expression's generic-function post-processing still runs on the returned type; this is not an arbitrary expression-type cache.

Probes, type-only/signature-help transactions, partially blocked inference and transient flow resolve independently without consuming or replacing normal operator entries. Generic function-returning candidates preserve deferral under `SkipGenericFunctions`; ordinary non-function results can still be reused in outer generic inference. Failed/native/recovery and incomplete checks do not create successful operator entries. Operand checks establish their own contextual/inference modes rather than inheriting an outer inferential flag with no corresponding inference context.

## Coverage and measurements

`TestTsPlusNestedProvenanceSharing` checks retained DAG/result counts at depths 16, 64 and 256 and replay after outer rejection. Provenance-index tests compare randomized lookup/update sequences with direct traversal and cover budget exhaustion/reclamation, many simultaneously active candidates, replacement, replay, and cancellation. Operator tests cover long assertion-shaped chains, contextual inference, generic operands/results, outer overload rejection, loop flow, checked/direct/noCheck emit, signature-help followed by normal preparation, and repeated CommonJS/ESNext execution.

`BenchmarkTsPlusCheck/operator-chain` and `/fluent-chain` exercise increasing nested source chains. A single current operator-chain iteration on an i9-11900K measured 49,323,936 B / 271,135 allocations at depth 10 and 86,281,536 B / 321,224 allocations at depth 100. Program and standard-library construction are included; these are smoke measurements, not isolated provenance costs or a statistical comparison.

See the [fncts performance investigation and implementation validation](../fncts-build-performance.md#implemented-durable-fix) for source-workload measurements, validation commands, and the cache correctness contract.
