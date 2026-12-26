# Requirements: Proper Source Map Support for tsplus

Status: Accepted as the basis for design and task planning. Implementation is not authorized.

Related documents: [Design](./design.md) and [Tasks](./tasks.md).

## Goal and scope

Extend the `tsplus` AST transformers in `tsc/internal/transformers/tsplustransforms/` so that JavaScript source maps (`sourceMap`, `inlineSourceMap`, `inlineSources`) and declaration maps (`declarationMap`) accurately map all `tsplus`-lowered constructs back to their original TypeScript source locations, without regressing comment emission, runtime behavior, or existing compiler baselines.

Out of scope:
- Single-file transpilation (`tsc/internal/transpile/tsplus.go` remains disabled when `tsPlusEnabled` is not `false`).
- Core `Printer` and `sourcemap` generator internals (`tsc/internal/printer/`, `tsc/internal/sourcemap/`).
- Runtime `__tsplusTrace` string formatting.

## Terms and users

- **Application author:** Writes TypeScript using `tsplus` extensions, macros, `Do`/`Bind`, `Derive<T>()`, `auto`, `lazy`, and `@@ tailRec`, and debugs or profiles the emitted JavaScript using source maps.
- **Library author:** Publishes `tsplus`-annotated declarations with `declarationMap: true`.
- **Compiler maintainer:** Maintains `tsplustransforms`, Go tests in `tsc/internal/tsplustest/`, and compiler baselines in `tsc/testdata/`.
- **Synthetic boilerplate:** Compiler-generated top-level `tsplus_module_*` imports, hoisted `tsplus_*` accessor functions, and constructor evidence alias functions that have no direct user-written source statement.

## R1. Runtime extension lowering (fluent, pipeable, getter, static, indexer, operator, curried)

**User Story:** As an application author, I want lowered extension calls and operators to map both the full expression and the invoked extension callee to my TypeScript source, so that stack traces and debugger stepping point to the exact extension I called.

### Acceptance criteria

1. WHEN the compiler lowers a fluent, pipeable, static, getter, indexer, or binary operator extension THEN the emitted outer expression SHALL map to the original source node's range.
2. WHEN the compiler lowers a property-access extension call (`receiver.method(...)`) or getter/static property access (`receiver.prop` or `Type.prop`) THEN the synthesized callee or member lookup that the compiler actually prints (including static property reads that bypass `extensionCall`) SHALL map to the source member name (`node.Expression().Name()` or `node.Name()`); WHEN emitting a JavaScript source map (`sourceMap` or `inlineSourceMap` is true) and a same-file static property read emits as a local accessor call (such as `Type.answer` emitting `tsplus_value_1()` with `op.Receiver == nil`) THEN the compiler SHALL wrap that accessor call in a `ParenthesizedExpression` (emitting `(tsplus_value_1())`) so the outer wrapper maps to `Type.answer` and the inner accessor call maps to `answer` without the outer range overwriting the member range; WHEN neither `sourceMap` nor `inlineSourceMap` is true THEN the compiler SHALL NOT emit those mapping-only parentheses.
3. WHEN the compiler lowers a binary operator extension (`a + b`) THEN the synthesized callee or member lookup that the compiler actually prints SHALL map to the source `OperatorToken`.
4. WHEN the compiler lowers an indexer extension (`a[i]`) THEN the synthesized callee or member lookup that the compiler actually prints SHALL map to the source element-access node.
5. WHEN the compiler lowers a curried pipeable extension (`curriedCall`) THEN the outer call SHALL map to the original source node, the inner invocation (`outerCall(self)`) SHALL map to the source callee token range for both same-file and cross-file curried calls, AND for cross-file curried calls the rebuilt printed member lookup (`member.Name()`) SHALL also map to the source callee token range.
6. WHEN the emitted outer call and its callee start at the same generated line and column (such as a local accessor call `tsplus_fn_1()(self, f)`) THEN the inner callee mapping SHALL take precedence at that column; WHEN the callee is a property or element member access (`tsplus_module_1.transform` or `tsplus_module_1["name"]`) THEN the outer call SHALL map at the namespace start and the member identifier or literal SHALL map at the member column so both positions survive without colliding.

## R2. Globals, local evidence aliases, evidence derivation, auto, and lazy thunks

**User Story:** As an application author, I want global references, local evidence aliases, `Derive<T>()` calls, `auto` arguments, and `lazy` argument thunks to map back to their source expressions, so that breakpoints and runtime errors inside derived or lazy expressions resolve to the right source location.

### Acceptance criteria

1. WHEN the compiler replaces a global identifier or shorthand property with a runtime implementation reference THEN the replacement node SHALL map to the original source identifier or shorthand property.
2. WHEN the compiler replaces a local evidence alias identifier or shorthand property THEN the replacement node SHALL map to the original source node AND multiple references to the same local alias SHALL NOT overwrite each other's source map ranges.
3. WHEN the compiler lowers an explicit `Derive<T>()` evidence call THEN the generated expression SHALL map to the original call expression; WHEN `Derive<T>()` resolves directly to a cloned local evidence identifier (such as a function parameter) THEN the compiler SHALL preserve the clone's existing original-node link and attach the `Derive` call's range and original-node link on a fresh punctuation-free `PartiallyEmittedExpression` wrapper so emit does not panic with `Original node already set.` and emits unchanged JavaScript (such as `return implicit_e_1;`) both with and without source maps.
4. WHEN the compiler wraps an expression in a lazy thunk (`() => expr`) via `wrapLazy` THEN the generated arrow function SHALL map to the original expression's range.
5. WHEN the compiler augments an existing call or `new` expression with `auto` or `trace` arguments THEN the updated call and its original argument list SHALL preserve their original source ranges.

## R3. Macros (`pipe`, `identity`, `remove`, `invalid`) and `pipeable` transforms

**User Story:** As an application author, I want `pipe(...)`, `pipeable(...)`, optimized pipeable calls `f(x)(self)`, and macro replacements to map each stage and outer expression to its source location, so that stepping through pipelines follows each stage in source order.

### Acceptance criteria

1. WHEN the compiler lowers a `remove` or `invalid` macro THEN the emitted `void 0` or error-throwing IIFE SHALL map to the original macro expression.
2. WHEN the compiler lowers a `pipe(...)` macro THEN the outer IIFE call SHALL map to the original `pipe` expression AND each generated stage call SHALL map to its corresponding source stage argument.
3. WHEN the compiler lowers a `pipeable(f)` generation call THEN the outer generated expression SHALL map to the original call AND the inner invocation of the data-first function SHALL map to `generation.DataFirst`.
4. WHEN the compiler optimizes a pipeable call `f(x)(self)` (`optimizePipeableCall`) THEN the outer IIFE call SHALL map to the original call expression AND the inner optimized stage call SHALL map to the source stage expression (`node.Expression()`).

## R4. `Do` and `Bind` lowering

**User Story:** As an application author, I want `Do` blocks and `Bind` statements to map each bound step, binding parameter, and continuation back to its original statement, so that I can set breakpoints on individual `Bind` lines and step through continuations.

### Acceptance criteria

1. WHEN the compiler lowers a `Do` expression THEN the outer lowered expression SHALL map to the original `Do` call expression; WHEN emitting a JavaScript source map (`sourceMap` or `inlineSourceMap` is true) and the `Do` expression lowers directly to a non-block expression (whether a first `Bind` call such as `Do($ => { const n = $(box(1)); return n; })`, a terminal `return $(effect)` returning `effect` directly, or a direct `return expr`) THEN the compiler SHALL wrap that expression in a `ParenthesizedExpression` for the outer `Do` range so the outer range does not overwrite the inner `Bind` or `effect` range; WHEN neither `sourceMap` nor `inlineSourceMap` is true THEN the compiler SHALL NOT emit those mapping-only parentheses so existing non-source-map JavaScript baselines (such as `hktTsPlusIntegration.js`) remain unchanged, AND SHALL omit outer `AssignCommentAndSourceMapRanges` on direct non-block `Do` results so inner effect comments are preserved without triggering the out-of-scope `Printer.emitPartiallyEmittedExpression` unwind bug on nested terminal `Do` blocks (known gap: comments attached to the outer `Do(...)` call itself and next-line comments inside an erased `$(...)` call are not preserved when source maps are off, matching pre-existing `do.go` behavior).
2. WHEN the compiler lowers a `Bind` step THEN the lowered bind call SHALL map to `step.Call`; WHEN a terminal `return $(effect)` step (`step.ReturnBound == true`) returns `effect` directly THEN the erased `$()` call SHALL NOT receive a separate mapping, the outer `ParenthesizedExpression` SHALL map to `Do(...)`, and `effect` SHALL retain its own original source map range; WHEN a continuation emits a block containing a `ReturnStatement` THEN that `ReturnStatement` SHALL map to `step.Statement`; WHEN a single `ReturnStatement` is unwrapped to a concise arrow expression body THEN the expression itself SHALL carry `step.Call` (for a `Bind` step) or its own original source range (for a final `return expr`).
3. WHEN a `Bind` step introduces a binding identifier (`step.Binding != nil`) THEN the generated continuation arrow parameter SHALL map to `step.Binding`.
4. WHEN ordinary non-`Bind` statements appear inside a `Do` block THEN those statements SHALL retain their original source map ranges in their lowered continuation blocks.

## R5. Tail-recursion lowering (`TailRecTransformer`)

**User Story:** As an application author, I want `@@ tailRec` functions to map parameter reads, tail-call `return` statements, and function body braces back to my TypeScript function, so that debugging and code coverage work inside tail-recursive loops.

### Acceptance criteria

1. WHEN `TailRecTransformer` redirects a parameter reference to `current[i]` (including shorthand property assignments) THEN each redirected reference SHALL map to its original source identifier without sharing mutable range state across references.
2. WHEN `TailRecTransformer` rewrites a tail-call `return f(a, b)` statement THEN the generated block and `continue` statement SHALL map to the original `ReturnStatement` AND each synthesized `const next_i = arg_i` declaration SHALL map to the corresponding source argument expression when present.
3. WHEN `TailRecTransformer` wraps a function body in the synthesized `while (true)` loop and outer `Block` THEN the synthetic loop block (`loopBody`) SHALL be kept as `UpdateBlock(body.AsBlock(), NewNodeList(rest), true)` so comments before the original function body `{` (such as `/* keep-body */`) survive when `removeComments` is `false`, AND `loopBody` SHALL be marked with `EFNoSourceMap | EFNoTokenSourceMaps` (not `EFNoNestedSourceMaps`) so neither synthetic loop brace maps to the original function braces while child statements inside the loop remain mapped, AND the outer `Block`'s `Statements` list SHALL preserve the original body's `Statements.Loc` so `Printer.emitFunctionBody` maps the closing brace `}` to the original body's closing position; opening-brace `{` behavior on the outer function body SHALL remain unchanged because `Printer.emitFunctionBody` is out of scope.

## R6. Comment safety, `NodeList.Loc`, and synthetic boilerplate hygiene

**User Story:** As an application author, I want source map support to avoid duplicating comments or mapping compiler-generated boilerplate to unrelated lines of my source file.

### Acceptance criteria

1. WHEN a synthesized replacement has a visited original child starting at `node.Loc.Pos()` (such as a receiver in `lowerExtension`, or `before != nil` in `pipe`) THEN `FluentTransformer` SHALL set `result.Loc = core.NewTextRange(-1, node.Loc.End())` (synthesized start, original end) and call `EmitContext.AssignSourceMapRange(result, node)` so `Printer.emitLeadingCommentsOfNode` does not advance `p.containerPos` (preserving standalone comments before the receiver without duplication) AND `result.End()` preserves both inline trailing comments (`[box.item /* keep-tail */, 0]`) and next-line comments before a list comma (`[box.item\n/* keep-next-line */\n, 0]`) when `removeComments` is `false`; WHEN no visited original child can carry `node`'s leading comments (such as `Derive<...>()`, globals, local aliases, `remove`, `invalid`, block-lowered `Do` IIFEs, source-map-wrapped direct `Do` results, `pipeable`, or static extensions with no receiver; direct non-block `Do` results when source maps are off are carved out per R4.1) THEN `FluentTransformer` SHALL use `EmitContext.AssignCommentAndSourceMapRanges` without suppressing comments so comments such as `/* keep-derive */` survive when `removeComments` is `false`, AND on every replacement for either existing `result.Loc = node.Loc` site in `fluent.go` (including all `Derive<...>()` replacements and all receiver-free static `lowerExtension` replacements where `op.Receiver == nil`) SHALL also set `result.Loc = core.NewTextRange(-1, node.Loc.End())` so the list printer (`previousSibling.End()`) preserves next-line comments before a comma (`[Derive<{ a: "ok" }>()\n/* keep-next-line */\n, 0]`, `[Type.answer\n/* keep-next-line */\n, 0]`, and `[Type.make()\n/* keep-next-line */\n, 0]`).
2. WHEN any `tsplus` transformer creates a replacement `NodeList` for `UpdateSourceFile`, `UpdateBlock`, `UpdateCallExpression`, `UpdateNewExpression`, or `UpdateNamedImports` THEN it SHALL preserve the original `NodeList.Loc`, except for the synthetic `while (true)` loop block's statement list in `TailRecTransformer`, which is intentionally left synthesized so its braces emit no source mappings.
3. WHEN `FluentTransformer` emits synthetic top-level namespace imports, reused-namespace accessor functions, local hoisted accessor functions, or constructor evidence alias functions THEN those synthetic declarations SHALL be marked with `EFNoNestedSourceMaps` so they emit no source map entries.

## R7. Declaration map compatibility

**User Story:** As a library author, I want `.d.ts.map` files generated alongside `tsplus` declaration metadata and global imports to remain valid and preserve statement list locations.

### Acceptance criteria

1. WHEN `DeclarationMetadataTransformer` prepends global imports to a declaration `SourceFile` THEN the updated `Statements` list SHALL preserve the original `Statements.Loc`.
2. WHEN `DeclarationMetadataTransformer` inlines a global type in a script `.d.ts` file THEN the synthesized `ImportTypeNode` SHALL retain its `CommentRange` and `SourceMapRange` from the original node.

## R8. Module parity and non-regression

**User Story:** As a compiler maintainer, I want source map improvements to work identically across CommonJS and ESNext without breaking existing runtime behavior or baselines.

### Acceptance criteria

1. WHEN a `tsplus` program is emitted with `sourceMap: true` under either `CommonJS` or `ESNext` THEN all requirements R1–R7 SHALL hold in both module formats.
2. WHEN existing `tsplus` and upstream compiler test suites run THEN emitted JavaScript semantics and existing passing tests SHALL NOT regress.

## R9. Test and baseline coverage

**User Story:** As a compiler maintainer, I want automated decoded source-map tests and a compiler baseline fixture so that future changes cannot silently drop `tsplus` mappings.

### Acceptance criteria

1. WHEN `go -C ./tsc test ./internal/tsplustest/...` runs THEN `tsc/internal/tsplustest/sourcemap_test.go` SHALL decode VLQ mappings and assert exact source line and column mappings for R1–R7 across CommonJS and ESNext, including standalone comments before `box.item`, inline trailing comments (`[box.item /* keep-tail */, 0]`), next-line comments before an array comma for `[box.item\n/* keep-next-line */\n, 0]`, `[Derive<{ a: "ok" }>()\n/* keep-next-line */\n, 0]`, `[Type.answer\n/* keep-next-line */\n, 0]`, and `[Type.make()\n/* keep-next-line */\n, 0]`, standalone `/* keep-body */` preservation before a `@@ tailRec` function body `{`, non-source-map emit omitting mapping-only parentheses (including local `Derive` emitting `return implicit_e_1;`), an `inlineSourceMap` + `inlineSources` output (verifying `sourcesContent` and decoded mappings), and declaration-only `.d.ts.map` assertions for both prepended global imports in a module and an inlined global type in a script.
2. WHEN `go -C ./tsc test -run='TestLocal/tsplusSourceMaps' ./internal/testrunner` runs THEN `tsc/testdata/tests/cases/compiler/tsplusSourceMaps.ts` with `@sourceMap: true` SHALL match its accepted `.sourcemap.txt` baseline.

## Requirements checklist

- [x] All user roles identified (application author, library author, compiler maintainer)
- [x] Normal, edge, and shared-node/comment cases covered
- [x] Requirements are testable and measurable (VLQ line/col assertions + baseline)
- [x] No conflicting requirements
- [x] EARS format used consistently
