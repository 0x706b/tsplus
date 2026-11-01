# ts-plus port: P4 registration, tagged types, and names

## Scope

P4 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) implements checker-local extension registration, relevant-symbol/tag lookup, successful companion/global-import name resolution, and registration provenance for invalidation. It builds on P1's immutable index and P2/P3's source/external input loading.

This step does **not** adapt extension signatures, check extension member calls, or lower synthetic references into JavaScript. A successful companion or global lookup is semantic infrastructure, not an end-to-end executable extension feature. The first fluent checking/lowering/declaration round trip remains P5; the other extension forms remain P6. Implicit/rule **defining files** are recorded here, but evidence indexing/search remains P7. Establishing project watches and invalidation remains P12.

## Ownership and APIs

All semantic state lives in the checker, in dedicated files:

| File | Responsibility |
|---|---|
| `tsc/internal/checker/tsplus_registry.go` | Ordered registrations, replacement/merge policy, symbol/tag and companion associations, built-in identities, defining-file provenance. |
| `tsc/internal/checker/tsplus_tags.go` | Constraint-first relevant-symbol collection, composite and heritage traversal, exclusions, primitive fallbacks. |
| `tsc/internal/checker/tsplus_names.go` | Per-scope synthetic companion lookup, unresolved global-import fallback, relative-path diagnostics, and original-node name provenance. |

`TsPlusRegistrations(kind, target, name)` returns a detached family in candidate order. `TsPlusRegistration` retains the annotation, checker-owned symbol, and checker-free operation provenance: declaration, source, export name, annotation identity, explicit location, and pipeable form. Source location annotations are associated with their declarations without mutating the AST. Signature adaptation and generated import construction will use these records and the backing symbol rather than resolve the exposed operation spelling again.

`TsPlusRelevantTags(type)` deduplicates tags in relevant-symbol/tag order. Internally the collector retains symbol identity, which matters when intersecting union branches: two distinct symbols carrying the same tag are not a common union identity. `TsPlusCompanionTags(symbol)` follows import aliases and returns a detached tag slice.

`TsPlusDefiningFiles(kind, target)` reports original defining files, including registrations subsequently replaced by another definition. An empty target selects every registration of that kind. Extension, companion, global-import, exported implicit, and rule registrations retain their defining source files. These are conservative registry inputs for P12, not a claim that consumer watches or an expression-level dependency graph are implemented.

## Registration ordering and policies

Initialization consumes the immutable program index after ordinary binding and built-in initialization. Each checker resolves its own symbols, types, and inheritance state; only source records are shared. Program order, not binding completion order or map iteration, determines selection.

The index preserves file-outer/category-inner ordering: type, companion, fluent, pipeable, operator, pipeable operator, static, getter, unifier, indexer, pipeable indexer. Within a bucket declarations retain source position order. P4 also corrects a P1 indexing gap: source and external records are interleaved by declaration position rather than putting every external annotation after every source annotation in that bucket. Annotation identities retain their original source/external ordinals.

- Fluent and pipeable families accumulate and sort by ascending priority, stably on ties. A data-first fluent family suppresses the pipeable family at lookup; they do not merge.
- Operator families include data-first registrations followed by deferred pipeable registrations, then stable priority sorting. Thus equal-priority data-first operators precede pipeables even when the pipeable file occurs earlier.
- Individual static functions, getters, unifiers, and indexers replace earlier entries in their category. Normal and pipeable indexers share one slot, respecting file/category order.
- Static values/classes are installed after the function scan, preserving their precedence over same-target/name static functions independent of file order.
- Global imports are registered separately in file/import/specifier order, keyed by local alias. Later registrations win. Their operation records retain the actual imported export name and literal module location.

Maps are used for keyed access only where iteration cannot affect selection. Public slices are copied; checker-owned symbols and types must not outlive checker acquisition. No parsed node or program-owned record is changed.

## Tagged-type collection

Type tags attach to the resolved type's symbol and alias symbol. Tagged unions/intersections prepend their tags to immediate constituent symbols/aliases. Tagged unions additionally install reverse membership edges. Companion tags use a separate symbol map, including declaration symbols before deferred type resolution.

The collector first uses the base constraint, retrying the original type only if the complete first result is empty. Its breadth-first traversal:

1. Accumulates `no-inherit` tags from both symbol and alias declarations.
2. Adds eligible own/alias identities and follows ordered heritage edges.
3. Intersects symbol sets for union branches, using copied exclusion/seen sets and the first shortest branch's order. Intersections instead enqueue constituent identities in order.
4. Appends primitive/built-in identities after ordinary traversal: string, number, boolean, bigint, function, mutable/readonly tuple, and object. These fallbacks bypass exclusions, as in the source.

A symbol is excluded if any of its registered tags is forbidden. Exclusions do not retroactively remove earlier results. Heritage follows classes, interfaces, implements clauses, and supported mixin return identities; it does not register structural subtypes. The target represents type-only heritage as `TypeReference` nodes, unlike the source's expression-with-type-arguments representation, so that path is handled explicitly. Traversal follows declaration/type identities and terminates reverse-membership cycles without sharing mutable caches between checkers.

## Successful name resolution

The binder's diagnostic-only `OnFailedToResolveSymbol` cannot supply a successful resolution. Two optional, checker-independent resolver hooks now serve distinct purposes:

- `LookupFallback`: checks a lexical/module/global table when ordinary requested-meaning lookup misses. The checker uses it only for companion-tagged types in direct property-receiver or call-callee value contexts. This finds an inner companion before an outer runtime value. Ordinary values in the same scope still win.
- `ResolveFallback`: runs after ordinary lookup fails, regardless of whether an error message was requested. The checker uses it for registered global imports, respecting `excludeGlobals`, requested meaning, and ordinary all-meaning shadowing. Even a nearer non-companion type blocks a world import fallback.

Checker-free resolvers leave both hooks unset. Suggestion lookup is unchanged. Empty companion/global registries take fast paths rather than repeating type lookup for ordinary names.

Pure interface/type-alias companion symbols obtain their declared type only after ordinary value/alias typing. Merged const/class/namespace runtime values therefore retain their native type and members. Alias typing has a narrow companion exception for APIs that request an alias's value type. Synthetic companion fallback returns a resolved target for aliases, allowing `import type` companions without pretending the import supplies a runtime namespace. Real value/class imports retain their aliases and ordinary import-type diagnostics.

Relative global module paths report diagnostic 50022 and do not enter the shared fallback map. Local uses of an ordinary relative import still follow normal TypeScript rules. Disabled mode supplies an empty index, so neither synthetic lookup nor ts-plus-specific relative-import validation runs.

Global name provenance is stored on checker-owned original-node maps, like ordinary resolved-symbol information, separately from candidate-specific adaptation plans. `TsPlusGlobalAtLocation` exposes it after silent symbol queries. Transactional value checks stage global plans, and emit preparation also merges cached name provenance after successful semantic preparation. This avoids losing a global when an editor request populated the symbol/type cache before diagnostics, including direct/noCheck JS and independent declaration preparation. It does not bypass transactional publication for overload-specific lazy/evidence/operation choices.

## Unavoidable upstream hooks

Implementation algorithms remain in dedicated ts-plus files. Small changes to ordinary paths are required in:

- `binder/nameresolver.go`: optional per-scope and terminal successful fallback hooks, because the binder owns lexical scope traversal and diagnostic-independent name lookup.
- `checker/checker.go`: wire those hooks; add the final type-only companion fallback and narrow alias exception; restage cached global identifiers; and validate relative global imports while checking their defining files.
- `tsplus/metadata.go`: preserve source declaration order across source/external overlays within each category.
- Existing `checker/tsplus.go`: initialize the registry and include cached global provenance during detached emit preparation.

There are no new AST fields, cross-checker semantic caches, plugins, or generated compiler assets in P4.

## Coverage and validation

New tests:

- `tsplustest/registration_test.go`: two distinct parallel checkers and repeated queries; reversed root order; stable fluent priorities; data-first/pipeable precedence; deferred static-value/operator rules; getter/indexer/unifier replacement; evidence/global defining files; aliases/composites; shared-symbol versus shared-tag unions; inheritance/implements/mixins; structural non-registration; multi-tag exclusions; primitive/tuple/array fallbacks; silent name queries; global collisions/shadowing; disabled mode; imported/local/global/type-only companions; real missing-member errors and non-error numeric types; relative imports; independent noCheck JS/declaration preparation after cached queries.
- `tsplustest/companion_test.go`: nearer companion versus outer value, imported companion versus global value, type-alias companions, merged runtime const/class precedence and constructor use.
- `tsplus/metadata_test.go`: source/external declaration ordering within a category while preserving annotation identity.

Executed from `typescript-go/` with Go 1.27:

```sh
go -C tsc test -count=1 ./internal/tsplus ./internal/checker ./internal/binder ./internal/compiler ./internal/tsplustest ./internal/parser ./internal/tsoptions ./internal/project ./internal/ls ./internal/transpile
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race -count=1 ./internal/tsplus ./internal/checker ./internal/compiler ./internal/tsplustest ./internal/project
go -C tsc test ./internal/testrunner -run='TestLocal/tsplusOrdinaryBaseline' -count=1 -v
go -C tsc test ./internal/fourslash/tests -run='TestTsPlusOrdinaryBaseline$' -count=1 -v
```

All passed. The first race invocation exceeded its command timeout while building instrumented dependencies; rerunning with a longer limit passed. Ordinary ESM/CommonJS compiler baselines executed rather than skipping for absent embedded assets, and the editor baseline passed without changes. Changed Go files were formatted with the repository's dprint. Independent read-only review found companion alias typing, runtime-value precedence, inner-scope shadowing, and type-only import issues; the fixes and regression tests above address them, and final re-review found no remaining concrete issue. No full conformance/performance run or completed extension runtime behavior is claimed.
