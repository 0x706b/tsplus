# Spec: Separate Higher-Kinded Types Implementation from Upstream TypeScript

## 1. Goal and scope

This specification defines a behavior-preserving refactor of the experimental higher-kinded types (HKT) implementation so that HKT logic lives in dedicated `hkt*.go` files and existing `tsplus` files rather than inline inside upstream TypeScript files. Separating fork logic from upstream files reduces merge conflicts when rebasing onto `upstream/main` (see [rebasing.md](../rebasing.md)).

The agreed scope covers:

1. Removing the obsolete `SourceFileParseOptions.HigherKindedTypes` field and its binary AST wire-format bit (`4`), passing the HKT flag directly to `parser.ExtractTsPlusAnnotations` from `compiler/tsplus.go`.
2. Reverting upstream files that only carried `HigherKindedTypes` or obsolete pre-`Kind` syntax tests (`ast/parseoptions.go`, `api/encoder/encoder.go`, `api/encoder/decoder.go`, `api/encoder/decoder_test.go`, `api/session.go`, `astnav/tokens_test.go`, `compiler/fileloader.go`, `ls/sourcedefinition.go`) plus `checker/exports.go`.
3. Grouping the nine HKT fields on `Checker` into a single `hkt hktState` field and adding a single `func (c *Checker) hktEnabled() bool` helper.
4. Moving standalone HKT methods and inline HKT blocks out of `checker/checker.go`, `checker/inference.go`, `checker/relater.go`, `checker/nodecopy.go`, `checker/nodebuilderimpl.go`, `checker/mapper.go`, and `ls/hover.go` into domain-split files (`checker/hkt.go`, `checker/hkt_inference.go`, `checker/hkt_relater.go`, `checker/hkt_nodebuilder.go`, and `ls/tsplus_display.go`), leaving minimal hooks in upstream files.
5. Folding the `unifyHigherKindedUnion` call inside `unifyTsPlusUnion` in `checker/tsplus_unification.go`.

Explicit exclusions:

- No changes to HKT semantics, diagnostics, type-checking rules, or emitted JS/DTS output.
- No changes to `InferencePriority` bit positions in `checker/checker.go`.
- No changes to `getSymbolFromImportTypeNode` in `checker/checker.go`.
- No changes to `checker/types.go` flags or struct layouts.
- No changes to the `@@` annotation prefix commits (`parser/jsdoc.go`, `parser/parser.go`, `scanner/scanner.go`).
- No changes to `checker/checker_test.go` (`TestPartialConstructorVariance` remains untouched unless separately requested).

## 2. Phase 1: Requirements

### R1. Remove `SourceFileParseOptions.HigherKindedTypes`

As a fork maintainer, I want to remove the unused HKT parse option so that `ast`, `api/encoder`, `api/session`, `compiler/fileloader`, and `ls/sourcedefinition` stay identical to upstream and do not occupy bit `4` of the binary AST parse-options bitmask.

1. WHEN a source file is parsed or serialized through `api/encoder` or `api/session` THEN the system SHALL NOT read, write, or store `HigherKindedTypes` on `SourceFileParseOptions`.
2. WHEN `compiler.Program.getTsPlusSourceAnnotations` extracts tsplus annotations THEN it SHALL pass `p.Options().ExperimentalHigherKindedTypes.IsTrue()` to `parser.ExtractTsPlusAnnotations`.
3. WHEN `parser.ExtractTsPlusAnnotations` runs with `hkt == true` on a top-level generic function declaration annotated with `/** @@ implicit */` THEN it SHALL record `tsplus.AnnotationImplicit`.
4. WHEN `parser.ExtractTsPlusAnnotations` runs with `hkt == false` on the same declaration THEN it SHALL NOT record `tsplus.AnnotationImplicit`.
5. WHEN comparing against `upstream/main` (base `431a8efa63`) THEN `ast/parseoptions.go`, `api/encoder/encoder.go`, `api/encoder/decoder.go`, `api/encoder/decoder_test.go`, `api/session.go`, `astnav/tokens_test.go`, `compiler/fileloader.go`, and `ls/sourcedefinition.go` SHALL have zero HKT diff lines.

### R2. Isolate `Checker` HKT state and `checker.go` helpers

As a fork maintainer, I want `Checker` HKT state and helper logic isolated in `checker/hkt.go` so that `checker.go` has minimal merge surface.

1. WHEN `Checker` is declared in `checker/checker.go` THEN all nine HKT fields (`typeConstructorTypes`, `hasQuantifiedConstructors`, `quantifiedParameters`, `quantifiedInvocations`, `typeApplicationTypes`, `unifyingHigherKindedUnions`, `typeConstructorNodeTypes`, `typeConstructorTypeArena`, `typeApplicationTypeArena`) SHALL live inside a single `hkt hktState` field defined in `checker/hkt.go`.
2. WHEN HKT hooks check whether higher-kinded types are enabled THEN they SHALL call `c.hktEnabled()`, which guards `c.compilerOptions != nil && c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()`.
3. WHEN `checker/exports.go` is compared against `upstream/main` THEN it SHALL have zero HKT diff lines; `GetKindSlotVariance` and `GetKindParametersOfTypeParameter` SHALL live in `checker/hkt.go`.
4. WHEN `checker/checker.go` checks type parameters, type references, merged type-parameter identity, failed call constructor arguments, quantified member lifting, or HKT alias attachment THEN `checker.go` SHALL delegate the HKT logic to helper methods in `checker/hkt.go`.
5. WHEN `getUnionTypeFromSortedListEx` runs union unification THEN `checker.go` SHALL keep a single `t = c.unifyTsPlusUnion(t)` call, and `unifyTsPlusUnion` in `checker/tsplus_unification.go` SHALL run `c.unifyHigherKindedUnion(union)` whenever `c.hktEnabled()` is true, including when `TsPlusEnabled` is false (`!c.tsPlus.registryReady`).

### R3. Isolate HKT inference helpers

As a fork maintainer, I want standalone HKT inference helpers out of upstream `inference.go` and `mapper.go` so that upstream inference changes rebase cleanly.

1. WHEN `checker/hkt_inference.go` is created THEN it SHALL hold `partialInferenceSite`, `matchesConstructorParameterArity`, `matchingConstructorLayout`, `sameConstructorTarget`, `constructorVariances`, `inferFromTypeConstructors`, `inferFromTypeApplication`, `resolvePartialSites`, `hasConstructorArgument`, `instantiatedBaseFor`, `matchingConcreteConstructorArguments`, `compatibleConstructorSlots`, `mergeAppliedConstructorCandidates`, `mergeConstructorCandidates`, and `mapPartialHigherKindedInference`.
2. WHEN `checker/inference.go` performs HKT inference THEN it SHALL only contain small hook calls (1–5 lines each) and SHALL NOT import `collections` for HKT.
3. WHEN `InferenceTypeMapper.Map` in `checker/mapper.go` encounters an unfixed inference with HKT enabled THEN it SHALL delegate partial-site resolution to `mapPartialHigherKindedInference` in `checker/hkt_inference.go`.

### R4. Isolate HKT type-relation helpers

As a fork maintainer, I want HKT relation logic out of upstream `relater.go` so that `structuredTypeRelatedToWorker` and related functions stay easy to rebase.

1. WHEN `checker/hkt_relater.go` is created THEN it SHALL hold `areInstantiatedConstructorsValid`, `shouldFallbackForConcreteConstructors`, `higherKindedTypeRelatedTo`, `checkQuantifiedAnonymousRelation`, `relateHigherKindedBaseType`, `acceptsQuantifiedSlot`, and `specializeQuantifiedConstructor`.
2. WHEN `checker/relater.go` checks HKT assignability, variance fallback, quantified specialization, or signature instantiation validity THEN it SHALL delegate to these helpers through 1–4 line hooks.

### R5. Isolate HKT node-building and AST-copying helpers

As a fork maintainer, I want HKT declaration-emit and type-printing helpers out of upstream `nodecopy.go` and `nodebuilderimpl.go`.

1. WHEN `checker/hkt_nodebuilder.go` is created THEN it SHALL hold `kindConstraintToTypeNode`, `higherKindedTypeToTypeNode`, `walkHigherKindedNodeForExpandability`, `walkConstructorArgForExpandability`, `visitConstructorTypeArgument`, `visitTypeReferenceArguments`, and `visitHigherKindedTypeParameter`.
2. WHEN `checker/nodecopy.go` and `checker/nodebuilderimpl.go` handle HKT nodes or types THEN they SHALL delegate to these helpers through 1–4 line hooks while preserving exact `nonLocalNode` and `recoveryBoundary` behavior.

### R6. Isolate HKT hover formatting

As a fork maintainer, I want HKT hover formatting in the existing `ls/tsplus_display.go` file rather than inline in `ls/hover.go`.

1. WHEN `ls/hover.go` formats `Kind<...>` constraints for type parameters THEN it SHALL call a helper in `ls/tsplus_display.go` instead of defining `writeKindConstraint` inline in `ls/hover.go`.

### R7. Zero behavior regression

As a user of tsplus and TypeScript, I want all existing compiler, language-server, tsplus, and API behavior to remain unchanged.

1. WHEN the full validation suite (`npx hereby validate --api`) runs THEN all tests SHALL pass with zero baseline diffs.
2. WHEN formatting and linting (`npx hereby check:format`, `npx hereby lint`) run THEN both SHALL pass with zero errors.

## 3. Phase 2: Technical design

### Overview

Go packages allow methods on `*Checker`, `*Relater`, and `*NodeBuilderImpl` to live in any file in `package checker`. This refactor splits HKT methods by compiler domain into four checker files (`hkt.go`, `hkt_inference.go`, `hkt_relater.go`, `hkt_nodebuilder.go`), moves the hover formatter into `ls/tsplus_display.go`, and replaces the obsolete `SourceFileParseOptions.HigherKindedTypes` plumbing with a direct `hkt bool` parameter to `parser.ExtractTsPlusAnnotations`.

### Architecture and file layout

Paths below are relative to `tsc/internal/`:

| File | Action | Responsibility |
|---|---|---|
| `ast/parseoptions.go` | Revert HKT diff | Remove `HigherKindedTypes bool` |
| `api/encoder/encoder.go` | Revert HKT diff | Remove `parseOpts |= 4` |
| `api/encoder/decoder.go` | Revert HKT diff | Remove `parseOpts & 4 != 0` |
| `api/encoder/decoder_test.go` | Revert HKT diff | Remove `TestDecodeV10TypeParameters` |
| `api/session.go` | Revert HKT diff | Remove `parseOptionsKey` bit `4` |
| `astnav/tokens_test.go` | Revert HKT diff | Remove `TestKindParameterAndDefaultPositions` |
| `compiler/fileloader.go` | Revert HKT diff | Remove `HigherKindedTypes` wiring |
| `ls/sourcedefinition.go` | Revert HKT diff | Remove `HigherKindedTypes` wiring |
| `checker/exports.go` | Revert HKT diff | Move HKT getters to `checker/hkt.go` |
| `parser/tsplus.go` | Update | Add `hkt bool` to `ExtractTsPlusAnnotations` |
| `compiler/tsplus.go` | Update | Pass `p.Options().ExperimentalHigherKindedTypes.IsTrue()` |
| `checker/hkt.go` | Update | Add `hktState`, `hktEnabled()`, `exports.go` getters, and `checker.go` helpers |
| `checker/hkt_inference.go` | Create | Hold HKT inference helpers + `mapper.go` partial-site helper |
| `checker/hkt_relater.go` | Create | Hold HKT `*Relater` and signature-validation helpers |
| `checker/hkt_nodebuilder.go` | Create | Hold HKT `*NodeBuilderImpl` helpers for `nodecopy.go` and `nodebuilderimpl.go` |
| `checker/tsplus_unification.go` | Update | Run `unifyHigherKindedUnion` before `!c.tsPlus.registryReady` |
| `ls/tsplus_display.go` | Update | Hold `writeKindConstraint` helper called from `ls/hover.go` |

### Components and interfaces

#### 1. `parser.ExtractTsPlusAnnotations` (R1)

Change the signature in `parser/tsplus.go`:

```go
func ExtractTsPlusAnnotations(file *ast.SourceFile, enabled bool, hkt bool) ([]tsplus.Annotation, []*ast.Diagnostic)
```

Store `hkt bool` on `tsPlusExtractor` and replace `e.file.ParseOptions().HigherKindedTypes` at `parser/tsplus.go:247` with `e.hkt`. Update `compiler/tsplus.go:32` to call:

```go
records, diagnostics := parser.ExtractTsPlusAnnotations(file, true, p.Options().ExperimentalHigherKindedTypes.IsTrue())
```

Update test callers in `parser/tsplus_test.go`, `checker/tsplus_registry_test.go`, and `tsplus/declaration_index_test.go` (passing `false` by default, and `true` in the HKT implicit-factory test in `parser/tsplus_test.go`).

#### 2. `hktState` and `hktEnabled()` (R2)

Define `hktState` in `checker/hkt.go`:

```go
type hktState struct {
	typeConstructorTypes       map[CacheHashKey]*Type
	hasQuantifiedConstructors  bool
	quantifiedParameters       map[[2]TypeId]*Type
	quantifiedInvocations      map[*ast.Node]string
	typeApplicationTypes       map[CacheHashKey]*Type
	unifyingHigherKindedUnions collections.Set[*Type]
	typeConstructorNodeTypes   map[*ast.Node]*Type
	typeConstructorTypeArena   core.Arena[TypeConstructorType]
	typeApplicationTypeArena   core.Arena[TypeApplicationType]
}

func (c *Checker) hktEnabled() bool {
	return c.compilerOptions != nil && c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()
}
```

Replace the nine HKT fields on `Checker` in `checker/checker.go` with `hkt hktState`.

Extract the following methods from `checker/checker.go` into `checker/hkt.go`:

- `liftQuantifiedMembers(t *Type, args, bases []*Type)`
- `signatureUsesQuantifiedParameter(sig *Signature, p *Type) bool`
- `checkReferenceArgumentNodes(node *ast.Node)`
- `checkKindConstraintNode(constraint *ast.Node) bool` (called in `checkTypeParameter`)
- `checkHigherKindedTypeParameterDefault(defaultType *ast.Node, typeParameter *Type) bool` (called in `checkTypeParameter`)
- `checkFailedTypeReferenceConstructors(node *ast.Node, t *Type)` (called in `checkTypeReferenceOrImport`)
- `areKindConstraintsIdentical(source *ast.Node, target *Type) (identical bool, isKind bool)` (called in `areTypeParametersIdentical`)
- `checkFailedCallConstructorTypeArguments(s *CallState)` (called in `resolveCall`)
- `attachHigherKindedAlias(result *Type, alias *TypeAlias) *Type` (called in `instantiateTypeWithAlias`)
- `GetKindSlotVariance(t *Type) VarianceFlags` and `GetKindParametersOfTypeParameter(t *Type) []*Type` (moved from `checker/exports.go`)

In `checker/tsplus_unification.go`, update `unifyTsPlusUnion`:

```go
func (c *Checker) unifyTsPlusUnion(union *Type) *Type {
	if c.hktEnabled() {
		union = c.unifyHigherKindedUnion(union)
		if union.flags&TypeFlagsUnion == 0 {
			return union
		}
	}
	if !c.tsPlus.registryReady || c.tsPlus.unifying || !c.tsPlus.registry.hasUnifier {
		return union
	}
	...
```

This keeps `checker.go:getUnionTypeFromSortedListEx` to its single `t = c.unifyTsPlusUnion(t)` line while preserving HKT union unification when `TsPlusEnabled` is false.

#### 3. `checker/hkt_inference.go` (R3)

Move verbatim from `checker/inference.go`:

- `partialInferenceSite`
- `matchingConstructorLayout`, `sameConstructorTarget`, `constructorVariances`
- `inferFromTypeConstructors`, `inferFromTypeApplication`, `resolvePartialSites`
- `hasConstructorArgument`, `instantiatedBaseFor`
- `matchingConcreteConstructorArguments`, `compatibleConstructorSlots`
- `mergeAppliedConstructorCandidates`, `mergeConstructorCandidates`

Add `matchesConstructorParameterArity(candidate, target *Type) bool` extracted from `checker/inference.go:185-193` (leaving a 3-line guard and early return in `inferFromTypes`) and `mapPartialHigherKindedInference(n *InferenceContext, index int, fixing bool) (*Type, bool)` extracted from `checker/mapper.go:365-378`. Remove the unused `collections` import from `checker/inference.go`.

#### 4. `checker/hkt_relater.go` (R4)

Move from `checker/relater.go`:

- `areInstantiatedConstructorsValid(sourceTypeParams []*Type, mapper *TypeMapper) bool` (called in `compareSignaturesRelated`)
- `shouldFallbackForConcreteConstructors(sourceTypeArguments, targetTypeArguments []*Type, referenceTarget *Type) bool` (called in `relateVariances`)
- `higherKindedTypeRelatedTo(source, target *Type, reportErrors bool, intersectionState IntersectionState) Ternary` (called at top of `structuredTypeRelatedToWorker`)
- `checkQuantifiedAnonymousRelation(source, target *Type, reportErrors bool) (sourceAlias *TypeAlias, targetAlias *TypeAlias, rejected bool)` (called in `structuredTypeRelatedToWorker`)
- `relateHigherKindedBaseType(source, target *Type, reportErrors bool, intersectionState IntersectionState, saveErrorState errorState, varianceCheckFailed *bool, originalErrorChain **ErrorChain) (Ternary, bool)` (called in `structuredTypeRelatedToWorker`)
- `acceptsQuantifiedSlot(source, target *Type) bool`
- `specializeQuantifiedConstructor(source, target *Type) *Type`

#### 5. `checker/hkt_nodebuilder.go` (R5)

Move from `checker/nodebuilderimpl.go` and `checker/nodecopy.go`:

- `kindConstraintToTypeNode(typeParameter *Type) *ast.TypeNode` (from `typeParameterToDeclarationWithConstraint`)
- `higherKindedTypeToTypeNode(t *Type) *ast.TypeNode` (from `typeToTypeNode`)
- `walkHigherKindedNodeForExpandability(node *ast.Node) bool` and `walkConstructorArgForExpandability(node *ast.Node)` (from `nodecopy.go`)
- `visitConstructorTypeArgument(arg *ast.Node, visitor *ast.NodeVisitor, bound *recoveryBoundary, nonLocalNode bool, trackExistingEntityName func(*ast.Node, *ast.Node) (bool, *ast.Node, *ast.Symbol)) *ast.Node`
- `visitTypeReferenceArguments(node *ast.Node, visitor *ast.NodeVisitor, bound *recoveryBoundary, nonLocalNode bool, trackExistingEntityName func(*ast.Node, *ast.Node) (bool, *ast.Node, *ast.Symbol)) *ast.NodeList`
- `visitHigherKindedTypeParameter(tp *ast.TypeParameterDeclaration, visitor *ast.NodeVisitor, bound *recoveryBoundary, nonLocalNode bool, trackExistingEntityName func(*ast.Node, *ast.Node) (bool, *ast.Node, *ast.Symbol)) (constraint *ast.Node, defaultType *ast.Node)`

Note on `nonLocalNode`: `getExistingNodeTreeVisitor` updates `nonLocalNode` on every visitor entry before invoking `tryVisitTypeReference` or the `IsTypeParameterDeclaration` branch. Passing the current `nonLocalNode` boolean at the call site preserves exact behavior.

#### 6. `ls/tsplus_display.go` (R6)

Move `writeKindConstraint` from `ls/hover.go` to `ls/tsplus_display.go` as a package-level helper:

```go
func writeKindConstraint(c *checker.Checker, dpw *displayPartsWriter, writeType func(*checker.Type, *ast.Node, checker.TypeFormatFlags), kps []*checker.Type, flags checker.TypeFormatFlags)
```

Call `writeKindConstraint(c, dpw, writeTypeClassified, c.GetKindParametersOfTypeParameter(tp), typeFormatFlags)` at both call sites in `ls/hover.go`.

### Decisions

| Decision | Reason |
|---|---|
| Domain-split `hkt_*.go` files (`hkt.go`, `hkt_inference.go`, `hkt_relater.go`, `hkt_nodebuilder.go`) | Keeps each file ~200–500 lines and mirrors the existing `tsplus_*.go` split in `package checker`. |
| Pass `hkt bool` to `parser.ExtractTsPlusAnnotations` instead of keeping `SourceFileParseOptions.HigherKindedTypes` | The parser does not read the flag; removing it reverts six upstream files and frees bit `4` in the AST wire format. |
| Revert both `decoder_test.go` and `tokens_test.go` additions | Both were artifacts of the removed custom `KindParameters` AST field; `Kind<...>` is standard TypeScript syntax covered by existing parser and HKT tests. |
| Keep `hktEnabled()` as a method on `*Checker` | Unifies ~35 option checks and eliminates inconsistent `c.compilerOptions != nil` guards. |

### Error handling and edge cases

- `unifyTsPlusUnion` must check `c.hktEnabled()` and run `c.unifyHigherKindedUnion` before returning early on `!c.tsPlus.registryReady`, so HKT union unification still works when `TsPlusEnabled` is disabled.
- `areKindConstraintsIdentical` must signal both whether the source node had a `Kind<...>` constraint (so `areTypeParametersIdentical` clears `constraintNode` when `isKind == true`) and whether the kind slots matched.
- `checkQuantifiedAnonymousRelation` must preserve the `sourceAlias`/`targetAlias` rewrite when `s == source && sameTemplate && s.Target().alias != nil && !sameAlias`.

### Testing strategy

1. Fast package tests after each logical step:
   `go -C ./tsc test ./internal/parser ./internal/api/encoder ./internal/astnav ./internal/checker ./internal/ls ./internal/tsplustest`
2. Formatting and linting:
   `npx hereby format && npx hereby lint`
3. Full validation including TypeScript API encoder/decoder tests:
   `npx hereby validate --api`
4. Diff audit against `431a8efa63`:
   `git diff --stat 431a8efa63..HEAD -- tsc/internal/` to confirm all nine reverted upstream files no longer appear in the HKT diff.

## 4. Phase 3: Implementation tasks

Work in order. Keep all tasks unchecked until completed and verified.

- [x] 1. Remove `SourceFileParseOptions.HigherKindedTypes` and revert upstream plumbing
  - [x] 1.1 Add `hkt bool` parameter to `parser.ExtractTsPlusAnnotations` in `tsc/internal/parser/tsplus.go`, store it on `tsPlusExtractor`, and replace `e.file.ParseOptions().HigherKindedTypes` with `e.hkt`.
  - [x] 1.2 Update `tsc/internal/compiler/tsplus.go` to pass `p.Options().ExperimentalHigherKindedTypes.IsTrue()`.
  - [x] 1.3 Update test callers of `ExtractTsPlusAnnotations` in `tsc/internal/parser/tsplus_test.go`, `tsc/internal/checker/tsplus_registry_test.go`, and `tsc/internal/tsplus/declaration_index_test.go`.
  - [x] 1.4 Revert HKT changes in `tsc/internal/ast/parseoptions.go`, `tsc/internal/api/encoder/encoder.go`, `tsc/internal/api/encoder/decoder.go`, `tsc/internal/api/encoder/decoder_test.go`, `tsc/internal/api/session.go`, `tsc/internal/astnav/tokens_test.go`, `tsc/internal/compiler/fileloader.go`, and `tsc/internal/ls/sourcedefinition.go`.
  - [x] 1.5 Run `go -C ./tsc test ./internal/parser ./internal/api/encoder ./internal/astnav ./internal/compiler ./internal/ls`.
  - _Requirements: R1.1–R1.5, R7.1._

- [x] 2. Isolate `Checker` HKT state, `exports.go` getters, and `checker.go` helpers
  - [x] 2.1 Add `hktState` and `func (c *Checker) hktEnabled() bool` to `tsc/internal/checker/hkt.go`; replace the nine HKT fields on `Checker` in `tsc/internal/checker/checker.go` with `hkt hktState` and update all references.
  - [x] 2.2 Move `GetKindSlotVariance` and `GetKindParametersOfTypeParameter` from `tsc/internal/checker/exports.go` to `tsc/internal/checker/hkt.go` so `exports.go` has zero HKT diff lines.
  - [x] 2.3 Move `liftQuantifiedMembers`, `signatureUsesQuantifiedParameter`, `checkReferenceArgumentNodes`, and the inline HKT blocks from `checkTypeParameter`, `checkTypeReferenceOrImport`, `areTypeParametersIdentical`, `resolveCall`, and `instantiateTypeWithAlias` into `tsc/internal/checker/hkt.go`, leaving small hooks in `checker.go`.
  - [x] 2.4 Move `unifyHigherKindedUnion` invocation from `checker.go:getUnionTypeFromSortedListEx` into `unifyTsPlusUnion` in `tsc/internal/checker/tsplus_unification.go` (before the `!c.tsPlus.registryReady` check).
  - [x] 2.5 Replace repeated `c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()` checks in `checker` with `c.hktEnabled()`.
  - [x] 2.6 Run `go -C ./tsc test ./internal/checker ./internal/tsplustest`.
  - _Requirements: R2.1–R2.5, R7.1._

- [x] 3. Extract HKT inference helpers to `tsc/internal/checker/hkt_inference.go`
  - [x] 3.1 Create `tsc/internal/checker/hkt_inference.go` and move `partialInferenceSite` and the twelve HKT inference methods out of `tsc/internal/checker/inference.go`.
  - [x] 3.2 Extract the constructor-candidate arity check (`inference.go:185-193`) into `matchesConstructorParameterArity` in `tsc/internal/checker/hkt_inference.go`, remove the unused `collections` import from `tsc/internal/checker/inference.go`, and update hook sites to use `c.hktEnabled()`.
  - [x] 3.3 Extract the partial-site resolution block from `tsc/internal/checker/mapper.go` into `mapPartialHigherKindedInference` in `tsc/internal/checker/hkt_inference.go`.
  - [x] 3.4 Run `go -C ./tsc test ./internal/checker ./internal/tsplustest`.
  - _Requirements: R3.1–R3.3, R7.1._

- [x] 4. Extract HKT relation helpers to `tsc/internal/checker/hkt_relater.go`
  - [x] 4.1 Create `tsc/internal/checker/hkt_relater.go` and move `acceptsQuantifiedSlot`, `specializeQuantifiedConstructor`, and the inline HKT blocks from `compareSignaturesRelated`, `relateVariances`, and `structuredTypeRelatedToWorker` out of `tsc/internal/checker/relater.go`.
  - [x] 4.2 Replace the removed blocks in `tsc/internal/checker/relater.go` with 1–4 line hooks using `r.c.hktEnabled()` / `c.hktEnabled()`.
  - [x] 4.3 Run `go -C ./tsc test ./internal/checker ./internal/tsplustest`.
  - _Requirements: R4.1–R4.2, R7.1._

- [x] 5. Extract HKT node-builder and AST-copying helpers to `tsc/internal/checker/hkt_nodebuilder.go`
  - [x] 5.1 Create `tsc/internal/checker/hkt_nodebuilder.go` and move the HKT blocks from `nodebuilderimpl.go` (`typeParameterToDeclarationWithConstraint`, `typeToTypeNode`) and `nodecopy.go` (`walkNodeForExpandability`, `walkConstructorArgForExpandability`, `visitConstructorTypeArgument`, `visitTypeReferenceArguments`, and the `Kind` constraint/default block in `getExistingNodeTreeVisitor`).
  - [x] 5.2 Replace the removed blocks in `tsc/internal/checker/nodebuilderimpl.go` and `tsc/internal/checker/nodecopy.go` with 1–4 line hooks.
  - [x] 5.3 Run `go -C ./tsc test ./internal/checker ./internal/tsplustest`.
  - _Requirements: R5.1–R5.2, R7.1._

- [x] 6. Extract HKT hover formatting to `tsc/internal/ls/tsplus_display.go`
  - [x] 6.1 Move `writeKindConstraint` from `tsc/internal/ls/hover.go` to `tsc/internal/ls/tsplus_display.go` and call it from both sites in `hover.go`.
  - [x] 6.2 Run `go -C ./tsc test ./internal/ls`.
  - _Requirements: R6.1, R7.1._

- [x] 7. Final validation and diff audit
  - [x] 7.1 Run `npx hereby format` and `npx hereby lint`.
  - [x] 7.2 Run `npx hereby validate --api` and confirm zero test or baseline failures.
  - [x] 7.3 Run `git diff --stat 431a8efa63..HEAD -- tsc/internal/` and confirm all nine reverted upstream files have zero HKT diff lines.
  - _Requirements: R1.5, R2.3, R7.1–R7.2._
