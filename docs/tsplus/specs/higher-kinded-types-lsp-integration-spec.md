# HKT LSP Integration Spec

Status: Draft for review
Feature gate: `experimentalHigherKindedTypes: true`

## Phase 1: Requirements

### User Stories

1. **US-1 (Hover / Quick Info):** As a TypeScript developer using tsplus HKT, I want hovering on `Kind`, `Out`, `In`, `InOut`, `Forall`, `_`, constructor parameters, and deferred applications to show clear, convention-matching quick info so that I can understand HKT syntax without guessing.
2. **US-2 (Semantic Tokens):** As a TypeScript developer using tsplus HKT, I want editors to color HKT markers differently from unresolved identifiers so that kind constraints, variance wrappers, quantified slots, and placeholders are visually distinct.
3. **US-3 (Signature Help and Inlay Hints):** As a TypeScript developer using tsplus HKT, I want signature help and inlay hints to display `Kind<...>`, variance wrappers, `Forall`, and deferred applications consistently so that generic HKT calls remain readable.
4. **US-4 (Completions):** As a TypeScript developer using tsplus HKT, I want HKT markers suggested only in valid contextual positions so that I can write HKT types faster without polluting normal type completions.

### Acceptance Criteria (EARS)

#### Feature Gate and Shadowing (R1)

- **R1.1:** IF `experimentalHigherKindedTypes` is false or unset THEN the language server SHALL preserve standard TypeScript behavior for hover, semantic tokens, signature help, inlay hints, and completions.
- **R1.2:** WHEN an identifier (`Kind`, `Out`, `In`, `InOut`, or `Forall`) resolves to a declared or imported type in scope THEN the language server SHALL treat it as that user symbol and SHALL NOT classify, hover, or suppress completions for it as an HKT marker.

#### Hover and Quick Info (R2)

- **R2.1:** WHEN the user hovers on an unshadowed `Kind` marker in a type-parameter constraint (`Kind<...>`) THEN the language server SHALL return quick info `(type constructor kind) Kind` even when ordinary symbol lookup returns a fallback symbol.
- **R2.2:** WHEN the user hovers on an unshadowed `Out`, `In`, or `InOut` wrapper with a single argument inside a `Kind<...>` constraint THEN the language server SHALL return quick info `(kind variance) Out`, `(kind variance) In`, or `(kind variance) InOut`.
- **R2.3:** WHEN the user hovers on an unshadowed `Forall` marker inside an ordinary-type slot of a partial constructor (including type references, heritage clauses, import types, constructor-parameter defaults, and call/new-expression type arguments) THEN the language server SHALL return quick info `(quantified type parameter) Forall`.
- **R2.4:** WHEN the user hovers on a `_` placeholder inside a `Kind<...>` constraint or an ordinary-type slot of a partial constructor (including defaults and call/new-expression type arguments) THEN the language server SHALL return quick info `(type placeholder) _` even if a user type named `_` exists in scope.
- **R2.5:** WHEN hover formats a `Kind<...>` constraint via `writeKindConstraint` for a Visual Studio-capable client THEN the language server SHALL emit classified runs (`Kind` as type, `Out`/`In` as keyword, `_` as type parameter name) while keeping plain text output unchanged when `vsCapability` is false.
- **R2.6:** WHEN hover displays a lifted signature containing a quantified `Forall` parameter from an abstract constructor target THEN the language server SHALL preserve the existing parameter naming (for example `flatMap<R, Forall, A, B>(a: IO<R, Forall, A>, f: (a: A) => IO<R, Forall, B>): IO<R, Forall, B>`).

#### Semantic Tokens (R3)

- **R3.1:** WHEN semantic tokens are collected for an unshadowed `Kind` marker in a valid `Kind<...>` constraint THEN the language server SHALL emit a token of type `type`.
- **R3.2:** WHEN semantic tokens are collected for an unshadowed `Out`, `In`, `InOut`, or `Forall` marker in a valid HKT position THEN the language server SHALL emit a token of type `keyword`.
- **R3.3:** WHEN semantic tokens are collected for a `_` placeholder in a valid `Kind<...>` slot or constructor-parameter argument slot THEN the language server SHALL emit a token of type `typeParameter`.
- **R3.4:** WHEN semantic tokens are collected in a file with `experimentalHigherKindedTypes` enabled THEN the checker marker query SHALL fast-return `HKTMarkerNone` for identifiers whose text is not one of the six marker names before performing any name resolution.

#### Signature Help and Inlay Hints (R4)

- **R4.1:** WHEN signature help is requested for a function with `F extends Kind<...>` THEN type-argument help SHALL display the `Kind<...>` constraint, variance wrappers, and defaults accurately, while value-call help MAY use standard instantiated labels with resolved parameter and return types (for example `use(value: Box<number>): Box<number>`).
- **R4.2:** WHEN inlay hints are requested for inferred HKT, partial-constructor, or deferred-application types THEN the hints SHALL display `Kind<...>`, `Forall`, `_`, and `F<A>` syntax accurately through `NodeBuilderImpl`.

#### Context-Gated Completions (R5)

- **R5.1:** WHEN completions are requested at the root type-parameter constraint position (`extends |` or `extends Ki|`, not inside nested type arguments such as `F extends Kind<|>` or `F extends Array<|>`) AND `Kind` is not shadowed THEN the language server SHALL include `Kind` in the completion items.
- **R5.2:** WHEN completions are requested inside a `Kind<...>` slot argument position THEN the language server SHALL include unshadowed `Out`, `In`, `InOut`, and `_` in the completion items.
- **R5.3:** WHEN completions are requested inside an ordinary-type slot of a partial constructor (such as `Monad<Either<|, _>>`, `type T<F extends Kind<_> = Either<|, _>> = F`, or `f<Either<|, _>>()`) THEN the language server SHALL include `_` and unshadowed `Forall` in the completion items.
- **R5.4:** WHEN completions are requested directly inside an outer constructor-parameter slot (such as `Monad<|>`), inside nested type arguments of a non-HKT constraint (such as `F extends Array<|>`), OR inside an ordinary type position (such as `const x: |`) THEN the language server SHALL NOT inject HKT marker completion items.
- **R5.5:** WHEN a completion request occurs at an incomplete AST position (for example `interface Foo<F extends |>` or `Monad<Either<|, _>>`) THEN the checker marker query SHALL handle `nil` or partially parsed nodes without panicking.

### Edge Cases and Constraints

- No new reserved keywords, AST nodes, compiler options, LSP fields, or external dependencies.
- Shadowing checks must match `tsc/internal/checker/hkt.go` exactly: `Kind`, `Out`, `In`, `InOut`, and `Forall` check `resolveName(..., ast.SymbolFlagsType, ...)`; `_` is context-only.
- Existing `TestHigherKindedTypes` and `TestHigherKindedTypesDiagnosticsAfterDeclarationAndHover` assertions must keep passing unchanged.
- All marker queries must be safe under the checker's normal language-service acquisition lock.

---

## Phase 2: Design Documentation

### Overview

Expose a single, read-only HKT marker classification and completion API on `checker.Checker` in `tsc/internal/checker/hkt.go`. Consume that API from `tsc/internal/ls/tsplus_display.go`, `tsc/internal/ls/hover.go`, `tsc/internal/ls/semantictokens.go`, and `tsc/internal/ls/completions.go`. Keep signature help and inlay hints on their existing `NodeBuilderImpl` path and verify them with regression tests.

### Architecture

```mermaid
flowchart LR
    Checker["checker/hkt.go\nHKTMarkerKind\nGetHKTMarkerAtNode\nGetHKTCompletionMarkers"]
    Display["ls/tsplus_display.go\nwriteKindConstraint (classified)\nwriteHKTMarkerQuickInfo\ngetHKTCompletionItems"]
    Hover["ls/hover.go\nbefore ordinary symbol handling"]
    SemTokens["ls/semantictokens.go\nbefore ordinary symbol lookup"]
    Completions["ls/completions.go\ngetCompletionsAtPosition"]

    Hover --> Display
    Completions --> Display
    Display --> Checker
    SemTokens --> Checker
```

### Components and Interfaces

#### 1. Checker API (`tsc/internal/checker/hkt.go`)

```go
type HKTMarkerKind int

const (
	HKTMarkerNone HKTMarkerKind = iota
	HKTMarkerKindConstraint
	HKTMarkerOut
	HKTMarkerIn
	HKTMarkerInOut
	HKTMarkerForall
	HKTMarkerPlaceholder
)

func (c *Checker) GetHKTMarkerAtNode(node *ast.Node) HKTMarkerKind
func (c *Checker) GetHKTCompletionMarkers(node *ast.Node) []HKTMarkerKind
```

Behavior of `GetHKTMarkerAtNode(node)`:
- Return `HKTMarkerNone` immediately if `!c.hktEnabled()` or `node == nil` or `!ast.IsIdentifier(node)`.
- Switch on `node.Text()` before any `resolveName` call:
  - `"Kind"`: true if `node.Parent` is a `TypeReferenceNode` with `TypeName == node`, `c.isKindConstraintNode(node.Parent)`, and `node.Parent.Parent` is a `TypeParameterDeclaration` whose `Constraint == node.Parent`.
  - `"Out"`, `"In"`, `"InOut"`: true if `node.Parent` is a `TypeReferenceNode` with `TypeName == node`, `node.Parent.Parent` is a recognized `Kind<...>` constraint node, and `variance, inner := c.unwrapKindSlot(node.Parent)` satisfies BOTH `inner != node.Parent` (successful unwrap, which rejects shadowed names and wrong argument counts) AND `variance` matches the wrapper name.
  - `"Forall"`: true if `node.Parent` is a `TypeReferenceNode` with `TypeName == node`, `c.isForallMarkerNode(node.Parent)`, and `node.Parent` sits inside an ordinary-type slot of a partial constructor (never directly occupying a constructor-valued parameter).
  - `"_"`: true if `node.Parent` is a `TypeReferenceNode` with `isTypePlaceholderNode(node.Parent)` and EITHER:
    - sits directly as a type argument of a recognized `Kind<...>` constraint node, OR
    - is the exact `inner` node returned by a successful `_, inner := c.unwrapKindSlot(wrapper)` (where `inner != wrapper` and `wrapper` is a direct type argument of a recognized `Kind<...>` constraint node), OR
    - sits inside an ordinary-type slot of a partial constructor (never directly occupying a constructor-valued parameter).
  - Default: return `HKTMarkerNone`.

Shared constructor-argument context helper (`isInsidePartialConstructorSlot` / `isDirectConstructorArgumentSlot`):
- Recognize all places the checker treats as constructor-type argument positions (`hkt.go`):
  - `TypeReferenceNode`, `ExpressionWithTypeArguments`, and `ImportTypeNode` type arguments whose destination parameter satisfies `isConstructorTypeParameter` (via `getTypeReferenceTypeParametersForCheck`).
  - `TypeParameterDeclaration.DefaultType` when the owning type parameter satisfies `isConstructorTypeParameter` (matching `checkHigherKindedTypeParameterDefault` in `hkt.go:1139–1145`).
  - `CallExpression` and `NewExpression` type arguments whose corresponding signature parameter satisfies `isConstructorTypeParameter` (matching `checkSignatureTypeArgumentNodes` in `hkt.go:914–925`).
- Distinguish the outer constructor argument itself (for example `Monad<|>`) from an inner ordinary-type argument of a partial constructor (for example `Monad<Either<|, _>>` or `type T<F extends Kind<_> = Either<|, _>> = F` or `f<Either<|, _>>()`). Nested constructor-valued parameters inside a partial constructor are also treated as direct constructor slots, not ordinary-type slots (`hkt.go:606–626`).

Behavior of `GetHKTCompletionMarkers(node)`:
- Return `nil` immediately if `!c.hktEnabled()` or `node == nil`.
- Inspect `node` and its parent chain safely (nil checks at every step for incomplete ASTs):
  - Check nested `Kind<...>` slot positions first (if directly inside a `Kind<...>` type-argument slot and not inside an existing `Out`/`In`/`InOut` wrapper argument): return unshadowed `Out`, `In`, `InOut`, and `Placeholder` (`_`).
  - If at the root of a `TypeParameterDeclaration`'s `Constraint` position (such as `F extends |` or `F extends Ki|`, not inside nested type arguments such as `F extends Kind<|>` or `F extends Array<|>`): return `[HKTMarkerKindConstraint]` if `Kind` is unshadowed.
  - If inside an ordinary-type slot of a partial constructor (including inside type references, heritage clauses, import types, constructor-parameter defaults, and call/new-expression type arguments): return `Placeholder` (`_`) and unshadowed `Forall`.
  - If directly inside an outer constructor-parameter slot (for example `Monad<|>`): return `nil`.
  - Otherwise return `nil`.

#### 2. LS Display Helpers (`tsc/internal/ls/tsplus_display.go`)

- Update `writeKindConstraint`:
  - Use `dpw.WriteClassified("Kind", lsproto.ClassificationTypeNameInterfaceName)` (or matching type classification used elsewhere in `hover.go`).
  - Use `dpw.WriteClassified("Out", lsproto.ClassificationTypeNameKeyword)` and `dpw.WriteClassified("In", lsproto.ClassificationTypeNameKeyword)`.
  - Use `dpw.WriteClassified("_", lsproto.ClassificationTypeNameTypeParameterName)`.
  - Keep plain-text output identical when `vsCapability` is false (handled by `displayPartsWriter`).
- Add `writeHKTMarkerQuickInfo(dpw *displayPartsWriter, marker checker.HKTMarkerKind) bool`:
  - Formats:
    - `HKTMarkerKindConstraint`: `(type constructor kind) Kind`
    - `HKTMarkerOut`: `(kind variance) Out`
    - `HKTMarkerIn`: `(kind variance) In`
    - `HKTMarkerInOut`: `(kind variance) InOut`
    - `HKTMarkerForall`: `(quantified type parameter) Forall`
    - `HKTMarkerPlaceholder`: `(type placeholder) _`
- Add `getHKTCompletionItems(c *checker.Checker, contextToken *ast.Node) []*CompletionItem`:
  - Maps `HKTMarkerKind` to `CompletionItem`:
    - `Kind`: label `"Kind"`, `CompletionItemKindTypeParameter` (or `Interface`), `SortTextLocationPriority`.
    - `Out`, `In`, `InOut`, `Forall`: label matching marker, `CompletionItemKindKeyword`, `SortTextLocationPriority`.
    - `Placeholder`: label `"_"`, `CompletionItemKindTypeParameter`, `SortTextLocationPriority`.

#### 3. Hover (`tsc/internal/ls/hover.go`)

- In `getQuickInfoAndDeclarationAtLocation`, check `if marker := c.GetHKTMarkerAtNode(node); marker != checker.HKTMarkerNone` **before** ordinary symbol handling (do not gate on `symbol == nil`). Call `writeHKTMarkerQuickInfo(dpw, marker)` and return `symbolDisplayInfo{displayParts: dpw}`.
- Shadowing is enforced inside `GetHKTMarkerAtNode`, so shadowed `Kind`, `Out`, `In`, `InOut`, and `Forall` fall through to normal symbol display while `_` stays context-only even when a user type named `_` exists.

#### 4. Semantic Tokens (`tsc/internal/ls/semantictokens.go`)

- In `collectSemanticTokensInRange`, for `ast.IsIdentifier(node)`, check `marker := c.GetHKTMarkerAtNode(node)` **before** calling `c.GetSymbolAtLocation(node)` (do not gate on `symbol == nil`).
- If `marker != checker.HKTMarkerNone`, map:
  - `HKTMarkerKindConstraint` → `tokenTypeType`
  - `HKTMarkerOut`, `HKTMarkerIn`, `HKTMarkerInOut`, `HKTMarkerForall` → `tokenTypeKeyword`
  - `HKTMarkerPlaceholder` → `tokenTypeTypeParameter`
- Append `semanticToken{node: node, tokenType: tt, tokenModifier: 0}` and skip ordinary symbol lookup for that token.

#### 5. Completions (`tsc/internal/ls/completions.go`)

- Near `getContextualKeywords` in `getCompletionsAtPosition` (around line 1919):
  - When `typeChecker != nil`, append items from `getHKTCompletionItems(typeChecker, contextToken)` if not already in `uniqueNames`.

### Decisions Log

#### Decision: Reuse a single checker marker API across LS features
**Context:** Hover, semantic tokens, and completions all need to identify unshadowed HKT markers in valid syntax positions.
**Options Considered:**
1. Duplicate marker detection in each LS file - Pros: no checker export / Cons: drifts from `hkt.go` shadowing and context rules.
2. Export `HKTMarkerKind`, `GetHKTMarkerAtNode`, and `GetHKTCompletionMarkers` on `Checker` - Pros: single source of truth, fast-path text switch / Cons: small new public API on `Checker`.
**Decision:** Option 2.
**Rationale:** Matches existing `GetKindSlotVariance` and `GetKindParametersOfTypeParameter` exports in `hkt.go` and guarantees consistency with the checker.

#### Decision: Semantic token mapping
**Context:** Standard LSP token types are required for HKT markers.
**Options Considered:**
1. All markers as `keyword`.
2. `Kind`/`Out`/`In`/`InOut`/`Forall` as `keyword`, `_` as `typeParameter`.
3. `Kind` as `type`, `Out`/`In`/`InOut`/`Forall` as `keyword`, `_` as `typeParameter`.
**Decision:** Option 3 (user selected).
**Rationale:** Visually distinguishes the kind constructor `Kind` from variance/quantifier keywords and open slot placeholders.

#### Decision: Keep lifted `Forall` parameter names unchanged
**Context:** Lifted signatures from abstract constructors display `Forall` when the target parameter has no slot name (e.g., `flatMap<R, Forall, A, B>`).
**Decision:** Keep existing names unchanged.
**Rationale:** Preserves `TestHigherKindedTypes` expectations and avoids touching `hkt.go` quantification naming or `.d.ts` emit baselines.

### Error Handling

- Incomplete ASTs in completion requests must not panic; guard every `Parent` and `TypeArguments()` access in `GetHKTCompletionMarkers` and `GetHKTMarkerAtNode`.
- When `c.hktEnabled()` is false, return immediately with zero allocation.
- If a marker name is shadowed by a user type, `resolveName` returns non-nil and the helper returns `HKTMarkerNone` (or excludes the marker from completions).

### Testing Strategy

All tests live in `tsc/internal/ls/hkt_test.go` and cover:
- Hover on `Kind`, `Out`, `In`, `InOut`, `Forall`, `_` (both plain markdown and `vsCapability: true` classified runs), including partial constructors in type references, constructor-parameter defaults (`type T<F extends Kind<_> = Either<Forall, _>> = F`), and call/new-expression type arguments (`f<Either<Forall, _>>()`).
- Hover on shadowed `Kind`, `Out`, `In`, `InOut`, `Forall`, malformed `InOut` (wrong argument count such as `InOut<string, number>` or bare `InOut`), context-only `_` when a user type named `_` exists in scope, and `_` inside a shadowed wrapper (`type _ = string; type Out<T> = T[]; interface X<F extends Kind<Out<_>>> {}`, where `_` must resolve as the user type and not an HKT placeholder).
- Hover `writeKindConstraint` classified runs for `Kind`, `Out`, `In`, `_`.
- Semantic tokens asserting exact token types for all 6 markers (including defaults and call/new-expression type arguments) and absence of marker tokens when shadowed, malformed (`InOut` with wrong arity), inside a shadowed wrapper (`Kind<Out<_>>` with user `Out` and `_`), or flag-off.
- Signature help and inlay hints verifying `Kind<...>`, variance wrappers, `Forall`, and deferred `F<A>` rendering.
- Completions:
  - Positive: root constraint (`extends |`, `extends Ki|`), `Kind<|>`, inner ordinary-type slots of partial constructors in type references (`Monad<Either<|, _>>`), defaults (`type T<F extends Kind<_> = Either<|, _>> = F`), and call/new-expression type arguments (`f<Either<|, _>>()`).
  - Negative: outer constructor-parameter slots (`Monad<|>`), nested non-HKT constraint arguments (`F extends Array<|>`), ordinary type positions (`const x: |`), shadowed markers, and flag-off cases.

Test commands:
```sh
go -C ./tsc test -run='TestHigherKindedTypes' ./internal/ls
go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
```

---

## Phase 3: Task Planning

- [x] 1. Checker marker classification API
  - [x] 1.1 Add `HKTMarkerKind`, `GetHKTMarkerAtNode`, and `GetHKTCompletionMarkers` to `tsc/internal/checker/hkt.go`
    - Fast-path on `c.hktEnabled()` and marker text before `resolveName`
    - Require `inner != node.Parent` from `unwrapKindSlot` so shadowed or wrong-arity `InOut` is rejected, and require `_` inside a variance wrapper to be the exact `inner` node returned by a successful unwrap
    - Check nested `Kind<...>` slot positions before root constraint replacement positions (`F extends |`, `F extends Ki|`), and exclude nested non-HKT constraint arguments such as `F extends Array<|>`
    - Distinguish outer constructor-argument slots from inner ordinary-type slots of partial constructors
    - Include constructor-parameter defaults (`checkHigherKindedTypeParameterDefault`) and call/new-expression type arguments (`checkSignatureTypeArgumentNodes`) in context detection
    - Guard incomplete AST parent chains against nil dereferences
    - _Requirements: R1.1, R1.2, R3.4, R5.1, R5.2, R5.3, R5.4, R5.5_

- [x] 2. Shared LS HKT display and completion helpers
  - [x] 2.1 Update `writeKindConstraint` in `tsc/internal/ls/tsplus_display.go` to emit classified runs (`Kind`, `Out`, `In`, `_`)
    - Preserve plain-text output when `vsCapability` is false
    - _Requirements: R2.5_
  - [x] 2.2 Add `writeHKTMarkerQuickInfo` and `getHKTCompletionItems` to `tsc/internal/ls/tsplus_display.go`
    - _Requirements: R2.1, R2.2, R2.3, R2.4, R5.1, R5.2, R5.3_

- [x] 3. Wire LS features
  - [x] 3.1 Call `c.GetHKTMarkerAtNode` and `writeHKTMarkerQuickInfo` **before** ordinary symbol handling in `tsc/internal/ls/hover.go`
    - _Requirements: R1.1, R1.2, R2.1, R2.2, R2.3, R2.4, R2.6_
  - [x] 3.2 Emit semantic tokens for unshadowed HKT markers **before** `c.GetSymbolAtLocation` in `tsc/internal/ls/semantictokens.go`
    - `Kind` -> `tokenTypeType`, `Out`/`In`/`InOut`/`Forall` -> `tokenTypeKeyword`, `_` -> `tokenTypeTypeParameter`
    - _Requirements: R1.1, R1.2, R3.1, R3.2, R3.3, R3.4_
  - [x] 3.3 Append context-gated HKT marker completion items in `tsc/internal/ls/completions.go`
    - Deduplicate against `uniqueNames`
    - _Requirements: R1.1, R1.2, R5.1, R5.2, R5.3, R5.4, R5.5_

- [x] 4. Tests and verification
  - [x] 4.1 Extend `tsc/internal/ls/hkt_test.go` with tests for marker hover, VS classified runs, shadowing, malformed `InOut`, context-only `_`, defaults and call/new-expression type arguments, flag-off, semantic tokens, signature help, inlay hints, and positive/negative completions (including `Monad<|>`, `Monad<Either<|, _>>`, defaults, and calls)
    - _Requirements: R1.1, R1.2, R2.1–R2.6, R3.1–R3.4, R4.1–R4.2, R5.1–R5.5_
  - [x] 4.2 Run focused LS and compiler HKT tests
    - `go -C ./tsc test -run='TestHigherKindedTypes' ./internal/ls`
    - `go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner`
    - _Requirements: R1.1–R5.5_
