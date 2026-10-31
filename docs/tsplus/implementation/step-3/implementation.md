# ts-plus port: P3 options, libraries, and external inputs

## Scope

P3 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) loads external annotations and import/trace maps into the existing program-owned annotation index. It registers generated options and bundles `lib.tsplus.d.ts`. Extension registration, checking, lowering, and editor behavior remain P4 onward; this is not evidence that fluent calls or macros execute.

The restricted single-file transpile opt-out from P5 is implemented here as a prerequisite: automatic library loading otherwise makes declaration transpilation request a library its deliberately restricted host cannot provide. Both `TranspileModule` and `TranspileDeclaration` now require explicit `tsPlusEnabled: false`. Omitted/true values produce diagnostic 50100 and no output, even with `ReportDiagnostics: false`; cancellation still returns nil. Full-program compilation remains enabled unless explicitly disabled.

## Options and libraries

`tools/scripts/tsc/options.ts` is the source of truth for `tsPlusEnabled`, `tsPlusConfig`, `tsPlusTypes`, and the `tsplus` library name. Normal generators produce Go/API options, schemas, option ordering, diagnostics, and bundled asset tables. `tsPlusTypes` is a string list, not a list of automatically rebased file paths; `tsPlusConfig` likewise retains the source compiler's string semantics through `extends`. Relative input paths use the effective config file directory, or the compiler host's current directory for API/CLI programs without a config filename.

All three options invalidate semantic diagnostics, emit, and build information. String-list invalidation uses value equality rather than slice identity. There is no options-sensitive source parse to invalidate: P2 syntax extraction is independent of options, and P3 overlays are rebuilt for each program. No project-dependent input is written onto a reusable parsed AST.

The file loader appends a tsplus library task after the usual default or explicit libraries. It does not replace an unset `lib` option. `noLib` suppresses automatic library loading, explicit empty `lib` does not load the normal default library, and explicit tsplus entries are deduplicated by ordinary file loading. The tsplus library itself retains its source ES5 reference, so enabled empty-lib compilation still receives that dependency, not the target-selected full/default library. Disabled mode adds no tsplus library and performs no ts-plus annotation, metadata, or map processing. An explicitly requested library is still an ordinary input file.

## Discovery and overlay ownership

`tsc/internal/compiler/tsplus_inputs.go` owns a temporary loader using `CompilerHost.FS()`, fresh ordinary module resolvers, and the resolver's package-scope API. It never uses the OS filesystem or process-global caches. A separate JSON-enabled resolver handles `@tsplus-types` discovery without changing the program's options. Resolution uses each source's effective default resolution mode. Package JSON's additional field is validated from its host-backed JSON AST after package-scope discovery; the general package JSON model does not need to retain ts-plus-specific payloads.

For each non-JSON source, discovery order is:

1. Configured relative/rooted `tsPlusTypes` paths, resolved against the config directory (or API/CLI current directory).
2. Configured nonrelative entries, resolved from the config filename and then the source. The first successful nonrelative entry stops the configured list. Ordinary resolution does not implicitly enable JSON modules for this list.
3. The containing installed package's `package.json.tsPlusTypes`, accepting a string or array of strings, relative to that package scope.
4. `@tsplus-types/<package>`, with scoped `@scope/pkg` mangled to `scope__pkg`, using JSON-enabled resolution. This discovery also works when the target package has no package JSON.

Node-modules membership is required for automatic package discovery; the source's accidental heuristic on unrelated paths is not reproduced. For symlinked packages whose source files have physical paths outside node_modules, the program's ordered resolved imports supply their logical package paths. File matching uses case-aware canonical real paths. No TypeScript escaped-underscore convention is copied: `__map` matches `"definitionName": "__map"`.

Each metadata object is visited in JavaScript object enumeration order. Duplicate keys use their last value at the original insertion position; array-index keys enumerate numerically before other keys. Module keys resolve first from the metadata file, then the current source. The first matching module in the first matching metadata file wins; definitions from subsequent files do not merge. Unreadable or malformed inputs stop that source's metadata search and report diagnostics rather than throwing or silently proceeding to a later file.

`parser/tsplus_external.go` reuses P2's payload grammar and collection rules without injecting JSDoc or changing shared caches. Eligible identifier-named functions, single variable declarations, classes, interfaces, and aliases receive matched tags and a location record, including unmatched declarations in a selected module. Any tsplus tag in the first source JSDoc block suppresses that declaration's entire overlay, including location injection. Same-named locals can receive nonregistered records; export validation is restricted to the source collector's statement scopes.

JSON structure and field types are validated explicitly. Malformed JSON/schema/mapping diagnostics point into a retained JSON source file, even though it is not an ordinary program source. Payload errors use the original annotation diagnostics with external spans. Missing files/unresolved configured modules have program diagnostics. `GetProgramDiagnostics` forces initialization and returns external-input diagnostics; source annotation diagnostics remain in `GetSyntacticDiagnostics`. Shared source diagnostics are untouched.

The final index retains separate source/external records and source declaration pointers. Its identity includes effective options and a content/discovery fingerprint of the loaded inputs. Only detached input records, diagnostics, compiled maps, and annotation records survive initialization; temporary filesystem/resolver objects are not retained in shared program data. The existing optional annotation-host override remains available for P1 contract tests.

## Import/trace mapping contract

Only explicit `tsPlusConfig` loads a mapping file; there is no `tsplus.config.json` discovery. `importMap` and `traceMap` must be objects of pattern-to-string replacements. Entries use the same JavaScript property ordering and duplicate handling described above. The first matching entry applies a global replacement. `Program.TsPlusImportLocation` returns a diagnostic for a missing match; `Program.TsPlusTraceLocation` leaves an unmatched path unchanged. Later emitter steps must use these APIs and propagate import diagnostics rather than inventing fallback paths.

The supported JavaScript/RE2 intersection is intentionally conservative:

- Patterns and matched paths are single-line ASCII. Non-ASCII or multiline paths do not match this mapping subset; imports consequently diagnose, while traces stay unchanged. Replacement strings may contain Unicode.
- ASCII literals, character classes, dot, anchors, alternation, capturing/noncapturing groups, and consuming greedy/lazy quantifiers are supported when Go's regexp parser accepts them.
- Supported escapes are `\\d`, `\\D`, `\\w`, `\\W`, `\\b`, `\\B`, `\\f`, `\\n`, `\\r`, `\\t`, `\\v`, escaped backslash, and escaped regexp punctuation/slash/hyphen. JavaScript Unicode/hex/identity escapes and `\\s`/`\\S` are rejected rather than given RE2 semantics.
- Inline flags, lookarounds, named groups, backreferences, octal escapes, POSIX classes, potentially empty matches, and captures inside repeated groups are diagnosed. In particular `(a(b)?)+` is rejected: JavaScript clears a capture omitted by a later iteration, whereas Go can retain its earlier value.
- Replacement expansion follows JavaScript string replacement: `$$`, `$&`, prefix ``$` ``, suffix `$'`, and `$1` through `$99`, including two-digit fallback, optional unmatched captures, and literal invalid references. Go's `${name}`/`$0` replacement semantics are not used.

Typical mappings such as `^/workspace/packages/([^/]+)/src/(.*)\\.ts$` → `@demo/$1/$2` are supported. This is not a claim of full JavaScript regular-expression equivalence.

## Dependency handoff to P12

`Program.TsPlusInputs()` returns detached ordered records for effective options, host reads, successful/failed file and directory probes, package/config inputs, realpath aliases, and resolution contexts. Read versions are SHA-256 content hashes; failed probes have `Exists: false`. The metadata identity includes these inputs, not merely the selected annotation file. Repeated/concurrent access returns the same immutable snapshot, and callers cannot mutate its backing slice.

P12 must consume these records to establish watches and invalidate/rebuild programs. Host reads alone do not establish watches. This step proves fresh/reconstructed programs isolate options and metadata and detect content-only changes even when parsed source objects are shared; it does **not** claim that a long-lived editor snapshot automatically reloads JSON or reacts to a newly created discovery path without P12 integration.

## Integration boundaries

Feature algorithms live in dedicated `tsplus*.go` files or the `internal/tsplus` package. Necessary changes to ordinary paths are small:

- `compiler/fileloader.go` calls the library hook inside its existing default-library/noLib lifecycle; a standalone parser or checker cannot add a correctly classified default-library task.
- `compiler/program.go` owns the detached input field and invokes the input-diagnostic hook from `GetProgramDiagnostics`, since metadata errors must participate in the program's existing diagnostic/emit policy.
- `transpile/transpile.go` validates the opt-out before constructing its restricted host or asserting that output exists. The ts-plus validation itself lives in `transpile/tsplus.go`.
- Option/diagnostic/library outputs use normal generators; the option generator now supports string-list equality for semantic/emit invalidation. The ordinary transpile test runner defaults to explicit opt-out before per-fixture overrides, preserving its baseline purpose.

No new compiler host requirement, AST mutation, checker-type export, process cache, or plugin framework was added.

## Tests and validation

Focused coverage is in `compiler/tsplus_inputs_test.go`, `compiler/tsplus_discovery_test.go`, `tsplus/maps_test.go`, and `transpile/tsplus_test.go`, in addition to P1/P2 suites:

- default/explicit/empty/duplicate libraries, disabled/noLib mode, API/CLI options and config inheritance;
- configured/module/package/scoped discovery, configured-list stop, first-file selection, source precedence, location injection, unescaped names, schema/payload errors, and source-located JSON diagnostics;
- case-sensitive/insensitive matching, symlinked packages, shared-source project isolation, content-only changes, concurrent queries, failed discovery records, and disabled input loading;
- captures, repeated matches, replacement escaping and optional/missing groups, first-match ordering, duplicate keys, numeric property ordering, and rejected unsupported patterns;
- the moved-forward single-file transpile boundary, including disabled ordinary output and mandatory errors when diagnostics reporting is off.

The normal library-order test and one invalid-`--lib` diagnostic baseline include the added library. No generated semantic baseline was blindly accepted.

Validation commands (from `typescript-go/`):

```sh
node node_modules/hereby/bin/hereby.js generate:compileroptions generate:diagnostics generate:bundled
node --test tools/scripts/tsc/options.test.ts
go -C tsc test -count=1 ./internal/compiler ./internal/parser ./internal/tsplus ./internal/tsoptions ./internal/bundled ./internal/checker ./internal/tsplustest ./internal/project ./internal/transpile
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race -count=1 ./internal/compiler ./internal/tsplus ./internal/tsplustest ./internal/project
```

Focused package suites, the multi-checker race run, the native compiler build, unchanged ordinary transpile baselines, filtered sync/async transpile and generator-batching API tests, and the ordinary compiler/editor fixtures pass. All 26 option/schema generator tests pass. The sync API test source was regenerated from the async source through `generate:sync`.

Formatting uses the repository's dprint configuration. Whitespace checking uses `git -c core.whitespace=cr-at-eol diff --check` because the TypeScript/generated inputs use CRLF. The independent review identified repeated-capture, local-export-validation, and JSON-property-ordering discrepancies; each has a regression and was corrected. Full conformance, full API package tests, performance measurement, and automatic project watches are not claimed here.
