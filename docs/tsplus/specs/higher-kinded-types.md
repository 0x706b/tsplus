# Spec: Native Higher-Kinded Types (`experimentalHigherKindedTypes`)

Opt-in native higher-kinded types (HKTs) for the tsplus Go compiler. Derived from [higher-kinded-types-prompt.md](higher-kinded-types-prompt.md) and [higher-kinded-types.md](../investigation/higher-kinded-types.md).

---

## 1. Requirements

### Scope & Exclusions

**In scope:** `experimentalHigherKindedTypes` flag (parser + checker), unary/multi-arity/constrained kind parameters (`F<_>`, `F<_, _>`, `F<_ extends C>`), deferred applications (`F<A>`), bare constructor arguments (`Functor<Option>`), partial applications (`Either<string, _>`), nominal constructor identity, exact-arity and [partial constructor inference](higher-kinded-types-inference.md), native `.d.ts` emit, minimal LSP parse-option plumbing, and tsplus feature integration (`Do`, fluent extensions, operators, union unification, derivation).

**Explicitly excluded:** Higher-order kinds (`T<_<_>, _>`), inline type lambdas, structural assignability across distinct constructor symbols, guessing non-trailing open positions without constructor evidence, lowering `.d.ts` to `TypeLambda` encodings, and dedicated LSP completions/quick-fixes/fourslash suites.

---

### R1. Opt-in Feature Gating
**User Story:** As a TypeScript user, I want HKTs disabled by default so existing codebases see zero behavior or diagnostic changes.

1. `IF` `experimentalHigherKindedTypes` is `false` or omitted `THEN` the parser `SHALL` reject `F<_>` and `Either<string, _>` with existing syntax diagnostics.
2. `IF` `experimentalHigherKindedTypes` is `false` or omitted `THEN` all existing compiler tests `SHALL` pass with zero baseline diffs.
3. `WHEN` `experimentalHigherKindedTypes` is `true` in `tsconfig.json` or CLI flags `THEN` both the parser and checker `SHALL` enable HKT syntax and semantics.

### R2. Kind Parameter Syntax & Parsing
**User Story:** As a library author, I want to declare unary, multi-arity, and constrained constructor parameters natively (`F<_>`, `F<_, _>`, `F<_ extends number>`).

1. `WHEN` `experimentalHigherKindedTypes` is `true` `AND` a type parameter is followed by `<...>` `THEN` the parser `SHALL` parse a comma-separated list of kind parameters (`_` with optional `extends Type`).
2. `WHEN` a kind parameter uses a name other than `_` or an invalid syntax inside `<...>` `THEN` the parser `SHALL` emit a syntax diagnostic and recover cleanly.
3. `WHEN` a type parameter list is printed or emitted to `.d.ts` `THEN` the printer `SHALL` preserve kind parameters verbatim (`F<_>`, `F<_, _>`, `F<_ extends number>`).

### R3. Constructor Resolution & Deferred Application
**User Story:** As a developer, I want to pass generic classes, interfaces, and type aliases as constructors and apply `F<A>` inside generic bodies without breaking ordinary type references.

1. `WHEN` a type argument corresponds to a constructor parameter `F` of arity `k` `THEN` the checker `SHALL` resolve bare generic declarations (`Option`, `Array`, `Box`, even when `Box<A = string>` has a default) as a constructor of arity `k` without filling default type arguments.
2. `WHEN` a bare generic declaration appears in an ordinary (non-constructor) type position `THEN` the checker `SHALL` preserve existing behavior (`Box<A = string>` resolves to `Box<string>`; `Option<A>` reports TS2314).
3. `WHEN` a constructor parameter `F` is passed to another constructor parameter `G` (`extends Functor<F>`) `THEN` the checker `SHALL` keep `F` as a constructor type parameter and verify matching arity and constraints.
4. `WHEN` a constructor parameter `F` is applied as `F<T0, ..., T_{k-1}>` `THEN` the checker `SHALL` verify argument count equals `k`, check each `T_i` against `F`'s `i`-th kind constraint, and produce a deferred application type.
5. `WHEN` `F` is substituted with a concrete constructor (class, interface, or type alias) `THEN` the checker `SHALL` instantiate the target with the substituted arguments (e.g., `Apply<Box, number>` -> `Box<number>`, `Apply<Array, string>` -> `string[]`) and preserve ordinary method inference (`boxFunctor.map({ value: 42 }, n => String(n))` -> `Box<string>`).
6. `WHEN` recursive aliases combine with deferred applications `THEN` the checker `SHALL` enforce existing instantiation depth guards to prevent non-termination.

### R4. Multi-Arity & Contravariant Kind Constraints
**User Story:** As a library author, I want constructor arity and parameter constraints checked soundly so invalid constructors fail at the instantiation site.

1. `WHEN` a constructor of effective arity `m` is passed to a constructor parameter of arity `k` where `m != k` `THEN` the checker `SHALL` report a kind arity mismatch diagnostic.
2. `WHEN` a constructor `C` with open parameter constraints `P_0, ..., P_{k-1}` is passed to `F` with kind constraints `K_0, ..., K_{k-1}` `THEN` the checker `SHALL` require each `K_i` (defaulting to `unknown`) to be assignable to `P_i` (defaulting to `unknown`).
3. `IF` `NumericBox<A extends number>` is passed to `F<_>` `THEN` the checker `SHALL` report an incompatible kind constraint error.
4. `IF` `Box<A>` is passed to `F<_ extends number>` `THEN` the checker `SHALL` accept it.

### R5. Nominal Constructor Identity
**User Story:** As a typeclass author, I want `Functor<Box>` and `Functor<Container>` to remain distinct even when `Box` and `Container` have the same structure.

1. `WHEN` relating two constructor types `THEN` the relater `SHALL` succeed only if both resolve to the same target symbol (following import aliases), have identical placeholder positions, and have compatible fixed arguments.
2. `WHEN` `Box<A>` and `Container<A>` are distinct declarations with identical structure `THEN` assigning `Functor<Box>` to `Functor<Container>` `SHALL` fail.
3. `WHEN` relating two deferred applications `F<A>` and `G<B>` `THEN` the relater `SHALL` succeed only if `F == G` and their type arguments are related.

<a id="r6-exact-arity-constructor-inference"></a>
### R6. Constructor Inference
**User Story:** As a developer, I want `lift(ArrayFunctor, f)`, `extract(option)`, and `extract(either)` to infer `F` and its open arguments automatically.

1. `WHEN` inferring a constructor parameter `F` (arity `k`) from a constructor argument position (e.g., `Functor<F>` against `Functor<Array>`) `AND` source has arity `k` `THEN` the checker `SHALL` record source as an inference candidate for `F`.
2. `WHEN` inferring from a deferred application `F<T_0, ..., T_{k-1}>` against an instantiated class, interface, array, or alias whose local type argument count equals `k` `THEN` the checker `SHALL` infer `F` as the source's constructor and recursively infer `T_i` from source's `i`-th type argument (supporting nesting like `F<G<A>>`).
3. `WHEN` the source has fewer than `k` local arguments after applying defaults `THEN` the checker `SHALL NOT` infer the constructor or its arguments from that site. `WHEN` it has more than `k` `THEN` the checker `SHALL` use the layout supplied by stronger constructor evidence. Without such evidence, it `SHALL` fix the leading arguments and leave the last `k` positions open. For example, `Either<string, number>` against `F<A>` gives `F = Either<string, _>` and `A = number`. See [partial constructor inference](higher-kinded-types-inference.md) for priority, variance, and inherited evidence.

### R7. Partial Application
**User Story:** As a developer, I want to partially apply multi-arity constructors (`Monad<Either<string, _>>`) to fit lower-arity parameters.

1. `WHEN` `experimentalHigherKindedTypes` is `true` `AND` a type reference in a constructor-expected position contains one or more `_` arguments `THEN` the checker `SHALL` resolve it as a partially applied constructor whose arity equals the count of `_` slots.
2. `WHEN` resolving a partial application `THEN` the checker `SHALL` check each fixed argument against its declared type parameter constraint on the target.
3. `WHEN` a partially applied constructor is applied to `k` arguments `THEN` the checker `SHALL` fill the `_` slots in left-to-right order with those arguments and instantiate the target.
4. `WHEN` `_` is written in a non-constructor type position `THEN` the checker `SHALL` preserve normal symbol lookup (no placeholder behavior).
5. `WHEN` relating two partial applications (e.g., `Either<string, _>` vs `Either<number, _>`) `THEN` the relater `SHALL` compare target symbol, placeholder positions, and fixed arguments.

### R8. Native `.d.ts` Declaration Emit
**User Story:** As a tsplus library author, I want emitted `.d.ts` files to preserve native HKT signatures for downstream tsplus consumers.

1. `WHEN` declaration emit serializes declarations or inferred types containing kind parameters, constructors, partial applications, or deferred applications `THEN` `NodeBuilder` and the printer `SHALL` emit valid native HKT syntax (`F<_>`, `Either<string, _>`, `F<A>`).

### R9. tsplus Feature Integration
**User Story:** As a tsplus user, I want `Do`, fluent extensions, operators, union unification, and derivation to work with HKT signatures.

1. `WHEN` resolving tsplus member/operator/Do/unification tags on a concrete `TypeConstructorType` or `TypeApplicationType` `THEN` `collectTsPlusRelevantSymbols` `SHALL` extract the underlying target symbol (and permit `"global"` tags for deferred `F<A>`).
2. `WHEN` `tsPlusDoBound`, `instantiateTsPlusOperation`, and `unifyTsPlusUnion` run inference `THEN` constructor `TypeParameter` inferences `SHALL` be preserved through `getSignatureInstantiation`.
3. `WHEN` tsplus derivation matches a rule targeting `Functor<F>` or `F<A>` `THEN` derivation `SHALL` match concrete constructor arguments and instantiate the derived expression with the inferred constructor.

### R10. Minimal LSP Plumbing
**User Story:** As an editor user, I want HKT files to parse cleanly and show accurate HKT types in hover and signature help.

1. `WHEN` the LSP project layer creates `ast.SourceFileParseOptions` `THEN` it `SHALL` populate `HigherKindedTypes` from `CompilerOptions.ExperimentalHigherKindedTypes.IsTrue()`.
2. `WHEN` an HKT file is opened with `experimentalHigherKindedTypes: true` `THEN` the LSP `SHALL` parse without false syntax errors and render HKT types in hover and signature help via `NodeBuilder`.

---

## 2. Design

### Overview & Architecture

Keep the diff minimal by extending existing compiler structures instead of building a parallel kind system:

```mermaid
flowchart LR
  Opts["CompilerOptions\nexperimentalHigherKindedTypes"] --> ParseOpts["ast.SourceFileParseOptions\nHigherKindedTypes bool"]
  ParseOpts --> Parser["parser.go\nparseTypeParameter"]
  Parser --> AST["TypeParameterDeclaration\n+KindParameters"]
  AST --> Checker["checker.go / types.go\nTypeConstructorType\nTypeApplicationType"]
  Checker --> Relater["relater.go\nNominal identity"]
  Checker --> Infer["inference.go\nExact and partial matches"]
  Checker --> TsPlus["tsplus_*.go\nSymbols & inference"]
  Checker --> Emit["nodebuilderimpl.go / printer.go\nNative .d.ts & hover"]
  ParseOpts -.-> LSP["LSP project layer"]
```

### Data Models

#### 1. Compiler & Parse Options
- `core.CompilerOptions`: add `ExperimentalHigherKindedTypes core.Tristate` via `tools/scripts/tsc/generate-options.ts`.
- `ast.SourceFileParseOptions` ([parseoptions.go](../../../tsc/internal/ast/parseoptions.go#L8-L12)): add `HigherKindedTypes bool`.

#### 2. AST (`tools/scripts/tsc/ast.json` -> `tsc/internal/ast/ast_generated.go`)
- Add optional `KindParameters *TypeParameterList` to `TypeParameterDeclaration`.
- Each kind parameter is a standard `TypeParameterDeclaration` with `Name: Identifier("_")`, optional `Constraint`, nil `DefaultType`. No new `ast.Kind` is added.

#### 3. Checker Types ([types.go](../../../tsc/internal/checker/types.go))
- `TypeFlags`:
  - `TypeFlagsHigherKinded = TypeFlagsReserved3` (`1 << 31`).
  - Include `TypeFlagsHigherKinded` in `TypeFlagsInstantiableNonPrimitive` (so `isGenericType` and instantiation walkers visit them automatically).
  - Add `{TypeFlagsHigherKinded, "HigherKinded"}` to `typeFlagNames`.
- `typeKind`: add `typeKindTypeConstructor` and `typeKindTypeApplication`.
- `TypeParameter` ([types.go](../../../tsc/internal/checker/types.go#L1510-L1526)): add `kindParameters []*Type`. Helper `isConstructorTypeParameter(t *Type) bool`.
- New structs:
  ```go
  type TypeConstructorType struct {
      Type
      targetSymbol   *ast.Symbol // resolved class, interface, or type alias symbol
      fixedArguments []*Type     // nil for bare constructor; len == target arity with nil at '_' slots for partial
      arity          int         // open slot count
  }

  type TypeApplicationType struct {
      Type
      target        *Type   // constructor TypeParameter (or unresolved TypeConstructorType)
      typeArguments []*Type // len == target arity
  }
  ```
- Separate cache map on `Checker` (or link field) for constructor-mode `TypeNode` resolution so `getTypeConstructorFromTypeNode(node)` never collides with `typeNodeLinks.resolvedType`.

### Key Decisions

#### Decision 1: Reuse `TypeParameterDeclaration` and `TypeReferenceNode` instead of new AST kinds
- **Context:** Need AST representation for `F<_ extends C>` and `Either<string, _>`.
- **Options:** (1) Add `KindParameter` and `TypePlaceholder` AST node kinds across Go + TS encoder + visitors. (2) Reuse `TypeParameterDeclaration` inside `KindParameters` and parse `_` in type arguments as a regular `TypeReferenceNode`.
- **Decision:** Option 2.
- **Rationale:** Avoids touching AST visitors, encoder tables, and unrelated parser paths. `_` is only treated as a placeholder when the checker is in constructor-expected mode.

#### Decision 2: Use `TypeFlagsReserved3` (`1 << 31`) instead of widening `TypeFlags` to `uint64`
- **Context:** `TypeFlags` is `uint32` with 1 bit left (`TypeFlagsReserved3`).
- **Options:** (1) Widen `TypeFlags` to `uint64`. (2) Use `TypeFlagsReserved3` for both new types and distinguish them via `t.kind`.
- **Decision:** Option 2.
- **Rationale:** Zero ripple across hundreds of flag masks and keeps upstream rebases clean. (Shortcut: `shortcut: uses last TypeFlags bit; widen to uint64 if upstream claims bit 31`.)

#### Decision 3: Nominal constructor identity and partial inference
- **Context:** A source with more arguments than the target needs can match several partial applications.
- **Decision:** Compare constructors by declaration identity. Match equal arities directly. For partial matches, follow the authoritative [constructor inference specification](higher-kinded-types-inference.md).
- **Rationale:** Stronger evidence can identify which slots to leave open. Without it, leaving the trailing slots open gives a predictable result.

### Components & Interfaces

1. **Parser ([parser.go](../../../tsc/internal/parser/parser.go#L3380-L3414))**:
   - In `parseTypeParameter`, if `p.opts.HigherKindedTypes && p.token() == ast.KindLessThanToken`, call `parseBracketedList(PCTypeParameters, (*Parser).parseKindParameter, ast.KindLessThanToken, ast.KindGreaterThanToken)`.
   - `parseKindParameter` expects identifier `_` (reports error on other identifiers and recovers), optional `extends Type`, returns `NewTypeParameterDeclaration(nil, name, constraint, nil, nil, nil)`.
2. **Contextual Resolution ([checker.go](../../../tsc/internal/checker/checker.go#L23979-L24720))**:
   - Add `getTypeConstructorFromTypeNode(node *ast.Node) *Type` (cached separately from `getTypeFromTypeNode`).
   - Where type arguments are resolved for class/interface/alias references and call signatures, check if the corresponding target `TypeParameter` has `len(kindParameters) > 0`; if so, resolve via `getTypeConstructorFromTypeNode`.
   - For a `TypeReferenceNode`:
     - If symbol is a constructor `TypeParameter` and no type arguments: return it directly.
     - If no type arguments and symbol is a generic class/interface/alias: return cached `TypeConstructorType{targetSymbol, nil, len(localTypeParams)}`.
     - If type arguments include `_` identifiers (only when `experimentalHigherKindedTypes` is true): resolve non-`_` args normally, leave `_` as `nil`, validate fixed args against target parameter constraints, return cached `TypeConstructorType{targetSymbol, fixedArgs, openCount}`.
   - In `getTypeFromTypeReference`, when symbol is a constructor `TypeParameter` with type arguments: validate arity and kind constraints, return cached `TypeApplicationType`.
3. **Instantiation ([checker.go](../../../tsc/internal/checker/checker.go#L23161-L23235))**:
   - In `instantiateTypeWorker`, handle `TypeFlagsHigherKinded`:
     - `TypeConstructorType`: instantiate non-nil `fixedArguments` with mapper `m`; return cached `TypeConstructorType`.
     - `TypeApplicationType`: instantiate `target` and `typeArguments`. If `newTarget` is still a constructor `TypeParameter`, return cached `TypeApplicationType`. If `newTarget` is a `TypeConstructorType`, merge `fixedArguments` (filling `nil` slots in order with `newTypeArguments`) and apply to `targetSymbol` via `createTypeReferenceEx` (class/interface) or `getTypeAliasInstantiation` (alias), reusing existing recursion depth guards.
4. **Kind Constraints & Nominal Relation ([checker.go](../../../tsc/internal/checker/checker.go), [relater.go](../../../tsc/internal/checker/relater.go))**:
   - In `checkTypeArgumentConstraints`: when parameter `F` has `kindParameters`, check `arg.arity == len(F.kindParameters)` and contravariantly check `isTypeAssignableTo(kindConstraint_i, targetParamConstraint_i)` for each open slot `i` (omitted constraint -> `unknownType`).
   - In `relater.go`:
     - `TypeConstructorType` vs `TypeConstructorType`: require `resolveAlias(s.targetSymbol) == resolveAlias(t.targetSymbol)`, matching `nil` slot positions, and related fixed arguments (using target parameter variance or identity).
     - `TypeApplicationType` vs `TypeApplicationType`: require `s.target == t.target` and related `typeArguments`.
5. **Inference ([inference.go](../../../tsc/internal/checker/inference.go#L712-L725))**:
   - In `inferFromTypes`: if target is a constructor `TypeParameter` and source is a `TypeConstructorType` or constructor `TypeParameter` of equal arity, add source as inference candidate.
   - In `inferFromTypes` / `inferFromObjectTypes`: if target is `TypeApplicationType` (`F<T_0, ..., T_{k-1}>`) and source is an instantiated `TypeReference` (including `Array`) or aliased type whose local type argument count equals `k`, infer `F := TypeConstructorType(sourceTarget)` and recursively infer `T_i` from `sourceArgs[i]`. If the source has fewer arguments, skip the site. If it has more, record a partial match and resolve its open slots using the [constructor inference rules](higher-kinded-types-inference.md). Process nested sites until none remain.
6. **Emit, Print & LSP ([nodebuilderimpl.go](../../../tsc/internal/checker/nodebuilderimpl.go), `printer.go`, LSP `project/`)**:
   - `typeToTypeNode`: serialize `TypeConstructorType` (bare symbol name or symbol name with `_` for `nil` slots) and `TypeApplicationType` (`F<A, B>`).
   - `typeParameterToDeclaration` + `printer.go` (`visitTypeParameterDeclaration`) + declaration transformer: preserve `KindParameters`.
   - Wire `HigherKindedTypes: options.ExperimentalHigherKindedTypes.IsTrue()` in every `SourceFileParseOptions` builder in `compiler/program.go` and LSP `project/`.
7. **tsplus Integration (`tsplus_members.go`, `tsplus_operators.go`, `tsplus_do.go`, `tsplus_unification.go`, derivation)**:
   - `collectTsPlusRelevantSymbols`: unwrap `TypeConstructorType` (`targetSymbol`) and concrete `TypeApplicationType`; keep `"global"` fallback for deferred `F<A>`.
   - Verify `newInferenceContext` + `getInferredTypes` + `getSignatureInstantiation` in `tsPlusDoBound`, `instantiateTsPlusOperation`, and `unifyTsPlusUnion` do not discard constructor candidates.
   - Derivation: allow rule matching on `Functor<F>` / `F<A>` to bind `TypeConstructorType` and instantiate derived expressions.

### Error Handling & Diagnostics

Add focused diagnostic messages via `npx hereby generate:diagnostics` (and reuse existing TS diagnostics where they already fit):
- Kind parameter syntax error (invalid name/token inside `<...>` when flag is on).
- Kind arity mismatch: constructor `C` takes `m` type argument(s), but kind parameter `F` expects `k`.
- Kind constraint mismatch: constructor `C`'s parameter constraint `P` is not compatible with kind parameter constraint `K`.
- Invalid partial application: fixed argument fails target constraint, or all arguments are concrete / no `_` slots when expected arity > 0.

### Testing Strategy

Follow the repo's golden/baseline workflow (`tsc/testdata/tests/cases/compiler/` + `go -C ./tsc test -run='TestLocal/<name>' ./internal/testrunner` + `npx hereby baseline-accept`), plus one Go LSP unit test for parse + hover/signature help. Every stage gets a minimal test before/with its implementation.

---

## 3. Implementation Tasks

Work on a dedicated feature branch created from `431a8efa63` (`docs(tsplus): document upstream rebase workflow and link from AGENTS.md`), which is the commit immediately before `e4480041c7` (`chore: replace microsoft branding and process`) and `eb84121010` (`chore: rename Go modules to github.com/0x706b/tsplus`). Per [rebasing.md](../rebasing.md), all functional commits stay below those two tip commits and use the upstream Go module paths (`github.com/microsoft/TypeScript/tsc` and `github.com/microsoft/TypeScript/tools`).

- [ ] 0. **Branch Setup**
  - [ ] 0.1 Create and switch to the feature branch from `431a8efa63`: `git checkout -b feat/higher-kinded-types 431a8efa63`.

- [ ] 1. **Options, AST, Parser, and Plumbing**
  - [ ] 1.1 Add `experimentalHigherKindedTypes` option to `tools/scripts/tsc/generate-options.ts` inputs and `KindParameters *TypeParameterList` to `TypeParameterDeclaration` in `tools/scripts/tsc/ast.json`; run `npx hereby generate`.
    - _Requirements: R1.3, R2.1_
  - [ ] 1.2 Add `HigherKindedTypes bool` to `ast.SourceFileParseOptions` ([parseoptions.go](../../../tsc/internal/ast/parseoptions.go)) and wire it in `tsc/internal/compiler/program.go` and LSP `project/` parse-option builders.
    - _Requirements: R1.1, R1.3, R10.1_
  - [ ] 1.3 Implement `KindParameters` parsing in `parseTypeParameter` ([parser.go](../../../tsc/internal/parser/parser.go#L3380-L3414)) gated by `p.opts.HigherKindedTypes`, plus printer and declaration transformer support for `KindParameters`. Add flag-off negative parser test.
    - _Requirements: R1.1, R1.2, R2.1, R2.2, R2.3_

- [ ] 2. **Stage 1: Core Checker Representation, Unary HKTs, and Native `.d.ts` Emit**
  - [ ] 2.1 Add `TypeFlagsHigherKinded`, `typeKindTypeConstructor`, `typeKindTypeApplication`, `TypeConstructorType`, `TypeApplicationType`, and `TypeParameter.kindParameters` in [types.go](../../../tsc/internal/checker/types.go); add HKT diagnostics via `npx hereby generate:diagnostics`.
    - _Requirements: R3.1, R3.4, R4.1_
  - [ ] 2.2 Implement constructor-mode resolution (`getTypeConstructorFromTypeNode` with separate cache), `F<A>` deferred application in `getTypeFromTypeReference`, and `instantiateTypeWorker` substitution for classes, interfaces, and type aliases in [checker.go](../../../tsc/internal/checker/checker.go).
    - _Requirements: R3.1, R3.2, R3.3, R3.4, R3.5, R3.6_
  - [ ] 2.3 Teach `NodeBuilder` ([nodebuilderimpl.go](../../../tsc/internal/checker/nodebuilderimpl.go)) to serialize `KindParameters`, `TypeConstructorType`, and `TypeApplicationType`. Add Stage 1 compiler tests (`Apply<Box, number>`, `Apply<Array, string>`, `Functor<Box>` method inference, bare `Box<A = string>` preservation, `.d.ts` emit).
    - _Requirements: R3.2, R3.5, R8.1_

- [ ] 3. **Stage 2: Multi-Arity, Contravariant Kind Constraints, and Nominal Identity**
  - [ ] 3.1 Implement arity checking and contravariant kind constraint checking in `checkTypeArgumentConstraints` ([checker.go](../../../tsc/internal/checker/checker.go)).
    - _Requirements: R4.1, R4.2, R4.3, R4.4_
  - [ ] 3.2 Implement nominal constructor and deferred-application relation in [relater.go](../../../tsc/internal/checker/relater.go). Add Stage 2 compiler tests (`Bifunctor<Either>`, `F<_ extends number>` accept/reject, `Functor<Box>` vs `Functor<Container>` rejection).
    - _Requirements: R5.1, R5.2, R5.3_

- [ ] 4. **Stage 3: Constructor Inference**
  - [ ] 4.1 Extend `inferFromTypes` and `inferFromObjectTypes` ([inference.go](../../../tsc/internal/checker/inference.go)) for direct constructor-parameter matches and exact or partial `TypeApplicationType` matches.
    - _Requirements: R6.1, R6.2, R6.3_
  - [ ] 4.2 Add Stage 3 compiler tests (`lift(ArrayFunctor, ...)`, `extract(option)`, `F<G<A>>` nested inference, and `Either<string, number>` against `F<A>` inferring `F = Either<string, _>` and `A = number`).
    - _Requirements: R6.1, R6.2, R6.3_

- [ ] 5. **Stage 4: Partial Application**
  - [ ] 5.1 Support `_` placeholder slots in `getTypeConstructorFromTypeNode`, fixed-argument constraint checking, slot-merging in `instantiateTypeWorker`, nominal comparison in `relater.go`, and `_` emission in `nodebuilderimpl.go`.
    - _Requirements: R7.1, R7.2, R7.3, R7.4, R7.5, R8.1_
  - [ ] 5.2 Add Stage 4 compiler tests (`Monad<Either<string, _>>`, multiple placeholders, fixed-arg constraint error, `Either<string, _>` vs `Either<number, _>`, `_` outside constructor position).
    - _Requirements: R7.1, R7.2, R7.3, R7.4, R7.5_

- [ ] 6. **tsplus Integration, LSP Test, and Full Validation**
  - [ ] 6.1 Update `collectTsPlusRelevantSymbols` / `TsPlusRelevantTags` ([tsplus_members.go](../../../tsc/internal/checker/tsplus_members.go)), verify inference retention in `tsplus_do.go`, `tsplus_operators.go`, `tsplus_unification.go`, and extend derivation rule matching for `TypeConstructorType`/`TypeApplicationType`. Add tsplus integration compiler tests.
    - _Requirements: R9.1, R9.2, R9.3_
  - [ ] 6.2 Add a Go LSP unit test verifying parse, hover, and signature help on an HKT file with `experimentalHigherKindedTypes: true`.
    - _Requirements: R10.1, R10.2_
  - [ ] 6.3 Run `npx hereby check:format`, `npx hereby lint`, and `npx hereby test`; accept reviewed baselines with `npx hereby baseline-accept` and confirm zero diffs on existing tests.
    - _Requirements: R1.2_
