# ts-plus port: P2 annotation extraction and validation

## Scope and status

P2 of the [port plan](../../../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) implements source annotation extraction, declaration attachment and collection eligibility, syntax validation, and program-level annotation diagnostics. Ordinary compiler hosts now populate P1's immutable annotation index from source files. This step does not register semantic extensions, change name resolution or inference, lower expressions, or preserve declaration metadata during emit; those remain later steps.

The source's 37 diagnostic messages are registered through the target's normal generator after checking for numeric collisions. This is not implementation of every diagnostic's semantic producer: only annotation-form, export, and auto-order validation are produced here. Source wording, including the incomplete quotation in diagnostic 50024, is retained.

The `tsPlusEnabled` option is introduced ahead of the remainder of P3 because P2 must suppress annotation validation when disabled. It preserves `TSUnknown` versus `TSFalse`: omitted and true enable extraction; explicit false returns an empty index and no ts-plus syntax diagnostics. Its normal option model generates API fields, CLI/config parsing, schemas, and semantic/emit/build-info comparisons. Message 50025 is the option's help description, not an error. External types/configuration, libraries, discovery, mapping, watch inputs and P3's broader option tests remain unimplemented.

## Implementation and ownership

Paths below are relative to `typescript-go/`.

| Owner | Contract |
|---|---|
| `tsc/internal/parser/tsplus.go` | `ExtractTsPlusAnnotations` operates on a finalized file and returns source-only annotation records and an independent diagnostic slice. No parse-diagnostic or declaration metadata fields are changed. JSON and disabled extraction return no records/errors. |
| `tsc/internal/tsplus/metadata.go` | `Annotation.InProgramRegistry` separates declaration/parameter metadata from declarations eligible for program-wide collection. `FileAnnotations.Source` and `Index.Declarations` retain both kinds; semantic registration must honor the flag and the annotation kind. |
| `tsc/internal/compiler/tsplus.go` | Each program extracts its finalized sources once under P1's `sync.Once`, constructs immutable file records/identities in stable file order, and retains source annotation diagnostics separately from ordinary parser diagnostics and future external-input diagnostics. |
| `tsc/internal/compiler/program.go` | Syntactic diagnostic retrieval includes ts-plus source diagnostics, including requests before semantic checking. Parsed source diagnostics remain unchanged, allowing enabled and disabled programs to share source trees. |
| `tools/scripts/tsc/options.ts` and generated outputs | Tri-state enablement, CLI/config/API/schema registration, and invalidation comparisons. Extraction does not depend on parse-cache options because it is program-owned rather than cached as option-dependent syntax data. |
| `tsc/internal/diagnostics/diagnosticMessages.json` and generated outputs | All 37 source messages, plus option help message 50025. Generated declarations and source localization keys are produced by `generate:diagnostics`. |

The optional P1 `TsPlusAnnotationHost` remains a complete-index input hook, not an external overlay merger. When provided, a non-nil host index replaces the default source index; source validation is still computed independently. A disabled program does not invoke this hook. P3 must provide project-owned overlays through this boundary, preserve extracted source records and precedence, and implement effective input versioning and dependency tracking. No process-global annotation, project, filesystem, or semantic cache is introduced here.

### Explicit JSDoc extraction

Go ordinarily parses TypeScript JSDoc lazily. The pass explicitly visits supported declaration/parameter owners after source finalization and normally uses the lock-protected `Node.JSDoc` cache. It derives annotation errors directly from tag nodes rather than expecting the lazy parser's discarded diagnostic buffer to preserve them. JavaScript, TypeScript, TSX/JSX, and eager `@see`/`@link` paths share annotation validation. Structured/link-bearing annotation comments are not flattened into strings.

Unicode-escaped JSDoc tag identifiers need a narrow exception. The Go scanner can cook these identifiers, but its ordinary tag-start prefilter does not accept a leading escape. Source ts-plus does accept such spellings. For files with raw `@\u`, extraction uses a detached JSDoc parse and an extraction-local cache; it shares the existing JSDoc parser worker rather than duplicating its grammar. A parser-local flag enables escaped starts only in this detached pass. It does not replace the shared source JSDoc cache, alter ordinary JSDoc parsing, or survive return to the parser pool. Embedded escapes in identifiers use the scanner's existing cooking support.

### Grammar and attachment compatibility

- Tags use the cooked, exact name `tsplus`. Comments split on literal spaces, not arbitrary whitespace. Repeated spaces can make required fields empty; tabs are not separators; extra fields normally remain ignored.
- Prioritized annotations preserve JavaScript `parseFloat` prefix behavior: missing/empty priority defaults to zero, negatives become zero, numeric suffixes are accepted, positive infinity/overflow are accepted, and nonnumeric prefixes are diagnosed. The decimal-prefix matcher includes exponents and JavaScript's leading whitespace set.
- Functions and single-variable **statements** use the value grammar. The latter attach statement tags to the sole declaration, regardless of `var`/`let`/`const`, destructuring, or initializer callability. Multi-declarator statements skip this grammar and export validation. Function/class expressions and arrow functions do not independently acquire value/type extension tags.
- Classes, interfaces, and type aliases accept type, companion and no-inherit tags. Only classes accept static tags; only classes/interfaces validate `derive nominal`. Value derivation comments retain their full payload without interpreting rule arguments.
- Exact `auto` tags are attached to ordinary parameters; the special `this` branch bypasses them. Each non-auto parameter following an auto parameter is diagnosed. Parameter checking includes declarations, methods, arrows, and signature/type forms.
- Call signatures retain the source's broader `macro` prefix recognition; construct signatures do not. Named imports with string module specifiers retain `global` prefix recognition, including a coexisting default import. Default-only, namespace and side-effect imports are ignored. Relative-path validation belongs to P4, not this syntax pass.
- Global implicit variables require the exact first command `implicit` and no `local` substring anywhere in the payload. Local implicit metadata requires exactly `implicit local`; similar spellings are not normalized into evidence.
- Tail recursion records require exactly `tailRec`, following the approved shared-recognizer requirement rather than the source transform's unsafe prefix behavior. Validation/lowering remains P10.
- Location-prefix records retain tag identity, order, raw payload and any quoted override. The first malformed or empty prefix must still be able to mask a later tag. Quoted matching is greedy, accepts trailing material, does not decode escapes, and uses JavaScript's line-terminator exclusions. Import mapping/fallback and use of these records remain later work.

### Collection boundaries

Two separate walks prevent syntax metadata from becoming accidental global extensions. The syntax walk can retain local annotations and validate their forms. The statement collection walk determines `InProgramRegistry` and checks required export modifiers; it does not descend into function bodies.

Named/exported values require an explicit modifier, even in exported namespaces or `global` blocks. A later `export { name }` does not qualify. Type/interface/class declarations may omit export inside the source's inherited special namespace mode: identifier-named `global` or an explicitly exported module with a module-block body enables that mode. Dotted namespace bodies are not traversed by this collection branch. Destructured values and anonymous class statics cannot become named operations. Variable unify annotations remain syntax records, not registered unifiers. Unknown commands matching the source's export-required prefixes can still produce export errors.

Records retain original declaration pointers and tag spans. Diagnostic spans use Go byte positions and guard missing declaration names; they do not reproduce the source's unsafe name assertion or assume UTF-16 offsets.

## Necessary upstream integration

Feature logic remains in dedicated ts-plus files. Small changes outside them are necessary:

- `compiler/program.go`: the source diagnostic map and one syntactic-diagnostic integration hook, because program options govern validation and source trees can be shared by differently configured programs.
- `parser/parser.go`: a parser-local detached-JSDoc mode flag, reset by the existing pool reset.
- `parser/jsdoc.go`: factor the existing lazy parser entry into a reusable worker and route its three tag-start checks through a helper that preserves ordinary behavior unless the detached mode is active. This avoids duplicating the JSDoc grammar or modifying the scanner's behavior for ordinary parsing.
- Normal option/diagnostic generator inputs and their generated artifacts.

No checker algorithms, binder/name resolver, ordinary syntax grammar, AST annotation fields, general plugin framework, or global parser mode are added.

## Executable coverage

`tsc/internal/parser/tsplus_test.go` covers recognized/malformed value and type forms, literal-space/tab behavior, surplus fields, numeric priorities, multiple blocks and malformed-plus-valid tags, statement/declaration ownership, multi-variable statements, destructuring, class expressions and anonymous class statics, namespace inheritance and dotted boundaries, later export lists, local validation, Unicode byte spans, escaped tag names, auto ordering/this parameters, call versus construct signatures, named global imports, exact local implicits/tailRec, location-prefix records, JSON, disabled mode, repeated parsing and concurrent extraction.

`tsc/internal/compiler/tsplus_annotations_test.go` covers automatic source indexing/identity/order, concurrent index and syntactic-diagnostic requests, file-specific/all-file diagnostics before checking, and enabled/disabled programs sharing identical parsed files. CLI tests preserve omitted/true/false enablement. P1's multi-checker, cancellation and emit-preparation tests continue to pass with real default extraction.

A pinned source-compiler probe verified numeric-prefix/negative/infinite/invalid-priority behavior and escaped tag recognition. It also confirmed that a JSDoc comment immediately after a namespace's opening brace on the same line is not attached; namespace tests use attached comments rather than treating that source behavior as a collection failure.

An independent read-only review identified the escaped-tag fast-path gap; the detached parser correction and regression tests address it. This is syntax/metadata coverage, not extension checking or runtime feature coverage.

## Validation

Run from `typescript-go/` using its required Go 1.27 toolchain:

```sh
npx hereby generate:diagnostics generate:compileroptions
npx hereby test:codegen

go -C tsc test -count=1 ./internal/parser ./internal/tsoptions ./internal/compiler ./internal/checker ./internal/tsplus ./internal/tsplustest ./internal/project ./internal/ls ./internal/transpile
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race -count=1 ./internal/parser ./internal/compiler ./internal/tsplustest ./internal/project

go -C tsc test ./internal/testrunner -run='TestLocal/tsplusOrdinaryBaseline' -count=1 -v
go -C tsc test ./internal/fourslash/tests -run='TestTsPlusOrdinaryBaseline$' -count=1 -v

node_modules/.bin/dprint check 'tsc/internal/parser/tsplus*.go' 'tsc/internal/compiler/tsplus*.go' tsc/internal/parser/parser.go tsc/internal/parser/jsdoc.go tsc/internal/compiler/program.go tsc/internal/tsplus/metadata.go tools/scripts/tsc/options.ts
git -c core.whitespace=cr-at-eol diff --check
```

CRLF generator/input formatting is retained; the whitespace check recognizes CRLF rather than reporting every generated added line as trailing whitespace. Code-generation tests pass (58 tests). The focused package and race suites pass. Compiler/editor ordinary baselines are checked without accepting new baselines. No full upstream conformance suite, implemented-feature runtime semantics, external metadata/watch integration, or performance threshold is claimed.
