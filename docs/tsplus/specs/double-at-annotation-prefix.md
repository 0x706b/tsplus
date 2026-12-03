# Spec: Replace `@tsplus` Annotation Prefix with `@@`

**Status:** Specification for replacing the `@tsplus` JSDoc annotation prefix with `@@ ` (hard cutover) across the compiler, language service, bundled library, diagnostics, tests, `Herebyfile.mjs`, `examples/typeclasses/`, and `docs/tsplus/reference.md`.

## 1. Goal and Acceptance Criteria

The compiler must recognize `@@ <command> ...` annotations in JSDoc comments and must stop recognizing `@tsplus` annotations. Every existing ts-plus feature (extensions, companions, getters, operators, indexers, unifiers, macros, derivation, implicits, `auto`, `tailRec`, `location`, and `global`) keeps its current semantics under the `@@` prefix.

Acceptance criteria:

1. The JSDoc parser parses `@@` followed by single-line whitespace, a line break, or the end of a comment as an `ast.KindJSDocUnknownTag` whose `TagName().Text()` is `"@"`, with zero parse errors in TS, TSX, JS, and JSX files.
2. The scanner and parser do not treat `@@fluent` (no space after `@@`), `@@@`, `@@@@@@` (such as upstream `jsDocSee2`), `email@@example.com`, or `@@` inside backticks or fenced code blocks as a `@@` tag.
3. `parser.ExtractTsPlusAnnotations` and `parser.ExtractTsPlusExternalAnnotations` recognize `@@` annotations and ignore `@tsplus` annotations.
4. Declaration emit (`tsc/internal/transformers/tsplustransforms/declarations.go`) emits `\n * @@ <payload>` and `\n * @@ location "<location>"` in generated `.d.ts` comments.
5. All 12 annotation-format diagnostics (TS50006 through TS50014, TS50017, TS50023, and TS50024) report `'@@ ...'` syntax.
6. Editor hover and QuickInfo display `@@` annotations as `*@@* — <payload>` in Markdown and `@@ — <payload>` in plain text.
7. `tsc/internal/bundled/libs/lib.tsplus.d.ts`, `Herebyfile.mjs`, all Go tests, fourslash tests, compiler golden tests and baselines, `examples/typeclasses/`, and `docs/tsplus/reference.md` use `@@`, and all test suites pass.

## 2. Agreed Scope and Explicit Exclusions

In scope:

- Scanner and JSDoc parser support for `@@` tags in [scanner.go](../../../tsc/internal/scanner/scanner.go), [parser.go](../../../tsc/internal/parser/parser.go), and [jsdoc.go](../../../tsc/internal/parser/jsdoc.go).
- Annotation extraction and external overlay blocking in [tsplus.go](../../../tsc/internal/parser/tsplus.go) and [tsplus_external.go](../../../tsc/internal/parser/tsplus_external.go).
- Declaration comment emission in [declarations.go](../../../tsc/internal/transformers/tsplustransforms/declarations.go).
- Bundled library updates in [lib.tsplus.d.ts](../../../tsc/internal/bundled/libs/lib.tsplus.d.ts) and regeneration of embedded library files (`libs_generated.go`, `embed_generated.go`).
- Diagnostic message updates in [diagnosticMessages.json](../../../tsc/internal/diagnostics/diagnosticMessages.json) and regeneration of diagnostic Go and JSON files (`diagnostics_generated.go`, `loc_generated.go`, `diagnosticMessages.generated.json`, `loc/*.json.gz`).
- Migration of [Herebyfile.mjs](../../../Herebyfile.mjs), Go tests, fourslash tests, compiler test cases and baselines, `examples/typeclasses/` (`README.md` and `src/*.ts`), and [reference.md](../../../docs/tsplus/reference.md).

Explicitly excluded:

- Backward compatibility or dual parsing for `@tsplus`. This change is a hard cutover.
- npm package scope names such as `@tsplus-types/` in [tsplus_inputs.go](../../../tsc/internal/compiler/tsplus_inputs.go) and `@tsplus-examples/typeclasses` in [package.json](../../../examples/typeclasses/package.json).
- Compiler configuration names (`tsPlusEnabled`, `tsPlusConfig`, `tsPlusTypes`), the `lib.tsplus.d.ts` filename, the `tsplus/LazyArgument` type tag, the `__tsplusTrace` parameter name, and Go package or symbol names.
- Historical specification files under `docs/tsplus/specs/`.
- Unrelated uncommitted HKT changes currently in the working tree on `feat/higher-kinded-types`.

## 3. Requirements

### R1. JSDoc Scanning and Parsing of `@@` Tags

**User story:** As a TypeScript or JavaScript author, I want `/** @@ <command> ... */` to parse cleanly as a JSDoc tag without breaking ordinary comments or upstream JSDoc syntax, so ts-plus annotations work consistently in TS, TSX, JS, and JSX files.

1. **R1.1** WHEN the JSDoc parser encounters `@` not preceded by `@`, immediately followed by `@`, and followed by single-line whitespace, a line break, or end-of-comment outside fenced code blocks and backticks THEN the parser SHALL parse an `ast.KindJSDocUnknownTag` whose `Pos()` is the first `@`, whose `TagName()` is an identifier with text `"@"` spanning the second `@`, and whose `CommentList()` contains the trailing payload text, without reporting a parse diagnostic.
2. **R1.2** WHEN `ScanJSDocCommentTextToken` scans comment text outside backticks and encounters `@` preceded by single-line whitespace, immediately followed by `@`, and followed by single-line whitespace, a line break, or end-of-comment THEN the scanner SHALL break before the first `@` so inline `@@` tags (such as `/** 日本語 @@ fluent */` or multiple `@@` tags on one line) are parsed as tags.
3. **R1.3** WHEN `@@` is immediately followed by a non-whitespace character (such as `@@fluent` or `@@hasInstance`), OR preceded by `@` (such as `@@@` or `@@@@@@`), OR preceded by non-whitespace inside comment text (such as `email@@example.com`), OR inside backticks or a fenced code block THEN the scanner and parser SHALL treat it as ordinary comment text and SHALL NOT start a `@@` tag.
4. **R1.4** WHEN `parseChildParameterOrPropertyTag` scans inside `@typedef` or `@callback` comments THEN it SHALL use `CanFollowJSDocAt()` alone and SHALL NOT invoke `tryParseChildTag` on `@@`.
5. **R1.5** WHEN `/** @@ */` has no trailing payload text THEN the parser SHALL produce a `KindJSDocUnknownTag` with nil `CommentList()` and `ExtractTsPlusAnnotations` SHALL ignore it.

### R2. Annotation Extraction and External Overlay Blocking (Hard Cutover)

**User story:** As a compiler user, I want only `@@` annotations to be extracted and to block external overlays, so the migration from `@tsplus` is unambiguous and complete.

1. **R2.1** WHEN `ExtractTsPlusAnnotations` runs with `enabled == true` on a non-JSON file THEN it SHALL fast-path return `nil, nil` if the file text does not contain `"@@"`, and otherwise extract annotations from `node.JSDoc(file)` tags with `tag.TagName().Text() == "@"` and a single `KindJSDocText` comment node.
2. **R2.2** WHEN a file contains `@tsplus ...` annotations THEN `ExtractTsPlusAnnotations` SHALL ignore them and emit no ts-plus records or ts-plus diagnostics for them.
3. **R2.3** WHEN `ExtractTsPlusExternalAnnotations` inspects a declaration for inline annotations THEN it SHALL block external overlays when `docs[0]` has a tag with `tag.TagName().Text() == "@"`.
4. **R2.4** IF `tsPlusEnabled` is `false` THEN `ExtractTsPlusAnnotations` SHALL return `nil, nil` and `@@` tags SHALL have no semantic effect.

### R3. Declaration Emit, Bundled Library, Diagnostics, and Hover

**User story:** As a library author and editor user, I want emitted `.d.ts` files, built-in macros, error messages, and hover tooltips to use the `@@` prefix consistently.

1. **R3.1** WHEN `DeclarationMetadataTransformer.visit` synthesizes ts-plus metadata comments in `.d.ts` output THEN it SHALL write `\n * @@ <payload>` and `\n * @@ location "<location>"`.
2. **R3.2** WHEN `lib.tsplus.d.ts` is loaded THEN `Pipeable`, `Derive`, `Do`, and `Bind` SHALL be annotated with `@@ macro ...`.
3. **R3.3** WHEN a malformed `@@` annotation triggers TS50006–TS50014, TS50017, TS50023, or TS50024 THEN the diagnostic message SHALL show `'@@ ...'` syntax and its span SHALL start at `@@`.
4. **R3.4** WHEN editor hover or QuickInfo renders documentation for a declaration with `@@` tags THEN `getDocumentationFromDeclaration` SHALL render `*@@* — <payload>` in Markdown and `@@ — <payload>` in plain text.

### R4. Repository Migration (Tests, Build Smoke Test, Examples, and Docs)

**User story:** As a repository maintainer, I want all tests, packaging checks, example code, and reference documentation migrated to `@@`, so the codebase stays verified and self-consistent.

1. **R4.1** WHEN `Herebyfile.mjs` runs `typescript:test-package` THEN it SHALL test malformed annotation reporting using `/** @@ getter */`.
2. **R4.2** WHEN Go tests, fourslash tests, and compiler golden tests run THEN all ts-plus tests and baselines SHALL use `@@` and pass with zero regressions on upstream tests (including `jsDocSee2`).
3. **R4.3** WHEN `examples/typeclasses/` is built and executed with `npm start` THEN it SHALL compile and pass all runtime assertions using `@@`, and `docs/tsplus/reference.md` SHALL document `@@` syntax.

## 4. Design

### Overview and Architecture

Today, `@tsplus` annotations are ordinary JSDoc unknown tags with tag name `"tsplus"`. Because `@` is not an identifier start, writing `/** @@ fluent Box map */` currently causes the JSDoc parser to save the first `@` as comment text and start a broken empty `@` tag at the second `@`, reporting `Identifier expected`.

This design teaches the shared JSDoc scanner and parser to recognize a standalone `@@` pair (followed by whitespace, a line break, or end-of-comment) as an `ast.KindJSDocUnknownTag` whose `TagName()` identifier has text `"@"`. Every downstream consumer (`ExtractTsPlusAnnotations`, `ExtractTsPlusExternalAnnotations`, and `hover.go`) reads that shared JSDoc AST, and the detached `tsPlusJSDoc` / `@\u` Unicode-escape machinery is removed because `@` has no Unicode-escaped identifier spelling.

```mermaid
flowchart LR
  Scan["scanner.go\nCanFollowJSDocDoubleAt\nScanJSDocCommentTextToken"] --> Parse["jsdoc.go\nparseTag -> KindJSDocUnknownTag\nTagName = '@'"]
  Parse --> Extract["tsplus.go\nExtractTsPlusAnnotations"]
  Parse --> External["tsplus_external.go\nExtractTsPlusExternalAnnotations"]
  Parse --> Hover["hover.go (unchanged)\n*@@* — payload / @@ — payload"]
  Emit["declarations.go\n* @@ payload / * @@ location"]
```

### Key Decisions

#### Decision 1: `@@ <command>` syntax (whitespace required after `@@`)

**Context:** Replacing `@tsplus` with `@@` could require whitespace (`@@ fluent Box map`), omit whitespace (`@@fluent Box map`), or accept both.

**Options Considered:**
1. Space after `@@` (`/** @@ fluent Box map */`) - Pros: direct prefix swap of `@tsplus` to `@@`; avoids collisions with strings such as `@@iterator`, `@@hasInstance`, or `@@type` (which would otherwise parse as JSDoc `@type`). Cons: one extra space compared to `@@fluent`.
2. No space after `@@` (`/** @@fluent Box map */`) - Pros: tag-like syntax attached to the command name. Cons: collides with well-known symbol comments like `@@hasInstance` and requires mapping tag names to commands.
3. Accept both forms - Pros: flexible input. Cons: two canonical spellings to parse, test, emit, and document.

**Decision:** Option 1 (`@@ <command> ...`).

**Rationale:** It is the smallest change, preserves a 1-to-1 prefix swap with `@tsplus`, and avoids colliding with existing `@@<identifier>` text in comments.

#### Decision 2: Hard cutover instead of dual `@tsplus` / `@@` support

**Context:** Decide whether `@tsplus` should remain accepted as a legacy alias.

**Options Considered:**
1. Hard cutover (recognize only `@@`, ignore `@tsplus`) - Pros: single syntax, simpler parser and extractor, unambiguous diagnostics and emit. Cons: breaking change for external files still using `@tsplus`.
2. Dual support (accept both, emit `@@`) - Pros: gradual migration. Cons: keeps old tag handling, detached `@\u` escape pass, and extra test matrix.

**Decision:** Option 1 (hard cutover).

**Rationale:** Selected by the user; removes dead code and keeps the implementation minimal.

#### Decision 3: Shared JSDoc parser (`TagName().Text() == "@"`) and remove detached `tsPlusJSDoc` pass

**Context:** `@@` tags can be recognized either in the ordinary shared JSDoc parser or only inside the detached `parseJSDocForNodeWorker(..., true)` pass previously used for `@\u` Unicode-escaped tag names.

**Options Considered:**
1. Parse `@@` in the shared JSDoc parser as `KindJSDocUnknownTag` with `TagName().Text() == "@"` - Pros: hover (`getDocumentationFromDeclaration`), `ExtractTsPlusAnnotations`, `ExtractTsPlusExternalAnnotations`, and JS files share one JSDoc AST; hover automatically renders `*@@* — <payload>` and `@@ — <payload>` with zero changes to `hover.go`; lets us delete `p.tsPlusJSDoc`, `e.jsdoc`, `escapedTags`, and `canFollowTsPlusJSDocAt`. Cons: requires guarding upstream JSDoc tests against accidental `@@` matches.
2. Detached ts-plus-only JSDoc pass - Pros: zero touch to ordinary JSDoc parsing. Cons: ordinary JSDoc and hover would still misparse `@@` as a broken empty `@` tag with `Identifier expected`.

**Decision:** Option 1 (shared JSDoc parser).

**Rationale:** Fixes parsing everywhere in one place, reuses existing hover rendering, and deletes the now-unnecessary Unicode-escape workaround.

#### Decision 4: Strict `@@` boundary guard and child-tag exclusion

**Context:** Some existing comments contain repeated `@` characters (for example, `/** @see @@@@@@ total invalid tag*/` in upstream fourslash test `jsDocSee2`) or `@typedef`/`@callback` child-tag scanning.

**Options Considered:**
1. Require preceding byte `!= '@'` and following rune to be single-line whitespace, line break, or EOF; keep `parseChildParameterOrPropertyTag` on `CanFollowJSDocAt()` alone - Pros: protects `jsDocSee2`, `email@@example.com`, `@@fluent`, and prevents spurious `Identifier expected` in `tryParseChildTag`. Cons: none.
2. Accept any `@@` sequence - Pros: slightly simpler condition. Cons: breaks `jsDocSee2` and misparses `@@@`/`email@@example.com`/`@@hasInstance`.

**Decision:** Option 1.

**Rationale:** Matches the exact boundary conditions required by R1.3 and R1.4 with minimal scanner logic.

### Components and Interfaces

1. **[tsc/internal/scanner/scanner.go](../../../tsc/internal/scanner/scanner.go)**
   - Add helper `canFollowDoubleAt(pos int) bool` returning `true` when `pos >= len(s.text)` or when the rune at `s.text[pos:]` is single-line whitespace or a line break.
   - Add `CanFollowJSDocDoubleAt() bool` checking `(s.tokenStart == 0 || s.text[s.tokenStart-1] != '@') && s.pos < len(s.text) && s.text[s.pos] == '@' && s.canFollowDoubleAt(s.pos+1)`.
   - In `ScanJSDocCommentTextToken`, when `previous` is single-line whitespace, break if `IsIdentifierStart(next)` or if `next == '@' && s.canFollowDoubleAt(s.pos+size+nextSize)`.
2. **[tsc/internal/parser/parser.go](../../../tsc/internal/parser/parser.go)**
   - Remove the `tsPlusJSDoc bool` field from `Parser`.
3. **[tsc/internal/parser/jsdoc.go](../../../tsc/internal/parser/jsdoc.go)**
   - Remove the `tsPlus bool` parameter from `parseJSDocForNodeWorker`.
   - At lines 239 and 598, replace `p.canFollowTsPlusJSDocAt()` with `p.scanner.CanFollowJSDocAt() || p.scanner.CanFollowJSDocDoubleAt()`.
   - At line 1196 (`parseChildParameterOrPropertyTag`), replace `p.canFollowTsPlusJSDocAt()` with `p.scanner.CanFollowJSDocAt()`.
   - In `parseTag`, after `p.nextTokenJSDoc()`, if `p.token == ast.KindAtToken`, record its `pos`/`end`, advance with `p.nextTokenJSDoc()`, and construct `tagName := p.finishNodeWithEnd(p.newIdentifier("@"), pos, end)` instead of calling `p.parseJSDocIdentifierName(...)`. The `switch tagName.Text()` falls through to `default: tag = p.parseUnknownTag(start, tagName, margin, indentText)`.
4. **[tsc/internal/parser/tsplus.go](../../../tsc/internal/parser/tsplus.go)**
   - Change the fast path in `ExtractTsPlusAnnotations` to `if !strings.Contains(file.Text(), "@@") { return nil, nil }`.
   - Remove `e.jsdoc` and `canFollowTsPlusJSDocAt`.
   - Match `tag.TagName().Text() == "@"` in `tsPlusExtractor.tags`.
   - Update the 12 diagnostic message constant references to match the regenerated names from `diagnosticMessages.json`.
5. **[tsc/internal/parser/tsplus_external.go](../../../tsc/internal/parser/tsplus_external.go)**
   - Remove the `escapedTags` detached `parseJSDocForNodeWorker` call.
   - Change the overlay-blocking check from `tag.TagName().Text() == "tsplus"` to `tag.TagName().Text() == "@"`.
6. **[tsc/internal/transformers/tsplustransforms/declarations.go](../../../tsc/internal/transformers/tsplustransforms/declarations.go)**
   - In `DeclarationMetadataTransformer.visit`, replace `\n * @tsplus ` with `\n * @@ ` and `\n * @tsplus location ` with `\n * @@ location `.
7. **[tsc/internal/bundled/libs/lib.tsplus.d.ts](../../../tsc/internal/bundled/libs/lib.tsplus.d.ts)**
   - Replace `@tsplus macro` with `@@ macro` for `Pipeable`, `Derive`, `Do`, and `Bind`.
   - Regenerate `libs_generated.go` and `embed_generated.go` via `npx hereby generate:bundled`.
8. **[tsc/internal/diagnostics/diagnosticMessages.json](../../../tsc/internal/diagnostics/diagnosticMessages.json)**
   - Replace `'@tsplus ` with `'@@ ` in the 12 annotation-format messages (TS50006–TS50014, TS50017, TS50023, TS50024).
   - Regenerate `diagnostics_generated.go`, `loc_generated.go`, `diagnosticMessages.generated.json`, and `loc/*.json.gz` via `npx hereby generate:diagnostics`.
9. **[tsc/internal/ls/hover.go](../../../tsc/internal/ls/hover.go)** (no code changes)
   - `getDocumentationFromDeclaration` already writes `*@` + `tag.TagName().Text()` + `*` in Markdown (`*@@*`) and `@` + `tag.TagName().Text()` in plain text (`@@`), followed by ` — ` and the tag comment.

### Error Handling and Risks

- **Generated diagnostic identifier renames:** Changing `@tsplus` to `@@` in `diagnosticMessages.json` changes the generated Go variable names in `diagnostics_generated.go`. Every reference in `tsc/internal/parser/tsplus.go` must be updated to match the generated names.
- **Upstream JSDoc regressions:** A repo search found only `jsDocSee2` (`@@@@@@`) among upstream tests. The preceding-`@` guard protects it; running `npx hereby test` will detect any other unexpected match.
- **Accidental over-replacement during migration:** Replacing `@tsplus` across tests, examples, and docs must preserve `@tsplus-types/`, `@tsplus-examples/typeclasses`, `tsplus/LazyArgument`, `__tsplusTrace`, `lib.tsplus.d.ts`, and compiler option names. Review `git diff` carefully before accepting.
- **Compatibility impact:** Breaking syntax change for source and `.d.ts` files containing `@tsplus` annotations. External JSON annotation files (`tsPlusTypes`) are unaffected because their schema stores `kind`, `typeName`, `name`, and `priority` without a prefix.
- **Existing uncommitted HKT changes:** Leave unrelated edits on `feat/higher-kinded-types` untouched; only replace `@tsplus` occurrences in files that contain them (such as `tsc/internal/tsplustest/hkt_test.go`).
- **Empty `/** @@ */` tags:** Parsed as a `KindJSDocUnknownTag` with nil `CommentList()`, ignored by `ExtractTsPlusAnnotations` just like `/** @tsplus */` today.

### Testing Strategy

- **Scanner and parser unit tests:** `tsc/internal/parser/tsplus_test.go` covers valid `@@` grammar across TS, TSX, JS, and JSX; verifies `@tsplus`, `@@fluent`, `@@@`, `@@@@@@`, and `@@` inside backticks and fenced code blocks are ignored; verifies inline `/** 日本語 @@ fluent */` works; verifies `/** @@ */` produces no records or diagnostics; verifies repeated/concurrent extraction.
- **Package, integration, and LSP tests:** `tsc/internal/tsplus`, `tsc/internal/tsplustest`, `tsc/internal/checker`, `tsc/internal/compiler`, `tsc/internal/ls`, `tsc/internal/fourslash/tests` (including `*@@* — ...` hover assertions and `jsDocSee2`).
- **Compiler golden tests and baselines:** `hktImplicitFactories`, `hktKindVariance`, `hktTsPlusIntegration`, `tsplusIntegrated`, `tsplusIntegratedErrors`.
- **Packaging smoke test, example project, and full suite:** `Herebyfile.mjs` (`typescript:test-package`), `npx hereby test`, `npx hereby format`, `npx hereby lint`, `npx hereby build`, and `npm start` inside `examples/typeclasses/`.

## 5. Implementation Tasks and Verification

- [x] **T1. Add `@@` JSDoc scanning/parsing and remove detached `tsPlusJSDoc` pass**
  - Add `canFollowDoubleAt` and `CanFollowJSDocDoubleAt`, and update `ScanJSDocCommentTextToken` in [tsc/internal/scanner/scanner.go](../../../tsc/internal/scanner/scanner.go).
  - Remove `tsPlusJSDoc` from [tsc/internal/parser/parser.go](../../../tsc/internal/parser/parser.go).
  - Remove `tsPlus` parameter from `parseJSDocForNodeWorker`, update tag-start guards (lines 239, 598, 1196), and handle the second `@` token in `parseTag` in [tsc/internal/parser/jsdoc.go](../../../tsc/internal/parser/jsdoc.go).
  - _Requirements: R1.1, R1.2, R1.3, R1.4, R1.5_

- [x] **T2. Switch annotation extraction and external overlay blocking to `@@`**
  - Update fast path (`"@@"`), tag match (`"@"`), and remove `e.jsdoc` / `canFollowTsPlusJSDocAt` in [tsc/internal/parser/tsplus.go](../../../tsc/internal/parser/tsplus.go).
  - Remove `escapedTags` detached parse and update tag match (`"@"`) in [tsc/internal/parser/tsplus_external.go](../../../tsc/internal/parser/tsplus_external.go).
  - _Requirements: R2.1, R2.2, R2.3, R2.4_

- [x] **T3. Switch declaration emit to `@@`**
  - Update `\n * @tsplus ` and `\n * @tsplus location ` to `\n * @@ ` and `\n * @@ location ` in [tsc/internal/transformers/tsplustransforms/declarations.go](../../../tsc/internal/transformers/tsplustransforms/declarations.go).
  - _Requirements: R3.1_

- [x] **T4. Update bundled library and diagnostic messages and regenerate outputs**
  - Update [tsc/internal/bundled/libs/lib.tsplus.d.ts](../../../tsc/internal/bundled/libs/lib.tsplus.d.ts) and run `npx hereby generate:bundled`.
  - Update the 12 annotation-format messages (TS50006–TS50014, TS50017, TS50023, TS50024) in [tsc/internal/diagnostics/diagnosticMessages.json](../../../tsc/internal/diagnostics/diagnosticMessages.json), run `npx hereby generate:diagnostics`, and update the 12 constant references in [tsc/internal/parser/tsplus.go](../../../tsc/internal/parser/tsplus.go).
  - _Requirements: R3.2, R3.3_

- [x] **T5. Update parser tests and add `@@` edge-case coverage**
  - Update [tsc/internal/parser/tsplus_test.go](../../../tsc/internal/parser/tsplus_test.go) to use `@@`.
  - Replace `TestTsPlusEscapedTagNames` with tests verifying that `@tsplus` is ignored, `@@fluent` without space is ignored, `@@@` and `@@@@@@` are ignored, `email@@example.com` is ignored, `@@` inside backticks and fenced code blocks is ignored, `/** @@ */` is ignored, and inline `/** 日本語 @@ fluent */` parses properly.
  - _Requirements: R1.1, R1.2, R1.3, R1.5, R2.1, R2.2, R3.3_

- [x] **T6. Migrate remaining Go tests, fourslash tests, `Herebyfile.mjs`, and compiler baselines**
  - Update [Herebyfile.mjs](../../../Herebyfile.mjs) (`typescript:test-package` smoke test from `@tsplus getter` to `@@ getter`).
  - Update `@tsplus` annotations and hover expectations (`*@@* — ...`) across `tsc/internal/checker/tsplus_registry_test.go`, `tsc/internal/compiler/tsplus_*_test.go`, `tsc/internal/execute/tsctests/tsplus_*_test.go`, `tsc/internal/fourslash/tests/tsplus*_test.go`, `tsc/internal/ls/tsplus_*_test.go`, `tsc/internal/project/tsplus_test.go`, `tsc/internal/tsplus/declaration_index_test.go`, and `tsc/internal/tsplustest/*`.
  - Update the 5 compiler test cases under `tsc/testdata/tests/cases/compiler/` (`hktImplicitFactories.ts`, `hktKindVariance.ts`, `hktTsPlusIntegration.ts`, `tsplusIntegrated.ts`, `tsplusIntegratedErrors.ts`).
  - Run compiler tests and accept updated baselines via `npx hereby baseline-accept`, inspecting `git diff tsc/testdata/baselines/reference`.
  - _Requirements: R2.1, R2.3, R3.1, R3.4, R4.1, R4.2_

- [x] **T7. Migrate `examples/typeclasses/` and `docs/tsplus/reference.md`**
  - Update `examples/typeclasses/README.md` and `examples/typeclasses/src/*.ts` (leave `@tsplus-examples/typeclasses` in `examples/typeclasses/package.json` unchanged).
  - Update [docs/tsplus/reference.md](../../../docs/tsplus/reference.md) to document `@@` syntax.
  - _Requirements: R4.3_

- [x] **T8. Run full verification, formatting, lint, and example build**
  - Run the verification commands below and confirm zero regressions.
  - Inspect `git diff` to confirm no `@tsplus-types/`, `@tsplus-examples/`, option names, or unrelated HKT edits were altered.
  - _Requirements: R1, R2, R3, R4_

### Verification Commands

```sh
# T1–T5: scanner and parser tests
go -C ./tsc test ./internal/parser ./internal/scanner

# T6: ts-plus unit, emit, declaration, LS, and fourslash tests (including jsDocSee2)
go -C ./tsc test ./internal/tsplus ./internal/tsplustest ./internal/checker ./internal/compiler ./internal/ls ./internal/fourslash/tests -run 'TsPlus|tsplus|jsDocSee2'

# T6: compiler baseline tests
go -C ./tsc test -run='TestLocal/(hktImplicitFactories|hktKindVariance|hktTsPlusIntegration|tsplusIntegrated|tsplusIntegratedErrors)' ./internal/testrunner

# T8: full validation, formatting, lint, and build
npx hereby test
npx hereby format
npx hereby lint
npx hereby build

# T8: example project build and runtime assertions
npm --prefix examples/typeclasses start
```
