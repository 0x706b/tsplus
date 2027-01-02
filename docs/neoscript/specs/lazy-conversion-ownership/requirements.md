# Requirements: Let consuming operations own lazy conversions

See [Design](./design.md) and [Tasks](./tasks.md). This plan replaces the collection rule from [the earlier fix](../lazy-fluent-arguments/design.md), not its runtime guarantees.

As a tsplus developer, I want to pass `log.update(xs => [...xs, "outer"])` directly to `IO.defer` or `IO.acquireRelease` without writing a thunk. A thunk is a zero-argument function that delays evaluation. As a checker maintainer, I want the operation that requires the thunk to record that decision without special rules in the generic result collector.

## Acceptance criteria

- R1. When a selected signature requires conversions, the consuming operation's `Plan.Lazy` shall name each converted source expression exactly once, receiver first and then arguments in order. An operand shall not record a conversion requested by its consumer. A nested call can own conversions for its own inputs.
- R2. When applicability runs more than once, the last successful pass of the winning attempt shall determine the complete list, including an empty list. Replaying a child shall not change its consumer's list. Replaying the winning consumer shall retain its list. Rejected attempts, diagnostic recovery, blocked inference, canceled checks and signature help shall not publish conversions.
- R3. When the collector sees multiple writes for a node, it shall use the entire newest result. It shall not recover a lazy conversion from an older result or a prefilled map. Staging a conversion list shall preserve all other current fields on the consumer. A pass with no conversions and none to remove shall not create a plan solely for lazy handling.
- R4. When a fluent call with a contextually typed arrow supplies a lazy argument, the emitted thunk shall evaluate it zero times before invocation and once per invocation. Explicit thunks shall not gain another wrapper. Eager winners shall receive values immediately. These rules apply after diagnostics, on direct emit, with `noCheck`, and after signature help. Checked code shall retain contextual typing and existing diagnostics.
- R5. When the pipe optimizer considers a stage, the checker and transformer shall agree on whether the stage itself needs wrapping. A wrapped stage shall not request an optimization-only runtime import. Conversions of the stage's own inputs alone shall not disable an otherwise eligible optimization.

## Scope

Cover the existing receiver and argument checks, including ordinary calls, constructors, static, fluent and pipeable extensions, getters, indexers and binary operators. Preserve existing restrictions on synthetic expressions, spread, `await`, `yield`, `any` and `never`. Do not change inference, overload ranking, cache policy, publication guards, public APIs, the plan schema, the transformer, dependencies or downstream IO code. Do not introduce a general plan merge or migrate other adaptations.
