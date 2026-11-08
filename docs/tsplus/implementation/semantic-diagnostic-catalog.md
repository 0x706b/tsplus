# Dedicated ts-plus semantic diagnostics

## Scope and research

This follow-up addresses [architecture review finding #8](../architecture-review.md#8-p2-distinct-semantic-errors-use-one-generic-diagnostic-plus-english-strings).

The audit followed every production use of `Invalid_ts_plus_input_Colon_0`, including the string-producing helpers for auto invocation, lazy conversion, `Pipeable`, and tail-recursion validation. Those helpers select from finite compiler restrictions; their explanations are not dynamic external input. The same distinction applies to the fixed single-file-transpile and script-module emit boundaries.

Stable restrictions now use 56 dedicated catalog entries. Their complete messages are in `tsc/internal/diagnostics/diagnosticMessages.json`, rather than English fragments passed to TS50100. The ordinary generator supplies Go message objects, localization keys, and localization-source entries. Existing source-compatible diagnostic families (TS50000–50024, TS51000–51005, and TS60000–60005) retain their codes and messages.

## Code allocation

| Codes | Restrictions |
| --- | --- |
| TS50200–50209 | Unsupported `Do`/`Bind` shapes, continuations, and captures |
| TS50210–50212 | Optional index extensions, index reference targets, and operator arity |
| TS50213–50214 | Optional identity calls and unsupported pipe arguments |
| TS50215–50216 | Trace propagation across direct `eval` and trace insertion after non-fixed spreads |
| TS50217–50222 | Auto invocation forms, evidence capture, and invalid regular/lazy derivation results |
| TS50223–50224 | Lazy conversion of spreads or suspension expressions |
| TS50225–50232 | Unsupported `Pipeable` calls, placement, and signatures |
| TS50233–50252 | Tail-recursion safety restrictions beyond the original TS50000–50003 family |
| TS50253 | Enabled/default single-file transpilation; explicit `tsPlusEnabled: false` remains required |
| TS50254 | JavaScript emit that would introduce an import into a script |
| TS50255 | Declaration global imports requiring explicit module scope |

Every restriction has its own generated message; none takes an English explanation argument. Helpers now pass `*diagnostics.Message` and use `nil` for success where they previously returned an empty string. Diagnostic locations, candidate staging, invalid-plan publication, emit blocking, and recovery behavior are unchanged.

TS50100 remains in `compiler/tsplus_inputs.go` for external configuration/annotation input errors and dynamic import-map failures. There are no remaining checker, transformer, or transpile producers of that generic diagnostic.

## Compatibility and localization

Consumers that inspected TS50100 for semantic restrictions must use the dedicated codes above. Messages no longer include the `Invalid ts-plus input:` wrapper. The TypeScript API transpilation tests now expect TS50253, including the synchronous test regenerated from its asynchronous source.

The entries participate in the standard localization mechanism. No translations are supplied by this change; locales without a translation fall back to the catalog's English message. The catalog test checks key-based lookup and fallback, unique codes, error categories, and absence of explanation placeholders.

Earlier implementation records describe the diagnostic choices at their respective steps. References there to semantic TS50100 errors are superseded by this follow-up; the external-input use of TS50100 is preserved.

## Validation

Go commands used an absolute, temporary session-specific `GOCACHE`, removed after validation.

- Regenerated diagnostics using the command configured by `generate:diagnostics` in `Herebyfile.mjs`, then applied the configured formatter. A second generation produced identical generated files.
- Regenerated synchronous API tests with `npm run generate:sync` in `packages/typescript`.
- Passed:
  ```sh
  go test ./tsc/internal/tsplustest ./tsc/internal/checker ./tsc/internal/compiler ./tsc/internal/transpile ./tsc/internal/diagnostics ./tsc/internal/transformers/tsplustransforms -count=1
  go test ./tsc/internal/tsplus -count=1
  ```
- The feature tests assert dedicated codes for `Do`, index targets/chains, derivation failures, lazy conversion, `Pipeable`, and tail recursion. Additional regressions check the exact code and substantive message for operator arity, identity/pipe restrictions, trace restrictions, and two further `Pipeable` signature/argument restrictions. Script JavaScript/declaration emit tests assert TS50254/TS50255.
- Built `built/local/tsc` and passed both focused API tests:
  ```sh
  node --conditions @typescript/source --test --test-name-pattern='transpile' ./test/async/api.test.ts ./test/sync/api.test.ts
  ```
  Run from `packages/typescript`; 2 tests passed.

### fncts integration validation

The sibling `fncts` checkout was force-rebuilt with this compiler, selected explicitly through `FNCTS_TSC` rather than relying on its installed compiler package:

```sh
# typescript-go
GOCACHE=<temporary-session-cache> go build -o built/local/tsc ./tsc/cmd/tsc
# fncts
FNCTS_TSC=/absolute/path/to/typescript-go/built/local/tsc pnpm build --force
pnpm test run
pnpm check:tag-ids
pnpm test:tools
```

The forced build passed and applied 16 build-time Tag IDs across five emitted JavaScript files. All 2,015 runtime tests across 64 files passed. Tag-ID verification reported no emitted files needing updates, and all 21 tooling tests passed. The fncts checkout had no tracked or untracked changes after validation.

The full compiler baseline, fourslash, and unfiltered TypeScript API suites were not run.
