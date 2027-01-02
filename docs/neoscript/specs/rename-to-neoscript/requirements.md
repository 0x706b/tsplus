# Requirements: rename the project to neoscript

## Goal and scope

This specification renames the project across the full repository from `tsplus` (currently checked out in a directory named `typescript-plus`) to `neoscript`. The rename uses lowercase `neoscript` in prose, diagnostics, and UI display names, and single-word identifier casing (`neoscript*`, `Neoscript*`, `NEOSCRIPT_*`) in code. It preserves the four-layer isolated tip-commit layout documented in [rebasing.md](../../rebasing.md) so upstream TypeScript rebases stay clean.

The [design](design.md) specifies the file mappings, generator dependencies, and commit layering. The [tasks](tasks.md) list the implementation steps in order. All tasks stay unchecked because implementation did not start.

Included in scope:

- Rename project branding, repository URLs, Go module paths, stack-sanitizer markers, and CI branch references.
- Rename user-facing compiler tokens, bundled library filename, package discovery keys, built-in tags, trace parameters, and diagnostics with no legacy aliases.
- Rename internal Go packages, files, symbols, environment variables, helper scripts, examples, compiler tests, and baselines.
- Rename the TypeScript API watch-input protocol and the Vite/Vitest plugin workspace package.
- Move `docs/tsplus/` to `docs/neoscript/` and update live docs (`docs/neoscript/README.md`, `docs/neoscript/rebasing.md`, `docs/neoscript/reference.md`, and `docs/neoscript/higher-kinded-types.md`).

Explicitly excluded from scope:

- Rename the `tsc` CLI binary or private `@typescript/*` workspace package names (`@typescript/repo`, `@typescript/typescript`, `@typescript/typescript-wasip1-wasm`, `packages/vscode-typescript`, `packages/vscode-typescript-nightly`).
- Change the `@@` annotation prefix syntax or alter compiler language semantics.
- Enable publishing, signing, or external reporting channels.
- Remove or alter upstream copyright notices, Microsoft attribution, or `ts-plus/typescript` derivation notices in `NOTICE.txt`, `LICENSE.txt`, and `README.md`.
- Modify historical specifications and design documents under `docs/neoscript/specs/`, `docs/neoscript/designs/`, or `docs/specs/remove-microsoft-branding.md`. Keep them untouched as historical documentation (and keep the `specs/tsplus-derivation-fixes/` and `specs/tsplus-source-maps/` directory names unchanged).
- Execute GitHub repository renames, local checkout directory renames, or remote branch pushes.

## R1. Project identity, Go modules, and commit layering

As a maintainer, I want the repository identity and Go module paths to use `neoscript` while keeping the upstream rebase layout intact.

1. WHEN Go loads the workspace from the repository root, THEN `go list -m` SHALL report `github.com/0x706b/neoscript/tools` and `github.com/0x706b/neoscript/tsc`.
2. WHEN the Go module rename script runs as `node tools/scripts/neoscript/rename-go-module.mjs --check`, THEN it SHALL exit with code 0.
3. WHEN the rename is committed, THEN the branch SHALL keep the four-layer layout from `docs/neoscript/rebasing.md`: functional commits using upstream `github.com/microsoft/TypeScript/{tsc,tools}` imports, the `tools/scripts/neoscript/rename-go-module.mjs` script below the tip, the branding and process commit at `HEAD~1`, and the generated Go module-path rename commit at `HEAD`.
4. WHEN the stack sanitizer formats crash traces, THEN `tsc/internal/lsp/stack_sanitizer.go`, `packages/vscode-typescript/src/client.ts`, `tsc/internal/lsp/stack_sanitizer_test.go`, and the baselines under `tsc/testdata/baselines/reference/lsp/stackSanitizer/` SHALL use `neoscript/tsc/`, `/workspaces/neoscript/tsc/`, and `neoscript|>tsc|>`.
5. WHEN the rename runs on layer 1, THEN all existing functional commits below `HEAD~1` (through `d360d783b8`) SHALL stay intact in Git history without squashing or rewriting.
6. WHEN files or directories move or change names, THEN the implementation SHALL use `git mv` and commit pure moves separately from large content edits so `git log --follow` preserves file history across the rename.
7. IF a maintainer needs to rename the Git branch, GitHub repository, or local checkout directory, THEN the documentation SHALL describe those manual steps without automating remote writes.

## R2. User-facing compiler tokens and diagnostics

As a compiler user, I want all user-facing configuration names, libraries, discovery rules, and messages to use `neoscript` with no legacy aliases.

1. WHEN the compiler reads `tsconfig.json` or CLI flags, THEN it SHALL recognize `neoscriptEnabled`, `neoscriptConfig`, and `neoscriptTypes`, and it SHALL reject `tsPlusEnabled`, `tsPlusConfig`, and `tsPlusTypes` as unknown compiler configuration keys.
2. WHEN `neoscriptEnabled` is active without `noLib`, THEN the compiler SHALL load `lib.neoscript.d.ts` instead of `lib.tsplus.d.ts`.
3. WHEN the compiler discovers external annotation metadata, THEN it SHALL read `neoscriptTypes` in `package.json` and resolve `@neoscript-types/*` packages instead of `tsPlusTypes` and `@tsplus-types/*`.
4. WHEN the compiler processes lazy arguments and trace parameters, THEN it SHALL recognize the built-in tag `neoscript/LazyArgument` and the parameter name `__neoscriptTrace` instead of `tsplus/LazyArgument` and `__tsplusTrace`.
5. WHEN a project uses a mapping file by convention, THEN examples, fixtures, and documentation SHALL name it `neoscript.config.json` instead of `tsplus.config.json`.
6. WHEN the compiler emits diagnostics `TS50025`, `TS50100`, `TS50101`, `TS50102`, or `TS50253`, THEN the message text SHALL keep the same diagnostic code and use lowercase `neoscript` and `neoscriptEnabled` instead of `ts-plus` and `tsPlusEnabled`.

## R3. Internal Go code, tooling, and tests

As a compiler developer, I want internal packages, files, symbols, environment variables, and test fixtures to use consistent `neoscript` naming.

1. WHEN Go compiles the compiler and tests, THEN the renamed packages SHALL live at `tsc/internal/neoscript`, `tsc/internal/neoscripttest`, `tsc/internal/transformers/neoscripttransforms`, and `tsc/internal/testutil/neoscriptbaseline`.
2. WHEN Go files and symbols represent fork functionality, THEN filenames and identifiers SHALL use lowercase `neoscript` or single-word `neoscript*` and `Neoscript*` casing, including `ExtractNeoscriptAnnotations`.
3. WHEN integration tests run or skip in build tasks and CI, THEN they SHALL read `NEOSCRIPT_SKIP_INTEGRATION` and `NEOSCRIPT_REQUIRE_INTEGRATION` instead of `TSPLUS_SKIP_INTEGRATION` and `TSPLUS_REQUIRE_INTEGRATION`.
4. WHEN developer scripts live under `tools/scripts/`, THEN the fork scripts SHALL live at `tools/scripts/neoscript/rename-go-module.mjs`, `tools/scripts/neoscript/check-inventory.mjs`, and `tools/scripts/neoscript/source-observations.mjs`.
5. WHEN compiler tests and baselines represent fork features, THEN the six renamed test files under `tsc/testdata/tests/cases/compiler/`, the two HKT test files that pass `// @neoscriptEnabled: true` (`hktImplicitFactories.ts` and `hktKindVariance.ts`), all matching compiler baseline files under `tsc/testdata/baselines/reference/compiler/` (32 renamed files plus `hktImplicitFactories.{js,symbols}`), the `tsoptions` library-flag baseline, and the three fourslash navigation baselines under `tsc/testdata/baselines/reference/fourslash/` SHALL use `neoscript` filenames and content with no stale `tsplus` or `TsPlus` references left behind.

## R4. TypeScript API, protocol, and Vite plugin

As a JavaScript or Vite developer, I want the programmatic compiler API and Vite plugin to expose `neoscript` names consistently across async, sync, and build surfaces.

1. WHEN the protocol and TypeScript API generators run, THEN `tsc/internal/api/proto.go`, `tsc/internal/api/session.go`, `packages/typescript/src/api/proto.generated.ts`, `packages/typescript/src/api/async/`, and `packages/typescript/src/api/sync/` SHALL expose `getNeoscriptWatchInputs`, `NeoscriptWatchInput`, and `NeoscriptWatchInputResponse`.
2. WHEN a project consumes the Vite and Vitest integration, THEN the workspace package SHALL live at `packages/vite-plugin-neoscript` with package name `vite-plugin-neoscript`, default export `neoscript`, types `NeoscriptPluginOptions` and `NeoscriptPlugin`, `NEOSCRIPT_*` plugin codes, and matching `package-lock.json` entries.
3. WHEN a test runs inside `packages/vite-plugin-neoscript`, THEN its fixtures SHALL use `neoscript.config.json`, `neoscriptEnabled`, `neoscriptConfig`, `@neoscript-types/*`, and `__NEOSCRIPT_RESULT__` instead of the `tsplus` names.
4. WHEN the example package at `examples/typeclasses/` builds, THEN its `package.json`, `tsconfig.json`, `neoscript.config.json`, `README.md`, and source files SHALL use `@neoscript-examples/typeclasses`, `neoscriptEnabled`, `neoscriptConfig`, and `neoscript/LazyArgument`.

## R5. Documentation, extensions, and CI identity

As a reader or contributor, I want project documentation, templates, extensions, and CI workflows to identify the project as `neoscript` everywhere in lowercase.

1. WHEN a reader opens `README.md`, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, `SUPPORT.md`, `AGENTS.md`, `flake.nix`, `docs/releasing.md`, or `.github/ISSUE_TEMPLATE/`, THEN those files SHALL name the project `neoscript` and point fork links to `https://github.com/0x706b/neoscript`.
2. WHEN a reader opens `README.md`, THEN the annotation syntax description SHALL show `@@` instead of the stale `@tsplus` mention.
3. WHEN `docs/tsplus/` moves to `docs/neoscript/`, THEN live documentation (`docs/neoscript/README.md`, `docs/neoscript/rebasing.md`, `docs/neoscript/reference.md`, and `docs/neoscript/higher-kinded-types.md`) SHALL use `neoscript` while preserving upstream `ts-plus/typescript` attribution, and historical specifications and design documents (`docs/neoscript/specs/`, `docs/neoscript/designs/`, and `docs/specs/remove-microsoft-branding.md`) SHALL remain unchanged.
4. WHEN VS Code loads `packages/vscode-typescript` or `packages/vscode-typescript-nightly`, THEN manifests, readmes, source messages, `package.nls.json`, and `l10n/bundle.l10n.json` SHALL display `neoscript` and `neoscript Nightly` and link to `https://github.com/0x706b/neoscript`.
5. WHEN `.github/workflows/ci.yml`, `AGENTS.md`, and `docs/neoscript/rebasing.md` name the fork branch or integration job, THEN they SHALL use `neoscript` and `neoscript-runtime` instead of `tsplus` and `tsplus-runtime`.
6. WHEN `package.json`, `packages/typescript/package.json`, `packages/typescript-wasip1-wasm/package.json`, and `Herebyfile.mjs` emit or test package metadata, THEN they SHALL use `https://github.com/0x706b/neoscript`, `neoscript` descriptions, and the `neoscript` release-guard message.

## R6. Preserved attribution, upstream scripts, and unchanged package names

As a maintainer, I want upstream credits, external script contracts, and excluded package names to stay intact.

1. WHEN the rename finishes, THEN `LICENSE.txt`, `NOTICE.txt`, and the upstream reference in `README.md` SHALL preserve Microsoft copyright notices, third-party notices, and the `ts-plus/typescript` derivation notice, and historical documentation under `docs/neoscript/specs/`, `docs/neoscript/designs/`, and `docs/specs/remove-microsoft-branding.md` SHALL remain untouched verbatim.
2. WHEN `tools/scripts/neoscript/source-observations.mjs` runs against an external upstream `ts-plus` JavaScript compiler, THEN it SHALL keep the upstream `tsPlusEnabled` and `tsPlusConfig` JSON properties and `tsplus.config.json` filename it writes for that external compiler, and it SHALL replace `neoscript/LazyArgument` back with `tsplus/LazyArgument` when copying fixture files into its temp directory, while updating its own usage text, temporary prefix, and local `tsc/internal/neoscripttest/testdata` fixture path.
3. WHEN `tools/scripts/neoscript/check-inventory.mjs` runs against the pinned upstream `ts-plus` patch, THEN it SHALL keep its pinned upstream commit hashes (`87aa917bef` and `bfd90645cf`) while updating its usage text and local ledger path to `docs/neoscript/source-inventory.md` (noting that the ledger file does not exist in this checkout).
4. WHEN the rename finishes, THEN the CLI binary name `tsc` and the private workspace names `@typescript/repo`, `@typescript/typescript`, `@typescript/typescript-wasip1-wasm`, `packages/vscode-typescript`, and `packages/vscode-typescript-nightly` SHALL remain unchanged.

## R7. Verification and audit

As a maintainer, I want reproducible build, test, packaging, and grep results that prove the rename is complete.

1. WHEN the functional and branding layers are complete and the tip commit is regenerated, THEN all of these commands SHALL pass: `go list -m`, `node tools/scripts/neoscript/rename-go-module.mjs --check`, `npx hereby generate`, `npx hereby check:format`, `npx hereby lint`, `npx hereby test`, `npx hereby test:tools`, `npx hereby test:codegen`, `npx hereby validate --api`, `npx hereby typescript:test-package`, `npx hereby test:extension`, `npm run -w packages/vite-plugin-neoscript test`, `git merge-base --is-ancestor d360d783b8 HEAD`, and `git log --follow -n 5 --oneline -- <path>` (run once per file on representative renamed files).
2. WHEN `git grep -i -E 'tsplus|ts-plus|typescript-plus'` runs after the rename, THEN every remaining match SHALL belong to preserved upstream attribution (`NOTICE.txt`, `README.md`, and derivation prose where it names the original `ts-plus` fork), `tools/scripts/neoscript/source-observations.mjs` upstream compiler inputs, `tools/scripts/neoscript/check-inventory.mjs` pinned upstream references, the manual branch and repository migration steps in `docs/neoscript/rebasing.md`, or untouched historical documentation under `docs/neoscript/specs/`, `docs/neoscript/designs/`, and `docs/specs/remove-microsoft-branding.md`.
3. IF any verification command fails or cannot run in the environment, THEN the implementer SHALL report the failure and SHALL NOT record the rename as complete.
