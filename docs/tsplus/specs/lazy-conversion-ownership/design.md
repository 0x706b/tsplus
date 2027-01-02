# Design: Let consuming operations own lazy conversions

See [Requirements](./requirements.md) and [Tasks](./tasks.md). Paths below start at `tsc/internal/`.

## Why ownership matters (R1, R3)

In `IO.defer(log.update(xs => [...xs, "outer"]))`, `update` selects a fluent operation and `defer` requires a thunk around its argument. Previously, both wrote to the `update` result. A later operation-only write hid the wrapper and the runtime tried to call a value. The current workaround in `checker/tsplus.go` recovers `Plan.Lazy` from older writes. It cannot distinguish a missing conversion from an intentional empty list.

Keep `update`'s operation on `update`. Put `LazyConversion{Expression: updateCall}` on the `defer` call alongside its own operation. This follows the consumer ownership used for auto arguments. Restore uniform newest-write-wins collection rather than changing replay precedence or merging fields.

## Build one list per applicability pass (R1–R4)

1. In `checker/checker.go`, start a local nil slice of `tsplus.LazyConversion` in the non-JSX path of `isSignatureApplicable`. Pass its address to `tsPlusLazyReceiverTarget` and `tsPlusLazyTarget` in `checker/tsplus_lazy.go`. Forward it through the receiver helper. Keep the existing target type and success returns. At the current staging site, append the validated expression instead of writing a plan. Retain all eligibility checks, diagnostic locations and early returns. Collect only once per source node if the effective inputs repeat it. Do not allocate a map on ordinary calls.
2. After receiver, argument, relation and rest checks succeed, pass `node` and the list to a checker-local staging helper in `tsplus_lazy.go`. Use the supplied operation node, not `expression.Parent`. The latter can be a property access rather than the call. On failure discard the local list. Do not skip all calls with `reportErrors` because getter checks use that mode on success.
3. Skip staging when tsplus is inactive or inference is blocked. For an empty list, skip the write if `currentTsPlusResult(node).Plan.Lazy` is empty. Otherwise use `stageTsPlusPlan` to assign the complete list, including nil to clear an earlier list. Do not append to a cached slice. This preserves unrelated fields and uses the existing candidate transaction. Keep the inactive fast path before looking up the current result. Use the existing indexed candidate lookup, not an additional provenance scan.
4. Remove the `Plan.Lazy` branch in `collectTsPlusProvenance`. Keep its traversal-local `seen` set so the newest write replaces a prefilled entry. Leave intermediate lookups, caches and publication rules alone.

`chooseOverload` can repeat applicability after contextual inference. `checkTsPlusIndexer` and `checkTsPlusBinary` in `checker/tsplus_operators.go` also run two checks. Each successful pass replaces its own operation's list. If the final pass fails, the enclosing attempt discards earlier writes. `tsplus_members.go` supplies the getter access as the owner. `tsplus_do.go` uses synthetic inputs, which remain subject to the existing restrictions. No caller needs to reconstruct an owner or change the `isSignatureApplicable` signature.

## Emit and pipe optimization (R5)

`tsplus/plans.go` already stores expression pointers and clones the list. `transformers/tsplustransforms/fluent.go` indexes each conversion by `Expression`, regardless of its owner. `wrapLazy` and the transformer's pipe optimizer use that index. Do not change them.

In `checker/tsplus_pipe_optimization.go`, remove the lookup in the stage's own `plan.Lazy`. For eligible direct binary and call parents, read the parent plan once and reject a stage when a parent conversion names that exact stage. Reuse the parent plan for existing macro and receiver checks. Keep the stage's own macro, evidence, optional-chain and spread guards. Preserve the direct callee case and all existing shape checks. This parent lookup is specific to the direct shapes this optimizer recognizes, not the rule for finding owners during checking. `PrepareTsPlusEmit` must still clear `DataFirst` for an ineligible stage before import preparation.

## Verification and risks

- R1, R4: Inspect plans by source-node identity. Check a lazy receiver plus multiple arguments, nested consumers, explicit thunks and an eager winner. Keep the four-mode Node.js assertions in `TestTsPlusLazyFluentCallback` and extension coverage in `TestTsPlusLazyAutoExtensions`.
- R2, R3: Exercise nonempty-to-empty, changed and repeated lists within a single candidate. Check that an empty first pass writes nothing. Verify rejection, child replay, consumer replay, and other fields on the newest result. Retain existing blocked, cancellation, probe and diagnostic tests. The principal risk is retaining an earlier pass's conversion after a later pass removes it.
- R5: Test the checker predicate with direct call and binary parent plans. Compare a conversion targeting the stage with a conversion targeting only an input. Check prepared `DataFirst`, runtime import use and emitted behavior with existing pipe fixtures. Use focused constructed plans for shapes that source syntax cannot express.

No persisted data or external interfaces change. The internal location of `Plan.Lazy` changes intentionally. Assertions that inspect only an operand can pass vacuously after the move, so test the consumer as well.
