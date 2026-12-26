# Tasks: Proper Source Map Support for tsplus

Status: Implementation plan prepared for review. No implementation task is complete. This plan does not authorize compiler source edits, commits, or history rewriting.

Related documents: [Requirements](./requirements.md) and [Design](./design.md).

## Execution rules

Work in the order below. Start with regression tests and record the current failures before modifying transformer files. Keep all task boxes unchecked until their completion criteria pass. Do not mark a test-first task complete merely because its new test fails as expected.

All paths and commands are relative to this compiler checkout. Use the existing Go test harness and `hereby` commands. Do not add dependencies or new testing frameworks. No commit or history operation is part of this plan unless the user separately requests it.

Before editing source, inspect the working tree and preserve any existing user edits.

## 1. Test-first coverage

- [x] 1.1 Add decoded VLQ source-map tests in `tsc/internal/tsplustest/sourcemap_test.go`.
  - Decode emitted `.js.map` files with `sourcemap.DecodeMappings` for both CommonJS and ESNext.
  - Cover runtime extensions (fluent, getter, cross-file static property reads, same-file static companion read `Type.answer` emitting `(tsplus_value_1())` with both generated columns asserted, indexer, binary operator, same-file curried `b.plus(2)` asserting inner `invoke`, and cross-file curried pipeable asserting rebuilt `member.Name()` and inner `invoke`) with exact generated-column assertions on the actually printed member lookups and same-column precedence for local extension calls.
  - Cover globals, multiple local evidence alias references, `Derive<...>()`, two `Derive<T>()` calls resolving to the same function parameter (verifying no `Original node already set.` panic and distinct mappings), `auto`, and `wrapLazy`.
  - Cover macros (`pipe`, `remove`, `invalid`), `pipeable(...)` (independent outer `pipeable(f)` and inner `dataFirst` call assertions), `optimizePipeableCall`, multiline `Do` starting with a `Bind` (distinct outer `Do` vs first `Bind`, plus block `ReturnStatement` vs concise-arrow unwrapping), direct terminal `Do($ => { return $(box(1)); })` (outer `(` maps to `Do(...)`, `box(1)` keeps its own mapping, erased `$()` has no separate mapping), and `@@ tailRec` (synthetic `while` loop braces emit no source mappings while child statements stay mapped, and outer closing brace `}` maps via outer `Statements.Loc`).
  - Cover boilerplate suppression (`EFNoNestedSourceMaps`), comment preservation on `/* keep-derive */ Derive<{a: "ok"}>()`, standalone comment on the line before `box.item`, inline trailing comment on `[box.item /* keep-tail */, 0]`, next-line comment before an array comma for `[box.item\n/* keep-next-line */\n, 0]`, `[Derive<{ a: "ok" }>()\n/* keep-next-line */\n, 0]`, `[Type.answer\n/* keep-next-line */\n, 0]`, and `[Type.make()\n/* keep-next-line */\n, 0]`, standalone `/* keep-body */` appearing exactly once before a `@@ tailRec` function body `{`, and single-emission (non-duplication) on `/* keep-receiver */ box.map(...)` with `removeComments: false`.
  - Verify non-source-map emit (`SourceMap: core.TSFalse`, `InlineSourceMap: core.TSFalse`) omits mapping-only parentheses on direct `Do` results, same-file static property reads, and local `Derive` (`return implicit_e_1;`).
  - Decode an `inlineSourceMap` + `inlineSources` output (verifying `sourcesContent` and decoded mappings) and add declaration-only `.d.ts.map` assertions for both prepended global imports in a module and an inlined global type in a script.
  - Run `go -C ./tsc test ./internal/tsplustest/...` and record the expected current failures for missing or coarse mappings.
  - _Design: Section 6. Requirements: R1–R9._

- [x] 1.2 Add compiler baseline fixture `tsc/testdata/tests/cases/compiler/tsplusSourceMaps.ts`.
  - Configure `@sourceMap: true`, `@tsPlusEnabled: true`, `@target: es2020`, `@strict: true`, and `@module: commonjs, esnext`.
  - Include representative extensions, operators, `pipe`, `Do`/`Bind`, `Derive<...>()`, `lazy`, and `@@ tailRec`.
  - Run `go -C ./tsc test -run='TestLocal/tsplusSourceMaps' ./internal/testrunner` to confirm baseline generation.
  - _Design: Section 6. Requirements: R8, R9.2._

## 2. Shared helpers, boilerplate hygiene, and `FluentTransformer` / `evidence.go`

- [x] 2.1 Add `newNodeListWithLoc` and preserve `NodeList.Loc` across `tsplustransforms`.
  - Add `newNodeListWithLoc(f *printer.NodeFactory, nodes []*ast.Node, original *ast.NodeList) *ast.NodeList` in `tsc/internal/transformers/tsplustransforms/fluent.go`.
  - Replace bare `NewNodeList` calls passed to `UpdateSourceFile`, `UpdateBlock`, `UpdateCallExpression`, `UpdateNewExpression`, or `UpdateNamedImports` in `fluent.go`, `evidence.go`, `macro_imports.go`, `tailrec.go`, and `declaration_imports.go`. Explicitly exempt `tailrec.go`'s synthetic `while (true)` loop block statement list from `newNodeListWithLoc`.
  - _Depends on: 1.1. Design: Sections 3.1, 3.2, 3.4, 3.7, 3.8, 3.9. Requirements: R2.5, R5.3, R6.2, R7.1._

- [x] 2.2 Suppress source maps on synthetic hoisted boilerplate.
  - Add `tx.EmitContext().AddEmitFlags(..., printer.EFNoNestedSourceMaps)` to synthesized top-level namespace imports, reused-namespace accessor functions, and local hoisted accessor functions in `tsc/internal/transformers/tsplustransforms/fluent.go`.
  - Add `EFNoNestedSourceMaps` to constructor evidence alias functions in `tsc/internal/transformers/tsplustransforms/evidence.go`.
  - _Depends on: 2.1. Design: Sections 3.2, 3.4, Decision 4. Requirements: R6.3._

- [x] 2.3 Replace `result.Loc = node.Loc` and map globals, local aliases, derivation, and `wrapLazy`.
  - In `tsc/internal/transformers/tsplustransforms/fluent.go`, add `sourceMap bool` initialized from `opts.CompilerOptions.SourceMap.IsTrue() || opts.CompilerOptions.InlineSourceMap.IsTrue()`.
  - Replace both existing `result.Loc = node.Loc` sites in `fluent.go` (`len(plan.Evidence) != 0` and all `lowerExtension` branches, including receiver-free static property accesses and receiver-free static calls where `op.Receiver == nil`) by setting `result.Loc = core.NewTextRange(-1, node.Loc.End())` on every replacement. Pair it with `tx.EmitContext().AssignSourceMapRange(result, node)` when a visited receiver starts at `node.Loc.Pos()` (do NOT use `EFNoLeadingComments`, so standalone comments before `box.item` and next-line comments before list commas both survive), or with `tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)` when no visited child carries `node`'s leading comments (`Derive<...>()` and receiver-free static extensions).
  - In `fluent.go`'s `len(plan.Evidence) != 0` branch, when `tx.EmitContext().Original(result) != nil` (such as a cloned local evidence identifier), wrap `result` in `tx.Factory().NewPartiallyEmittedExpression(result)` (not `NewParenthesizedExpression`) before calling `SetOriginal(result, node)`, setting `result.Loc = core.NewTextRange(-1, node.Loc.End())`, and calling `AssignCommentAndSourceMapRanges(result, node)`.
  - Assign ranges for global identifiers, global shorthand properties, and cloned local evidence aliases (including shorthand properties).
  - In `tsc/internal/transformers/tsplustransforms/evidence.go`, assign `SourceMapRange` in `wrapLazy` and clone identifiers returned from `localEvidenceName` / `tx.evidenceNames` using `AsIdentifier().Clone(f)` while keeping each clone's `onClone` original link intact (verifying unique-name consistency).
  - Verify `/* keep-derive */`, standalone comments before `box.item`, `[box.item /* keep-tail */, 0]`, `[box.item\n/* keep-next-line */\n, 0]`, `[Derive<{ a: "ok" }>()\n/* keep-next-line */\n, 0]`, `[Type.answer\n/* keep-next-line */\n, 0]`, and `[Type.make()\n/* keep-next-line */\n, 0]` survive once and `/* keep-receiver */` is not duplicated when `removeComments: false`.
  - _Depends on: 2.2. Design: Sections 3.2, 3.4, Decisions 1 and 3. Requirements: R2.1–R2.4, R6.1._

## 3. Extension callee and curried mappings

- [x] 3.1 Add fine-grained callee and inner-curried source map ranges in `tsc/internal/transformers/tsplustransforms/extensions.go`.
  - Determine `calleeLoc` in `lowerExtension` (`node.Expression().Name()`, `node.Name()`, `OperatorToken`, or `node` for indexers).
  - Add a helper to attach `calleeLoc`'s `SourceMapRange` to the actually printed callee node: `implementation.Name()` for `PropertyAccessExpression`, `ArgumentExpression` for `ElementAccessExpression`, or `implementation` itself for local accessor calls (where the inner callee wins at the shared generated column under `AddSourceMapping`).
  - Apply the helper both in `extensionCall`/`extensionCallOffset` and on the static `PropertyAccessExpression` branch (`op.Kind == tsplus.AnnotationStatic`), which bypasses `extensionCall`. For same-file static property reads (`op.Receiver == nil` with a local accessor `CallExpression`, such as `Type.answer` → `tsplus_value_1()`), wrap `implementation` in `tx.Factory().NewParenthesizedExpression(implementation)` when `tx.sourceMap` is true so `fluent.go`'s outer `Type.answer` range does not overwrite the inner `answer` range (leaving it unparenthesized when `!tx.sourceMap`).
  - In `curriedCall`, assign `calleeLoc`'s `SourceMapRange` to `invoke` (`outerCall(self)`) unconditionally before the `if owner != nil` branch so both same-file and cross-file curried calls map `invoke`. Keep the rebuilt `member.Name()` assignment inside the cross-file `if owner != nil` branch.
  - _Depends on: 2.3. Design: Section 3.3, Decision 2. Requirements: R1.1–R1.6._

## 4. Macros, `pipeable`, and `Do`/`Bind` mappings

- [x] 4.1 Add source map ranges in `fluent.go`, `macros.go`, and `pipeable_macro.go`.
  - In `tsc/internal/transformers/tsplustransforms/fluent.go`, assign `AssignCommentAndSourceMapRanges(result, node)` on the outer expression returned by `tx.generatePipeable(plan.Pipeable)` in the `plan.Pipeable != nil` branch (before `wrapLazy`).
  - In `tsc/internal/transformers/tsplustransforms/macros.go`, assign `AssignCommentAndSourceMapRanges` to `invalid`, `remove`, and outer `pipe` IIFE calls when `before == nil` (when `before != nil`, set `result.Loc = core.NewTextRange(-1, node.Loc.End())` and call `AssignSourceMapRange(result, node)`), and assign `arg`'s `SourceMapRange` to each generated stage call.
  - In `tsc/internal/transformers/tsplustransforms/pipeable_macro.go`, assign `generation.DataFirst`'s `SourceMapRange` to the inner `body` call in `generatePipeable`, `node`'s `SourceMapRange` to outer `optimizePipeableCall` IIFEs, and `stage`'s `SourceMapRange` to inner optimized stage calls in `prepareOptimizedPipeStage`.
  - _Depends on: 2.3. Design: Sections 3.2, 3.6, Decision 2. Requirements: R3.1–R3.4._

- [x] 4.2 Add source map ranges in `tsc/internal/transformers/tsplustransforms/do.go`.
  - When `tx.sourceMap` is true and `body(continuation)` returns a non-block expression directly (first `Bind`, terminal `return $(effect)`, or direct `return expr`), wrap `result` in `tx.Factory().NewParenthesizedExpression(result)` before calling `AssignCommentAndSourceMapRanges(result, node)` so the outer `Do` range does not overwrite the inner `Bind` or `effect` range. When `!tx.sourceMap`, leave `result` unparenthesized so non-source-map baselines (such as `hktTsPlusIntegration.js`) remain unchanged.
  - For a terminal `return $(effect)` step (`step.ReturnBound == true`), leave the erased `$()` call without a separate mapping so the outer `ParenthesizedExpression` maps to `Do(...)` and `effect` retains its own range.
  - Assign `step.Call`'s `SourceMapRange` to each lowered `Bind` call, `step.Statement`'s `SourceMapRange` to each emitted block continuation `ReturnStatement` (concise-arrow unwrapping drops the `ReturnStatement`, leaving `step.Call` or the original expression range), and `step.Binding`'s `SourceMapRange` to each continuation parameter when non-nil.
  - Confirm ordinary non-`Bind` statements retain their original ranges.
  - _Depends on: 3.1. Design: Section 3.5, Decision 2. Requirements: R4.1–R4.4._

## 5. Tail-recursion mappings

- [x] 5.1 Add source map ranges and preserve closing-brace location in `tsc/internal/transformers/tsplustransforms/tailrec.go`.
  - Clone `current[i]` with `current[i].AsIdentifier().Clone(f)` at each parameter reference site and assign `n`'s `SourceMapRange` (including shorthand `PropertyAssignment` nodes and values).
  - Assign `n`'s `SourceMapRange` to each tail-call replacement `Block` and `ContinueStatement`, and assign `arguments[i]`'s range to each `const next_i = argument` declaration when `i < len(arguments)`.
  - Keep `loopBody` as `f.UpdateBlock(body.AsBlock(), f.NewNodeList(rest), true)` (leaving its statement list synthesized, exempt from `newNodeListWithLoc`) so `/* keep-body */` before the original function body `{` survives, and add `tx.EmitContext().AddEmitFlags(loopBody, printer.EFNoSourceMap|printer.EFNoTokenSourceMaps)` (not `EFNoNestedSourceMaps`) so neither synthetic loop brace maps to the original function braces while comments and child statements remain intact.
  - Preserve `originalBody.Statements.Loc` on the **outer** `Block`'s `Statements` list via `newNodeListWithLoc` so `Printer.emitFunctionBody` maps the closing brace `}` to the original body's closing position.
  - _Depends on: 2.1. Design: Section 3.8, Decision 3. Requirements: R5.1–R5.3._

## 6. Verification and baselines

- [x] 6.1 Run tests, inspect `.sourcemap.txt` baseline diffs, and verify non-regression.
  - Run `go -C ./tsc test ./internal/tsplustest/...` and confirm all tests in `sourcemap_test.go` and existing `tsplus` tests pass across CommonJS and ESNext.
  - Run `go -C ./tsc test -run='TestLocal/tsplusSourceMaps' ./internal/testrunner`, run `npx hereby baseline-accept`, and inspect the generated `.sourcemap.txt` baseline diff to confirm accurate mappings and no leaked boilerplate positions.
  - Run `npx hereby test` and confirm no existing compiler or baseline tests regress.
  - Complete when all commands pass and all requirements R1–R9 are verified.
  - _Depends on: 1.2, 3.1, 4.1, 4.2, 5.1. Design: Section 6. Requirements: R7, R8, R9._
