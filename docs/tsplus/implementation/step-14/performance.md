# P14 performance record

See [implementation and methodology](implementation.md#performance-workloads) for workload boundaries and reproduction commands.

## Environment and interpretation

- Linux amd64, Intel Core i9-11900K, Go 1.27.3, Node 24.22.1.
- Pinned upstream: `6161772c1370bdd4a82f808e6823bd755eb1870d`, reconstructed in a detached worktree.
- Single logical Go execution thread for measurements (`GOMAXPROCS=1`, `-cpu=1`), `-benchmem`, three repetitions of three iterations. These are exploratory samples, not a statistically powered release gate.
- P0 did not capture quantitative samples or establish thresholds. Upstream's existing checker benchmarks can be compared; feature programs unsupported by upstream cannot be presented as equivalent upstream runs.
- Fresh-program allocation traffic, retained checker heap and mock-watch cycle latency are different metrics. The mock watcher excludes real OS notifications/debounce. Retained heap includes checker-pool overhead, excludes shared bound-program construction, and is measured after forced GC.

## Integration-driven discovery

The initial feature/watch smoke benchmarks passed their diagnostic/output assertions. Initial timing samples overlapped compilation and a stalled compiler process, so they are not accepted as representative timings.

The ordinary pinned-upstream checker workload completed in roughly 2.3–2.8 seconds per check/fresh-program iteration in the first samples. The integrated checker, even after fixing callee flow reentry, failed to finish an ordinary check within five minutes. A captured Go stack identified duplicate recursive binary-operand checking in `checkTsPlusBinary`, not merely host contention. This is a discovered regression, not an acceptable overhead percentage.

Two fixes address that path:

1. An immutable token-presence index prevents semantic discovery when there is no matching operator token, including the ordinary macro-only default-library case.
2. A native worker reuses discovery operands only when the incoming check mode already includes `SkipContextSensitive`. This removes exponential recursion for an unrelated same-token registration without suppressing normal nested-callback diagnostics.

The same-token normal path remains quadratic; `operator-fallback/10` and `/100`, enabled/disabled, explicitly measure this remaining cost. No checker-wide cache of context-sensitive results or performance configuration knob was added.

## Post-fix ordinary comparison

Measurements below were collected sequentially after the native test/tool suites, followed by a fresh pinned-upstream run. Values are medians of the three samples; each metric is aggregated independently. Raw samples: [upstream](samples/upstream.txt), [integrated](samples/integrated.txt), [features/watch](samples/features-watch.txt). MiB means 1,048,576 bytes.

| Existing benchmark | Upstream ms/op | Integrated ms/op | Time delta | Upstream MiB/op | Integrated MiB/op | Allocation delta |
|---|---:|---:|---:|---:|---:|---:|
| NewChecker | 21.62 | 28.04 | +29.7% | 6.65 | 7.05 | +6.0% |
| Check | 1426.86 | 1744.85 | +22.3% | 110.00 | 131.57 | +19.6% |
| CheckFreshProgram | 1863.60 | 2000.10 | +7.3% | 208.80 | 231.07 | +10.7% |

These compare the same upstream benchmark source against the port's default-enabled configuration, including its additional ambient library and semantic bookkeeping. They are not a disabled-port-versus-upstream isolation experiment. The large-source ordinary check no longer stalls. The remaining allocation/time overhead is real evidence to profile further, not a hidden cost or a statistically justified acceptance threshold.

## Integrated fresh-program workloads

All iterations passed their diagnostic oracles. Library parsing/checking dominates these small programs; the apparent enabled speedups in some three-sample cells are noise, not evidence that adding features makes checking faster.

| Program / enablement | 10 operations ms/op | 10 operations MiB/op | 100 operations ms/op | 100 operations MiB/op |
|---|---:|---:|---:|---:|
| Ordinary, false | 208.040 | 46.09 | 223.600 | 47.29 |
| Ordinary, true | 213.379 | 46.53 | 211.707 | 47.87 |
| Same-token native operator fallback, false | 217.713 | 47.30 | 210.788 | 48.08 |
| Same-token native operator fallback, true | 210.888 | 47.78 | 224.806 | 49.48 |
| Generic fluents | 225.697 | 48.96 | 224.933 | 50.72 |
| Structural derivation | 212.558 | 49.53 | 226.869 | 52.77 |
| Recursive lazy evidence | 216.851 | 50.56 | 226.183 | 55.25 |
| Guarded union construction | 212.577 | 50.51 | 212.465 | 51.07 |

The same-token 100-link case completes rather than growing exponentially; its residual quadratic algorithm is not claimed to scale linearly at arbitrary depths. Union measurements repeat guarded construction, not increasing union width.

## Retained checker heap

A shared program is bound before the first sample and retained through the second forced GC. Each requested checker checks the same 100-fluent source. Program construction is excluded from these heap deltas; pool/bookkeeping overhead is included.

| Checkers | Median retained MiB/checker |
|---:|---:|
| 1 | 1.95 |
| 2 | 1.96 |
| 4 | 1.92 |

This establishes an approximately linear retained-checker cost for this workload, not a peak RSS guarantee or an upstream retained-memory comparison.

## Mock watch cycle

Every timed cycle updates an input, runs checking/emit, and asserts fresh JS or declarations. Setup/initial checking and OS notification/debounce are excluded.

| Change | Median ms/cycle | Median MiB allocated/cycle |
|---|---:|---:|
| Ordinary, disabled | 0.415 | 0.17 |
| Ordinary, enabled | 0.501 | 0.25 |
| Annotated extension source | 2.000 | 0.56 |
| Mapping file | 1.985 | 0.58 |

## Disposition

This records a reproducible integrated baseline and the tuning that removed a severe regression. It does **not** establish a release performance budget: P0 supplied no thresholds, three short repetitions do not provide statistical confidence, and large-source checking still allocates more than pinned upstream. Use longer idle-host repetitions and profiling before setting budgets or claiming a speedup. P14's aggregate lint and final matrix gates remain separate from these measurements.
