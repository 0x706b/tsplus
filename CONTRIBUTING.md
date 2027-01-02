# Contributing to neoscript

Use this guide to build and test a local change. See [SUPPORT.md](SUPPORT.md) for the status of issue reporting.

## Prerequisites

- Go 1.27
- Node.js 24
- npm (the version declared by `packageManager` in `package.json`)
- Git

On Windows, enable long paths:

```bash
git config --global core.longpaths true
```

## Setup

From the root of your neoscript checkout, install the dependencies:

```bash
npm ci
```

The repository uses a Go workspace with modules in `tsc/` and `tools/`.

## Common tasks

```bash
npx hereby build         # Build the native compiler into built/local/tsc
npx hereby test          # Run compiler and language-service Go tests
npx hereby test:all      # Also run benchmarks, tools, and API tests
npx hereby test:codegen  # Run codegen tests without regenerating source outputs
npx hereby lint          # Lint both Go modules and the TypeScript package
npx hereby lint:typescript # Lint the TypeScript package using the local compiler
npx hereby generate:go   # Run the generators also exposed through go generate
npx hereby generate      # Regenerate all sources, assets, localization, and vendored files
npx hereby format        # Format Go, TypeScript, JSON, and YAML
npx hereby check:format  # Check formatting without changing files
npx hereby tidy          # Tidy both modules and synchronize go.work
```

Generation is owned by `Herebyfile.mjs`; Go directives forward to the same
`generate:*` tasks for compatibility. Use a subtask such as
`npx hereby generate:diagnostics` to run one generator group, and pass `--force`
to bypass incremental caches. `generate` includes every generator and fetches
the pinned LSP model when its local cache is missing or stale. Use
`generate:go` for the narrower scope of `go generate ./...` in the `tsc` module.
Up-to-date generators emit no status messages.

`npx hereby build` runs `generate` before compiling; a separate generation step
is not needed. The API and package build tasks share this prerequisite, and
`build:watch` runs the full incremental generation suite before every rebuild.
Each watch pass clears cached input fingerprints and runs generation in-process.
Restart the watcher after editing generator implementations. Generator-owned outputs are
excluded from watch events to avoid regeneration loops.

Package-specific commands:

```bash
npm run -w @typescript/typescript build
npm run -w @typescript/typescript test
npm run -w packages/vscode-typescript build
```

## Compiler tests

New compiler tests live in `tsc/testdata/tests/cases/compiler/`. Generated
baselines are written below `tsc/testdata/baselines/local/`; accepted
baselines live below `tsc/testdata/baselines/reference/`.

Run a focused Go test with:

```bash
go -C ./tsc test -run='TestLocal/<test name>' ./internal/testrunner
```

## Before submitting a pull request

Run:

```bash
npx hereby validate --all
npx hereby tidy
git diff --exit-code
```

Describe the problem, the change, and the tests in your pull request.

See [First public release](docs/releasing.md) for the setup required before publishing.
