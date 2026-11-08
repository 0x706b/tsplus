# Indexed declaration metadata

Architecture review finding [#6](../architecture-review.md#6-p2-declaration-emit-repeatedly-reconstructs-program-wide-metadata-indexes) is addressed by moving reusable declaration lookups into the immutable program annotation index.

## Research and implementation

Previously, declaration preparation scanned every annotation for each output. It selected local metadata plus all program-wide auto/macro annotations. Each metadata transformer then rebuilt a declaration map and traversed annotation source trees to recover variable-statement ownership. Location lookup also searched the selected records for each declaration requiring an import location.

Foreign auto/macro records cannot simply be discarded: declaration serialization preserves original parameter, signature, and macro-owner identities when producing inferred types. The existing cross-file regression exercises call signatures, auto parameters, and a function-local annotated variable whose function type is exported through another file.

`tsplus.Index` now constructs these immutable lookups once:

- Source identity to annotation ordinals, preserving the existing index order.
- Original serialized declaration identity to annotation ordinals.
- Variable declaration to its original variable statement, without requiring AST parent pointers.
- Presence of auto/macro signature metadata, so otherwise empty emissions can skip the metadata transformer when foreign signature metadata is impossible.

The lookup tables refer to the existing ordered annotation records rather than retaining additional record copies. Iterators yield annotation values, not mutable index-owned slices or maps. Variable ownership includes unannotated declarations: a variable can later receive generated Pipeable metadata from a checker-prepared declaration plan.

`prepareTsPlusDeclarations` examines only the current source's records and the current emission's generated records. Explicit location annotations are queried through the declaration lookup. Import locations and diagnostics remain per-emission state.

`DeclarationMetadataTransformer` queries the shared index using `EmitContext.MostOriginal` as each declaration node is visited. For foreign nodes it accepts only auto/macro annotations; other metadata remains source-local. Variable metadata is keyed by the statement's exact identity, so visiting both the serialized variable declaration and its statement does not print it twice. Generated Pipeable annotations are stored separately in an emission-local map and follow indexed records in the existing order. Synthetic comments, global imports, and all other mutable transformer state remain emission-local.

## Validation

`TestDeclarationIndex` covers source/external ordering, grouped variable metadata, exact statement identity, ownership without parent pointers, unannotated variables eligible for generated metadata, foreign identity lookup, signature-metadata presence, and isolation from mutations to returned values.

Existing integration regressions continue to cover inferred cross-file signature metadata with comments enabled and removed, external declaration round trips, nested metadata, generated Pipeable declaration round trips and repeated emit, global imports, and parallel declaration emission. Independent read-only review found no issues in the implementation.

Passed from the repository root:

```sh
go test ./tsc/internal/tsplus ./tsc/internal/tsplustest -count=1
go test ./tsc/internal/compiler ./tsc/internal/checker -run TsPlus -count=1
go test ./tsc/internal/tsplus -run '^$' -bench BenchmarkDeclarationIndexLookup -benchmem -count=1
go test -race ./tsc/internal/tsplustest -run 'TestTsPlusDeclarationParallelEmit|TestTsPlusDeclarationCrossFileSignatures|TestTsPlusPipeableMacroRepeatedDeclarationEmit' -count=1
```

All Go commands used an isolated session-specific temporary `GOCACHE`.

The lookup benchmark queries one source and one declaration with 1, 100, and 10,000 indexed files. A measured run reported approximately 8, 14, and 15 ns/op, respectively, with **0 B/op and 0 allocs/op** in every case. These are lookup-only measurements: they do not establish an end-to-end declaration emission speedup or measure index construction.

## Boundaries

Index construction now walks each distinct source tree once to recover variable ownership, including sources without annotations that may acquire generated metadata. It retains ownership entries and source/declaration annotation lookup ordinals for the program lifetime. This moves reusable work and storage to the program boundary; it does not eliminate that work or introduce cross-program reuse.

Declaration serialization and metadata attachment still visit the emitted declaration tree. Source preparation is proportional to that source's annotations plus generated records, and each serialized declaration queries its own annotation group. Sources without local metadata still require transformation when the program contains auto/macro metadata, because inferred signatures can refer to foreign declarations. The full upstream compiler test matrix was not run.
