# Fourslash environment isolation

## Policy

Inherited fourslash tests run with `tsPlusEnabled: false`. TSPlus fixtures opt in explicitly:

```ts
// @tsPlusEnabled: true
```

This is a harness policy, not a change to the compiler's default. Ordinary full-program compilation still enables TSPlus when the option is omitted. No completion-result filtering, library-content filtering, or special production library-loader behavior was added.

The [branch-base investigation](fourslash-failure-analysis.md) established why isolation was needed: P3 added ambient TSPlus globals to inherited exact completion lists, and preliminary mock-library builds acquired a duplicate mock standard library.

## Scope and precedence

- **Inferred projects:** `fourslash.go` initializes `TsPlusEnabled` to false before parsing fixture directives. An explicit directive wins.
- **Configured projects:** fourslash passes the same fallback through `lsp.ServerOptions.DefaultTsPlusEnabled` and `project.SessionOptions.DefaultTsPlusEnabled`. Config loading applies it only after inheritance and command-line settings have been resolved. An explicit effective config setting, including one inherited through `extends`, wins over the harness fallback.
- **Configured-fixture directives:** `@tsPlusEnabled` is allowed alongside a config file because it supplies a harness fallback rather than overriding that config. Other compiler-option directives retain the existing restriction.
- **Preliminary builds:** fourslash uses `tsctests.GetFileMapWithBuildAndTsPlusBaseline` to carry resolved-default provenance into its state renderer. Its per-system default is consulted after option resolution for ordinary compilations and each `--build` project. Explicit CLI/config settings remain authoritative. P11 originally left `GetFileMapWithBuild` using the product default. [Subsequent CLI isolation](../step-12/cli-isolation.md) gives that inherited-fixture helper a false fallback too; product-default tests explicitly request `core.TSUnknown` through the parameterized helper.
- **Watch reloads:** successful config reparses reapply the same test-system fallback. Removing an explicit setting restores the fallback, rather than accidentally restoring product enablement.

`tsoptions.ParsedCommandLine.ApplyTsPlusDefault` clones the effective compiler-options value before applying a fallback and does nothing for an unknown fallback or an already explicit setting. It does not modify fixture config text, raw config metadata, or inherited-option caches. Defaults are per session/system, not process-global, so enabled and disabled fixtures can run concurrently over the shared parse cache.

## Boundaries in ordinary code

The compiler's TSPlus feature gates and library loader are unchanged. Small plumbing changes are needed outside the fourslash package:

- LSP server/session options transport the configured-project fallback to config loading. Their zero value preserves existing product behavior.
- Normal and build command-line paths invoke a narrow optional testing-host capability after config parsing. Ordinary command-line execution has no such override. Watch config reparses use the same hook.
- The fallback operation lives in the dedicated `tsoptions/tsplus_defaults.go`; the optional command-line testing hook lives in `execute/tsc/tsplus_testing.go`.

The generic mock-library generation policy is unchanged. Enabled build-default regressions provide their own distinct TSPlus mock-library declaration. P11 isolated inherited fourslash tests; [subsequent CLI isolation](../step-12/cli-isolation.md) extends the false test-host fallback to inherited CLI fixtures and shares harness-only baseline projection with fourslash. Neither changes production library loading.

## Tests and baseline review

- Existing TSPlus presentation/navigation fixtures now explicitly enable TSPlus. The disabled-mode fixture retains its explicit false setting.
- `TestTsPlusOrdinaryBaseline` explicitly enables TSPlus and continues to test ordinary generic inference, hover, and diagnostics without extension annotations.
- `tsplusEnvironment_test.go` checks that value/type globals are absent by default and present when enabled, across inferred/configured projects, directives, inherited settings, explicit overrides, and config edits.
- `tsoptions/tsplus_defaults_test.go` checks fallback precedence, nil handling, preservation of the normal unknown default, and non-mutation of the original compiler-options value.
- `execute/tsctests/tsplus_defaults_test.go` checks ordinary and build-mode compilation, config/CLI/inherited overrides, a referenced project, emitted files/build info, helper copying, and isolation from explicitly requested product-default behavior.
- `execute/tsctests/tsplus_watchdefaults_test.go` drives mock watch events without sleeps and checks false → explicit true → explicit false → unset/fallback false.

The inherited completion expectations and source fixtures were not rewritten. P11 initially updated sixteen project-state references for the host-injected `tsPlusEnabled: false` option and its serialized-size increase. The [harness-only presentation follow-up](../step-12/cli-isolation.md) restores all sixteen to their original bytes. `tsplusbaseline` records the resolved option's origin and projects only registered build-info artifacts during filesystem rendering; readable sizes come from the same captured compact artifact. Actual files, compiler options, project snapshots, and change detection are untouched. Explicit ts-plus directives or effective settings remain unfiltered, including explicit false settings. `tsplus_baseline_test.go` verifies preliminary-build/state integration and raw snapshot preservation. There are no accepted duplicate-library diagnostics, added library graph entries, or reference/rename result changes.

## Validation

Passed from `tsc/`:

```sh
go test ./internal/tsoptions ./internal/compiler ./internal/project ./internal/ls \
  ./internal/fourslash ./internal/fourslash/tests -count=1
go test ./internal/execute ./internal/execute/build ./internal/execute/tsc -count=1
go test ./internal/execute/tsctests \
  -run 'TestTsPlusDefaults|TestTsPlusBuildFileMapDefaults|TestTsPlusDefaultWatchConfigReload' -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go test -race -parallel=4 \
  ./internal/tsoptions ./internal/execute/tsctests ./internal/fourslash/tests \
  -run 'TestTsPlus|TestBasicGlobalCompletions|TestDeclarationMapsRename' -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go test -race -parallel=8 \
  ./internal/fourslash/tests -count=1
```

An initial unrestricted full fourslash race run exceeded a 300-second tool timeout. Both the focused race run and the bounded full race run passed; the latter completed in 125.342 seconds. The [presentation follow-up validation](../step-12/cli-isolation.md#regression-coverage-and-validation) also passes full CLI/fourslash suites and their bounded race runs against the restored references, plus exact byte-comparison checks.
