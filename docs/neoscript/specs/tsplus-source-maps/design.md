# Design: Proper Source Map Support for tsplus

Status: Prepared for review. This document and [Tasks](./tasks.md) plan the accepted [Requirements](./requirements.md). They do not authorize implementation, commits, or history rewriting.

## 1. Overview and scope

The compiler's `Printer` already emits JavaScript source maps and declaration maps from `EmitContext` ranges. This change adds accurate source map ranges, preserves `NodeList.Loc` on updated lists, and suppresses source maps on synthetic boilerplate across `tsc/internal/transformers/tsplustransforms/`. It reuses `EmitContext.AssignSourceMapRange`, `EmitContext.SetSourceMapRange`, and `EmitContext.AddEmitFlags` without changing public Go interfaces, compiler options, `tsc/internal/printer/`, `tsc/internal/sourcemap/`, `tsc/internal/transpile/tsplus.go`, or `__tsplusTrace` formatting.

All implementation paths in the table below are relative to `tsc/internal/transformers/tsplustransforms/`.

| File | Responsibility | Planned change |
| --- | --- | --- |
| `fluent.go` | Main `FluentTransformer` lowering, hoisted imports, local accessors | Add `newNodeListWithLoc` and `sourceMap bool`; at both existing `result.Loc = node.Loc` sites (all `Derive` and all `lowerExtension` branches, including receiver-free statics where `op.Receiver == nil`), set `result.Loc = core.NewTextRange(-1, node.Loc.End())` for list-comma comments and use `AssignSourceMapRange` when a visited child starts at `node.Loc.Pos()` or `AssignCommentAndSourceMapRanges` otherwise; wrap cloned `Derive` results that already have `Original` set in a `PartiallyEmittedExpression`; assign outer range on `plan.Pipeable`; assign ranges for globals and cloned local aliases; mark synthetic imports and accessors with `EFNoNestedSourceMaps`; preserve `NodeList.Loc`. |
| `extensions.go` | Fluent, pipeable, getter, static, indexer, operator, and curried calls | Compute the callee source-map target; when `tx.sourceMap` is true, wrap same-file static property reads (`tsplus_value_1()`) in a `ParenthesizedExpression` so the outer range does not overwrite the member range; attach `invoke`'s range before the cross-file branch in `curriedCall` and keep rebuilt `member.Name()` in the cross-file branch. |
| `evidence.go` | `wrapLazy`, evidence aliases, derivation, constructor evidence aliases | Assign `SourceMapRange` in `wrapLazy`; clone identifiers returned from `localEvidenceName` and `tx.evidenceNames` while preserving their `onClone` original link; mark constructor alias functions with `EFNoNestedSourceMaps`; preserve `Statements.Loc`. |
| `do.go` | `Do` and `Bind` lowering | When `tx.sourceMap` is true, wrap any direct non-block result (first `Bind`, terminal `return $(effect)`, or direct `return expr`) in a `ParenthesizedExpression` so the outer `Do` range does not overwrite the inner range; assign ranges to per-step `Bind` calls, emitted continuation `ReturnStatement`s, and `step.Binding` parameters; document concise-arrow unwrapping and terminal erased `$()`. |
| `macros.go` | `invalid`, `remove`, `identity`, `pipe` macros | Assign `AssignCommentAndSourceMapRanges` (or `result.Loc = core.NewTextRange(-1, node.Loc.End())` + `AssignSourceMapRange` when `before != nil`) to `invalid`, `remove`, outer `pipe` IIFE calls, and each generated stage call. |
| `pipeable_macro.go` | `pipeable(...)` generation and `optimizePipeableCall` | Assign `SourceMapRange` to inner data-first calls and optimized stage calls (`fluent.go` assigns the outer `plan.Pipeable` range). |
| `macro_imports.go` | Cleanup of erased macro imports | Preserve `NodeList.Loc` on updated named-import lists and source-file statement lists. |
| `tailrec.go` | `TailRecTransformer` | Clone `current[i]` before assigning per-reference ranges; assign ranges to tail-call blocks, argument capture declarations, and `continue` statements; keep `loopBody` as `f.UpdateBlock(body.AsBlock(), f.NewNodeList(rest), true)` (preserving `/* keep-body */` before `{`) and add `EFNoSourceMap | EFNoTokenSourceMaps` (keeping comments and child statements intact); preserve `originalBody.Statements.Loc` on the outer `Block`'s `Statements` list for closing-brace `}` mapping. |
| `declaration_imports.go` | Declaration global import prepending and script inlining | Preserve `Statements.Loc` when prepending global imports in `TransformSourceFile`. |

## 2. Architecture and printer mechanics

`lowerTsPlus` ([tsc/internal/compiler/tsplus_emit.go](../../../../tsc/internal/compiler/tsplus_emit.go)) runs `NewFluentTransformer` and then `NewTailRecTransformer` before `runScriptTransformers` and `Printer` ([tsc/internal/compiler/emitter.go](../../../../tsc/internal/compiler/emitter.go)). For declarations, `DeclarationMetadataTransformer` runs after `runDeclarationTransformers` and before `Printer` with `SpanMap` composition for `declarationMap`.

`Printer` resolves source map positions through three rules:

1. Before and after emitting a node, `emitSourceMapsBeforeNode` and `emitSourceMapsAfterNode` ([tsc/internal/printer/printer.go](../../../../tsc/internal/printer/printer.go)) read `EmitContext.SourceMapRange(node)` ([tsc/internal/printer/emitcontext.go](../../../../tsc/internal/printer/emitcontext.go)). That method returns the explicit `emitNode.sourceMapRange` if set, or falls back to `node.Loc`.
2. Nodes created with `Factory.New*` start with `Loc = (-1, -1)` (synthesized) and emit no mappings. `EmitContext.SetOriginal` does not copy `Loc`. Only `Factory.Update*` copies `original.Loc` via `updateNode` ([tsc/internal/ast/ast.go](../../../../tsc/internal/ast/ast.go)).
3. Setting `EFNoNestedSourceMaps` on a node disables source map emission for that node and its entire subtree (`p.sourceMapsDisabled = true` while emitting the node).

Currently, `tsplustransforms` sets source map locations at only three sites: `fluent.go:180` (`result.Loc = node.Loc` for derivation), `fluent.go:193` (`result.Loc = node.Loc` for `lowerExtension`), and `declaration_imports.go:47` (`AssignCommentAndSourceMapRanges(result, node)` for `inlineGlobalType`).

## 3. Component specifications

### 3.1 `newNodeListWithLoc` helper

Requirements: R2.5, R5.3, R6.2, R7.1.

Add one package-private helper in `fluent.go`:

```go
func newNodeListWithLoc(f *printer.NodeFactory, nodes []*ast.Node, original *ast.NodeList) *ast.NodeList {
	list := f.NewNodeList(nodes)
	if original != nil {
		list.Loc = original.Loc
	}
	return list
}
```

Use it wherever a transformer builds a replacement `NodeList` for `UpdateSourceFile`, `UpdateBlock`, `UpdateCallExpression`, `UpdateNewExpression`, or `UpdateNamedImports` in `fluent.go`, `evidence.go`, `macro_imports.go`, `tailrec.go`, and `declaration_imports.go`.

### 3.2 `fluent.go`

Requirements: R2.1, R2.2, R2.3, R2.5, R3.3, R6.1, R6.2, R6.3.

- Add a `sourceMap bool` field on `FluentTransformer`, initialized from `opts.CompilerOptions.SourceMap.IsTrue() || opts.CompilerOptions.InlineSourceMap.IsTrue()`. Use it to gate mapping-only `ParenthesizedExpression` wrappers so non-source-map JavaScript output remains unchanged.
- Replace both existing `result.Loc = node.Loc` sites (`len(plan.Evidence) != 0` and `lowerExtension`) by setting `result.Loc = core.NewTextRange(-1, node.Loc.End())` on every replacement (including receiver-free static property accesses and receiver-free static calls where `op.Receiver == nil`), and pick the side-table range helper by comment ownership:
  - For evidence derivation (`len(plan.Evidence) != 0`), set `result.Loc = core.NewTextRange(-1, node.Loc.End())` AND call `tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)` (because no visited original child carries `node`'s leading comments such as `/* keep-derive */`, and the array/list printer in `tsc/internal/printer/printer.go:4956-4959` reads `previousSibling.End()`, not `CommentRange`, to emit comments on the next line before a comma such as `[Derive<{ a: "ok" }>()\n/* keep-next-line */\n, 0]`).
  - For `lowerExtension`, always set `result.Loc = core.NewTextRange(-1, node.Loc.End())` so `previousSibling.End()` preserves inline trailing comments (`[box.item /* keep-tail */, 0]`) and next-line comments before a list comma (`[box.item\n/* keep-next-line */\n, 0]`, `[Type.answer\n/* keep-next-line */\n, 0]`, and `[Type.make()\n/* keep-next-line */\n, 0]`). When a visited receiver starts at `node.Loc.Pos()`, call `tx.EmitContext().AssignSourceMapRange(result, node)`. Do NOT use `EFNoLeadingComments`: in `Printer.emitLeadingCommentsOfNode` (`tsc/internal/printer/printer.go:5433-5458`), `EFNoLeadingComments` with `pos >= 0` advances `p.containerPos`, causing the receiver to skip standalone comments before `box.item`. Leaving `Pos()` synthesized (`-1`) leaves `p.containerPos` untouched so the receiver emits its leading comments once. When `lowerExtension` handles a receiver-free static call or static property access (`op.Receiver == nil`), call `tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)` without suppressing comments because no visited child carries `node`'s leading comments (and keeping `result.Loc = core.NewTextRange(-1, node.Loc.End())` preserves list-comma comments with or without source maps).
- For `len(plan.Evidence) != 0`: when `tx.EmitContext().Original(result) != nil` (for example, `DerivationLocal` or `DerivationReference` returning a cloned identifier whose `Original` was set by `EmitContext.onClone`), wrap `result` in `tx.Factory().NewPartiallyEmittedExpression(result)` (not `NewParenthesizedExpression`) before calling `tx.EmitContext().SetOriginal(result, node)`, setting `result.Loc = core.NewTextRange(-1, node.Loc.End())`, and calling `tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)`. This matches `tsc/internal/transformers/tstransforms/typeeraser.go:275-278`: it preserves the clone's original link, avoids `SetOriginalEx` panicking with `Original node already set.`, preserves list-comma comments via `result.End()`, and emits zero punctuation so local `Derive` output stays unchanged (`return implicit_e_1;`) both with and without source maps.
- For `plan.Pipeable != nil`: assign `tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)` on the outer expression returned by `tx.generatePipeable(plan.Pipeable)` before passing it to `tx.wrapLazy(node, result)`.
- For global identifiers (`len(plan.Globals) != 0`), call `tx.EmitContext().AssignCommentAndSourceMapRanges(replacement, node)` before passing to `wrapLazy`.
- For global shorthand property assignments, call `tx.EmitContext().AssignCommentAndSourceMapRanges(propAssignment, node)` and assign `node.Name()`'s `SourceMapRange` to the replacement value.
- For local evidence aliases (`len(plan.LocalAliases) != 0`), clone the identifier returned by `localEvidenceName` before calling `AssignCommentAndSourceMapRanges` so multiple references do not overwrite the same `EmitContext` entry. Apply the same range assignment for shorthand property assignments.
- Mark synthetic top-level nodes added in `visitSourceFile` with `tx.EmitContext().AddEmitFlags(stmt, printer.EFNoNestedSourceMaps)`:
  - generated namespace `ImportDeclaration` statements,
  - reused-namespace accessor `FunctionDeclaration` statements,
  - local hoisted accessor `FunctionDeclaration` statements.
  This prevents `SetOriginal(reference, root)` in `localImplementation` from leaking source map ranges from `root` into hoisted accessors.
- Preserve `NodeList.Loc` in `visit` (updated `CallExpression`/`NewExpression` argument lists) and `visitSourceFile` (updated `SourceFile.Statements`).

### 3.3 `extensions.go`

Requirements: R1.1, R1.2, R1.3, R1.4, R1.5, R1.6.

Compute a `calleeLoc *ast.Node` target in `lowerExtension`:

| Extension form | `calleeLoc` target |
| --- | --- |
| Property-access call (`receiver.method(...)`) | `node.Expression().Name()` |
| Other call (`static` or identifier-based call) | `node.Expression()` |
| Getter or static `PropertyAccessExpression` | `node.Name()` |
| `BinaryExpression` operator | `node.AsBinaryExpression().OperatorToken` |
| `ElementAccessExpression` indexer | `node` |

Attach `calleeLoc` to the actual node that `Printer` prints rather than a discarded intermediate node:

- Define a small helper (for example `markCalleeSourceMap(implementation, calleeLoc *ast.Node)`) and call it both in `extensionCall`/`extensionCallOffset` and on the static `PropertyAccessExpression` branch (`ast.KindPropertyAccessExpression` with `op.Kind == tsplus.AnnotationStatic`), which bypasses `extensionCall`.
- For a same-file static `PropertyAccessExpression` (`op.Kind == tsplus.AnnotationStatic` with `op.Receiver == nil`) where `implementation` is a local accessor `CallExpression` (such as `Type.answer` emitting `tsplus_value_1()`), call `markCalleeSourceMap(implementation, calleeLoc)` with `node.Name()` (`answer`). When `tx.sourceMap` is true, wrap `implementation` in `tx.Factory().NewParenthesizedExpression(implementation)` (emitting `(tsplus_value_1())`) so `fluent.go` assigns the full expression range (`Type.answer`) to the outer `ParenthesizedExpression` without overwriting `implementation`'s `answer` range. When `!tx.sourceMap`, return `implementation` unparenthesized so non-source-map JavaScript output is unchanged.
- Placement rules by printed shape:
  - If `implementation` is a `PropertyAccessExpression` (`tsplus_module_1.transform`), assign `calleeLoc`'s `SourceMapRange` to `implementation.Name()` (`transform`). The outer call maps at `tsplus_module_1` and the member identifier maps at `transform`, so both positions survive without colliding.
  - If `implementation` is an `ElementAccessExpression` (`tsplus_module_1["name"]`), assign `calleeLoc`'s `SourceMapRange` to `implementation.AsElementAccessExpression().ArgumentExpression`.
  - If `implementation` is a local accessor `CallExpression` (`tsplus_transform_1()`), both the outer call and the callee start at the same generated line and column. Assign `calleeLoc`'s `SourceMapRange` to `implementation`. Because `sourcemap.Generator.AddSourceMapping` keeps the later source mapping when generated line and column match, the inner callee position wins at that column.
- In `curriedCall`, assign `calleeLoc`'s `SourceMapRange` to `invoke` (`tx.call(outerCall, []*ast.Node{self})`) unconditionally when `invoke` is created (before the `if owner != nil` branch), so both same-file and cross-file curried calls map `invoke` to the source callee token range. In the cross-file `if owner != nil` branch, which rebuilds `member := tx.Factory().NewPropertyAccessExpression(owner, nil, tx.Factory().NewIdentifier(implementation.Name().Text()), ast.NodeFlagsNone)` and discards `implementation`, also assign `calleeLoc`'s `SourceMapRange` to `member.Name()` (the actually printed member lookup).
- Note that `fluent.go` assigns `node`'s range to the outer lowered result returned by `lowerExtension`.

### 3.4 `evidence.go`

Requirements: R2.2, R2.3, R2.4, R6.2, R6.3.

- In `wrapLazy(original, expression)`, when `tx.lazy[original]` is true, call `tx.EmitContext().AssignSourceMapRange(wrapped, original)` on the generated arrow function.
- Clone identifiers returned from `localEvidenceName` (and stored in `tx.evidenceNames`) at each reference site so each emitted use can carry its own `SourceMapRange` without mutating the shared pointer stored in `tx.aliases` or `tx.evidenceNames`. Because `Identifier.Clone(f)` calls `EmitContext.onClone`, both `autoGenerate` metadata and the existing `Original` link are copied to the clone. Callers that need a different `Original` (such as `fluent.go`'s `len(plan.Evidence) != 0` branch) MUST wrap the clone in a fresh `PartiallyEmittedExpression` rather than calling `SetOriginal` on the clone itself. (If `onClone` does not share the resolved unique name between clones in tests, fall back to assigning ranges only on wrapper nodes that are unique per reference.)
- In `evidenceConstructor`, mark each synthesized alias `FunctionDeclaration` with `printer.EFNoNestedSourceMaps` and preserve `body.Statements.Loc` via `newNodeListWithLoc`.

### 3.5 `do.go`

Requirements: R4.1, R4.2, R4.3, R4.4.

- When `tx.sourceMap` is true and `body(continuation)` returns a non-block expression directly — whether a first `Bind` call (such as `Do($ => { const n = $(box(1)); return n; })`), a terminal `return $(effect)` (`step.ReturnBound == true`) returning `effect` directly, or a direct `return expr` — wrap `result` in `tx.Factory().NewParenthesizedExpression(result)` before calling `tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)`. Without this wrapper, assigning `node`'s range to `result` overwrites the first `Bind` call's `step.Call` range or the inner `effect`/expression's original source range. When `!tx.sourceMap`, return `result` unparenthesized and without calling `AssignCommentAndSourceMapRanges(result, node)` so existing non-source-map JavaScript baselines (such as `tsc/testdata/baselines/reference/compiler/hktTsPlusIntegration.js`) remain unchanged and inner effect comments are preserved. Using `NewPartiallyEmittedExpression` to attach outer `Do` comments without parentheses avoids losing those comments on a single direct `Do`, but nested terminal `Do` blocks trigger an unwind bug in `Printer.emitPartiallyEmittedExpression` (`tsc/internal/printer/printer.go:L3044-3053`), where `node`'s emit flags and ranges are read before `node = entry.node`, causing inner trailing comments to be emitted twice; because `tsc/internal/printer/` is out of scope, `do.go` leaves `!tx.sourceMap` direct results unwrapped and unannotated. When `result` is already an outer IIFE call wrapping a block, assign `AssignCommentAndSourceMapRanges(result, node)` directly to that IIFE call.
- For a terminal `return $(effect)` step (`step.ReturnBound == true`), the erased `$()` call does not receive a separate mapping: the outer `ParenthesizedExpression` maps to `Do(...)` and the inner `effect` (such as `box(1)`) keeps its own original source map range.
- For each `Bind` step (`step, ok := byStatement[statement]`):
  - When `!step.ReturnBound`, assign `tx.EmitContext().AssignSourceMapRange(expression, step.Call)` on the lowered bind call.
  - When `step.Binding != nil`, assign `tx.EmitContext().AssignSourceMapRange(parameter, step.Binding)` on the generated continuation arrow parameter (and preserve `step.Binding`'s range on the visited binding node).
  - Assign `tx.EmitContext().AssignSourceMapRange(ret, step.Statement)` on the synthesized continuation `ReturnStatement`.
- Concise-arrow unwrapping: `body(continuation)` unwraps a single `ReturnStatement` into its bare expression, discarding the `ReturnStatement` node. Therefore, `step.Statement` appears in the source map only when the continuation emits a block containing that `ReturnStatement`. For a single-statement concise arrow body, the expression itself carries `step.Call` (for a `Bind` step) or its own original source range (for a final `return expr`).
- Ordinary non-`Bind` statements are visited through `tx.Visitor().VisitNode(statement)` and retain their original ranges.

### 3.6 `macros.go` and `pipeable_macro.go`

Requirements: R3.1, R3.2, R3.3, R3.4.

- In `macros.go`:
  - `invalid`: assign `AssignCommentAndSourceMapRanges(result, node)` to the returned error-throwing IIFE.
  - `remove`: assign `AssignCommentAndSourceMapRanges(result, node)` to the returned `void 0` expression.
  - `pipe`: assign `arg`'s `SourceMapRange` to each generated stage call inside the `stages` closure. Assign `AssignCommentAndSourceMapRanges(result, node)` to the outer IIFE call when `before == nil`. When `before != nil`, set `result.Loc = core.NewTextRange(-1, node.Loc.End())` and call `tx.EmitContext().AssignSourceMapRange(result, node)` on the outer `sequence` expression so trailing and list comments survive while the visited `before` expression keeps standalone and inline leading comments without duplication.
- In `pipeable_macro.go`:
  - `generatePipeable`: assign `generation.DataFirst`'s `SourceMapRange` to the inner `body` call. `fluent.go` sets the outer `AssignCommentAndSourceMapRanges(result, node)` on the `plan.Pipeable` branch.
  - `prepareOptimizedPipeStage`: pass the original `stage` node so the apply closure assigns `stage`'s `SourceMapRange` to the generated `tx.call(captured[1], ...)`.
  - `optimizePipeableCall`: assign `AssignSourceMapRange(result, node)` to the outer IIFE call (a leading visited callee carries any leading comments); the inner stage call receives `node.Expression()`'s range from `prepareOptimizedPipeStage`.

### 3.7 `macro_imports.go`

Requirements: R6.2.

- Use `newNodeListWithLoc` when calling `UpdateNamedImports` (preserving `bindings.AsNamedImports().Elements`) and when calling `UpdateSourceFile` (preserving `file.Statements`).

### 3.8 `tailrec.go`

Requirements: R5.1, R5.2, R5.3.

- Parameter reference rewrites (`isReference`): clone `current[i]` with `current[i].AsIdentifier().Clone(f)` (and assign `n`'s `SourceMapRange` to the clone). For shorthand property assignments, assign `n`'s `SourceMapRange` to the generated `PropertyAssignment` and to the cloned value identifier.
- Tail-call `return` rewrites (`calls[tx.EmitContext().MostOriginal(n.Expression())]`):
  - For each synthesized `const next_i = argument` variable statement, when `i < len(arguments)`, assign `arguments[i]`'s `SourceMapRange` to the declaration and statement.
  - Assign `n`'s `SourceMapRange` to the generated `ContinueStatement` and the replacement `Block`.
- Synthesized outer body and loop:
  - In `Printer.emitFunctionBody` (`tsc/internal/printer/printer.go:1591-1628`), the printer adds `EFNoSourceMap` to `body`, writes `{` with `p.writePunctuation("{")` (no source mapping), and writes `}` with `p.emitTokenEx(ast.KindCloseBraceToken, body.Statements.End(), ...)` using the **outer** `Block`'s `Statements` list.
  - Therefore, preserve `originalBody.Statements.Loc` on the **outer** `Block`'s `Statements` list via `newNodeListWithLoc(f, statements, originalBody.AsBlock().Statements)` so the closing brace `}` maps to the original body's closing position.
  - In `tailrec.go`, `loopBody` is created with `f.UpdateBlock(body.AsBlock(), f.NewNodeList(rest), true)`. Keep `UpdateBlock` (do NOT replace it with `f.NewBlock`) so `loopBody` retains `originalBody.Loc`, which the printer needs to preserve standalone comments before the original function body `{` (such as `/* keep-body */`) when `removeComments` is `false`. To stop `Printer.emitBlock` (`tsc/internal/printer/printer.go:3382-3394`) from mapping the synthetic `while (true)` braces to the original function braces, call `tx.EmitContext().AddEmitFlags(loopBody, printer.EFNoSourceMap|printer.EFNoTokenSourceMaps)`. Do NOT use `EFNoNestedSourceMaps` so child statements inside the loop remain mapped.
  - Because `loopBody`'s statement list is synthetic, it is explicitly exempt from `newNodeListWithLoc` (R6.2).
  - Opening-brace `{` mapping on the outer function body remains unchanged because `Printer.emitFunctionBody` is out of scope.

### 3.9 `declaration_imports.go`

Requirements: R7.1, R7.2.

- Use `newNodeListWithLoc` when calling `UpdateSourceFile` in `TransformSourceFile` to preserve `output.Statements.Loc`.
- Keep `inlineGlobalType`'s existing `SetOriginal(result, node)` and `AssignCommentAndSourceMapRanges(result, node)` unchanged.

## 4. Design decisions

### Decision 1: Preserve `result.Loc.End()` with synthesized `Pos()` instead of `EFNoLeadingComments` or mutating `result.Loc`
**Context:** `fluent.go` currently mutates `result.Loc = node.Loc` for extensions and derivations. Dropping `CommentRange` unconditionally loses comments where no visited original child starts at `node.Loc.Pos()` (such as `/* keep-derive */ Derive<{a: "ok"}>()`) AND loses trailing comments on lowered extensions (such as `[box.item /* keep-tail */, 0]`, because the receiver `box` ends before `item`). Using `EFNoLeadingComments` with `pos >= 0` advances `p.containerPos` in `Printer.emitLeadingCommentsOfNode` (`tsc/internal/printer/printer.go:5433-5458`), causing the receiver to skip standalone comments before `box.item`. In addition, the list printer reads `node.End()`, not `CommentRange`, to find comments on the next line before a list comma (`[box.item\n/* keep-next-line */\n, 0]`).
**Options Considered:**
1. Continue mutating `result.Loc = node.Loc` - Pros: fewer lines / Cons: duplicates leading comments when a visited receiver starts at `node.Loc.Pos()`.
2. Always use `AssignSourceMapRange` - Pros: never duplicates comments / Cons: silently loses `/* keep-derive */`, `[box.item /* keep-tail */, 0]`, and next-line comments before a comma.
3. Use `AssignCommentAndSourceMapRanges` with `EFNoLeadingComments` - Pros: avoids duplicate inline leading comments / Cons: advances `p.containerPos`, dropping standalone comments before `box.item`, and does not supply `node.End()` for next-line list comments.
4. For every replacement at both existing `result.Loc = node.Loc` sites (`Derive<...>()`, all `lowerExtension` branches including receiver-free statics where `op.Receiver == nil`) and for `pipe` with `before != nil`, set `result.Loc = core.NewTextRange(-1, node.Loc.End())`; then call `AssignSourceMapRange(result, node)` when a visited child starts at `node.Loc.Pos()`, or `AssignCommentAndSourceMapRanges(result, node)` when no visited child carries `node`'s leading comments (such as `Derive<...>()` and receiver-free static extensions) - Pros: preserves standalone leading comments on the receiver (no `p.containerPos` advance), inline trailing comments, next-line list comments via `result.End()` for `box.item`, `Derive`, and receiver-free static properties/calls (with or without source maps), and `/* keep-derive */` / Cons: callers must pick the right side-table range helper based on whether a visited child starts at `node.Loc.Pos()`.
**Decision:** Option 4.
**Rationale:** Matches printer mechanics without dropping or duplicating standalone leading, inline trailing, or next-line list comments when `removeComments` is `false`.

### Decision 2: Fine-grained callee, operator, and step mappings with explicit same-column rules
**Context:** Lowered `tsplus` constructs often wrap user code in IIFEs, curried arrows, or multi-statement loop blocks. In `sourcemap.Generator.AddSourceMapping` (`tsc/internal/sourcemap/generator.go:275-296`), when two mappings share the same generated line and column, the later mapping wins.
**Options Considered:**
1. Outer-node-only ranges - Pros: minimal helper changes / Cons: stack frames and breakpoints land on the start of a receiver or wrapper expression rather than the invoked extension, operator, `pipe` stage, `Bind` line, or `continue`.
2. Fine-grained outer + inner ranges placed on the actually printed member lookup (`Name()` / `ArgumentExpression`) and inner `invoke` nodes (including rebuilt cross-file `member.Name()` and static property reads), plus a `ParenthesizedExpression` wrapper when `Do` lowers directly to its first `Bind` call - Pros: accurate stack traces, stepping, and coverage positions without colliding at the same generated column / Cons: requires passing `calleeLoc` in `extensions.go` and attaching per-step ranges in `do.go`, `macros.go`, `pipeable_macro.go`, and `tailrec.go`.
**Decision:** Option 2.
**Rationale:** Matches user-approved scope and ensures callee and first-`Bind` positions actually survive in the emitted VLQ map.

### Decision 3: Cloning shared generated identifiers with a wrapper when `Original` must change
**Context:** `current[i]` in `tailrec.go`, cached names from `localEvidenceName`, and entries in `tx.evidenceNames` are reused across multiple reference sites. `Identifier.Clone(f)` calls `EmitContext.onClone`, which sets the clone's `Original` pointer to the source identifier. Calling `SetOriginal(clone, deriveCall)` on that clone panics with `Original node already set.`.
**Options Considered:**
1. Assign `SourceMapRange` directly on the shared `*ast.Node` - Pros: no clone / Cons: each reference overwrites the previous reference's range in `EmitContext`.
2. Clone the identifier at each reference site and overwrite `Original` - Pros: avoids shared range / Cons: panics with `Original node already set.` during emit.
3. Clone the identifier at each reference site, keep the clone's `onClone` original link intact, and wrap the clone in a fresh punctuation-free `PartiallyEmittedExpression` when a caller (such as `Derive<...>()`) needs to attach a different `Original` and range - Pros: distinct per-reference ranges, no panic, and unchanged emitted JavaScript (`return implicit_e_1;`) both with and without source maps / Cons: one extra synthesized AST node when `Derive` resolves directly to a local identifier.
**Decision:** Option 3.
**Rationale:** Required for R2.2, R2.3, and R5.1 without crashing valid programs.

### Decision 4: `EFNoNestedSourceMaps` on synthetic hoisted boilerplate
**Context:** Generated top-level namespace imports, reused-namespace accessors, local hoisted accessors, and constructor alias functions have no user source line. `localImplementation` calls `SetOriginal(reference, root)`, which copies `emitNode` data if present.
**Options Considered:**
1. Leave boilerplate unflagged - Pros: relies on `Loc = (-1, -1)` / Cons: fragile if `root` carries an explicit `SourceMapRange`.
2. Mark synthetic declarations with `printer.EFNoNestedSourceMaps` - Pros: guarantees no source map entries anywhere inside the subtree / Cons: one flag call per synthetic declaration.
**Decision:** Option 2.
**Rationale:** Explicitly protects against leaked mappings on synthetic code (R6.3).

### Decision 5: `newNodeListWithLoc` helper for `NodeList.Loc`
**Context:** Five files build replacement `NodeList` values for `Update*` calls, dropping `original.Loc`.
**Options Considered:**
1. Inline `list := f.NewNodeList(...); list.Loc = orig.Loc` at each call site - Pros: no helper / Cons: repetitive nil checks.
2. Add one 7-line `newNodeListWithLoc` helper in `tsplustransforms` - Pros: concise and uniform / Cons: one package-private function.
**Decision:** Option 2.
**Rationale:** Smallest clean reuse inside the existing package.

## 5. Error handling and edge cases

- **Synthesized or missing source positions:** `EmitContext.AssignSourceMapRange` safely copies `(-1, -1)` when `from` has no real position, and `Printer.emitSourceMapsBeforeNode` skips synthesized positions (`ast.PositionIsSynthesized`).
- **Comments when `removeComments` is `false`:** Replacing `result.Loc = node.Loc` with `AssignSourceMapRange` avoids duplicating leading comments attached to receivers that start at `node.Loc.Pos()`.
- **Nested rewrites (`Do` inside `Do`, `tailRec` inside `tailRec`, curried calls in `pipe`):** Each pass assigns ranges to its own synthesized nodes before or around recursive `VisitNode` calls without mutating original parsed AST nodes.
- **Repeated emit:** `AssignSourceMapRange` writes to `EmitContext` (per-emit), never to parsed AST nodes, so repeated emits remain deterministic.
- **CommonJS vs ESNext:** `lowerTsPlus` runs before module transforms. Downstream module transforms preserve `SourceMapRange` on nodes produced by `tsplustransforms`, and tests assert parity in both module formats.
- **Known gap: non-source-map direct `Do` comments:** When both `sourceMap` and `inlineSourceMap` are false and a `Do` expression lowers directly to a non-block expression, `do.go` omits both the mapping-only `ParenthesizedExpression` and outer `AssignCommentAndSourceMapRanges(result, node)`. Leading and inline comments on the inner effect are preserved without duplication in nested terminal `Do` blocks, matching pre-existing `do.go` behavior, but comments attached to the outer `Do(...)` call itself and next-line comments inside an erased `$(...)` call (such as `$(doBox(1)\n/* inner-tail */\n)`) are not preserved. Closing this gap requires wrapping with `NewPartiallyEmittedExpression` and fixing the unwind loop in `Printer.emitPartiallyEmittedExpression` (`tsc/internal/printer/printer.go:L3044-3053`) to assign `node = entry.node` before reading `node`'s flags and ranges (out of scope here).
- **No `NodeFactory.CloneNode`:** The repository exposes `node.AsIdentifier().Clone(f)` (and `f.DeepCloneNode(node)`), not `f.CloneNode`.

## 6. Testing strategy

1. **Decoded VLQ Go tests (`tsc/internal/tsplustest/sourcemap_test.go`, new):** Decode `.js.map` files with `sourcemap.DecodeMappings` across both `ModuleKindCommonJS` and `ModuleKindESNext`. Assert expected source line and column mappings (and absence of mappings on synthetic boilerplate) for:
   - Fluent, getter, static (including cross-file static property reads AND same-file static companion reads such as `Type.answer` emitting `(tsplus_value_1())`, asserting both generated columns: `(` maps to `Type.answer` and `tsplus_value_1()` maps to `answer`), indexer, binary operator, and curried pipeable calls (both same-file `b.plus(2)` asserting inner `invoke` maps to `plus`, and cross-file rebuilt `member.Name()` + inner `invoke`), asserting exact generated columns on the printed member lookups rather than only checking that a source column appears anywhere in the map.
   - Same-column precedence on local extension calls (`tsplus_fn_1()(self, f)`).
   - Globals, local evidence aliases (multiple references do not overwrite each other), `Derive<...>()`, two `Derive<T>()` calls resolving to the same function parameter (verifying no `Original node already set.` panic and distinct mappings), `auto`, and `wrapLazy`.
   - `pipe`, `remove`, `invalid`, `pipeable(...)` (independent outer `pipeable(f)` and inner `dataFirst` call assertions), and optimized `f(x)(self)`.
   - Multiline `Do` starting with a `Bind` (verifying distinct outer `Do` vs first `Bind` mappings), direct terminal `Do($ => { return $(box(1)); })` (verifying outer `(` maps to `Do(...)`, `box(1)` keeps its own mapping, and erased `$()` has no separate mapping), subsequent `Bind` steps, block continuation `ReturnStatement` vs concise-arrow unwrapping, `step.Binding` parameters, and ordinary statements.
   - `@@ tailRec` (multiple parameter references, shorthand property, tail-call capture/`continue`, synthetic `while` loop braces emitting no source mappings while child statements remain mapped, and outer closing brace `}` mapping via outer `Statements.Loc`).
   - Synthetic `tsplus_module_*` imports, hoisted `tsplus_*` accessors, and constructor alias functions emit no source mappings.
   - Comment preservation on `/* keep-derive */ Derive<{a: "ok"}>()`, standalone leading comment on the line before `box.item` (appears once), inline trailing comment on `[box.item /* keep-tail */, 0]`, next-line comment before an array comma for `[box.item\n/* keep-next-line */\n, 0]`, `[Derive<{ a: "ok" }>()\n/* keep-next-line */\n, 0]`, `[Type.answer\n/* keep-next-line */\n, 0]`, and `[Type.make()\n/* keep-next-line */\n, 0]`, standalone `/* keep-body */` preservation (appears exactly once) between a `@@ tailRec` function's signature and `{`, AND single-emission (non-duplication) on `/* keep-receiver */ box.map(...)` when `removeComments: false`.
   - Non-source-map emit (`SourceMap: core.TSFalse`, `InlineSourceMap: core.TSFalse`) omits mapping-only parentheses on direct `Do` results, same-file static property reads, and local `Derive` (asserting `function f(e: {n: number}) { return Derive<{n: number}>(); }` emits `return implicit_e_1;`), preserving `hktTsPlusIntegration.js`.
   - Unique-name hygiene holds when cloned identifiers are used for `localEvidenceName` and `current[i]`.
   - Inline source map + `inlineSources` decoding (`//# sourceMappingURL=data:application/json;base64,...`, verifying both `sourcesContent` and decoded mappings).
   - Declaration-only `.d.ts.map` assertions for both prepended global imports in a module and an inlined global type in a script.
2. **Compiler baseline fixture (`tsc/testdata/tests/cases/compiler/tsplusSourceMaps.ts`, new):** Enable `@sourceMap: true`, `@tsPlusEnabled: true`, and `@module: commonjs, esnext` covering representative constructs, and accept the generated `.sourcemap.txt` baselines via `npx hereby baseline-accept`.
3. **Regression checks:** Run `go -C ./tsc test ./internal/tsplustest/...`, `go -C ./tsc test -run='TestLocal/tsplusSourceMaps' ./internal/testrunner`, and `npx hereby test`.
