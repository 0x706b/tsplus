# CLI and fourslash fixture isolation

## Policy and scope

Inherited CLI fixtures default to `tsPlusEnabled: false`, following [P11 fourslash isolation](../step-11/fourslash-isolation.md). This is a per-test host policy, not a product-default change. Ordinary compilation still enables ts-plus when its option is omitted.

`NewTscSystem` supplies the false fallback, and `GetFileMapWithBuild` supplies the same fallback for preliminary builds. The existing post-resolution hook applies it to ordinary compilations, each solution-build project, and watch config reloads. Explicit CLI/config settings, including inherited settings, remain authoritative. Tests of product defaults explicitly request `core.TSUnknown` through the parameterized helper.

Enabled semantic fixtures explicitly opt in and provide a distinct mock `lib.tsplus.d.ts`, rather than receiving a second copy of the mock standard library. No production library filtering, completion filtering, or process-global test switch is used.

## Harness-only presentation

The shared implementation lives in `tsc/internal/testutil/tsplusbaseline/`. Small hooks connect it to the CLI and fourslash harnesses:

- The optional observer in `execute/tsc/tsplus_testing.go` reports the resolved command line and whether the host supplied the default. The projector records only synthetic false defaults and their computed build-info paths. Re-observing a cached command line retains its original provenance.
- Explicit ts-plus CLI options, config options, or fourslash directives keep ts-plus fixtures unfiltered, including explicit false settings. Enabled/product-default test hosts also retain unfiltered output.
- `fsbaselineutil.FSDiffer.FormatContent` is a general presentation callback. Captured snapshots, change detection, timestamps, written-file tracking, and virtual file contents remain unprojected.
- Projection applies only to recorded build-info artifact paths, following the resolved filesystem's case rules. Source files, other emitted files, diagnostics inside build info, and unrecorded artifacts are not filtered.
- The display omits only the injected false option. Readable build-info size is derived from the projected compact counterpart in the **same captured snapshot**, not from a fixed byte adjustment or a newer live file. An inconsistent original size is left visible rather than silently corrected.
- CLI `--showConfig` presentation omits the synthetic option without changing the real compiler options or raw output.
- Public help/list presentation is isolated for inherited fixtures. It recognizes the actual help header and library section, exact ts-plus help entries, and the public TS6046 `--lib` diagnostic, rather than deleting phrases from arbitrary diagnostic/source lines. Dedicated ts-plus CLI tests check the real unfiltered public options, true default, and library-validation list.
- Incremental/fresh-build comparisons use raw output and emitted files. Only the displayed output-comparison section can be projected; emitted-source diffs and unexpected-difference detection remain unfiltered.

The initial CLI filesystem snapshot is captured before compilation, but rendered after option resolution supplies provenance. The renderer retains the original snapshot even if compilation rewrites its files. This handles inherited preliminary builds without editing their fixture calls.

Fourslash passes the same per-fixture projection through `GetFileMapWithBuildAndTsPlusBaseline` into `newStateBaseline`. It is attached before the first filesystem rendering and reused for subsequent state displays. An explicit ts-plus directive disables presentation filtering; effective explicit config/CLI settings are observed during preliminary builds. No final whole-baseline string normalizer is used.

## Investigation and unchanged references

The original **555** reported failures included Go parent tests and subtests, not 555 independent fixtures. The same failure-name set occurred on pre-P12 commit `800f98d126`; this showed that the names were not new to P12, not that the inherited harness was correct.

After adding the false CLI fallback, the first rerun reported **368 failing entries: 42 parents and 326 subtests**. All 326 subtests identified changed reference baselines. Investigation accounted for every difference:

- 299 files differed only in false-option persistence and exact build-info size changes.
- The remaining 27 concerned config output, deliberately corrupted build-info fixture text, or public ts-plus help/library-list additions.

Those 326 reference updates have now been reverted. Harness-only presentation makes the suite pass against their original bytes. The sixteen P11 fourslash state references were likewise restored to their pre-isolation bytes. Duplicate-library diagnostics, changed dependency graphs, changed JavaScript/declarations, and changed incremental/watch behavior are not accepted or normalized away.

The exact-reference verifier performs no semantic normalization:

```sh
# From typescript-go/:
python docs/tsplus/implementation/step-12/verify-cli-isolation.py
# CLI: 0 changed reference files against 3ddf4713e2
# P11 fourslash state: 0 changed reference files against 800f98d126^
```

The sixteen state-reference reversions appear in the current diff because P11's changes were already committed. They restore inherited references rather than introduce new ts-plus expectations.

## Regression coverage and validation

Dedicated tests cover:

- File-mode, configured, build-mode, and preliminary-build defaults; explicit true/false, CLI/config/extends precedence, product defaults, and watch reloads.
- Provenance, repeated observation, explicit disabled fixtures, raw-versus-displayed build info and `--showConfig`, real public help/defaults/library lists, and fourslash preliminary-build/state integration.
- Deferred capture, unmodified snapshots and virtual files, unchanged change detection, readable size, corrupted build-info text, source/unregistered artifact preservation, and case-insensitive artifact matching.
- Diagnostic messages, pretty source excerpts, emitted-source diffs, and an emitted template containing an entire help document remaining unfiltered.

Passed with Go 1.27.3, from `tsc/`:

```sh
go test -json ./internal/testutil/tsplusbaseline ./internal/testutil/fsbaselineutil \
  ./internal/execute/... ./internal/tsoptions \
  ./internal/fourslash ./internal/fourslash/tests -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go test -race -parallel=4 -json \
  ./internal/testutil/tsplusbaseline ./internal/testutil/fsbaselineutil \
  ./internal/execute/... ./internal/tsoptions \
  ./internal/fourslash ./internal/fourslash/tests -count=1
```

Both suites use the restored original references. The exact-reference verifier and `git diff --check` also pass.
