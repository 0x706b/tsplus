# Spec: Valid-TypeScript Higher-Kinded Type Parameter Syntax (`F extends Kind<...>`)

## 1. Goal and Acceptance Criteria

This specification replaces the non-standard kind parameter syntax `F<_>`, `F<_, _>`, and `F<_ extends C>` with valid TypeScript syntax: `F extends Kind<_>`, `F extends Kind<_, _>`, and `F extends Kind<C>`.

The goal is full compatibility with Prettier, ESLint, dprint, Biome, Babel, SWC, and standard TypeScript editors without plugins, while deleting the custom parser grammar and AST extension from the compiler.

Acceptance criteria:

1. Prettier (`typescript` and `babel-ts` parsers), `@typescript-eslint/typescript-estree`, and `dprint` parse every HKT declaration in `examples/typeclasses/src/` and the HKT compiler tests with zero syntax errors.
2. When `experimentalHigherKindedTypes` is `true`, `F extends Kind<_>`, `F extends Kind<_, _>`, `F extends Kind<C>`, and `F extends Kind<_> = Array` work in interfaces, type aliases, classes, functions, methods, call signatures, and `.ts`/`.tsx` arrow functions.
3. When a user declares or imports a type named `Kind` in scope, `F extends Kind<T>` keeps its normal TypeScript constraint meaning and does not become a kind parameter.
4. When `experimentalHigherKindedTypes` is `false` or omitted, `F extends Kind<_>` behaves as ordinary TypeScript with zero baseline diffs on existing non-HKT tests.
5. Declaration emit (`.d.ts`) and LSP hover render constructor type parameters as `F extends Kind<...>`.
6. The custom parser grammar (`parseKindParameter`), the JSX arrow lookahead extension, and the `KindParameters` AST field are removed from the compiler.

## 2. Agreed Scope and Explicit Exclusions

In scope:

- Replace `F<_>`, `F<_, _>`, and `F<_ extends C>` with `F extends Kind<_>`, `F extends Kind<_, _>`, and `F extends Kind<C>` everywhere in the compiler, tests, and `examples/typeclasses/`.
- Recognize non-shadowed `Kind<...>` in `TypeParameterDeclaration.Constraint` inside the checker when `experimentalHigherKindedTypes` is `true`.
- Delete `parseKindParameter`, the HKT branch in `parseTypeParameter`, the HKT JSX arrow lookahead in `parser.go`, the `KindParameters` field in `tools/scripts/tsc/ast.json` (and regenerated AST, encoder, printer, declaration transformer, nodecopy, and codeaction plumbing), and the unused `Kind_parameter_must_be_named` diagnostic.
- Update `NodeBuilderImpl`, LSP hover, compiler golden tests, `tsplustest` integration tests, LSP HKT tests, and `examples/typeclasses/`.

Explicitly excluded:

- Dual support for the old `F<_>` syntax alongside `F extends Kind<...>`.
- Higher-order kinds (`Kind<Kind<_>>`) or a global `lib.d.ts` declaration for `Kind`.
- Changes to bare constructor arguments (`Functor<Option>`), deferred applications (`F<A>`), or partial applications (`Either<string, _>`), which already parse as valid TypeScript.
- Changes to `SourceFileParseOptions.HigherKindedTypes`, because `tsc/internal/parser/tsplus.go` still reads it for `@tsplus implicit` on generic function declarations.
- Any changes to existing uncommitted work in `tsc/internal/checker/hkt.go`, `tsc/internal/checker/tsplus_fluent.go`, and `tsc/internal/checker/tsplus_members.go` beyond what this specification requires.

## 3. Requirements

### R1. Non-Shadowed `Kind<...>` Recognition

User story: As a TypeScript developer, I want higher-kinded type parameters to use valid TypeScript syntax so Prettier and other standard tools format my files without plugins, and without breaking code that defines its own `Kind` type.

1. WHEN `experimentalHigherKindedTypes` is `true` AND a `TypeParameterDeclaration` has a `Constraint` that is a bare `TypeReferenceNode` named `Kind` with one or more type arguments AND no type named `Kind` is declared or imported in scope THEN the checker SHALL treat that type parameter as a constructor type parameter whose arity equals the number of type arguments to `Kind<...>`.
2. WHEN a type named `Kind` is declared or imported in scope THEN the checker SHALL treat `F extends Kind<T>` as an ordinary TypeScript type constraint.
3. WHEN `Kind<...>` appears outside `TypeParameterDeclaration.Constraint` (for example in `type T = Kind<_>`) OR uses a qualified name (`ns.Kind<_>`) THEN the checker SHALL NOT treat it as a kind constraint.
4. IF `experimentalHigherKindedTypes` is `false` or omitted THEN the checker SHALL treat `F extends Kind<_>` as an ordinary TypeScript type constraint.

### R2. Kind Arity, Slot Constraints, and Constructor Defaults

User story: As a library author, I want to express unary, multi-arity, constrained, and defaulted constructor parameters using `Kind<...>`.

1. WHEN a slot argument inside `Kind<...>` is the bare identifier `_` THEN the checker SHALL treat that slot as unconstrained (`unknown` bound).
2. WHEN a slot argument inside `Kind<...>` is any other `TypeNode` `C` THEN the checker SHALL check `C` as a normal type node and use `C` as that slot's kind constraint.
3. WHEN a constructor type parameter `F extends Kind<...>` is queried for its ordinary value-level constraint via `getConstraintDeclaration` or `getConstraintOfTypeParameter` THEN the checker SHALL return `nil` (no ordinary constraint).
4. WHEN a constructor type parameter has a default (`F extends Kind<_> = Array` or `F extends Kind<_> = Either<string, _>`) THEN the checker SHALL resolve and check the default in constructor mode, matching existing default behavior.
5. WHEN two declarations of a merged interface declare type parameters at the same position THEN `areTypeParametersIdentical` SHALL require matching kind arity and identical slot bounds.

### R3. Deletion of Custom Parser Grammar and AST Extension

User story: As a compiler maintainer, I want to remove the non-standard parser and AST extensions so upstream rebases stay small and clean.

1. WHEN `F<_>` is parsed THEN the parser SHALL reject it with standard TypeScript syntax diagnostics even when `experimentalHigherKindedTypes` is `true`.
2. WHEN `tools/scripts/tsc/ast.json` is updated and code generation runs THEN `TypeParameterDeclaration` SHALL NOT have a `KindParameters` field.
3. WHEN `tsc/internal/diagnostics/diagnosticMessages.json` is updated and code generation runs THEN the unused `Kind_parameter_must_be_named` diagnostic SHALL be removed.

### R4. Declaration Emit and LSP Hover

User story: As a library author and editor user, I want generated `.d.ts` files and hover tooltips to display valid `F extends Kind<...>` syntax.

1. WHEN `NodeBuilderImpl.typeParameterToDeclarationWithConstraint` serializes a constructor type parameter THEN it SHALL emit `Constraint` as `Kind<T_0, ..., T_{k-1}>`, where unconstrained slots emit `_` and constrained slots emit their constraint type node.
2. WHEN LSP hover in `tsc/internal/ls/hover.go` formats a constructor type parameter THEN it SHALL write ` extends Kind<...>` with `_` for unconstrained slots and the formatted constraint type for constrained slots.

### R5. Migration of Tests and Examples

User story: As a contributor, I want all HKT compiler tests, `tsplus` integration tests, LSP tests, and examples to use `F extends Kind<...>` and pass cleanly.

1. WHEN all HKT tests and `examples/typeclasses/src/*.ts` are migrated to `F extends Kind<...>` THEN all compiler tests, `tsplustest`, LSP HKT tests, and `dprint` / Prettier parsing checks SHALL pass.

## 4. Design

### Overview and Architecture

All syntax recognition moves from the parser into a single checker helper (`isKindConstraintNode`) in `tsc/internal/checker/hkt.go`. The rest of the HKT system (`TypeConstructorType`, `TypeApplicationType`, nominal relation, exact and partial inference, partial application, constructor-kinded fixed arguments, and `tsplus` derivation) stays unchanged because it already reads kind slots through `isConstructorTypeParameter`, `getKindParameterArity`, and `getKindParametersOfTypeParameter`.

```mermaid
flowchart LR
  Source["F extends Kind<_, number>"] --> Parser["Standard TS Parser\n(TypeParameterDeclaration.Constraint)"]
  Parser --> Helper["hkt.go: isKindConstraintNode\n(flag on + bare Kind<...> + not shadowed)"]
  Helper --> Checker["hkt.go: getKindParametersOfTypeParameter\n(synthetic TypeParameter per slot)"]
  Helper --> NoOrdinary["checker.go: getConstraintDeclaration\n(returns nil for Kind<...>)"]
  Checker --> Existing["Unchanged: TypeConstructorType,\nTypeApplicationType, relater, inference, tsplus"]
  Checker --> Emit["nodebuilderimpl.go & hover.go\n(emit F extends Kind<...>)"]
```

### Key Decisions

#### Decision 1: Use `F extends Kind<...>` instead of `F extends HKT<...>` or `F extends <_>() => _`

Context: The declaration-site syntax must be valid standard TypeScript so Prettier and other tools parse it without plugins.

Options considered:
1. `F extends Kind<_>`, `F extends Kind<_, _>`, `F extends Kind<number>`. Pros: idiomatic FP name, concise, works in single-parameter TSX arrows (`<F extends Kind<_>>(x: F<number>) => x`) and with defaults (`F extends Kind<_> = Array`). Cons: `Kind` can exist as a user type in some codebases.
2. `F extends HKT<_>`. Pros: lower collision risk. Cons: less idiomatic name.
3. `F extends <_>() => _` / `F extends <_ extends number>() => _`. Pros: no reserved type name. Cons: looks like a generic function type and triggers duplicate `_` type parameter errors in `<_, _>() => _`.

Decision: Option 1 (`F extends Kind<...>`), paired with non-shadowed resolution (Decision 2).

Rationale: Matches standard FP terminology and removes the need for custom TSX arrow lookahead.

#### Decision 2: Non-shadowed resolution for `Kind`

Context: Codebases that enable `experimentalHigherKindedTypes` may also define or import their own type named `Kind` (for example a discriminated union tag or a `typescript` AST `Kind` enum).

Options considered:
1. Non-shadowed only: recognize `F extends Kind<...>` only when `Kind` does not resolve to any declared or imported type in scope.
2. Unconditional under flag: always treat `F extends Kind<...>` as a kind constraint when `experimentalHigherKindedTypes` is `true`.

Decision: Option 1 (non-shadowed only).

Rationale: Prevents breaking existing files that declare or import `Kind` while keeping `F extends Kind<_>` zero-boilerplate everywhere else.

#### Decision 3: Replace `F<_>` completely and delete `KindParameters` from the AST

Context: Keeping both `F<_>` and `F extends Kind<_>` would preserve the custom parser, TSX lookahead, AST field, encoder bits, and printer branch.

Decision: Replace `F<_>` completely and delete the parser and AST extensions.

Rationale: Follows ponytail ("deletion beats addition"), reduces upstream rebase surface, and gives one canonical syntax for `.d.ts` emit and hover.

#### Decision 4: Synthesize slot `TypeParameter` types inside `getKindParametersOfTypeParameter`

Context: Previously, each kind slot was a `TypeParameterDeclaration` node with a binder symbol. Under `F extends Kind<_, number>`, each slot is a `TypeNode` (`_` or `number`) with no symbol.

Decision: In `getKindParametersOfTypeParameter`, build one synthetic `kp := c.newTypeParameter(nil)` per type argument of `Kind<...>`. For `_` (`isTypePlaceholderNode(arg)`), set `kp.AsTypeParameter().constraint = c.noConstraintType`. For any other `TypeNode` `arg`, set `kp.AsTypeParameter().constraint = c.getTypeFromTypeNode(arg)`.

Rationale: Zero changes to downstream callers. `getConstraintFromTypeParameter(kp)` returns `kp.constraint` directly, `cloneTypeParameter(kp)` preserves `target` and `mapper` for dependent bounds (such as `F extends Kind<A>`), and `getResolvedBaseConstraint(kp, nil)` handles `symbol == nil` safely.

### Components and Interfaces

1. Kind constraint helper in `tsc/internal/checker/hkt.go`:
   - Add `isKindConstraintNode(node *ast.Node) bool`: returns `true` when `c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()`, `node != nil`, `ast.IsTypeReferenceNode(node)`, `ast.IsIdentifier(node.AsTypeReferenceNode().TypeName)`, `node.AsTypeReferenceNode().TypeName.Text() == "Kind"`, `len(node.TypeArguments()) > 0`, and `c.resolveName(node, "Kind", ast.SymbolFlagsType, nil, false, false) == nil`.
   - Add `getKindConstraintNode(decl *ast.Node) *ast.Node`: returns `decl.AsTypeParameterDeclaration().Constraint` if `ast.IsTypeParameterDeclaration(decl)` and `c.isKindConstraintNode(decl.AsTypeParameterDeclaration().Constraint)`, else `nil`.
   - Update `isConstructorTypeParameter`, `getKindParameterArity`, and `getKindParametersOfTypeParameter` to read `c.getKindConstraintNode(decl)` instead of `decl.AsTypeParameterDeclaration().KindParameters`.
   - In `getKindParametersOfTypeParameter`, cache `tp.kindParameters` as a slice of synthetic `c.newTypeParameter(nil)` values whose `.constraint` is `c.noConstraintType` for `_` or `c.getTypeFromTypeNode(arg)` for a constraint type node.

2. Checker integration in `tsc/internal/checker/checker.go`:
   - `getConstraintDeclaration` (line 30534): skip `constraint` when `c.isKindConstraintNode(constraint)` so constructor type parameters report no ordinary constraint.
   - `checkTypeParameter` (line 2710): remove the `tpNode.KindParameters` loop. If `c.isKindConstraintNode(tpNode.Constraint)`, check each non-placeholder type argument of `tpNode.Constraint` with `c.checkSourceElement(arg)` instead of calling `c.checkSourceElement(tpNode.Constraint)` (which would report `Cannot find name 'Kind'` and `Cannot find name '_'`).
   - `areTypeParametersIdentical` (line 4615): compare `c.getKindConstraintNode(source)` slots against `c.getKindParametersOfTypeParameter(target)` instead of `source.AsTypeParameterDeclaration().KindParameters`. Also skip the ordinary `constraintNode` comparison when `c.isKindConstraintNode(constraintNode)` is true.
   - `checkTypeParametersNotReferenced` (line 7329): replace `typeParameters[index].AsTypeParameterDeclaration().KindParameters != nil` with `c.getKindConstraintNode(typeParameters[index]) != nil`.

3. Emit and LSP hover:
   - `tsc/internal/checker/nodebuilderimpl.go` (`typeParameterToDeclarationWithConstraint`, line 1447): when `kps := b.ch.getKindParametersOfTypeParameter(typeParameter); len(kps) > 0`, build `argNodes` with `b.f.NewTypeReferenceNode(b.f.NewIdentifier("_"), nil)` for unconstrained slots and `b.typeToTypeNodeHelperWithPossibleReusableTypeNode(constraint, nil)` for constrained slots, then set `constraintNode = b.f.NewTypeReferenceNode(b.f.NewIdentifier("Kind"), b.f.NewNodeList(argNodes))`. Remove `kindParametersList`.
   - `tsc/internal/ls/hover.go` (lines 613 and 922): add a small helper `writeKindConstraint(kps []*checker.Type)` that writes ` extends Kind<...>` using `_` for unconstrained slots and `writeTypeClassified(cons, ...)` for constrained slots. Call it in both places instead of `writeTypeParams(c.GetKindParametersOfTypeParameter(tp))`.

4. Parser, AST, printer, and generated code deletions:
   - `tsc/internal/parser/parser.go`: remove the `KindParameters` branch in `parseTypeParameter` (lines 3385-3391), delete `parseKindParameter` (lines 3420-3437), and remove the HKT JSX arrow lookahead (lines 4477-4480).
   - `tools/scripts/tsc/ast.json`: remove the `KindParameters` property on `TypeParameterDeclaration` (line 5102).
   - `tsc/internal/diagnostics/diagnosticMessages.json`: remove `Kind_parameter_must_be_named` (code 50258) if unused.
   - Run `npx hereby generate` to regenerate `tsc/internal/ast/ast_generated.go`, `tsc/internal/api/encoder/encoder_generated.go`, and `tsc/internal/diagnostics/diagnostics_generated.go`.
   - Remove remaining `KindParameters` references in `tsc/internal/ast/utilities.go` (line 3428), `tsc/internal/printer/printer.go` (line 1442), `tsc/internal/printer/utilities.go` (line 455), `tsc/internal/transformers/declarations/transform.go` (line 842), `tsc/internal/ls/codeactions_missingmemberfixer.go` (line 249), and `tsc/internal/checker/nodecopy.go` (line 573).

### Affected Files Summary

Compiler and codegen:
- `tools/scripts/tsc/ast.json` (edit, then run `npx hereby generate`)
- `tsc/internal/diagnostics/diagnosticMessages.json` (edit, then run `npx hereby generate`)
- `tsc/internal/parser/parser.go`
- `tsc/internal/ast/utilities.go`
- `tsc/internal/printer/printer.go`
- `tsc/internal/printer/utilities.go`
- `tsc/internal/transformers/declarations/transform.go`
- `tsc/internal/ls/codeactions_missingmemberfixer.go`
- `tsc/internal/ls/hover.go`
- `tsc/internal/checker/hkt.go`
- `tsc/internal/checker/checker.go`
- `tsc/internal/checker/nodebuilderimpl.go`
- `tsc/internal/checker/nodecopy.go`

Tests and examples to migrate:
- Compiler golden tests: `tsc/testdata/tests/cases/compiler/hkt*.ts` and `hktTsxArrow.tsx` (plus their baselines in `tsc/testdata/baselines/reference/`).
- Go tests: `tsc/internal/tsplustest/hkt_test.go`, `tsc/internal/tsplustest/derivation_test.go`, `tsc/internal/tsplustest/derivation_rules_test.go`, `tsc/internal/tsplustest/declaration_edges_test.go`, `tsc/internal/tsplustest/registration_test.go`, `tsc/internal/tsplustest/benchmark_test.go`, `tsc/internal/ls/hkt_test.go`, `tsc/internal/astnav/tokens_test.go`, `tsc/internal/checker/checker_test.go`, `tsc/internal/checker/tsplus_registry_test.go`, `tsc/internal/project/tsplus_test.go`.
- Examples: `examples/typeclasses/src/*.ts` and `examples/typeclasses/README.md`.

### Error Handling

- `F extends Kind<>`: standard TypeScript parser reports `Type argument list cannot be empty` (TS1099).
- `F extends Kind` (without type arguments): standard TypeScript checker reports `Cannot find name 'Kind'` (TS2304).
- `F extends Kind<BadType>`: `checkTypeParameter` checks `BadType` normally and reports `Cannot find name 'BadType'` (TS2304).
- `F extends Kind<T>` when a type `Kind` is in scope: checked as a normal TypeScript constraint with zero HKT interference.
- `F<_>` (old syntax): rejected by the standard TypeScript parser whether `experimentalHigherKindedTypes` is on or off.
- Dependent circular bounds (for example `interface Bad<A extends F<A>, F extends Kind<A>>`): guarded by existing `getResolvedBaseConstraint` and instantiation depth checks.

### Testing Strategy

1. Add or update minimal compiler golden tests first (per `AGENTS.md`), including:
   - Positive cases: `F extends Kind<_>`, `F extends Kind<_, _>`, `F extends Kind<number>`, `F extends Kind<_, Array<number>>`, `F extends Kind<_> = Array`, single-param and multi-param `.tsx` arrows (`<F extends Kind<_>>(x: F<number>) => x`), and `.d.ts` emit.
   - Shadowing case: a file declaring `interface Kind<T> { value: T }` alongside `interface Box<F extends Kind<number>>` behaves as ordinary TypeScript.
   - Flag-off case: `F extends Kind<_>` with `experimentalHigherKindedTypes: false` reports standard TS2304 diagnostics.
   - Negative case: `F<_>` fails parsing even with `experimentalHigherKindedTypes: true`.
2. Migrate existing HKT compiler tests, `tsplustest`, LSP hover tests, and `examples/typeclasses/src/*.ts`.
3. Run the verification suite and make sure `@typescript-eslint/typescript-estree` and `dprint` parse all files in `examples/typeclasses/src/`.

### Risks and Assumptions

- Risk: A file that enables `experimentalHigherKindedTypes` and also imports a type named `Kind` (for example from another library) cannot use `F extends Kind<_>` in that file without aliasing the import (`import type { Kind as AstKind }`). This is intentional to avoid silently breaking existing `Kind` types.
- Risk: `c.resolveName(node, "Kind", ast.SymbolFlagsType, ...)` inside `isKindConstraintNode` is called during type parameter inspection. Make sure it does not trigger recursive type resolution loops on self-referential declarations (for example `interface Kind<F extends Kind<_>>` resolves `Kind` to the interface symbol itself and treats it as shadowed, avoiding any cycle).
- Assumption: `SourceFileParseOptions.HigherKindedTypes` stays in place for `@tsplus implicit` on generic function declarations in `tsc/internal/parser/tsplus.go`.
- Assumption: Local uncommitted edits in `tsc/internal/checker/hkt.go`, `tsc/internal/checker/tsplus_fluent.go`, and `tsc/internal/checker/tsplus_members.go` remain preserved when implementation begins.

## 5. Implementation Tasks

- [x] 1. Remove `KindParameters` from AST, parser, printer, and diagnostics
  - [x] 1.1 Remove `KindParameters` from `tools/scripts/tsc/ast.json` and remove `Kind_parameter_must_be_named` from `tsc/internal/diagnostics/diagnosticMessages.json`, then run `npx hereby generate`.
    - _Requirements: R3.2, R3.3_
  - [x] 1.2 Remove `parseKindParameter`, the `KindParameters` branch in `parseTypeParameter`, and the HKT JSX arrow lookahead in `tsc/internal/parser/parser.go`.
    - _Requirements: R3.1_
  - [x] 1.3 Remove remaining `KindParameters` plumbing in `tsc/internal/ast/utilities.go`, `tsc/internal/printer/printer.go`, `tsc/internal/printer/utilities.go`, `tsc/internal/transformers/declarations/transform.go`, `tsc/internal/ls/codeactions_missingmemberfixer.go`, and `tsc/internal/checker/nodecopy.go`.
    - _Requirements: R3.2_

- [x] 2. Implement `F extends Kind<...>` in checker, emit, and hover
  - [x] 2.1 Add `isKindConstraintNode` and `getKindConstraintNode` in `tsc/internal/checker/hkt.go`, and update `isConstructorTypeParameter`, `getKindParameterArity`, and `getKindParametersOfTypeParameter` to synthesize slot `TypeParameter`s from `Kind<...>` type arguments.
    - _Requirements: R1.1, R1.2, R1.3, R1.4, R2.1, R2.2_
  - [x] 2.2 Update `getConstraintDeclaration`, `checkTypeParameter`, `areTypeParametersIdentical`, and `checkTypeParametersNotReferenced` in `tsc/internal/checker/checker.go`.
    - _Requirements: R2.2, R2.3, R2.4, R2.5_
  - [x] 2.3 Update `NodeBuilderImpl.typeParameterToDeclarationWithConstraint` in `tsc/internal/checker/nodebuilderimpl.go` and both hover sites in `tsc/internal/ls/hover.go` to emit `F extends Kind<...>`.
    - _Requirements: R4.1, R4.2_

- [x] 3. Migrate tests and examples and run full verification
  - [x] 3.1 Update `hktParserSyntax.ts`, `hktParserDisabled.ts`, `hktKindRecovery.ts`, `hktTsxArrow.tsx`, and add a shadowing test case (`interface Kind<T>`) plus flag-off test case.
    - _Requirements: R1.1, R1.2, R1.4, R3.1, R5.1_
  - [x] 3.2 Migrate all remaining `tsc/testdata/tests/cases/compiler/hkt*.ts`, Go tests (`tsplustest`, `ls/hkt_test.go`, `astnav`, `checker`, `project`), and `examples/typeclasses/`.
    - _Requirements: R5.1_
  - [x] 3.3 Run verification commands, review baseline diffs, and run `npx hereby baseline-accept` for intended HKT baseline updates only.
    - _Requirements: R5.1_

### Verification Commands

```sh
go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
go -C ./tsc test ./internal/tsplustest ./internal/ls ./internal/checker ./internal/astnav ./internal/project
npx hereby lint
npx hereby test
```

Parser compatibility check on migrated examples:

```sh
node -e 'const fs=require("fs"), p=require("@typescript-eslint/typescript-estree").parse; for (const f of fs.readdirSync("examples/typeclasses/src")) { if (f.endsWith(".ts")) p(fs.readFileSync("examples/typeclasses/src/"+f,"utf8")); } console.log("All examples parsed cleanly");'
npx dprint check examples/typeclasses/src/*.ts
```