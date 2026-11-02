# P9: declaration metadata and import preservation

## Implemented behavior

P9 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) prepares declaration semantics independently of JavaScript lowering and preserves the metadata needed by declaration-only consumers. It builds on the producer/consumer coverage from P5–P8 for fluents, companions, operators, pipeables, evidence, auto parameters, macros, and traces.

- Declaration preparation checks the original source even for direct emit and `noCheck`. Its complete syntax walk is independent of JavaScript macro erasure and continuation traversal. Prepared declaration plans retain selected operations as well as global provenance and generated pipeable metadata; callers of the existing preparation API still receive full semantic plans.
- Before the ordinary declaration transformer runs, compiler emit collects annotation records, generated pipeable annotations, global uses, and mapped/explicit implementation locations. After ordinary serialization, the dedicated metadata transformer attaches comments and imports to emit-local output nodes. Printing does not call the checker.
- Source and external annotations survive declarations. Required tags, generated locations, nested `auto` parameters, and macro call signatures remain semantic metadata under `removeComments`; ordinary prose is still removed. Location-only records on externally described declarations are retained too. With comments enabled, multiple source JSDoc blocks remain intact.
- Signature serialization retains annotation provenance for inferred callables, not just explicitly written type nodes. This includes parameters and macro call signatures originating in another file, and macros attached to a local arrow's owning variable statement. Macro-bearing single-callable types remain call-signature type literals rather than losing their annotations through conversion to function-type syntax. Foreign source offsets are never installed as comment ranges in the emitting file.
- Declaration globals use the registered module, actual imported export name, and local alias. Named type references, namespace-qualified types, `typeof` queries, interface/class members, and ordinary declaration contexts work without the registering `.ts` file. String-named exports retain string import syntax. Existing imports are not duplicated.
- An original `@tsplus global` import is retained in full, even if ordinary declaration liveness would remove it or retain only some specifiers: the unused specifiers are part of its registration contract. Multiple global tags on the same declaration do not duplicate the import. Required global tags survive `removeComments`.
- Module declaration files receive ordinary named imports for surviving global names. Script declaration files instead use inline import types for supported type and type-query references, preserving their global scope. No implicit conversion from a script to a module occurs.
- Selected extension/evidence references resolve public barrel exports by symbol identity, preferring the recorded export spelling when it exists and otherwise preserving ordered export lookup. This handles aliases and re-exports for extensions, exported implicits, ordinary rules, and lazy rules. The program host can resolve an otherwise unimported public location to an existing program member; no new source files are added during emit. String-named runtime exports use element access rather than invalid identifier property syntax. An unresolved/non-program location retains its declared import ABI; arbitrary installed modules are not loaded as an additional semantic world during emit.

## Ownership and integration boundaries

Checker-specific code lives in `checker/tsplus_declarations.go` and `checker/tsplus_exports.go`. The shared macro annotation-owner traversal in `tsplus_derivation.go` is used by both checking and serialization. The ordinary `nodebuilderimpl.go` and `pseudotypenodebuilder.go` contain only narrow provenance/type-shape hooks, because these serializers alone know which source signature or parameter produced a fresh output node.

`compiler/tsplus_emit.go` prepares metadata and provides host-backed resolution for existing-program public locations. `compiler/emitter.go` prepares before declaration serialization and applies the resulting metadata transformer afterward. These steps cannot be implemented as a JavaScript transform: declaration-only emit must work independently, and declaration serialization can manufacture nested inferred signatures.

Checker-free transforms live in `transformers/tsplustransforms/declarations.go` and `declaration_imports.go`. All comments, original links, imports, and names belong to the emit context. Parsed AST nodes and immutable annotation overlays are not modified. Detached plans are cloned before public-export normalization, including recursive evidence and lazy-rule references. Repeated and simultaneous declaration emits are covered under the race detector, with explicitly multi-threaded programs containing multiple files.

## Diagnosed safety boundary

A script's heritage position (and other residual declaration positions that cannot be represented by an inline import type) cannot receive a module-local import without changing global scope. Such uses receive TS50100 requesting explicit module opt-in (`export {}`), rather than emitting an invalid heritage element or silently changing the declaration file's meaning. String-named global types in script positions requiring an ordinary local import have the same boundary. Ordinary module declarations and native/global script declarations remain unchanged.

Editor protocol integration, automatic metadata watches/invalidation, and tail-recursion lowering remain P10–P12 work. No full-upstream-suite, distribution-build, or performance result is claimed here.

## Tests and validation

New tests under `tsc/internal/tsplustest/`:

- `declarations_test.go`: checked/direct/`noCheck`/declaration-only preparation, ESM/CommonJS, both comment settings, renamed and string-named global imports, qualified names, type queries, shadowing, nested inferred auto/macro metadata, multiple JSDoc blocks, and repeated emit.
- `declaration_edges_test.go`: external annotation round trips (including unmatched location records), aliased/string-named public barrel exports with and without explicit consumer barrel imports, extension/implicit/rule execution from declarations alone, retained complete global registrations, repeated global tags, script-scope preservation and safe heritage diagnostics, cross-file/local-variable inferred signatures, and simultaneous declaration emits with unchanged diagnostics.
- `declaration_project_test.go`: composite producer declarations/maps and project-reference consumption using emitted `.d.ts` files rather than producer source files.

The existing P5–P8 runtime/declaration round-trip matrices remain enabled, including pipeables, companions, operators, auto/evidence/recursive rules, generated pipeables, macros, and declaration-only emit.

Validation uses the required Go 1.27 toolchain with embedded libraries and explicitly multi-threaded test programs:

```sh
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test ./internal/tsplustest ./internal/checker ./internal/compiler ./internal/tsplus ./internal/parser ./internal/printer ./internal/transpile ./internal/project -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race ./internal/tsplustest -run='TestTsPlus(Declaration|DoCheckerIsolation)' -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test ./internal/testrunner -run='TestLocal/tsplusOrdinaryBaseline' -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test ./internal/fourslash/tests -run='TestTsPlusOrdinaryBaseline$' -count=1
go -C tsc build -o /tmp/tsgo-p9 ./cmd/tsc
# dprint fmt/check on changed Go and documentation files.
```

All listed tests, the focused race suite, and the standalone CLI build passed. The final broad feature/package suite completed in about 101 seconds and the declaration/checker-isolation race suite in about 70 seconds. The combined validation invocation timed out during the final binary build after all tests had passed; the standalone build retry completed successfully. Independent review findings were corrected and covered with regressions for foreign signature provenance, local-variable macro ownership, repeated global annotations, string-named runtime exports, and unimported public locations.
