# Design: tsplus Vite plugin v1

## 1. Project and host boundary (R1, R6)

The new local workspace `packages/vite-plugin-tsplus/` exports a default factory `tsplus(options?: { tsconfig?: string })`. The root `packages/*` workspace pattern already covers it. Use the repository's compiler workspace and matching native binary, not an unrelated registry compiler. `packages/typescript/package.json` exports `./async`. Vite 8 is a peer. Vitest 4 is an optional peer for Node tests. The plugin must load without Vitest installed. Use compatible versions in the workspace tests. Do not publish packages or change release tooling.

```ts
import { defineConfig } from 'vite'
import tsplus from 'vite-plugin-tsplus'

export default defineConfig({ plugins: [tsplus()] })
```

Use this configuration in Vitest too. If a separate Vitest configuration replaces it, register the plugin there. Resolve `options.tsconfig ?? 'tsconfig.json'` against Vite's resolved root. Use one project that includes both source and test files, with tsplus enabled, semantic diagnostics enabled, ESM output such as `module: 'ESNext'`, and external maps (`sourceMap: true`, `inlineSourceMap: false`). `noEmit: true` is fine. Report incompatible settings, including `noCheck`, as configuration errors with the required change. Do not mutate the project's configuration. A project must use module specifiers that both the compiler and host resolve. Only precompiled dependency code is supported.

Use a [Vite pre-transform](https://vite.dev/guide/api-plugin.html#plugin-ordering) before ordinary type erasure. Place it before other user transforms that change TypeScript. Scope it to browser dev, browser build and Vitest's Node runner. Identify Vitest with [configureVitest](https://v4.vitest.dev/api/advanced/plugin), not a blanket exclusion of server transforms. Do not turn on application SSR. Keep state per host session, not at module scope. In a multi-environment host, only the selected environment owns transform state and receives invalidations.

Accept normalized absolute physical `.ts` IDs. Remove host cache markers such as `?t=...` before matching. Retain the original module IDs for invalidation. Skip null-prefixed and virtual IDs, `node_modules`, `.d.ts`, resource requests such as `?raw`, `?url` and worker requests, and other file types. Do not strip arbitrary queries to manufacture paths. Resolve logical and real names against project membership with the compiler's case rules. Reject a matching source request outside the selected project. Do not alter Vite's filesystem allow or deny lists. The plugin is for trusted local projects, not arbitrary paths supplied by a browser.

## 2. Compiler session and transform (R2, R3, R6)

`tsc/internal/transpile/tsplus.go` rejects isolated transpilation with diagnostic 50253. The program index in `tsc/internal/compiler/tsplus.go` includes unimported declarations. Use the existing selected-file emit route instead of `transpileModule`, a new compiler process per request or a batch emit of unused files.

1. Open one async `API` for the session. Use `createSnapshot({ openProjects: [configPath], ensurePrograms: true })` and `snapshot.getConfiguredProject(configPath)`. Keep the snapshot alive for all requests on that revision. Start watch discovery in watch sessions even if the first transform fails.
2. Use the physical file contents for project inputs. Compare incoming `code` with the snapshot source text before emit. If disk changed first, refresh the snapshot and retry against the current input. Never overlay stale hook text onto a newer revision. If an earlier plugin changed the source, report an ordering error rather than compiling different text. Do not persist overlays for ordinary disk updates.
3. Read `getConfigFileParsingDiagnostics` and `getProgramDiagnostics` once per revision. For the requested file, use `getSyntacticDiagnostics(file)` and the proposed `getJavaScriptEmitDiagnostics(file)` below. Do not call the existing `getGlobalDiagnostics` API. Its handler runs `GetSemanticDiagnostics(ctx, nil)` across the project. Deduplicate overlapping errors. Send warnings through the host warning channel. For errors, report the TypeScript code, message chain and available location through the host error channel. Convert positions using the corresponding source text and the host's line and column conventions. Do not attach another file's position to the current module.
4. Call `program.getJavaScriptEmit([file])` and inspect `diagnostics` and `emitSkipped`. `tsc/internal/api/session.go` (`handleSelectedFilesEmit` and `emitToOutput`) forces emit even with `noEmitOnError`, so emit success cannot replace step 3. Require one matching JavaScript output and its map. Use the output keys and `sourceFileName` when present, not array order or a guessed path beside the input. Reject missing, ambiguous, non-ESM when the project emits CommonJS, or malformed output. Do not reject valid empty modules merely for containing no imports.
5. Parse the map, resolve its sources against the compiler's map location and `sourceRoot`, and identify the original module by its Vite path. Preserve mappings, names and available source content. Remove the compiler's trailing map directive from the code. Return `{ code, map }` without writing files. Let Vite compose maps and resolve imports introduced by `lowerTsPlus` in `tsc/internal/compiler/tsplus_emit.go`. Vite controls final bundle map publication. Test generated imports that the [dependency scanner](https://vite.dev/guide/dep-pre-bundling.html) did not see. Do not compile dependency sources in the optimizer.

The public implementation points are `packages/typescript/src/api/async/api.ts` (`API`, `Snapshot`, `Program`) and the selected-file tests in `packages/typescript/test/async/api.test.ts`. A transport failure fails pending requests, releases the failed session and permits a fresh initialization on a later request. No failure falls back to ordinary type erasure.

### Requested-file diagnostics (R3)

Add `Program.getJavaScriptEmitDiagnostics(file: DocumentIdentifier): Promise<readonly Diagnostic[]>` alongside selected emit, with the same snapshot, project and file validation and a generated sync equivalent. Return diagnostics only. In `tsc/internal/compiler/program.go`, acquire the file checker, use `getBindAndCheckDiagnosticsWithChecker` with its directive handling, add include-processor diagnostics for that file and collect the checker's global diagnostics after the request, including those discovered during it. Sort and deduplicate before releasing the checker. Do not visit unrelated bodies to discover further globals. Do not use `FilterNoEmitSemanticDiagnostics`, which drops `SkippedOnNoEmit` errors, or modify compiler options or existing diagnostic methods. Use the existing diagnostic response conversion in `tsc/internal/api/session.go`. Test TS18027 with `noEmit: true` and an appropriate downlevel target using `privateNameWeakMapCollision.ts`. Instrument checker visits to distinguish lazy dependency resolution from a full semantic pass.

## 3. Automatic watch discovery (R4)

Add a snapshot-bound method to `Program` in the async API and its generated sync counterpart. Follow `getConfigFileNames` in `tsc/internal/api/proto.go` and `session.go` for request validation and dispatch. Use the repository generators for protocol types, method lists and sync bindings. This is a proposed interface, not an existing export:

```ts
getTsPlusWatchInputs(): Promise<readonly TsPlusWatchInput[]>

type TsPlusWatchInput =
  | { kind: 'file' | 'directory', path: string, exists: boolean }
  | { kind: 'alias', path: string, target: string }
  | { kind: 'membership', path: string, recursive: boolean }
```

All paths are normalized absolute filesystem paths. Resolve the project from the request snapshot and handle. Reject invalid or released handles like other program calls. Return detached, deduplicated records in a stable order. Keep the method read-only. Do not return source text, input hashes, resolution context or pathless options. Do not expose the API through a browser endpoint.

- Combine `program.getSourceFileNames()` and `getConfigFileNames()` with the new records and the selected configuration path. Include missing literal members and directory scopes from `ParsedCommandLine.LiteralFileNames()` and `WildcardDirectories()` in `tsc/internal/tsoptions/parsedcommandline.go`. A membership scope tracks possible new source files, not every edit to unrelated assets. Let the compiler decide final membership.
- In `tsc/internal/project/tsplus.go`, expose a read-only copy of the configured project's retained inputs. `projectcollectionbuilder.go` calls `compiler.RetainTsPlusInputAliases`. Use the retained list rather than only a new program's `TsPlusInputs()` so that dangling targets survive deletion. Project `read` and `file` probes to file records, directory probes to directory records and `realpath` to alias pairs. Preserve failed lookups. Audit all recorded kinds in `tsc/internal/compiler/tsplus_inputs.go` against the projection. Track both names of symlinked sources and configurations as well.
- Include ordinary module, type-reference and configuration resolution probes as well as tsplus records. `tsc/internal/module/types.go` does not list failed probes on `ResolvedModule` or `ResolvedTypeReferenceDirective`. Capture file and directory probes, manifest reads and realpaths at the project resolver's filesystem boundary for those resolutions, including type-only imports and missing extended configurations. Retain the path records with cached resolutions, reuse them on cache hits and replace them on invalidation. Project them to the same watch records. Do not infer them from resolved source names or rerun a different resolver in the plugin. Reopen from disk on a changed resolution probe if the project cache cannot invalidate it. Test installing a previously missing type-only package under `node_modules` with no source edit.
- Capture automatic type discovery before individual resolution. When `UsesWildcardTypes()` applies, `GetAutomaticTypeDirectiveNames` in `tsc/internal/module/resolver.go` enumerates the effective type roots. Return a nonrecursive `membership` record for each root, even if empty or missing, and file records for the package manifests it probes or reads. Match child directory additions and removals as membership changes, not just directory existence. Recompute automatic types on these events.
- Keep the previous watch set until replacement watches are active. On failed configuration reload retain the last working set plus newly discovered paths. Always watch the selected configuration or its nearest existing parent, even before the project exists. Track missing extended configuration paths identified by configuration resolution so that their creation can recover a failing session.

### Watch ownership and events

Use Vite's watcher for covered paths. [Vite does not watch installed packages](https://vite.dev/config/server-options.html#server-watch). Supplement skipped and external paths with plugin-owned Node filesystem watches. In Vitest use its Vite server's watcher where available. Do not assume that calling `add` guarantees coverage. For disabled or uncertain coverage, use the supplemental path. One-shot modes need no persistent watches.

Group exact targets by parent. For missing paths watch the nearest existing ancestor nonrecursively and advance the watch as components appear. Observe replacement of watched directories and links through parent events. Reconcile by stat and realpath on rename, ambiguous events and recreation. Only descend recursively for compiler-selected recursive membership scopes, never for an arbitrary ancestor of a missing lookup. Match exact paths, ancestor changes, failed directory probes and alias targets according to `TsPlusInputAffectsPath` in `tsc/internal/compiler/tsplus_dependencies.go`. A positive directory probe alone does not make every descendant an input. Ignore unrelated outputs and cache churn. Reconcile after installing watches to catch changes during discovery. If coverage fails, report the path and reason, invalidate affected outputs and block use of the incomplete revision until coverage returns or the host restarts.

## 4. Revisions and host updates (R3 through R6)

A revision consists of a snapshot, project, project diagnostics and input set. Track transformed and failed module IDs separately so recovery reaches consumers even if the previous request failed. `tsc/internal/execute/incremental/programtosnapshot.go` discards old incremental state for implicit tsplus dependencies. Use the same conservative boundary for host caches. Do not infer affected consumers from runtime edges.

1. Mark the current revision obsolete as soon as a relevant event arrives. Coalesce duplicate events. Serialize snapshot changes and use one shared refresh promise. Pass `fileNotifications` with created, changed and deleted paths to `snapshot.update` with `ensurePrograms: true`. Include logical aliases. For uncertain membership, configuration or ancestor changes, reopen the configured project from disk if a notification cannot establish a current snapshot. Reconcile retained aliases across a reopen. A failed refresh is an error revision, not permission to serve old code.
2. Hold references for in-flight transforms. Before returning code or errors, compare the request revision with the current one. Discard obsolete results and retry with current source or let the host issue a fresh request after invalidation. Release obsolete snapshots after their last user. `update` can return the same object, so never dispose the live snapshot on a no-op. If another change arrives during refresh or a rerun, schedule another pass before declaring the session current.
3. Invalidate every recorded module variant in the active [Vite environment graph](https://vite.dev/guide/api-environment-plugins.html), including failed requests where nodes exist. In browser dev send `full-reload` after invalidation. Coordinate host hot-update hooks and supplemental events through the same queue. Suppress redundant partial updates for handled files. Do not intercept unrelated host updates.
4. In Vitest Node watch mode, use the [Vitest 4 API](https://v4.vitest.dev/api/advanced/vitest) to `invalidateFile` for compiled source and test paths before `rerunTestSpecifications`. Use the current selected test specifications, not an unfiltered filesystem glob or only importers of the changed file. Preserve file and test-name filters. Capture selection from the host's run lifecycle, not a subset from the last automatic affected-file rerun. Coordinate with in-progress runs and built-in watch triggers. Only filesystem changes schedule plugin reruns. Never send browser messages in this mode. Test the selection and invalidation contract against the chosen Vitest 4 release. Reject an incompatible persistent module cache if it bypasses the transform. A one-shot run uses the same diagnostics and emit path without watch callbacks.
5. On close, restart or failed initialization, stop new work, detach only owned listeners, cancel scheduled passes, close owned watchers, drain or discard outstanding results, dispose snapshots and call `API.close()`. Make cleanup idempotent. Wire server teardown, build completion and failure, and Vitest shutdown separately. A watch-session compilation error keeps the recovery watches alive. A terminal initialization failure does not.

## 5. Acceptance tests and risks

Use a fixture with a tagged type, a separate provider and a consumer with no explicit provider import. Compare execution with direct tsplus ESM emit, not generated identifier spelling. Use existing compiler fixtures `tsplusIntegrated.ts` and `tsplusSourceMaps.ts` under `tsc/testdata/tests/cases/compiler/` and `tsc/internal/execute/tsctests/tsplus_invalidation_test.go` as examples.

| Requirements | Evidence required before implementation is complete |
| --- | --- |
| R1, R2 | Run the fixture in a real dev browser, built bundle and Vitest Node. Compare fluent, operator, macro and evidence results. Exercise generated imports, custom root, `noEmit`, unsupported IDs and a missing project member. Trace a rewritten expression through a downstream transform and through a build with maps enabled. |
| R3 | Inject configuration, parse, bind, type and emit failures, warnings, bad maps and compiler failure. Assert codes and locations, no fallback, recovery, and success with an unrelated unused type error. |
| R4 | Compare API snapshots and actual watch events for missing files, membership changes, external maps, package metadata, ancestor removal and dangling symlink recreation. Exercise a failed watch, bounded watch scopes and unchanged server permissions. |
| R5 | Add, edit, reprioritize and delete an unimported provider. Observe the unchanged browser consumer and filtered Vitest suite after each edit. Include failed-to-valid transitions and an unrelated file that must not cause a loop. |
| R5, R6 | Control request completion order in unit tests. Exercise rapid real edits, no-op updates, concurrent transforms, restart, teardown and failed startup. Assert latest output, one compiler per live session and no retained obsolete handles or duplicate listeners. |

The main uncertainties are host watcher coverage, selection during Vitest reruns and latency after project-wide invalidation. Test these boundaries before optimizing. No latency guarantee or implementation test result is part of this plan.

## 6. Future enhancements, outside v1

| Enhancement | Benefit and prerequisite | Compatibility risk |
| --- | --- | --- |
| Selective invalidation and hot updates | Preserve browser state by tracking semantic dependencies, including failed candidate lookups. | A new higher-priority provider can affect consumers without an old edge. Keep a full-reload fallback. |
| TSX and frameworks | Define JSX ownership and plugin order for component applications. | Double transforms can break refresh and maps. |
| Application SSR and other environments | Isolate sessions by environment and resolution conditions. | Client and server package exports can differ. Vitest Node support alone does not prove SSR compatibility. |
| Vitest Browser Mode | Test in a real browser with a supported provider and lifecycle integration. | Browser caches and reruns differ from the Node runner. |
| Monorepos and project references | Select the owning project and coordinate referenced outputs. | A shared source can have different annotations in each project. |
| Uncompiled dependencies | Integrate with dependency scanning and optimization before type erasure. | Optimizer caches can bypass semantic transforms. |
| Virtual modules | Define stable identities, project membership, source overlays and map composition. | Generated text can diverge from the compiler snapshot. |
| Performance and caching | Measure cold start and edit latency before adding caches or batching. | Keys based only on source text miss external inputs and compiler options. |
