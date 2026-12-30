# Tasks: tsplus Vite plugin v1

Follow the numbered order. Each group depends on the previous group. Within each group, add the smallest failing test before the behavior it covers. Use the [requirements](requirements.md) as acceptance criteria and the [design](design.md) for interfaces. These are planned changes, not completed work. Do not implement the future enhancements in design section 6.

## 1. Expose watch inputs (design section 3)

- [x] 1.1 Add configured-project fixtures in `tsc/internal/project` for successful and failed probes, wildcard membership, missing literal sources, configuration inheritance and symlinks. Add a read-only projection of retained inputs in `tsplus.go`. Compare the records before deletion, while a target is absent and after recreation. Cover disabled tsplus and pathless options. (R4)
- [x] 1.2 Capture ordinary module, type-reference and configuration lookup dependencies at the project resolver boundary. Test missing type-only packages, manifest changes and missing extended configurations across cached resolutions and invalidation. (R3, R4)
- [x] 1.3 Add the snapshot and project request in `tsc/internal/api/proto.go` and dispatch in `session.go`. Include membership scopes and configuration lookup dependencies needed for recovery. Test automatic type-root enumeration and manifest probes with `types: ["*"]` and an empty external `typeRoots` directory. Test stable, detached path records, missing paths, no content or hashes, and invalid or released handles. (R4)
- [x] 1.4 Add the single-file JavaScript diagnostic path in `tsc/internal/compiler/program.go` and the API request in `tsc/internal/api/{proto,session}.go`. Test TS18027 under `noEmit`, directive suppression, binding and global errors, and instrument checker visits to rule out a whole-project semantic pass. Keep ordinary API behavior unchanged. (R2, R3)
- [x] 1.5 Add `Program.getJavaScriptEmitDiagnostics(file)` and `Program.getTsPlusWatchInputs()` in `packages/typescript/src/api/async/api.ts` and its public result types. Regenerate protocol and sync surfaces with the repository generators. Add async and sync tests in `packages/typescript/test/` for parity, snapshot isolation, alias retention, notification updates and requested-file diagnostics under forced emit. Run `npx hereby validate --api`. (R3, R4, R6)

## 2. Establish the workspace and compiler session (design sections 1 and 2)

- [x] 2.1 Create `packages/vite-plugin-tsplus/` with a local package manifest, TypeScript build, `src/index.ts` default export and test harness. Use the workspace compiler, Vite 8 peer and optional Vitest 4 peer. Obtain approval before adding dependencies. Test local resolution against the matching native executable and loading without Vitest. Do not publish. (R1, R6)
- [x] 2.2 Add an integration fixture under the new workspace's `test/` with one configuration, separate registrations, consumer and Node tests. Record expected runtime values from normal program emit for fluent calls, operators, macros and implicit evidence. Include generated imports with no explicit provider import in the consumer. (R1, R2)
- [x] 2.3 Implement the pre-transform filter and project selection. Test root-relative, absolute and default paths, query variants, declarations, virtual IDs, dependencies, unsupported source kinds, unknown members, incompatible options and unchanged server permissions. (R1, R3)
- [x] 2.4 Open the async API and configured snapshot per active session. Add disposal for no-op and replaced snapshots, partial initialization and close. Test compiler reuse, concurrent initialization and retry after transport failure with controlled API responses. (R1, R3, R6)

## 3. Transform and report failures (design section 2)

- [x] 3.1 Compare incoming text with the project source. Handle disk changes and conflicting earlier transforms. Implement revision-wide configuration and program diagnostics, requested-file syntax diagnostics and `getJavaScriptEmitDiagnostics(file)` for binding, semantics and globals. Assert locations, warning behavior, blocking errors and success with an unused erroneous file. (R2, R3)
- [x] 3.2 Request selected-file JavaScript. Match JS and map outputs, normalize source paths, remove the compiler map directive and return code and map. Test `noEmit`, `noEmitOnError`, output directories, reordered outputs, skips, emit diagnostics, malformed maps and missing outputs. Assert no compiler writes or fallback. (R2, R3)
- [x] 3.3 Run the fixture through a Vite dev server and a production build. Execute both in a browser and compare with the reference values. Trace a rewritten expression through a second transform and the final bundle map. Exercise late generated imports and a resolution failure. (R1, R2, R3)

## 4. Discover changes and refresh the browser (design sections 3 and 4)

- [x] 4.1 Combine source names, configuration names and watch records. Test event matching for case rules, membership, failed lookups, aliases and ancestor changes against compiler behavior. Assert that unrelated output and cache paths do not trigger refreshes. (R4)
- [x] 4.2 Add Vite watcher subscriptions and supplemental Node watches. Reconcile additions before removing obsolete watches. Test real external and installed package metadata, installation of a missing type-only dependency without a source edit, addition and removal of an ambient declaration package in an initially empty external type root without a source edit, missing directories, atomic replacements, symlink recreation, new members, failed watches and recovery. Assert bounded scopes and ownership on cleanup. (R4, R6)
- [x] 4.3 Serialize snapshot updates, coalesce notifications, retain aliases on reopen and guard results by revision. Test edits during discovery, delayed results, same-object updates, refresh failures and recovery after missing or broken configuration and metadata. (R3, R4, R5, R6)
- [x] 4.4 Invalidate all recorded browser module variants and send full reloads. Test unchanged consumers after adding, editing, reprioritizing and removing unimported providers, plus external metadata changes. Include failed requests, rapid edits and recovery without restarting. (R3, R4, R5)

## 5. Integrate Vitest and validate lifecycle (design sections 4 and 5)

- [x] 5.1 Register the Vitest hook and run the fixture in Vitest 4 Node mode. Test both source and test transforms, generated imports, diagnostics, mapped locations and one-shot exit. Keep application SSR and browser tests outside plugin support. (R1, R2, R3, R5, R6)
- [x] 5.2 Track the selected suite and coordinate invalidation and reruns with Vitest's watcher. Exercise file and test-name filters, unimported provider edits, package metadata, source failure and recovery, an edit during a run and a cache that bypasses transforms. Assert fresh results without widening selection, loops or browser reloads. (R3, R4, R5)
- [x] 5.3 Exercise teardown after success, failure, server restart and Vitest shutdown. Assert that no obsolete request publishes output, no owned process connection, snapshot, watcher or listener remains, and host resources still work. Repeat rapid-edit and restart cases with the real hosts. (R5, R6)
- [x] 5.4 Run the new workspace's test harness and `npx hereby validate --api`. Compare results with the acceptance matrix in design section 5. Record any untested platform or host limitations before marking the plan complete. (R1, R2, R3, R4, R5, R6)
