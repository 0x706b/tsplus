# ts-plus port: P1 metadata, results, and ownership

## Scope and status

P1 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) establishes compiling metadata and result contracts, program/checker ownership, transactional publication, and transform-time preparation. It does **not** parse annotations, load external metadata/options, resolve extensions, or lower ts-plus expressions. Those remain P2–P11 work. P1 tests supply annotation records through a small test compiler host; ordinary hosts initially produced an empty index. [P2](../step-2/implementation.md) now supplies source extraction and diagnostics for ordinary hosts, while retaining this ownership/result infrastructure.

The [P0 compatibility contract](../step-0/implementation.md) still applies. Its opt-in semantic regressions remain opt-in: this step is not passing coverage of pipeables, lazy conversion, derivation, macros, or tail-recursion semantics.

## Ownership and boundaries

Paths below are relative to `typescript-go/`.

| Owner | Files and contract |
|---|---|
| Syntax/provenance | `tsc/internal/tsplus/metadata.go`: annotation kinds, source span, target, exposed name, raw payload, priority, location, identity and registration order. No checker types, signatures, or symbols. |
| Program/snapshot | `tsc/internal/compiler/tsplus.go`: `Program.TsPlusAnnotations` builds one immutable index through `sync.Once`. The optional `TsPlusAnnotationHost` supplies records after files have loaded. |
| Checker | `tsc/internal/checker/tsplus.go`: ordered checker-local declaration entries and a selected-result map on original nodes. Each checker initializes its own state after binding and built-in type initialization. |
| Emit contracts | `tsc/internal/tsplus/plans.go`: checker-free operation/evidence/control-flow plans and detached `PreparedFile` snapshots. |
| Emit adapter | `tsc/internal/printer/tsplus.go`, `tsc/internal/checker/tsplus_emit.go`: preparation and plan lookup on the existing emit resolver, without pool reacquisition. |
| Services | `Checker.GetTsPlusResultAtLocation` prepares an annotated file on demand; `Checker.TsPlusResult` reads an already-published result. Both are for callers already holding the checker. Editor behavior and response formatting remain P11. |

### Immutable records and external overlays

`NewFileAnnotations` copies source and external annotation slices separately. `NewIndex` copies file inputs and produces file-outer/category-inner declaration order, retaining source order within category ties. It does not apply extension priorities or merge/replacement policies: those are semantic registration work in P4. All iteration yields value records rather than writable backing slices.

Annotation identity includes the finalized parsed `SourceFile`, effective-options version, external-metadata version, origin, and ordinal within its origin. The loader must supply meaningful version keys when P2/P3 introduce input caching. Reuse is deliberately conservative now: no annotation index is reused across `Program` instances, even if all parsed files are shared. `ReuseProgram` constructs a new program and obtains records from its replacement host. No project-dependent annotation or location field is written onto parsed nodes.

The host is an input-layer contract, not an arbitrary compiler plugin. It must use the supplied program's finalized files and effective inputs. A loader must not recursively request its own program's annotation index. Existing compiler host retention rules remain intact: `Program` does not retain an opaque factory callback. P3/P12 must integrate actual input versions, enabled/disabled options, discovery and watches; a version string alone does not establish filesystem dependencies.

### Semantic results and speculative work

`TsPlusSelection` keeps the implementation's original signature separate from its instantiated and receiver-hidden editor signatures, together with its symbol and operation provenance. `Operation` retains annotation identity/kind/name, original declaration, defining file, actual export name, location, receiver, and pipeable form.

`NodePlan` has ordered storage for derivations, missing auto-argument positions, lazy conversions, Do composition, traces, globals and validated tail calls. Derivation backedges use reference IDs rather than cyclic pointers. Result/container copies recursively clone mutable slices. Parsed nodes remain shared read-only; checker-owned signatures/types never enter program metadata or prepared emit files.

Applicability code must use `beginTsPlusCandidate` and finish every scope in stack order. Beginning a candidate installs it as the active scope: nested checker entry points automatically inherit the actual containing candidate and probe mode. A successful inner candidate merges only into its parent. A rejected outer candidate discards all nested work. Publication requires explicit applicability success, normal/non-probe mode, an uncanceled context and a usable checker; a non-nil overload-recovery signature is not proof of success.

`checkSourceFile` establishes an enclosing publication transaction for nonempty annotation indexes. Thus cancellation after an overload succeeds but before its containing check finishes also discards that overload's decisions. Future feature paths outside file checking must establish equivalent containing scopes, and signature-help paths must propagate their speculative mode. No applicability algorithms have been patched to generate these results yet; P5–P8 must use this API rather than writing the result map directly.

### Emit and service lifetimes

JavaScript and declaration emit independently call `PrepareTsPlusEmit` before their transforms. This includes direct full-program emit with no prior diagnostics and `noCheck`: preparation explicitly checks annotated files instead of relying on the program's diagnostic-skip policy. The declaration path does not depend on JavaScript emit, including declaration-only and builder-signature entry points. Empty annotation indexes take a no-check fast path.

The resolver caches detached plans separately by file and emit kind. Canceled preparation does not publish a prepared file. Plans are collected in source-tree order, not map order, and carry no checker-owned types/signatures. Future lowering must materialize generated imports, names, traces and comments during transform. Deferred `emitter.print` remains checker-free and must not invoke either resolver preparation or plan queries. Declaration metadata preservation/lowering remains P9.

Service callers must not retain semantic pointers after releasing their checker acquisition or reacquire the pool reentrantly. The on-demand service entry point makes no changes to the language-service protocol and does not yet add completions, hover, references, or rename behavior.

### Necessary upstream integration

Feature algorithms and contracts live in dedicated ts-plus files/packages. Five ordinary compiler files have small unavoidable changes:

- `compiler/program.go`: program-owned immutable index/once fields, and request-context propagation into per-file emitters. Program owns the file universe and emit request lifetime.
- `checker/checker.go`: checker-local state field, initialization after ordinary checker initialization, and the containing source-check transaction. These require private checker lifecycle access.
- `checker/emitresolver.go`: emit-local prepared-plan storage on the existing resolver, whose checker mutex protects preparation.
- `printer/emitresolver.go`: embed the narrow ts-plus preparation/query interface for transformer consumers without importing the checker package.
- `compiler/emitter.go`: context field and independent preparation hooks immediately before JavaScript/declaration transformation. They cannot live solely in a future JavaScript transformer because declaration-only emit bypasses it.

No AST fields, parser behavior, compiler options, generated assets, name resolution, or general plugin framework were added.

## Executable coverage

| Tests | Assertions |
|---|---|
| `tsc/internal/tsplus/metadata_test.go` | Input/output mutation isolation; separate source/external records; file/category order and stable ties; source/options/metadata identity; deep prepared-plan copies including evidence/auto/tail-call slices. |
| `tsc/internal/checker/tsplus_test.go` | No publication before selection; rejected lazy plans; distinct original/instantiated/editor signatures; detached service results; probe modes; nested automatic candidate scopes; rejected/probe outer candidates; cancellation before/after child success; cancellation after selection but before request completion; exactly-once finish; checker-local result maps. |
| `tsc/internal/tsplustest/metadata_test.go` | Two simultaneously held distinct checkers with `SingleThreaded: false` and two root files; same parsed file but separate semantic types; index built once under concurrent checker initialization; cross-program options/metadata overlays without AST replacement; replacement-host `ReuseProgram` rebuilds an overlay on identical parsed source; canceled preparation and subsequent retry; independent direct/noCheck and declaration-only/noCheck preparation. |
| `tsc/internal/compiler/tsplus_test.go` | Explicit preparation hooks for JS, declarations, combined output and builder signatures under `noCheck`; original request context reaches preparation; deferred printing does not query ts-plus plans. |
| Existing P0/compiler/project/editor tests | Ordinary inference, runtime, consumable declarations, project mutation, compiler snapshots and hover before diagnostics remain unchanged. |

The deliberately incorrect ordinary assignment exercises semantic preparation and later diagnostic retrieval, while the recording-resolver test directly verifies which preparation hooks run for each output mode. These are not ts-plus diagnostic/selection fixtures; concrete feature selections and lowering enter in P5. Synthetic result-map tests and real multi-checker tests exercise complementary parts of ownership until then.

## Validation

Run from `typescript-go/` with the target's Go 1.27 toolchain. Focused package suites, P0 runtime/declaration tests, ordinary compiler/editor baselines, race checks and formatting pass:

```sh
go -C tsc test -count=1 ./internal/tsplus ./internal/checker ./internal/compiler ./internal/printer ./internal/tsplustest ./internal/parser ./internal/tsoptions ./internal/project ./internal/ls ./internal/transpile
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race -count=1 ./internal/tsplus ./internal/checker ./internal/compiler ./internal/printer ./internal/tsplustest ./internal/project
go -C tsc test ./internal/testrunner -run='TestLocal/tsplusOrdinaryBaseline' -count=1 -v
go -C tsc test ./internal/fourslash/tests -run='TestTsPlusOrdinaryBaseline$' -count=1 -v
```

Use the repository's `node_modules/.bin/dprint` on the changed Go files; its configured plugins do not format Markdown. `git diff --check` also passes. No generated baselines changed. The compiler baseline was verified to execute (not skip for missing embedded assets). An initial combined validation command timed out while compiling test dependencies; the compiler/editor commands were rerun successfully with a longer execution limit. No full conformance suite, feature-specific runtime coverage, watcher integration, or performance threshold is claimed.

An independent read-only review found a nested-candidate publication gap in the initial implementation. The active-scope stack and regression tests above correct it; race validation includes the correction. Follow-up read-only review found no remaining concrete P1 blockers.
