# Demand-driven source-annotation syntax diagnostics

Architecture review finding [#5](../architecture-review.md#5-p2-single-file-syntax-diagnostics-initialize-the-entire-annotation-world) is addressed by separating source extraction from program annotation-world initialization.

## Research and implementation

Previously, `Program.GetSyntacticDiagnostics` reached `TsPlusAnnotations()` through `tsPlusSyntacticDiagnostics`. A cold request for one source file therefore loaded maps, extracted every source file, discovered external metadata, and constructed and fingerprinted the program index. Source syntax diagnostics only require the requested file's annotation validation. External-input errors already belong to `GetProgramDiagnostics`.

`Program` now owns a concurrency-safe cache keyed by source-file identity. Each entry uses the existing `lazyValue`/`sync.Once` mechanism to retain that file's immutable source annotation records and diagnostics. Extraction does not access the filesystem or initialize overlays. Concurrent syntax and index requests share the same extraction.

`tsPlusSyntacticDiagnostics` returns the cached file diagnostics directly. All-file syntax requests extract each requested source, but still do not initialize external inputs. Explicitly disabled programs return no ts-plus syntax diagnostics and do not populate this cache.

`TsPlusAnnotations()` retains its program-wide initialization boundary and ordering. It obtains source records from the same per-file cache before combining them with external overlays. `NewFileAnnotations` copies the records and assigns program-index provenance, leaving the extraction cache unchanged. Maps, external metadata, input fingerprints, and the optional annotation host remain on this full initialization path.

The cache belongs to the program, not the parsed source file. Programs with different effective options can continue to share parsed ASTs without sharing annotation state or modifying parser diagnostics.

## Validation

`TestTsPlusSingleFileSyntaxIsDemandDriven` uses a compiler host backed by a tracking filesystem. After program construction it clears filesystem observations and issues concurrent cold syntax requests for one file. It asserts:

- No filesystem operations occur during single-file or subsequent all-file syntax requests.
- Only the requested file is extracted by the single-file requests.
- Neither the annotation index nor external-input state is initialized by syntax requests.
- Later full index initialization reads configured maps and external metadata, combines source/external records, and preserves cached extraction and diagnostic identity.

`TestTsPlusSyntaxDefersInputDiagnostics` checks that missing maps and metadata report errors through program diagnostics, not source syntax diagnostics. The disabled/shared-source regression also verifies that disabled syntax requests neither extract annotations nor initialize the index. Existing concurrent index/syntax coverage continues to exercise mixed request ordering.

Passed from the repository root:

```sh
go test ./tsc/internal/compiler ./tsc/internal/tsplus -count=1
go test -race ./tsc/internal/compiler -run 'TestTsPlus|TestProgramSharedData' -count=1
go test ./tsc/internal/parser ./tsc/internal/tsplus ./tsc/internal/checker ./tsc/internal/project ./tsc/internal/tsplustest -run TsPlus -count=1
```

The filtered integration command does not select tests in `internal/tsplus`; that package was run unfiltered separately. All Go commands used an isolated session-specific temporary `GOCACHE`.

## Boundaries

This change addresses direct compiler API requests. The project builder still eagerly initializes the program annotation index; it does not turn ordinary project-backed syntax requests into a new lazy filesystem-loading path. Full index initialization still extracts all remaining sources and performs program-wide discovery. This change does not add cross-program source-extraction reuse or alter annotation-host overlay behavior.
