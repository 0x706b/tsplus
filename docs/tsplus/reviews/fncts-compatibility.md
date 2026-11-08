# fncts compatibility assessment

## Scope and result

The sibling `fncts` checkout now builds locally with the native TypeScript-Go ts-plus compiler. A forced workspace rebuild passes with zero TypeScript diagnostics, and the emitted-JavaScript runtime suite passes: **64 files, 2,015 tests**, with two Vitest workers. These are local compatibility results, not completion of the port's broader P14 gates.

A later [forced-build performance investigation](./fncts-build-performance.md) identified a severe slowdown on long overloaded assertion-operator chains at revision `27a9aba69b`. The [implemented durable fix](./fncts-build-performance.md#implemented-durable-fix) retains completed operator resolution with transaction-safe replay and bounded provenance indexes. Its isolated forced fncts build passed in 8.63 seconds and all 64 runtime files / 2,015 tests passed; these later measurements supersede the earlier revision's build-performance limitation.

The inventory and sections 1–3 below retain the **pre-migration assessment**: references there to missing dependencies, unsupported shapes, the removed plugin, and proposed alternatives describe the starting point, not outstanding work. The implemented migration and current validation are recorded at the end.

The smallest useful migration is **not** another implementation of derivation, auto parameters, Do, lazy arguments, tracing, unification, or tail recursion. Those feature families already have implementations and tests in this checkout. The additional work identified here is:

1. Replace or narrowly reproduce the fncts build-time Tag-ID transformer, without building a general Node/TypeScript plugin bridge.
2. Widen a few conservative tail-recursion restrictions, or rewrite the affected fncts functions to supported iterative forms.
3. Move the test/development compilation path off the JavaScript TypeScript compiler API.
4. Install dependencies and perform real producer/consumer builds to discover remaining inference, annotation, and configuration mismatches.

The port's implementation guide records P0–P13 and describes P14 integrated validation; the P14 record still lists outstanding final validation gates. Existing feature tests are evidence of implementation, not proof that fncts passes.

## Inventory

A scan of 1,116 `.ts`/`.tsx` files under fncts, excluding dependencies, Git internals, and build output, found 4,914 literal `@tsplus` annotations. Counts below measure declarations/metadata, **not executable uses**.

| Annotation family | Count | Current port status |
| --- | ---: | --- |
| pipeable | 1,615 | Implemented |
| static | 1,498 | Implemented |
| getter | 527 | Implemented |
| type / companion | 454 / 180 | Implemented |
| global | 179 | Implemented |
| fluent | 135 | Implemented |
| implicit / auto / derive | 68 / 67 / 45 | Implemented |
| pipeable-operator / operator | 44 / 20 | Implemented |
| macro | 36 | Implemented families used here: remove (20), identity (14), pipe (2) |
| tailRec | 22 | Implemented, but actual fncts shapes exceed the supported subset |
| unify | 13 | Implemented |
| pipeable-index | 2 | Implemented |
| no-inherit | 1 | Implemented |

Other spellings include `tailrec`, `tailRef`, `optimize`, `identity` without `macro`, `opipeable-operator`, and `concrete`. They must not automatically be treated as additional language features to port: the current annotation parser ignores unknown commands (`tsc/internal/parser/tsplus.go`). Check the installed legacy compiler's actual behavior before treating a likely typo or historical spelling as supported syntax.

### Actual semantic dependencies

- **Extension syntax and global names:** pervasive throughout the workspace. `fncts/packages/base/src/global.ts` and package-specific global modules register imports used without local import statements. Ordinary TypeScript-only transpilation is not an alternative.
- **Implicit evidence and auto arguments:** service/tag APIs use omitted evidence arguments; examples include `fncts/packages/io/src/IO/api.ts:638`. `fncts/packages/io/src/Layer/api.ts:130–134` uses local implicits and actual `Derive()` calls.
- **Structural and recursive derivation:** `fncts/packages/schema/src/Schema/derivations.ts` supplies rules; `fncts/packages/schema/test/Schema/Eq.test.ts` directly requests `Derive<Schema<...>>()`. Production Guard code requests `Derive<Guard<{}>>()` in `fncts/packages/base/src/data/Guard/api.ts:295,316`. Lazy derivation rules also exist for Eq, Guard, Monoid, and Semigroup.
- **Lazy value-to-thunk adaptation:** the actual marker is `@tsplus type tsplus/LazyArgument` in `fncts/packages/base/src/data/function/definition.ts:27`. Absence of a `@tsplus lazy` command does not imply absence of lazy arguments.
- **Do:** production examples include `fncts/packages/io/src/Layer/MemoMap.ts:33–46`, Stream, Query, HTTP, and Node APIs. Bind calls use callback parameter names such as `_` and `Δ`; searching only for a literal `Bind(` misses them. Go already implements declaration-directed Do/Bind.
- **Tracing:** 1,295 source lines mention `__tsplusTrace`, including explicit propagation and optional API parameters. Trace injection is name-convention-based, not a `@tsplus trace` command. This is a real dependency despite no such annotation.
- **Unification:** IO, Stream, STM, HKT, Tag, and other type families register unifiers. It is checker behavior rather than a visible call at each use.
- **Configuration maps:** `fncts/packages/config/tsplus.config.json` contains simple capture-based import and trace mappings. They fit the port's documented mapping subset; verify emitted module paths in workspace and declaration-only consumption tests.

Implementation seams already exist in `tsc/internal/checker/tsplus_derivation.go`, `tsplus_do.go`, `tsplus_unification.go`, `tsplus_trace.go`, and the other dedicated ts-plus files. Test fncts-shaped cases there before concluding that an entire feature is missing.

## 1. Deferred Node transformer: build-time Tag IDs

### What fncts actually requires

`fncts/packages/io/tsconfig.build.json`, `packages/observable/tsconfig.build.json`, and `packages/cache/tsconfig.build.json` configure the same after-transformer, `@fncts/transformers/id`.

`fncts/packages/transformers/src/id.ts`:

1. Receives a JavaScript TypeScript `Program` and obtains its checker.
2. Visits calls after ts-plus lowering.
3. Uses `getOriginalNode` and private `getNodeLinks(...).tsPlusCallExtension` state to identify the selected callable extension declaration.
4. For omitted parameters carrying `/** @fncts id */`, inserts a UUID v4 string literal.
5. Leaves supplied arguments alone.

Only one parameter declaration in fncts carries that marker:

```ts
// fncts/packages/base/src/data/Tag/constructors.ts
export function makeTag<T, I = T>(/** @fncts id */ id: string = v4()): Tag<T, I>
```

The function is annotated as the static `fncts.TagOps __call` operation. Source calls include `Tag<string>()` in Schema annotations and service Tags in HTTP. The Tag class compares and hashes its `id` (`fncts/packages/base/src/data/Tag/definition.ts`), so the distinction between a build-time ID and a new runtime ID can matter across evaluations/module copies.

The runtime default means removal of the transformer does not inherently make `Tag<T>()` uncallable. It changes omitted IDs from emitted constants to runtime-generated UUIDs. That may be acceptable for single-instance module usage, but must be a deliberate semantic decision, not silently assumed equivalent.

### Narrow solutions

**Preferred if fncts can change:** remove the transformer settings and make identity policy explicit in the library/application. Use explicit stable ID strings or a build-time codemod for sites that need cross-evaluation identity; retain runtime UUID defaults where fresh identity is intended. This requires no compiler plugin framework.

**If compiler-side compatibility is required:** add a small selected-operation metadata and argument-synthesis hook:

- Recognize the parameter marker on the resolved implementation, not a source identifier spelled `Tag`.
- Carry the omitted parameter position through a checker-owned plan and emit a literal at that position.
- Preserve explicit arguments, generic instantiation, source evaluation order, trace positions, and direct/noCheck emit behavior.
- Preserve needed metadata in declarations if consumers must compile against `.d.ts` only.
- Define UUID generation, incremental rebuild, and reproducibility policy. Random UUIDs match the old mechanism more closely; deterministic project/site IDs are a different policy and require collision and relocation tests.
- Test source and declaration consumers, renamed imports, user-supplied IDs, repeated emit, watch rebuilds, and ESM/CommonJS.

This is a small-to-medium, bounded feature. Supporting arbitrary Node transformer modules would instead require a JavaScript runtime plus TypeScript AST/checker interoperability; the private node-link dependency makes a superficial AST adapter insufficient. That is not justified by this single behavior.

The current port intentionally rejects nonempty transformer lists with TS50104; see P13 and `tsc/internal/execute/tsctests/tsplus_plugins_test.go`. Do not weaken the diagnostic globally just to ignore this plugin.

## 2. Tail-recursion shapes beyond the implemented subset

`tsc/internal/checker/tsplus_tailrec.go` is deliberately conservative. It rejects all ternaries, nested runtime functions/classes, frame-sensitive expressions including `this`, and functions whose final statement cannot be structurally proven terminal. `tsPlusTailRecTerminates` does not recognize switches. The transformer already uses symbol-directed parameter references and parallel updates; preserve those guarantees when widening acceptance.

Concrete fncts examples:

| Unsupported shape | fncts examples | Assessment |
| --- | --- | --- |
| Final switch | `base/src/data/Cause/api.ts:233,560`; `base/src/data/Cause/api/unified.ts:33`; `base/src/data/EnvironmentPatch.ts:85`; `io/src/FiberRefs/Patch.ts:112`; `io/src/Semaphore/definition.ts:99`; `io/src/SupervisorPatch.ts:89`; `query/src/internal/BlockedRequests.ts:241`; `schema/src/AST.ts:1168` | High feasibility. Extend terminal-path proof for default-covered switches and checker-proven exhaustive discriminated unions. Correctly account for fallthrough and breaks. A default throw/source rewrite is an alternative. |
| Ordinary nonrecursive ternaries | `base/src/data/Intervals.ts:90`; `base/src/collection/immutable/RoseTree/api.ts:269,273` | High feasibility. Permit ordinary expression traversal with parameter redirection; retain rejection of self-calls outside a supported tail-return form. This does not require conditional tail-call lowering. |
| Nested callbacks | `base/src/data/Cause/api/fold.ts:58`; `query/src/internal/BlockedRequests.ts:305` | Medium feasibility. Initially allow callbacks proven not to capture rewritten parameter bindings or recursive self. Then consider explicit per-iteration capture snapshots. Do not merely remove the rejection: stored callbacks can otherwise observe later iterations' mutable state. Extracting helpers in fncts is a simpler alternative. |
| Lexical `this` in a local arrow | `io/src/Channel/internal/ChannelExecutor.ts:506–511` | Medium feasibility. The loop is an arrow inside a method; distinguish lexical `this` from dynamic function frames and preserve arrow scope. Keep unrelated `arguments`, `super`, suspension, and cleanup exclusions. A source helper with an explicit executor parameter is another narrow option. |
| Synthesized lazy/trace/evidence work | checker rejects these plans inside any annotated function | Needs actual semantic build. Reused extension calls may create such plans even when source syntax looks harmless. Captures and trace provenance must retain logical-call semantics. |

These are source-based predictions, not a complete count of failing functions. Some functions can encounter more than one restriction; removing the first does not prove acceptance. Functions whose final `if` contains a switch can also fail the terminal-path proof.

Simply ignoring/removing `tailRec` annotations can let ordinary recursion run, but changes stack-safety guarantees in Cause traversals, patch application, and other potentially deep operations. Prefer verified loop rewrites or targeted compiler support.

## 3. JavaScript compiler API in the test pipeline

`fncts/plugins/vite-plugin-typescript.ts` uses `createDocumentRegistry`, `createLanguageService`, `getProgram`, diagnostics, and `program.emit`. Base, IO, Observable, and Schema Vitest configs install this plugin. This is separate from the Tag-ID transformer and from command-line compilation.

The Go compiler is not a drop-in replacement for the npm `typescript` JavaScript API. Compiling the workspace with the Go binary does not automatically migrate this test path.

The narrow path is to build source and tests with the Go compiler, then run Vitest on emitted JavaScript without invoking this plugin. The existing CI branches already point toward `build/test/**/*.test.js`, but still install the plugin unconditionally, so this needs deliberate cleanup/verification. Test aliases and generated `@fncts/...` paths must resolve to the intended emitted packages. Watch mode can start with a Go compiler watcher plus emitted-JS tests; a fresh in-process compiler API integration is not necessary to establish compatibility.

## Initial assessment validation and limitations

- Both repositories were clean before investigation.
- `typescript-go/built/local/tsc --version` returned `7.1.0-dev`.
- Running that binary against `fncts/packages/io/tsconfig.build.json` with `--noEmit --pretty false` reported missing `@types/node` (fncts has no installed dependencies) and **TS50104** for the configured Node transformer.
- Four minimal standalone annotated functions in a temporary file confirmed **TS50100** for final-switch termination, an ordinary ternary, a nested callback, and lexical `this` respectively. These test the current binary's restrictions, not full fncts semantics.
- No dependency installation, full fncts build, runtime suite, or declaration-consumer build was performed. The existing binary was used rather than rebuilt during this assessment.
- `stableTypeOrdering: true` is configured by fncts and is accepted/generated as an option in the target. No matching checker implementation use was found in the current Go source; acceptance must not be mistaken for identical legacy ordering. Test ordering-sensitive inference/unification rather than implementing broad ordering behavior speculatively.

## Original recommended implementation sequence

1. Establish a reproducible legacy build and tests after installing fncts dependencies, recording the installed patched compiler version rather than assuming package.json's TypeScript version identifies its semantics.
2. Decide whether Tag identity must remain build-time constant. Remove/replace only this transformer; keep general plugin rejection.
3. Use Go CLI compilation for a minimal real dependency chain (`typelevel` → `base` → `io`), collecting errors by family rather than treating cascades as independent missing features.
4. Land final-switch terminal proof and ordinary-ternary support with fncts-derived runtime regressions. Handle noncapturing callbacks and lexical-this arrows only as required; source rewrites may be cheaper.
5. Exercise actual implicit/auto/Do/lazy/trace/unification interactions and declaration-only project references. Add minimized regressions to existing feature suites for real failures.
6. Migrate Vitest to emitted JavaScript, then expand to Schema, Query, HTTP, and the remaining workspace. Validate deep traversals, service identity, side-effect timing, traces, source maps, and declaration consumers.

The initial assessment identified whole-project interaction coverage, rather than absence of the core ts-plus feature families, as the substantial uncertainty. The migration below exercises those interactions.

## Implemented local migration

- **Native builds:** `fncts/scripts/tsc.mjs` selects the sibling native binary, with an explicit `FNCTS_TSC` override. Workspace source and test projects use native project-reference builds. Nonempty Node transformer configurations remain rejected by the compiler.
- **Build-time Tag-ID codemod:** `fncts/scripts/tag-ids.mjs` replaces the removed ID emit plugin. After a successful native build, `scripts/tsc.mjs` passes only compiler-reported JavaScript outputs to it. It resolves emitted factory declaration identity through aliases, namespaces, and project output mappings, inserts omitted UUIDs into JavaScript, and adjusts external source-map columns. Source files and declarations are untouched. IDs are stable for a given artifact and regenerate on re-emission, matching the old plugin's policy; explicitly supplied IDs are preserved. The initial source-persisting codemod was superseded at the user's request, and its generated source UUIDs were removed. Standalone commands inspect or repair existing emitted JavaScript. Watch mode is explicitly rejected until per-cycle postprocessing exists.
- **Emitted-JavaScript tests:** Vitest resolves fncts aliases to `build/esm` and runs `build/test` output without the old TypeScript language-service/Vite plugin. Root concurrency is capped at two workers; CLI overrides remain available. The previous eight-worker run had three 5-second property-test timeouts, which did not recur in isolated or two-worker runs; timeouts were not increased.
- **Tail recursion:** the validated subset now covers fncts's terminal switches, ordinary nonrecursive ternaries, safe nested closures, lexical `this` in arrows, and optional/default parameters. Fresh per-iteration bindings preserve captures and parameter-default semantics; unsupported frame-sensitive and cleanup forms remain diagnosed. Runtime regressions include deep fncts-shaped recursion.
- **Inference and declarations:** lazy inference, multiline global-import annotation preservation, and generated module/local namespace name uniqueness have focused regressions. Source compatibility edits in fncts address unsupported Do shapes, API typing, explicit generic arguments, and iterator narrowing. They are part of this migrated checkout, not a claim that unmodified legacy fncts compiles.
- **Iterable companion:** the type-only Iterable operations use companion metadata instead of a synthetic ambient runtime value, avoiding emitted references to a nonexistent global.
- **Cached initializer provenance:** the only new ordinary checker hook is a request boundary in `checkExpressionCachedEx`; provenance storage/replay stays in dedicated `tsplus_replay.go`. This hook is needed where the upstream Type cache bypasses semantic traversal. A rejected overload can infer an initializer's type and discard its descendant ts-plus plans. Later normal declaration checking then reuses the cached type without visiting the initializer. Expression-type caches now retain detached descendant plans alongside the exact cached Type, replaying into the active transaction rather than publishing rejected work. This fixes raw `map.find` and `SortedMap.make` calls in SortedMap tests. Coverage includes pipeable/default/generic declaration consumers, static calls inside generic callbacks, non-call initializer expressions, CommonJS/ESNext, checked/direct/noCheck/repeated emit, cancellation, signature-help probes, and blocked inference. Temporary absolute-path debug probes and compiler logging were removed.

## Remaining fncts annotation and inference questions

An investigation of explicit types introduced during the migration distinguishes observed diagnostics from confirmed compiler defects. The current fncts checkout builds and its full runtime suite passes after removing the migration's explicit `Eval.whileLoop` and `Eval.defer` type arguments, the `ExpressApp` runtime annotation, and the Stream `enqueue` return annotation. These results do not prove that every remaining annotation can be removed or that legacy ts-plus behaves identically.

- **Callback context inside `Do` and an overloaded operator:** In `fncts/packages/io/test/io.test.ts`, the callback passed to `withLatch` previously annotated `release: UIO<void>`, although `withLatch` declares its callback parameter as `UIO<void>`. The annotation has now been removed. Removing the annotation produced TS2345 at the enclosing `Do` expression (`IO<unknown, never, TestResult>` versus `IO<TestEnvironment, never, TestResult>`) and TS2322 at `release > IO.never` (`boolean` versus `IO<unknown, unknown, unknown>`). The follow-up below identifies reentrant operator checking as the source of the boolean result and describes the correction that also resolves the environment-type mismatch.
- **Unconstrained channel arguments and `>>>`:** `fncts/packages/io/src/Sink/api.ts` previously used `Channel.bufferChunk<In, never, unknown>(leftoversRef)`; the explicit type arguments have now been removed. Without those arguments, the enclosing sink infers error type `unknown` instead of `E | E1` (TS2322). The `InErr` and `InDone` parameters occur in the return type, not the input `ref`, so their inference depends on context. A standalone ordinary TypeScript analogue with an unconstrained return type parameter infers `unknown` in both the Go compiler and TypeScript 6. The operator-specific reduction and legacy comparison below establish a distinct contextual-inference regression in Go's ts-plus operator checking.
- **Tuple receiver widening:** The `unzip` test in `fncts/packages/base/test/collection/immutable/readonlyArray.test.ts` asserts the receiver as `ReadonlyArray<readonly [number, string]>`. Without it, the Go compiler reports TS2339 because the receiver is inferred as `(string | number)[][]`, which does not match the getter's tuple receiver; a subsequent TS50004 is consistent with the unresolved property in a lazy argument. A standalone stored nested-array literal widens the same way in both the Go compiler and TypeScript 6. Whether legacy ts-plus supplied additional contextual typing for the getter has not been established.
- **Computed keys and recursive initializer:** In `fncts/packages/base/src/data/CaseClass.ts` and `Data.ts`, the optional generic key is captured as `const tagKey: string | symbol = key` before use as a computed class-property name. A minimized use of the original `key` directly in a nested class produces TS2464 in both the Go compiler and TypeScript 6; a captured `const tagKey = key` without an explicit annotation passes both in that example. Removing the annotations in the actual project still needs a full build. The recursive `reader` initializer in `fncts/packages/node/src/fs/api.ts` retains an explicit channel type; its successful branch already had that annotation before the `Do`-shape rewrite. Neither case establishes a Go-specific inference defect.

A follow-up native compiler check independently reproduced both reported diagnostics using `--noEmit` and separate temporary build-info files: the callback case against `packages/io/tsconfig.test.json`, and the channel case against `packages/io/tsconfig.build.json`. In the same kind of check, removing both explicit `tagKey` annotations together produced no diagnostics for `packages/base/tsconfig.build.json`. This establishes that those annotations are unnecessary for that project's no-emit check, not that a full workspace rebuild or legacy comparison was performed. The original source files were restored after the checks. The IO test also contains an unannotated `withLatch` callback at line 476, so the failure is not universal to such callbacks. `Channel` registers two `>>>` pipeable operators (`pipeTo` and `pipeToOrFail`); candidate selection as well as contextual generic inference must be considered when reducing the channel case.

### Follow-up: operator inference and reentrant checking

Two experiments identified concrete checker behavior behind these failures. The experimental placeholder was not retained; targeted corrections and regression tests are now in place:

- **Eager right-operand discovery loses generic context.** `checkTsPlusBinary` in `tsc/internal/checker/tsplus_operators.go` checks *both* operands for registration discovery before trying any left-side operator candidate. A generic call on the right can therefore be resolved and cached without the operator's contextual parameter type. The following reduction fails on the last line with `Box<unknown>` in the Go compiler but passes in the built legacy ts-plus compiler (6.0.0-dev); the ordinary `compose` call passes in both:

  ```ts
  export {};
  /** @tsplus type Box */
  export interface Box<T> { readonly value: T }
  /** @tsplus operator Box >>> */
  export function compose<T>(left: Box<T>, right: Box<T>): Box<T> { return right }
  declare function empty<T>(): Box<T>;
  declare const a: Box<never>;
  const direct: Box<never> = compose(a, empty());
  const operator: Box<never> = a >>> empty();
  ```

  Operator discovery now delays checking the right operand until left-side candidates have failed. The reduction and the actual IO build check without `bufferChunk`'s explicit type arguments pass. Right-side discovery, native fallback, and candidate isolation remain covered by the operator tests.
- **Reentrant binary checking exposes native `boolean`.** Instrumenting `checkTsPlusBinary` while checking the unannotated `withLatch` case showed reentry on the same `release > IO.never` node during callback-return inference inside `IO.bracketExit`. The `resolvingOperators` guard returns no extension result; `checkBinaryExpression` then falls back to ordinary comparison checking, whose result is `boolean`. The outer operator checks subsequently selected the IO operator and returned `IO<never, never, never>`, but the nested check had already exposed the native result to inference. A temporary experiment returning `silentNeverType` on reentry removed TS2322 but **did not** remove the enclosing TS2345, which still inferred `IO<unknown, never, TestResult>`. Returning a placeholder is not a proposed fix: it can hide errors or contaminate inferred types. The underlying trigger was the `Do` escape-validation walk resolving every identifier, including unrelated names that forced checking during inference. The walk now resolves only identifiers with the Bind parameter's spelling, still comparing symbols to handle shadowing. The reduced callback regression and the actual IO test-project check without the annotation now pass, including the previously failing environment type. This avoids the observed reentrant path; it does not claim a general solution to every possible reentrant operator query.

The reduced operator comparison used each compiler's `--strict --noEmit --pretty false` options. The fncts checks used the project `--noEmit` commands described above and isolated temporary build-info paths. Instrumentation and temporary fncts edits were restored. The checker and ts-plus feature suites pass with the corrections; the full compiler and runtime suites were not run as part of this follow-up.

The earlier `Eval` workarounds addressed a confirmed lazy-inference defect: constructing the internal lazy target union with ordinary union reduction could invoke a registered ts-plus unifier and lose generic information. The checker now constructs that internal union without reduction, and focused lazy inference tests cover the fix. This is separate from the callback and operator questions above.

## Local validation after recovery

Commands run from the indicated repositories:

```sh
# typescript-go/tsc
GOMAXPROCS=4 go test ./internal/tsplustest ./internal/checker -count=1 -parallel=4 -timeout=180s
GOMAXPROCS=4 go build -o ../built/local/tsc ./cmd/tsc

# fncts
pnpm build --force
pnpm exec vitest run sortedMap.test.js iterable.test.js listBuffer.test.js roseTree.test.js --maxWorkers=1
pnpm test run --maxWorkers=2
pnpm test:tools
node --test packages/config/vitest-aliases.test.js
pnpm test run
```

The forced build and focused runtime tests pass (315 tests across five matching files), and the full runtime run passes (2,015 tests across 64 files). Logs are `/tmp/resume-fncts-build.log`, `/tmp/resume-fncts-focused-runtime.log`, and `/tmp/resume-fncts-runtime.log`; these temporary paths are local execution evidence, not repository fixtures.

The default `pnpm test run` also passes all 2,015 tests after the two-worker cap. Tooling tests pass (21 tests after the emitted-output codemod refactor), as do resolver-alias tests (3 tests). The final compiler feature/checker rerun is recorded in `/tmp/resume-go-tests-final.log`.

After the build-time ID refactor, `pnpm build --force`, package-only Schema/Scripts/Typelevel builds, `pnpm check:tag-ids`, the 21 tooling tests, and all 2,015 runtime tests pass. The forced build inserts 16 UUIDs into five JavaScript files. Hash comparisons across all 1,114 tracked TypeScript files confirm that builds do not rewrite source, and package re-emission generates fresh artifact IDs. NoEmit projects, unrelated standalone packages, source-path rejection, effective watch aliases/response files, map-column shifts, failed-build behavior, and actual-emitted-file filtering have regression coverage. Logs are `/tmp/fncts-output-ids-build-final.log`, `/tmp/fncts-output-ids-tools-final.log`, and `/tmp/fncts-output-ids-runtime-final.log`.

The formerly interrupted generated-import test also passes in CommonJS/ESNext and checked/direct/noCheck modes. The compiler feature/checker suites pass; the additional blocked-inference publication guards have focused unit coverage. No full upstream compiler/CLI/language-service matrix or race run is implied by these fncts-specific results. The P14 integrated gates remain separately tracked.
