# Fourslash failures: branch-base comparison and cause

## Conclusion

All **58 failing top-level fourslash tests** recorded during P11 were introduced after the base of the tsplus branch. They do **not** fail at that branch point. They predate P11, but are not pre-existing failures of the branch's original compiler.

The causal change is automatic inclusion of `lib.tsplus.d.ts`, introduced in **`9176bb420733ebde4c5c1638e827f364750a441c` (`tsplus: step 3`)**. The failures divide into two groups:

- **50 exact-completion-list failures:** the real bundled library adds three value globals or two type globals that the inherited exact lists do not include.
- **8 project-state baseline failures (16 failing leaves):** the build-test harness supplies the mock standard library as the contents of the new tsplus library, duplicating global declarations. The additional library also intentionally changes the program/build-info file graph.

This is not evidence that 58 completion/navigation algorithms are broken. It is evidence that the TSPlus input-loading change was not fully integrated with ordinary fourslash expectations and mock-library infrastructure. At the investigated revision, the full suite remained failing without experimental overlays. The subsequent [harness isolation implementation](fourslash-isolation.md) resolves these failures without changing the compiler's default-enabled behavior.

## Compared revisions and execution

The requested control was the **base of the tsplus branch**, not the latest upstream main:

| Revision / experiment | Result |
| --- | --- |
| `d17f410331ca8ebc173e92f77230090ce4752a18` (`tsplus: step 0`), `git merge-base main tsplus` | Full fourslash suite passes; package time 5.186s |
| `027833fde3` (`tsplus: step 11`) | Full fourslash suite fails: 58 top-level tests; package time 5.624s |
| Current tip, diagnostic-only Go overlay printing unexpected completion labels, skipping `TsPlus` tests | Same 58 failures; all 50 completion mismatches contain only the extra globals listed below, with no missing labels |
| Current tip, Go overlay suppressing automatic tsplus-library inclusion when `TsPlusEnabled` is unset, skipping `TsPlus` tests | All ordinary fourslash tests pass; package time 7.831s |

The branch-point commit adds test infrastructure and documentation, not TSPlus compiler behavior. It is one commit after the pinned upstream revision `6161772c1370bdd4a82f808e6823bd755eb1870d`.

The full-suite command, run from each checkout's `tsc/` directory, was:

```sh
go test ./internal/fourslash/tests -count=1
```

A detached worktree at `/tmp/tsplus-fourslash-base` isolated the control. Both checkouts used Go 1.27.3 and their own checked-in bundled libraries and reference baselines. The control ran real tests, not the no-embedded-libraries skip path. The current failure-name set exactly matches `/tmp/p11-fourslash-after.log` from P11.

The experimental overlay changed only the existing guard in `addTsPlusLibraryTask` from:

```go
if options.TsPlusEnabled == core.TSFalse {
```

to:

```go
if options.TsPlusEnabled != core.TSTrue {
```

This removes implicit library loading for the ordinary fixtures without removing any checker or P11 LS hooks. Explicit enablement still loads the library. It is a causal experiment, **not a proposed change to the default-enabled product semantics**. TSPlus-specific tests were skipped in this experiment because suppressing their implicit library would change their required environment.

The overlay commands, run from the current checkout's `tsc/`, were:

```sh
go test -overlay=/tmp/tsplus-fourslash-investigation/diagnostic.json \
  ./internal/fourslash/tests -skip TsPlus -count=1
go test -overlay=/tmp/tsplus-fourslash-investigation/no-auto-lib.json \
  ./internal/fourslash/tests -skip TsPlus -count=1
```

Local evidence logs (temporary, not committed):

- `/tmp/tsplus-fourslash-base.log`
- `/tmp/tsplus-fourslash-current.log`
- `/tmp/tsplus-fourslash-diagnostic.log`
- `/tmp/tsplus-fourslash-no-auto-lib.log`

No implementation files or reference baselines were changed or accepted by this investigation.

## 1. Exact completion lists: 50 failures

`tsc/internal/compiler/fileloader.go` calls `addTsPlusLibraryTask` after processing normal/default libraries, inside the `!NoLib` path. `tsc/internal/compiler/tsplus_library.go` includes `lib.tsplus.d.ts` unless explicitly disabled or already listed. An unset `TsPlusEnabled` therefore adds it to ordinary programs, including those whose explicit `lib` is just `es5`.

Ordinary fourslash editor requests use `bundled.WrapFS` and `bundled.LibPath()` (`tsc/internal/fourslash/fourslash.go`). They see the **real** bundled `tsc/internal/bundled/libs/lib.tsplus.d.ts`, which declares:

- Value globals `Derive`, `Do`, and `Pipeable`.
- Type aliases `PipeableFirst` and `PipeableShift`.

The diagnostic-only overlay compared actual labels against expected labels at every failing exact-list assertion:

| Failing tests | Extra labels | Missing labels |
| ---: | --- | --- |
| 34 | `Derive`, `Do`, `Pipeable` | none |
| 16 | `PipeableFirst`, `PipeableShift` | none |

Thus the +3/+2 count changes are fully accounted for. For example, `TestBasicGlobalCompletions` explicitly requests `es5`, expects the inherited shared `CompletionGlobals` list, and gets 112 items instead of 109. Type-position tests such as `TestJsDocFunctionTypeCompletionsNoCrash` get 142 instead of 140.

These names are ordinary ambient library declarations, not erroneous candidates manufactured by the P11 extension-completion hook. Their appearance is consistent with the approved default-enabled library-loading behavior. The inherited exact lists were not adapted to that larger global environment. Suppressing only automatic library loading makes these ordinary tests pass while retaining all language-service hooks.

## 2. Project-state baselines: 8 top-level failures, 16 leaves

Affected top-level tests:

- `TestDeclarationMapsRename` — nine failing subtests.
- `TestFindAllRefsRootOfReferencedProject` — the declaration-maps subtest.
- `TestFindAllRefsProjectWithOwnFilesReferencingFileFromReferencedProject`.
- `TestFindAllRefsSolutionReferencingDefaultProjectDirectly`.
- `TestFindAllRefsSolutionReferencingDefaultProjectIndirectly`.
- `TestFindAllRefsSolutionWithDisableReferencedProjectLoadReferencingDefaultProjectDirectly`.
- `TestFindAllRefsSolutionReferencingDefaultProjectIndirectlyThroughDisableReferencedProjectLoad`.
- `TestFindAllRefsSolutionReferencingDefaultProjectIndirectlyThroughDisableReferencedProjectLoadInOneButWithoutItInAnother`.

These fixtures invoke `tsc` builds through `tsctests.GetFileMapWithBuild` before starting the editor (`fourslash.go`). That build environment differs from the bundled editor-library environment above.

`tsc/internal/execute/tsctests/sys.go` initializes its test filesystem by calling `ensureLibPathExists` for every entry in `tsoptions.LibFilesSet`. Missing library files are filled with the same `tscDefaultLibContent`: a compact mock standard library containing, among other things, numeric index signatures and `console`. P3 registered `lib.tsplus.d.ts` in the generated library-name table, so this generic mock-library loop now creates it too.

The compiler then automatically includes this mock `lib.tsplus.d.ts` alongside mock `lib.es2026.full.d.ts`. Both contain the same mock standard-library declarations. Consequently the build state gains:

- TS2374, duplicate numeric index signatures.
- TS2451, redeclared block-scoped `console`, with related declarations in the other library.
- An additional default-library entry in build-info `fileNames`.
- Shifted root/file/reference indices and changed serialized/readable `.tsbuildinfo` contents and sizes.

These differences are visible in the local/reference state baselines for, for example, `findAllRefsSolutionReferencingDefaultProjectDirectly`, `findAllRefsProjectWithOwnFilesReferencingFileFromReferencedProject`, and `declarationMapsRenameWithSourceMapsNotSolution`.

The mock-library collision is a **test-harness integration defect**, not a property of the real tsplus library: the real file references ES5 and declares TSPlus helpers; it does not redeclare `console` or standard array index signatures. Independently, including a genuine extra library is expected to change build-info graph entries. Correcting the mock contents alone need not restore byte-identical upstream state baselines.

## Follow-up implications

The initial investigation applied no implementation or reference-baseline changes. The subsequent [isolation implementation](fourslash-isolation.md) adopts test-side disablement for inherited fixtures, explicit enablement for TSPlus fixtures, and separate enabled-mode ordinary-TypeScript coverage. It initially updated only the host-injected false option and size fields in sixteen build-info state baselines. The [shared presentation follow-up](../step-12/cli-isolation.md) restores those references to their original bytes by isolating synthetic defaults only in displayed artifacts, leaving actual compiler options, files, and comparisons unchanged. No duplicate-library diagnostics are accepted. The original cleanup considerations were:

1. Decide how ordinary upstream-compatibility tests express their environment: explicitly disable TSPlus for an upstream-equivalent environment, and/or maintain enabled-mode exact completion expectations including the TSPlus ambient globals. Keep separate enabled-without-annotations coverage.
2. Make the build-test harness represent the tsplus library deliberately instead of cloning the mock standard library into it. Then review intended additional-library/build-info changes.
3. Do not blindly accept the current state baselines: that would bless the artificial duplicate declarations.
4. Keep the distinction in validation reports: the failures were pre-existing **relative to P11**, but were introduced by **P3 of this port** and are absent at the branch point.
