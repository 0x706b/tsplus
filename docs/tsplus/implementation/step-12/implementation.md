# P12 — Project, checker, and incremental invalidation

## Ownership and reuse

Parsed/bound source files remain shareable through `project.ParseCache`: their identity is still source text, script kind, and source parse options. External annotation records, effective options, maps, discovery results, and semantic types are **not** added to that syntax cache. The program-owned annotation index is reconstructed for every replacement program, including the single-file `ReuseProgram` path; that path creates a new checker pool rather than copying checker links or types.

Project construction now materializes `Program.TsPlusInputs()` before the compiler host is frozen. This both fixes the dependency set before publication and ensures metadata is read through the building snapshot's filesystem rather than first being read by an arbitrary later editor request. Project clones carry detached input records and watch state, never checker-owned types. Source-only edits can retain the ordinary single-file program optimization because its semantic ownership is fresh. Changes to a tracked external input force the full program path, even when the source text and source filenames are unchanged. Existing pool discard, snapshot references, and checker leases keep old requests usable without allowing their results into a new program.

Registration changes are treated program-wide. Adding a previously absent fluent/global/implicit/rule, changing a priority, or removing a registration recreates all checker-local positive and negative lookups, union caches, evidence/local-alias state, and selected-operation plans together. The tests explicitly disable `SingleThreaded`, use multiple source files and simultaneous distinct checker leases, and retain an old snapshot/checker through replacement.

## Watches and snapshot filesystem

`compiler.TsPlusInput` records configured metadata, discovered package/scoped metadata, mapping files, relevant package/config reads, failed file/directory probes, content versions, and resolution contexts. File and directory probes also record physical spellings when `Realpath` differs. Config text already supplied by the parsed command line is versioned directly rather than unnecessarily reading it again through the program host.

The dedicated project integration in `project/tsplus.go`:

- Tracks input paths with the program watches and adds watches for external inputs, including shallow locations ordinary module-lookup watches deliberately omit.
- Uses exact external path/parent globs and recursive failed-directory globs instead of recursively watching an entire filesystem root for a `/node_modules` probe.
- Updates input watches on every replacement program, including same-filename updates, and integrates registration, removal, and failed-registration retries with the session watch registry.
- Admits dependency events at both session scheduling and snapshot extension-filtering gates, including metadata/maps with nonstandard filename extensions.
- Recognizes ancestor directory events and failed-directory descendants, without making every descendant of an existing positive directory probe a dependency.
- Expands physical-target events to logical cache keys **before** snapshot file invalidation. This is needed for configured symlinked metadata/maps outside `node_modules`, not only ordinary package symlinks.
- Retains watch-only physical aliases while a logical read is missing. A dangling symlink's `Realpath` can revert to its logical spelling; forgetting its old target would miss recreation. These retained records do not contribute annotations or semantic results, and are dropped when the logical input is no longer requested.

Bulk config invalidation also refreshes the snapshot file cache before comparing current config content with the parsed config. Eager metadata discovery exposed an existing assumption that a relevant excessive creation batch had already invalidated those cached reads. The unchanged-content and irrelevant-creation behavior remains covered by the existing project suite.

## CLI watch, solution build, and incremental state

Ordinary `--watch` and `--build --watch` independently consume detached input records for desired watches and event relevance. Matching metadata/map/package/discovery events force a full compiler rebuild; this is independent of source-cache misses and cached solution-task status. Watches are refreshed after single-file compiler reuse as well as full builds. Solution tasks retain input records after releasing their compilation result.

The incremental layer must not infer semantic independence from unchanged source hashes or import edges. In-memory incremental semantic/emit state is conservatively discarded when either the old or new program has non-library ts-plus annotations, explicit metadata/maps, or trace-sensitive source. This invalidates consumers with no prior import/dependency on a new registration. Ordinary annotation-free programs still use the normal in-memory incremental algorithm.

Persisted build info does not encode the full ts-plus semantic world. Enabled programs therefore do not reuse persisted incremental state, and enabled solution projects are rebuilt rather than declared up-to-date solely from source/build-info timestamps. This is intentional conservative invalidation, not a new persistence format. Narrower reuse and performance optimization require a versioned, exhaustive semantic fingerprint and additional correctness tests. Explicitly disabled programs retain ordinary incremental behavior.

## Global-import emit isolation

The multi-checker mutation fixture exposed a runtime gap: global fallback plans were prepared but not lowered by the JavaScript transformer, and foreign fallback uses could mark the registration file's native alias referenced. This made import elision depend on which files a checker happened to have checked.

Global value plans now participate in referenced-operation/import preparation and lower to generated implementation references, including shorthand properties. A fallback use does not mark the original alias in another file referenced; ordinary local uses still do. ESM/CommonJS runtime tests cover checked/direct/noCheck emit, calls, shorthand values, shadowing, and repeated emit.

## Tests and validation

New tests:

- `project/tsplus_test.go`: repeated watch mutations compared against fresh sessions for diagnostics, pre-diagnostic hover/types, parallel JavaScript emit, and declarations. Covers new/removed families, priorities, external metadata creation/change/deletion, inherited options and enablement, import/trace maps, physical symlink events and directory deletion/recreation, package metadata, failed scoped discovery, derivation rules, implicit/global ordering, and project-reference source registrations. Requests use distinct checker leases, cancellation, parse reuse, and old-pool discard.
- `project/tsplus_isolation_test.go`: two sessions share the same parsed AST cache but use different external metadata, with an input-only mutation in one session leaving the other program and editor/emit results unchanged.
- `execute/tsctests/tsplus_invalidation_test.go`: unimported registration/priority changes recheck and re-emit unchanged consumers; metadata/map-only changes rebuild normal watch, repeated solution builds, and solution watch.
- `tsplustest/global_emit_test.go`: generated global imports execute correctly and remain checker-independent.

Executed successfully:

```sh
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -count=1 \
  ./internal/compiler ./internal/project ./internal/execute/incremental \
  ./internal/execute/build ./internal/execute/watchmanager
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -count=1 \
  ./internal/checker ./internal/ls ./internal/tsplus ./internal/transformers/...
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race -count=1 \
  ./internal/compiler ./internal/project ./internal/checker ./internal/ls
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -count=1 \
  ./internal/tsplustest ./internal/fourslash/tests
go -C tsc test -count=1 ./internal/execute/tsctests -run '^TestTsPlus'
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race -count=1 \
  ./internal/project ./internal/execute/tsctests -run '^TestTsPlus'
```

The initial full CLI `execute/tsctests` run reported 555 failing parent-test/subtest names, exactly matching a detached pre-P12 (`800f98d126`) run. Those counts include parent tests and do not represent 555 independent fixtures. [CLI fixture isolation and baseline investigation](cli-isolation.md) subsequently traced the duplicate declarations to automatic loading of a second mock standard library, disabled ts-plus by default only for inherited fixtures, and retained explicit enabled/product-default tests. The 326 initially changed CLI references were fully explained, then restored rather than retained: a shared harness-only presentation layer removes synthetic fallback details from inherited displays and isolates public ts-plus help/list additions. The sixteen P11 state references are also restored to their pre-isolation bytes. Compiler options, actual files, change detection, and semantic/incremental comparisons remain unprojected, while explicit ts-plus fixtures stay unfiltered. Exact byte-comparison verification reports zero CLI or P11-state reference changes against their original revisions. The full execute, options, fourslash, and projection suites pass normally and under the bounded race run.

## Separation and remaining scope

Algorithms and watch-dependency helpers live in dedicated `tsplus*.go` files in compiler/project/execute/build. Small ordinary-path hooks are necessary for snapshot event filtering, program publication and watch registration, bulk config refresh, incremental/build reuse decisions, and alias-elision bookkeeping. None moves checker-owned types into snapshots or introduces a process-global metadata cache.

P13's deferred-plugin diagnostics and P14's generated-asset, broad baseline, and performance work remain separate. P12 deliberately chooses correctness over narrow external-input/incremental invalidation; it does not claim optimized watch latency or persisted ts-plus incremental reuse.
