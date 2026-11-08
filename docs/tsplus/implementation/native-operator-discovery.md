# Native operator operand discovery

This implements finding **#7** in [the architecture review](../architecture-review.md).

## Research and design

The previous operator path checked both operands with `SkipContextSensitive` whenever the annotation index contained the operator token. If neither operand selected an extension, normal native checking visited both operands again. Each native prefix in a left-associated chain repeated discovery for all of its descendants. An unrelated same-token annotation therefore introduced quadratic discovery work and allocations.

An expression type cannot safely be cached without its checking context. In particular, callbacks must not acquire parameter types before the selected operator signature supplies their context. Upstream `isContextSensitive` is an overload-inference predicate, not a complete test for contextual forwarding: it does not recurse through `&&` or comma expressions. Generic calls also have their own signature resolution and argument-checking modes; changing their outer `SkipContextSensitive` bit does not replace those internal modes.

The implementation uses one operand-checking protocol:

- Discovery checks independent operands in the enclosing operand mode, without forcing `SkipContextSensitive`.
- Context-forwarding operands containing functions retain deferred discovery. Classification follows logical expressions, comma's right operand, parentheses, const assertions, conditionals, object/array properties and elements, spreads, JSX containers, and yields. Functions are conservatively classified as needing context, including explicitly typed functions.
- Native fallback reuses completed independent operand types in normal and contextual checking. Discovery continues to strip `Contextual` and `Inferential` from operand mode. Contextual information remains available on the contextual-type stack. Inferential fallback is deliberately rechecked: those checks can mark skipped generic functions and trigger higher-order inference retries, so retaining only the resulting type is insufficient.
- Classification is a syntax-only memo scoped to the outer binary check, shared with nested discovery and native fallback and cleared by `defer`. This prevents logical-prefix classification from itself becoming quadratic. It stores no types, signatures, flow state, or semantic selections.
- Ordinary native paths with no matching operator registration retain their original checking, including destructuring assignment.

Operator ordering, attempted-candidate error recovery, applicability checking, and successful signature/provenance replay remain unchanged. The existing cancellation, inference, transaction, and transient-control-flow guards still govern semantic-plan publication.

## Regression coverage

`tsc/internal/tsplustest/operator_discovery_test.go` adds:

- Right-tag operator selection with callbacks beneath `&&`, `||`, `??`, conditionals, object/array containers, const assertions, and comma expressions. These must receive the selected signature's parameter context rather than implicit `any`.
- Higher-order generic-function inference through an unrelated logical operator registration.
- Mixed native prefixes and selected extensions, including callback operands, overload rejection, direct emit, checked emit, signature-help probing, and repeated runtime emit.
- Increasing native call chains using `+`, `&&`, `||`, and `??`, with an unrelated same-token registration, both enabled and disabled. Each workload runs as a top-level initializer and as a contextually checked call argument.

Existing tests retain native diagnostic parity, generic contextual calls, callback inference, failed-candidate behavior, pipeable operators, loop-flow checking, and operator-plan replay coverage.

## Measurements

Linux amd64, Intel i9-11900K; Go benchmark `-benchtime=3x -count=1`. The benchmark constructs and checks a fresh program without standard-library loading (`NoLib`, file semantic diagnostics only). This isolates discovery allocations better than the existing whole-library benchmark, but is not a pure traversal benchmark.

The same new benchmark was copied into an isolated worktree at pre-change commit `9276726c85`. Enabled arithmetic results:

| Links | Contextual call argument | Before ms/op | After ms/op | Before B/op | After B/op | Before allocs/op | After allocs/op |
| ---: | :---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 100 | no | 7.77 | 0.93 | 3,200,461 | 211,792 | 57,484 | 2,423 |
| 100 | yes | 7.79 | 0.85 | 3,202,258 | 217,109 | 57,499 | 2,447 |
| 1,000 | no | 744.26 | 8.23 | 297,488,445 | 1,384,842 | 5,516,181 | 15,679 |
| 1,000 | yes | 765.01 | 8.55 | 297,494,712 | 1,388,045 | 5,516,194 | 15,694 |

At 4,000 arithmetic links the new enabled path used about 5.24 MB / 59,800 allocations, in both contexts. Disabled used about 1.58 MB / 7,540 allocations. The additional enabled allocation count grows approximately with chain length, rather than its square.

All four operators were measured at 100, 1,000, and 4,000 links in both contexts. For example, at 4,000 links, enabled/disabled `||` took approximately 116/114 ms at top level; `??` took 250/227 ms. Native compiler work itself is not linear in these complete workloads, even with ts-plus disabled. These timings do not establish a whole-compiler linear-time guarantee.

An initial unrestricted pre-change benchmark including the deepest logical chains exceeded the ten-minute command limit and was terminated. The before/after table uses a subsequent bounded arithmetic-only run; it does not infer missing baseline measurements.

## Validation

Passed from the repository root, using an isolated temporary `GOCACHE`:

```sh
go test ./tsc/internal/tsplustest ./tsc/internal/checker ./tsc/internal/tsplus -count=1
go test ./tsc/internal/ls ./tsc/internal/compiler ./tsc/internal/transformers/tsplustransforms -run TsPlus -count=1
go test ./tsc/internal/tsplustest -run '^$' -bench '^BenchmarkTsPlusNativeOperatorDiscovery$' -benchtime=3x -count=1
git diff --check
```

The final benchmark matrix was run in separate arithmetic and logical selections. The transformer package has no standalone test files; end-to-end transform coverage comes from `tsplustest`.

### fncts integration validation

The committed compiler was built with `go build -o built/local/tsc ./tsc/cmd/tsc`
(`Version 7.1.0-dev`) and selected explicitly through `FNCTS_TSC` in the sibling
`fncts` checkout. The supported wrapper completed a forced full project-reference
rebuild and its emitted-JavaScript Tag-ID postprocessing:

```sh
FNCTS_TSC=/absolute/path/to/typescript-go/built/local/tsc pnpm build --force
pnpm test run
```

Both commands passed. Vitest ran the freshly emitted JavaScript: **64 test files,
2,015 tests passed**, in 21.48 seconds. No fncts source changes were needed.

## Boundaries

This removes repeated native-prefix discovery for context-independent operand trees. Genuinely context-dependent operands still require discovery followed by contextual completion. Inferential requests retain native rechecking to preserve inference effects. This work does not introduce a type cache for those computations or claim a linear bound for arbitrary callback-bearing logical trees or inferential workloads. It does not change the existing flattened/shared provenance design, optimize extension candidate search, or remove native compiler flow-analysis and parsing costs. The full upstream compiler, project, and fourslash matrices were not run.
