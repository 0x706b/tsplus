# Spec: Fix `@@ macro identity` and `@@ macro remove` Edge Cases

**Status:** Specification for fixing three bugs in `@@ macro identity` and `@@ macro remove` dispatch, lowering, and emit-reference collection, along with targeted regression tests.

## 1. Goal and Acceptance Criteria

This change fixes three bugs in how the compiler selects, prepares, and rewrites calls tagged with `@@ macro identity` or `@@ macro remove`, and adds tests that fail if any of the three bugs returns.

Acceptance criteria:

1. A fluent or pipeable extension function (including `__call`) tagged with `@@ macro identity` and called with zero explicit arguments (for example `box().id()` or `b()`) rewrites to the receiver expression (`box()` or `b`), and keeps receiver imports alive when the receiver references an imported binding.
2. A fluent or pipeable extension function (including `__call`) tagged with `@@ macro identity` and called with one or more explicit arguments (for example `box().tag("x")` or `b(3)`) does not rewrite as an identity macro, leaves `plan.Macro` unset, retains its import dependency (including cross-file `importMap` resolution without `@@ location`), and lowers as a normal extension call.
3. A static extension function (named static or static `__call`) tagged with `@@ macro identity` and called on a runtime receiver (for example `getBox().id(value)` or `getBox()(value)`) emits `(getBox(), value)` so the receiver still runs, and keeps receiver imports alive when `getBox` is imported. When called on a synthetic companion (for example `Box.id(value)` where `op.Receiver == nil`), the call emits only `value`.
4. An overloaded function—whether an ordinary function or a fluent/pipeable/`__call` extension—where only the first overload carries `@@ macro identity` or `@@ macro remove` does not apply that macro when a call resolves to a different overload.
5. A call or getter rewritten by `@@ macro identity` or `@@ macro remove` does not fail emit with import-location errors or script-module errors for unused `@@ auto` parameters.
6. All new and existing tests in `tsc/internal/tsplustest` pass, and formatting and lint checks pass.

## 2. Agreed Scope and Explicit Exclusions

In scope:

- Extension receiver handling (named fluent/pipeable, named static, and `__call`) for `@@ macro identity` in [tsplus_macros.go](../../../tsc/internal/checker/tsplus_macros.go) and [macros.go](../../../tsc/internal/transformers/tsplustransforms/macros.go).
- Overload isolation in `tsPlusCallMacro` ([tsplus_macros.go](../../../tsc/internal/checker/tsplus_macros.go)) and `tsPlusMacro` ([tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go)).
- Skipping `p.Auto` in `NodePlan.ReferencedOperations` when `p.Macro != ""` in [plans.go](../../../tsc/internal/tsplus/plans.go).
- Targeted regression tests in [macros_trace_test.go](../../../tsc/internal/tsplustest/macros_trace_test.go).

Explicitly excluded:

- Matching extra trailing text after `@@ macro identity` or `@@ macro remove` (for example `/** @@ macro identity extra */`). Exact payload matching remains unchanged.
- Optimizing the three-pass macro lookup loop in `selectTsPlusMacro`.

## 3. Requirements

### R1. Extension Receiver Handling for `@@ macro identity`

**User story:** As a library author using `@@ fluent`, `@@ pipeable`, or `@@ static` (including `__call`) with `@@ macro identity`, I want extension calls to account for their receiver consistently across checker, emit preparation, and lowering, so 1-argument fluent identity calls rewrite to the receiver, multi-argument fluent calls are not mis-rewritten, and static receivers keep their side effects.

1. **R1.1** WHEN a non-static fluent or pipeable extension function (including `__call`) carries `@@ macro identity` AND is called with zero explicit arguments (`box().id()` or `b()`) THEN the checker SHALL include the selected operation's receiver as the single effective argument and stage `plan.Macro = "identity"`, and the transformer SHALL emit the visited receiver (`box()` or `b`).
2. **R1.2** WHEN a non-static fluent or pipeable extension function (including `__call`) carries `@@ macro identity` AND is called with one or more explicit arguments (`box().tag("x")` or `b(3)`) THEN the checker SHALL include the selected operation's receiver (2 or more effective arguments), SHALL leave `plan.Macro` unset so `ReferencedOperations` retains the operation's import dependency (including cross-file `importMap` resolution), and the transformer SHALL emit the normal extension call.
3. **R1.3** WHEN a static extension function (named static such as `getBox().id(value)` or static `__call` such as `getBox()(value)`) carries `@@ macro identity` AND is called with one non-spread explicit argument on a runtime receiver THEN the checker SHALL carry the static operation onto the call plan so `PrepareTsPlusEmit` visits `op.Receiver` and `lowerMacro` sees `tx.operations[node]`, and the transformer SHALL emit `tx.sequence(visitedReceiver, visitedArgument)` (`(getBox(), value)`).
4. **R1.4** WHEN a static extension function carries `@@ macro identity` AND is called with one non-spread explicit argument on a synthetic companion (`Box.id(value)` where `op.Receiver == nil`) THEN the transformer SHALL emit only `visitedArgument` (`value`).
5. **R1.5** WHEN the receiver of a rewritten fluent, pipeable, `__call`, or static `@@ macro identity` call references an imported binding THEN `cleanMacroImports` SHALL retain that import binding.

### R2. Overload Isolation in `tsPlusCallMacro` and `tsPlusMacro`

**User story:** As a TypeScript author defining overloaded functions or overloaded extensions, I want a `@@ macro identity` or `@@ macro remove` annotation on one overload to apply only to calls that resolve to that overload, so unrelated overloads execute normally.

1. **R2.1** WHEN a call expression resolves to a non-nil `signature` of an overloaded ordinary function OR an overloaded fluent/pipeable/`__call` extension AND the selected overload does not carry `@@ macro <name>` THEN `tsPlusMacro` and `tsPlusCallMacro` SHALL return `false`, even if overload 1 (`symbol.ValueDeclaration()` or `info.registration.Operation.Declaration`) carries `@@ macro <name>`.
2. **R2.2** WHEN a call expression resolves to a variable declaration with an explicit callable type (such as `/** @@ macro identity */ export const typed: Identity = ...` or an extension declared as `export const id: IdType = ...`) THEN `tsPlusCallMacro` and `tsPlusMacro` SHALL continue to match the `VariableDeclaration` because `ast.IsVariableDeclaration(decl)` is `true`.
3. **R2.3** WHEN `tsPlusCallMacro` is called with `signature == nil` (such as the fast path in `tsplus_services.go`) THEN it SHALL continue to inspect `symbol.ValueDeclaration()`.

### R3. Ignoring Unused `@@ auto` Operations on Macro Calls

**User story:** As a developer calling a `@@ macro identity` or `@@ macro remove` function or getter that has an `@@ auto` parameter, I want emit to succeed without requiring import locations or module mode for evidence that the macro discards.

1. **R3.1** WHEN a `NodePlan` has `Macro != ""` THEN `NodePlan.ReferencedOperations` SHALL NOT yield operations from `p.Auto`.
2. **R3.2** WHEN a `@@ macro remove` call or a `@@ getter` + `@@ macro identity` read has an `@@ auto` parameter resolved from another file without `@@ location` or `importMap` THEN JavaScript emit SHALL succeed in both module files and script files without emitting an import or an error.

### R4. Regression Tests and Validation

**User story:** As a maintainer, I want targeted tests for extension `identity` calls, overloaded macro functions, and `@@ auto` parameters on `identity`/`remove` macros, so regressions fail CI immediately.

1. **R4.1** WHEN `go -C ./tsc test -run='TestTsPlusMacro' ./internal/tsplustest` runs before the fixes THEN the new tests SHALL fail, demonstrating each bug.
2. **R4.2** WHEN `go -C ./tsc test ./internal/tsplustest`, `npx hereby format`, and `npx hereby lint` run after the fixes THEN all checks SHALL pass with zero regressions.

## 4. Design

### Overview and Architecture

Macro handling spans three layers:

1. **Checker selection** ([tsplus_macros.go](../../../tsc/internal/checker/tsplus_macros.go)): `tsPlusCallMacro` detects whether a call matches a macro, and `selectTsPlusMacro` validates the call shape and stages `plan.Macro`.
2. **Emit preparation and dependency collection** ([tsplus.go](../../../tsc/internal/checker/tsplus.go), [plans.go](../../../tsc/internal/tsplus/plans.go), [tsplus_emit.go](../../../tsc/internal/compiler/tsplus_emit.go)): `PrepareTsPlusEmit` visits receivers and arguments for macro calls, and `lowerTsPlus` iterates `NodePlan.ReferencedOperations()` to enforce script-mode rules and resolve module import paths.
3. **JavaScript lowering** ([macros.go](../../../tsc/internal/transformers/tsplustransforms/macros.go), [fluent.go](../../../tsc/internal/transformers/tsplustransforms/fluent.go)): `lowerMacro` rewrites the AST node and runs `discardMacroImports`, and `FluentTransformer.visit` returns immediately without running `autoArguments` or `lowerExtension`.

```mermaid
flowchart LR
  Check["checker/tsplus_macros.go\ntsPlusCallMacro\nselectTsPlusMacro"] --> Plan["tsplus/plans.go\nNodePlan.ReferencedOperations"]
  Plan --> Emit["compiler/tsplus_emit.go\nlowerTsPlus"]
  Emit --> Lower["tsplustransforms/macros.go\nlowerMacro"]
```

### Key Decisions

#### Decision 1: Use the selected operation's receiver uniformly across checker, preparation, and lowering

**Context:** Extension operations live in two places after call resolution:
- Fluent, pipeable, fluent `__call`, and static `__call` operations are staged on the `CallExpression` itself by `selectTsPlusFluent` ([tsplus_fluent.go](../../../tsc/internal/checker/tsplus_fluent.go#L109-L144)), which runs before `selectTsPlusMacro`.
- Named static extensions (`getBox().id(7)`) are staged on the callee `PropertyAccessExpression` (`getBox().id`) by `checkTsPlusStaticMember` ([tsplus_members.go](../../../tsc/internal/checker/tsplus_members.go#L124-L135)), NOT on the enclosing `CallExpression`. Because `PrepareTsPlusEmit` skips `node.Expression()` when `plan.Macro != ""`, both `PrepareTsPlusEmit` and `lowerMacro` would miss a named static receiver unless it is carried onto the call plan.

Similarly, for fluent `__call` (`b(3)`), `node.Expression()` is `b` (not a `PropertyAccessExpression`), so checking `ast.IsPropertyAccessExpression(node.Expression())` in the checker while checking `tx.operations[node]` in the lowerer would make the checker stage `plan.Macro = "identity"` (suppressing `ReferencedOperations`) while the lowerer sees 2 arguments and falls back to `lowerExtension` with an empty module path.

**Options Considered:**
1. **Read the selected operation in `selectTsPlusMacro` (from `node`, or for named static from `ast.SkipOuterExpressions(node.Expression(), ast.OEKAll)` and carry it onto `node`'s plan)** — Pros: checker and lowerer inspect the exact same `op.Kind` and `op.Receiver` for fluent property calls, `__call`, and named static calls (including runtime-transparent wrappers such as `getBox().id!(7)` and instantiation expressions such as `(getBox().id<number>)(7)` via `OEKExpressionsWithTypeArguments` in `OEKAll`); `PrepareTsPlusEmit` already visits `op.Receiver` for `plan.Operations` on macro calls; `ReferencedOperations` still skips `p.Operations` when `p.Macro != ""`. Cons: none.
2. **Check `ast.IsPropertyAccessExpression(node.Expression())` in checker and read callee plan in lowerer** — Pros: avoids copying static op onto call plan. Cons: disagrees on `__call` (`b(3)`), and `PrepareTsPlusEmit` still skips `node.Expression()` so named static receivers would not be prepared.

**Decision:** Read the selected operation uniformly and carry named static operations onto the call plan (Option 1).

**Rationale:** Eliminates all checker/lowerer mismatches across fluent, pipeable, `__call`, and named static calls, and reuses `PrepareTsPlusEmit`'s existing `op.Receiver` traversal.

#### Decision 2: Restrict both `tsPlusCallMacro` and `tsPlusMacro` fallbacks to `VariableDeclaration`

**Context:** Both `tsPlusCallMacro` ([tsplus_macros.go](../../../tsc/internal/checker/tsplus_macros.go#L29)) and `tsPlusMacro` ([tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go#L87)) have fallbacks that read the macro annotation from `symbol.ValueDeclaration()` or `info.registration.Operation.Declaration` rather than the selected overload's `s.declaration`. For overloaded `FunctionDeclaration`s (both ordinary functions and fluent/pipeable/`__call` extensions), `ValueDeclaration()` and `Operation.Declaration` point to overload 1, leaking overload 1's macro annotation onto every other overload. Meanwhile, for fluent, pipeable, and `__call` extensions on functions, `s.declaration` is already the exact selected overload ([tsplus_fluent.go](../../../tsc/internal/checker/tsplus_fluent.go#L90), [tsplus_pipeable.go](../../../tsc/internal/checker/tsplus_pipeable.go#L59), [tsplus_members.go](../../../tsc/internal/checker/tsplus_members.go#L268)).

**Options Considered:**
1. **Guard `tsPlusCallMacro` fallback with `signature == nil || ast.IsVariableDeclaration(decl)` and guard `tsPlusMacro` registration lookup with `ast.IsVariableDeclaration(info.registration.Operation.Declaration)`** — Pros: stops overload 1 from leaking onto other overloads for both ordinary functions and extensions; preserves variable-based declarations (`const typed: Identity = ...` and variable-based extensions) and `tsplus_services.go:35` (`signature == nil`). Cons: none.
2. **Guard only `tsPlusCallMacro`** — Pros: fixes ordinary overloaded functions. Cons: leaves overloaded fluent/pipeable/`__call` extensions broken via `tsPlusMacro`.

**Decision:** Guard both `tsPlusCallMacro` and `tsPlusMacro` (Option 1).

**Rationale:** Both paths exist solely for variable declarations whose explicit callable type lives elsewhere, not for overriding unannotated function overloads.

#### Decision 3: Skip `p.Auto` in `NodePlan.ReferencedOperations` when `p.Macro != ""`

**Context:** `FluentTransformer.visit` returns immediately after `lowerMacro` produces a node, so `autoArguments` never runs when `plan.Macro != ""`. `ReferencedOperations` already skips `p.Operations` when `p.Macro != ""`, but still yields `p.Auto`.

**Decision:** Move `for _, arg := range p.Auto` inside `if p.Macro == ""` in `NodePlan.ReferencedOperations`.

**Rationale:** Two-line fix that aligns dependency reporting with what `FluentTransformer` actually emits.

### Components and Interfaces

1. **`Checker.tsPlusMacro`** ([tsc/internal/checker/tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go#L79-L91)):
   - Guard the `fluentSignatures` registration lookup so it only applies when `ast.IsVariableDeclaration(info.registration.Operation.Declaration)`.
2. **`Checker.tsPlusCallMacro`** ([tsc/internal/checker/tsplus_macros.go](../../../tsc/internal/checker/tsplus_macros.go#L12-L30)):
   - After resolving `symbol` (and unwrapping alias), inspect `decl := symbol.ValueDeclaration()`.
   - Return `decl != nil && (signature == nil || ast.IsVariableDeclaration(decl)) && c.hasTsPlusAnnotation(decl, tsplus.AnnotationMacro, "macro "+name)`.
3. **`Checker.selectTsPlusMacro`** ([tsc/internal/checker/tsplus_macros.go](../../../tsc/internal/checker/tsplus_macros.go#L53-L84)):
   - In `if name == "identity" && ast.IsCallExpression(node)`:
     - Keep the `ast.IsOptionalChain(node)` diagnostic (`50213`) and `plan.Macro = "invalid"` check first.
     - Build `args := node.Arguments()` and `var staticOp *tsplus.Operation`.
     - Check `plan := c.currentTsPlusResult(node).Plan`:
       - If `len(plan.Operations) != 0`: take `op := plan.Operations[len(plan.Operations)-1]`. If `op.Kind != tsplus.AnnotationStatic && op.Receiver != nil`, prepend `op.Receiver` to `args`.
       - Else: check `callee := ast.SkipOuterExpressions(node.Expression(), ast.OEKAll)` (covering parentheses, type/non-null assertions, `satisfies`, and `OEKExpressionsWithTypeArguments`); if `calleeOps := c.currentTsPlusResult(callee).Plan.Operations; len(calleeOps) != 0`: take `op := calleeOps[len(calleeOps)-1]`; if `op.Kind == tsplus.AnnotationStatic`, set `staticOp = &op`.
     - Check `if len(args) != 1 { return }` and `if ast.IsSpreadElement(args[0]) { ... return }`.
     - When staging `plan.Macro = name`, if `staticOp != nil`, also set `plan.Operations = []tsplus.Operation{*staticOp}` so `PrepareTsPlusEmit` visits `op.Receiver` and `FluentTransformer` populates `tx.operations[node]`.
4. **`FluentTransformer.lowerMacro`** ([tsc/internal/transformers/tsplustransforms/macros.go](../../../tsc/internal/transformers/tsplustransforms/macros.go#L34-L40)):
   - In `case "identity":` for `ast.IsCallExpression(node)`:
     - Initialize `args := node.Arguments()` and `var before *ast.Node`.
     - If `op, ok := tx.operations[node]; ok && op.Receiver != nil`:
       - If `op.Kind == tsplus.AnnotationStatic`: `before = tx.Visitor().VisitNode(op.Receiver)`.
       - Else: `args = append([]*ast.Node{op.Receiver}, args...)`.
     - If `len(args) == 1 && !ast.IsSpreadElement(args[0])`:
       - `result := tx.Visitor().VisitNode(args[0])`
       - If `before != nil`: `result = tx.sequence(before, result)`
       - Return `result`.
5. **`NodePlan.ReferencedOperations`** ([tsc/internal/tsplus/plans.go](../../../tsc/internal/tsplus/plans.go#L224-L240)):
   - Move `for _, arg := range p.Auto { if !visit(arg.Evidence) { return } }` inside `if p.Macro == ""`.

### Error Handling

- Optional-chain `@@ macro identity` calls continue to emit diagnostic `50213` and stage `plan.Macro = "invalid"`.
- Spread-argument `@@ macro identity` calls continue to emit diagnostic `50015` without staging `plan.Macro`.
- If `lowerMacro` returns `nil` for any unexpected call shape, `FluentTransformer.visit` falls through to `lowerExtension` / normal child visiting without panicking.

### Testing Strategy

- Follow `AGENTS.md` TDD order: add failing tests first, confirm they fail against the current code, implement the fixes, and confirm all tests pass.
- Add tests in [tsc/internal/tsplustest/macros_trace_test.go](../../../tsc/internal/tsplustest/macros_trace_test.go) exercising both CommonJS and ESNext emit (and script emit for R3.2), verifying runtime output via `execute(...)` and emitted JS where relevant.

## 5. Implementation Tasks and Verification

- [x] **T1. Add failing regression tests for R1, R2, and R3**
  - Add test cases in [tsc/internal/tsplustest/macros_trace_test.go](../../../tsc/internal/tsplustest/macros_trace_test.go) for:
    - 0-arg fluent `@@ macro identity` (`box().id()` returning `box()`, including an imported `box` helper so import cleanup is verified).
    - 1-arg fluent `@@ macro identity` (`box().tag("x")` running the extension function rather than returning `"x"`).
    - Cross-file fluent `__call` with `@@ macro identity` using `importMap` (without `@@ location`): 0-arg `b()` rewriting to `b`, and 1-arg `b(3)` leaving `plan.Macro` unset and emitting the cross-file extension call cleanly.
    - Named static `@@ macro identity` on a runtime receiver (`getBox().id(7)`, `getBox().id!(7)`, and `(getBox().id<number>)(7)` each evaluating `getBox()` once and returning `7`, including an imported `getBox` so import cleanup is verified) and on a synthetic companion (`Box.id(7)` emitting only `7`).
    - Overloaded ordinary functions AND overloaded fluent extensions where overload 1 has `@@ macro remove` or `@@ macro identity` and overload 2 does not, verifying overload 1 rewrites and overload 2 runs normally.
    - A typed-variable fluent extension (`type IdType = (self: Box) => Box; /** @@ fluent Box id\n * @@ macro identity */ export const id: IdType = () => { throw new Error("macro ran") }`), verifying `box.id()` returns `box` without running the body.
    - A `@@ macro remove` call and a `@@ getter` + `@@ macro identity` read whose declarations take an `@@ auto` parameter from another file without `@@ location` or `importMap`, emitted in both a module and a script file.
  - Run `go -C ./tsc test -run='TestTsPlusMacro' ./internal/tsplustest` and confirm the new tests fail.
  - _Requirements: R1.1, R1.2, R1.3, R1.4, R1.5, R2.1, R3.1, R3.2, R4.1_

- [x] **T2. Fix overload isolation and extension argument/receiver handling in checker**
  - Update `tsPlusMacro` in [tsc/internal/checker/tsplus_derivation.go](../../../tsc/internal/checker/tsplus_derivation.go) to guard the `fluentSignatures` registration lookup with `ast.IsVariableDeclaration(info.registration.Operation.Declaration)`.
  - Update `tsPlusCallMacro` in [tsc/internal/checker/tsplus_macros.go](../../../tsc/internal/checker/tsplus_macros.go) to restrict the `symbol.ValueDeclaration()` fallback to `signature == nil || ast.IsVariableDeclaration(decl)`.
  - Update `selectTsPlusMacro` in [tsc/internal/checker/tsplus_macros.go](../../../tsc/internal/checker/tsplus_macros.go) to read the selected operation from `node` (handling fluent, pipeable, and `__call` receivers uniformly) or a named static operation from `ast.SkipOuterExpressions(node.Expression(), ast.OEKAll)` (carrying it onto `node`'s `plan.Operations` when staging `plan.Macro = "identity"`).
  - _Requirements: R1.1, R1.2, R1.3, R1.4, R2.1, R2.2, R2.3_

- [x] **T3. Fix extension receiver lowering in `FluentTransformer.lowerMacro`**
  - Update `case "identity":` in [tsc/internal/transformers/tsplustransforms/macros.go](../../../tsc/internal/transformers/tsplustransforms/macros.go) to prepend non-static `op.Receiver` to `args` and sequence static `op.Receiver` via `tx.sequence(before, result)`.
  - _Requirements: R1.1, R1.2, R1.3, R1.4, R1.5_

- [x] **T4. Skip `p.Auto` in `NodePlan.ReferencedOperations` for macro plans**
  - Move `for _, arg := range p.Auto` inside `if p.Macro == ""` in [tsc/internal/tsplus/plans.go](../../../tsc/internal/tsplus/plans.go).
  - _Requirements: R3.1, R3.2_

- [x] **T5. Run verification, formatting, and lint**
  - Run the verification commands below and confirm all tests, formatting, and lint pass.
  - _Requirements: R4.2_

### Verification Commands

```sh
# Targeted macro tests
go -C ./tsc test -run='TestTsPlusMacro' ./internal/tsplustest

# Full ts-plus test suite
go -C ./tsc test ./internal/tsplustest ./internal/tsplus ./internal/checker ./internal/compiler

# Repository formatting and lint
npx hereby format
npx hereby lint
```
