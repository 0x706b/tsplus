# P13: build assets and deferred Node transformers

## Scope and behavior

Node transformer compatibility is deliberately deferred. The source factories receive a TypeScript `Program` and TypeScript AST nodes; this port does not implement a Node bridge or a Go-native plugin API.

`compilerOptions.transformers` is now recognized as a tsconfig-only list of objects. A nonempty list produces **TS50104**:

> Configured Node.js transformers are not supported by this compiler. Remove 'transformers' from compilerOptions; TypeScript Program and AST plugins cannot run in the Go compiler.

This error applies regardless of `tsPlusEnabled`, `noCheck`, and `noEmitOnError`. Direct, declaration-only, forced, and builder-signature emit return the error and skip output rather than silently producing code without the requested transformation. Both restricted transpile APIs reject the option before program creation, including when `ReportDiagnostics` is false. Omitted, null, and empty lists are inert; nonempty lists containing unnamed objects or null entries still fail. Invalid non-object entries receive normal option-shape diagnostics.

The generated field reuses `PluginImport` to retain names only. Transformer positions and arbitrary configuration payloads are neither retained nor executed; recognizing this option is a rejection boundary, not a supported plugin configuration/API. Ordinary language-service `plugins` and the target's separate content-mapper mechanism are unchanged. Inherited transformer lists can be cleared by an explicit empty list. The usual option-diagnostic location machinery points at a local option value; an inherited option without local syntax can receive a global diagnostic.

The canonical option model generates compiler/API fields, parsing, cloning/equality, merge/null handling, emit/semantic invalidation, build-info serialization, showConfig, help, and tsconfig/jsconfig schemas. **TS50103** is the option help message. Required generated outputs are produced by the target generators, not parallel hand-maintained definitions.

## Ownership and integration boundaries

- `tsc/internal/compiler/tsplus_plugins.go` owns option rejection and direct-emit diagnostic reuse. Two small hooks in `program.go` use existing option-span reporting and guard emission before any outputs are prepared.
- `tsc/internal/transpile/tsplus.go` rejects configured transformers before output assertions can run. The existing explicit ts-plus opt-out requirement remains unchanged.
- The incremental wrapper delegates rejected emits directly to the compiler rather than putting this option-level error into its per-file declaration-diagnostic cache. Otherwise removal of the option could leave a stale error on an unchanged third build, especially without declaration emit.
- Source JSON conversion now honors the existing element-level `listPreserveFalsyValues` flag. Both list conversion stages preserve null transformer entries, preventing an explicit nonempty list from becoming an apparently empty list. Other options retain their filtering behavior.
- All upstream-file changes are narrow integration/generator hooks. There is no transformer loader, general plugin framework, new dependency, or checker-owned state.

## Build assets and attribution

The target's existing pipeline already includes the P3 library and generated diagnostics:

1. `tsc/internal/bundled/libs/lib.tsplus.d.ts` is registered in generated library metadata and embedded declarations. The bundled generator validates the standard Apache header and file formatting.
2. `npx hereby build` generates assets, copies all libraries to `built/local`, and builds the compiler with `noembed`. This standard binary reads libraries beside the executable; it does **not** embed them. Default Go builds without `noembed` use the generated embedded assets instead.
3. Native platform packages copy the same library set beside their compiler. The WASI artifact package copies the libraries and generates `libFiles.json`. Diagnostic messages are generated Go data compiled into the binaries.
4. `NOTICE.txt` now identifies the ts-plus source repository and pinned revision, covering the adapted ambient library and diagnostics. Existing copyright/license headers remain intact. The existing package pipeline copies the root Apache license as `LICENSE` and the notices as `NOTICE.txt` into main, native, and WASI packages.

`typescript:test-package` now explicitly checks native/WASI ts-plus library entries, the WASI manifest, packed license/notice files, and ts-plus attribution. Its isolated packaged native compiler checks default library inclusion exactly once, availability of the ambient `Derive` declaration, disabled-mode exclusion, a real TS50008 annotation error, and the TS50104 plugin error with no emitted JavaScript. This goes beyond a self-consistent library manifest or source-tree-only asset test. WASI package contents are checked, but this step does not execute the WASI compiler.

No obsolete TypeScript namespace/project build graph, prerelease/packing scripts, repository/editor setup, or unused `hashing.ts` implementation was copied. Package naming and release policy remain deferred.

## Tests and validation

New regression coverage:

- `tsc/internal/compiler/tsplus_plugins_test.go`: source and object configs, nonempty/null/empty/unnamed lists, inheritance and clearing, CLI config-only rejection, option invalidation/equality, all enablement states, direct/noCheck/forced/JS/declaration/builder-signature emits, and no output writes.
- `tsc/internal/transpile/tsplus_test.go`: both APIs return TS50104 without output or assertion failures, with diagnostic reporting on/off.
- `tsc/internal/execute/tsctests/tsplus_plugins_test.go`: configured → removed → unchanged incremental builds, with and without `noCheck`, without declaration emit.
- `tools/scripts/tsc/options.test.ts`: comparable plugin-list invalidation, config schema shape, arbitrary transformer configuration keys, and unsupported-option hover documentation without a nonexistent TSConfig reference link.
- `Herebyfile.mjs`: packaged assets, attribution, and native executable smoke checks described above.

The three CLI help references (`tsbuild/commandLine/help.js`, `tsbuild/commandLine/locale.js`, and `tsc/commandLine/help-all.js`) are updated only to include the newly recognized unsupported option. Their diffs were reviewed before acceptance.

Executed successfully during implementation:

- `npx hereby generate:diagnostics` and `npx hereby generate:compileroptions`; subsequent option changes regenerated with `node tools/scripts/tsc/generate-options.ts`.
- `npx hereby build`.
- `npx hereby test:codegen` — all 59 tests pass.
- Full compiler, tsoptions, transpile, and bundled package tests.
- `go -C tsc test ./internal/compiler ./internal/tsoptions ./internal/transpile ./internal/bundled ./internal/execute/... -count=1` — all packages pass after the three reviewed help-reference updates. Focused ts-plus CLI/incremental recovery tests also pass.
- `npx hereby typescript:test-package` — builds the host native and WASI packages; packed-file, attribution, isolated native asset/diagnostic, and no-output plugin smoke checks all pass.
- `go -C tsc test -race ./internal/compiler ./internal/transpile ./internal/tsoptions ./internal/execute/tsctests -run 'TestTsPlusDeferred|TestTsPlusLibraries' -count=1 -parallel=2` — focused compiler, transpile, and CLI tests pass with no race reports (the tsoptions package has no matching test names).
- `npx hereby check:herebyfile check:scripts test:codegen` — build-file/script type checks and all 59 codegen tests pass.
- `dprint check` on the changed implementation and generator files — passes. Markdown documentation is outside this repository's configured formatter file set. The three generated help-reference additions retain the help printer's existing trailing space after `one or more:`; no unrelated line-ending normalization was performed.

The first combined build/package command completed `build` but exceeded its tool-call timeout before package validation finished. The package task was subsequently run to completion separately. Likewise, the first bounded race invocation exhausted its compilation timeout; its completed rerun is the passing result above. The independent review identified the null-entry and incremental-cache cases; both fixes and regressions passed the follow-up review.

Integrated feature/performance validation remains P14; this step does not claim a release or Node transformer compatibility.
