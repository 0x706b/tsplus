# Requirements: tsplus Vite plugin v1

## Goal and scope

Use the same tsplus project to serve a browser application with Vite 8, build it for production, and run Node tests with Vitest 4. One project means one TypeScript configuration that includes application and test sources. A requested module is a physical, executable `.ts` file that Vite or Vitest asks the plugin to transform. A tracked input can change that module's output even if the module never imports it.

The [design](design.md) explains how to meet these requirements. The [tasks](tasks.md) cover v1 only. V1 assumes precompiled JavaScript dependencies and source syntax that Vite's discovery step can read. It does not include publication, TSX, framework containers, virtual sources, application SSR, Vitest Browser Mode, multiple projects, compilation of dependency sources, or selective hot updates.

## R1. Select the project

As an application developer, I want one plugin configuration for development, production and tests.

1. WHEN the user registers `tsplus()` from the separate `vite-plugin-tsplus` workspace, THEN the plugin SHALL select `tsconfig.json` under the resolved Vite root. IF the user supplies `tsconfig`, THEN it SHALL resolve a relative path against that root and accept an absolute path as given.
2. WHEN the host requests an eligible module, THEN the plugin SHALL use the selected project, including for Node tests. IF the file is not a member, THEN it SHALL report the file and project instead of silently using ordinary TypeScript.
3. WHEN a request is for a declaration, dependency, virtual module, asset, special resource query or unsupported source kind, THEN the plugin SHALL leave it to the host. It SHALL NOT grant additional filesystem access to the browser.

## R2. Compile requested modules

As a developer, I want code that depends on tsplus annotations to behave the same in the browser, bundle and tests.

1. WHEN a host requests a module, THEN the plugin SHALL emit only that module on demand from a persistent compiler session with full project context. It SHALL return ESM in memory without writing compiler outputs or requiring the user to turn off `noEmit`.
2. WHEN code uses fluent extensions, operators, macros or implicit evidence, THEN each supported host SHALL produce the same observable result as normal tsplus program emit. Generated imports SHALL reach host resolution.
3. WHEN a transform succeeds, THEN the plugin SHALL supply a source map that maps rewritten code to the original TypeScript after host transforms. The host controls publication of final bundle maps.

## R3. Explain failures and recover

As a developer, I want errors in the requested code to stop execution without unrelated type errors blocking work.

1. IF configuration, program or global errors prevent valid compilation, or a requested file has syntax, binding, semantic or emit errors, THEN the plugin SHALL fail the request and report the diagnostic code, message and original location when available. Warnings alone SHALL NOT block output.
2. IF only an unrequested file has a local semantic error, THEN the plugin SHALL NOT block a valid request on that error. The plugin SHALL NOT initiate a whole-project semantic pass. IF `noEmit` is set, THEN requested-file diagnostics SHALL still include errors that apply to forced JavaScript output. Whole-project type checking remains a separate operation.
3. IF the compiler fails, skips output or returns unusable code or maps, THEN the plugin SHALL report the failure instead of returning stale or untransformed code. WHEN a developer corrects a source, configuration or metadata error in a running watch session, THEN the next update SHALL use the correction without a manual restart.

## R4. Discover and monitor inputs

As a library author, I want edits to annotations and registrations to take effect without maintaining a list of paths.

1. WHEN the project opens or changes, THEN the compiler API and plugin together SHALL identify source and declaration files, membership paths including automatic type roots, configuration and extended configuration files, external annotations, import mappings, package metadata, failed probes for ordinary module and type resolution as well as tsplus metadata, and symlink aliases that affect the project. Discovery SHALL NOT depend on an existing runtime import.
2. WHEN a tracked input appears, changes, disappears or returns, THEN watch sessions SHALL detect it even outside the root or under `node_modules`. This includes ancestor directory changes, new project members and recreation of a missing symlink target.
3. IF the plugin cannot maintain required watch coverage, THEN it SHALL identify the failure and stop claiming that outputs are current. Watch discovery SHALL NOT expose file contents or register unrelated filesystem trees.

## R5. Refresh the browser and tests

As a developer, I want the next browser load and test results to reflect changes to implicit dependencies.

1. WHEN a relevant change occurs, THEN the plugin SHALL refresh the project and watch set, invalidate all of its transformed modules in the active host and trigger a full browser reload in development or a rerun of the selected suite in Vitest watch mode. An edit to an unimported registration, including its addition or removal, SHALL refresh unchanged consumers.
2. WHEN Vitest runs once or watches, THEN it SHALL apply the same transform and diagnostic rules to application and test modules. Automatic reruns SHALL respect test selection and SHALL NOT trigger a browser reload or a rerun loop.
3. WHEN requests and edits overlap, THEN no superseded result SHALL replace newer output. After edits settle, the browser or test run SHALL reflect the last revision, including any current error.

## R6. Own resources for one host session

As a developer, I want repeated edits, builds and restarts to release resources.

1. WHEN multiple requests use the same session, THEN the plugin SHALL reuse the compiler process and release obsolete snapshots after their last request. It SHALL NOT retain a history of all edits.
2. WHEN a server restarts, a build or test session ends, or initialization fails, THEN the plugin SHALL release its listeners, watchers, pending work, snapshots and compiler connection without closing resources the host owns. One-shot runs SHALL NOT leave watch activity behind.
