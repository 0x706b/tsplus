# P11 — Language services

## Implemented scope

Language-service requests consume the same checker-local signatures and original-node selections as checking and emit. No TypeScript-server protocol types or emitted-JavaScript navigation layer are introduced.

### Semantic preparation and lifetime

`tsc/internal/checker/tsplus_services.go` owns the service-facing algorithms. `PrepareTsPlusLocation` uses the checker already held by the request: it recognizes declaration-tagged containing Do calls, checks the outer containing binary expression when extension registrations exist, and normally checks the queried extension access/call. This establishes contextual bindings and committed operation selections before diagnostics. Preparation is transactional, observes cancellation, and restores the prior checker context. It does not acquire another checker.

Preparation is deliberately not a whole-source-file check. Testing found that doing so changes ordinary generic hover presentation (`B<string>.bar` becomes `B<T>.bar`). Ordinary files with only the bundled macro declarations do not need extension-access checking. Reference searches check the requested source files to enumerate selected uses, but ordinary reference searches without extension/global identities retain the ordinary algorithm.

Checker-owned symbols/signatures are used only during the caller's acquisition. Reference nodes, annotation IDs, and provenance remain tied to the current immutable program/index; nothing is retained across edited snapshots. Automatic metadata/watch invalidation remains P12.

### Completions and signature presentation

- Applicable fluents, supported flattened pipeables, getters, statics, companions, and configured global names enter the existing completion sorting, filtering, and deduplication paths. Native properties win, receiver applicability is checked, and `__call` is not advertised as a dot member.
- Value-position completion accepts companion-tagged type declarations, including in-program auto-import candidates. Symbols from auxiliary auto-import programs are not passed into the current checker.
- Global names preserve normal local value/type shadowing. Their last-write-wins registrations are not reconstructed from spelling.
- Synthetic completion symbols carry the exposed name, adapted type, and backing declarations. Completion details describe the requested candidate, not a different call already present at the cursor.
- Hover uses instantiated selected signatures, getter return types, original documentation/JSDoc, and the original source-token range. Operators have operation-aware hover; ordinary macro/derived-value hover remains normal type information, not a derivation-tree renderer or a general macro classification.
- Fluent self is hidden and pipeables use the checker's existing flattening. Signature-help candidates retain pointer identity for overload/active-parameter selection; provenance supplies exposed names even for incomplete calls with no committed winner.
- The shared display adapter hides an unsupplied final `__tsplusTrace` consistently and preserves resolved return/predicate types, target/mapper, and semantic signatures. Supplied trace arguments remain visible in help. Rest parameters merely bearing that name remain ordinary visible parameters. Disabled mode leaves signatures unchanged.

### Definitions, references, highlights, and rename

Definitions map selected operations to backing source declarations, including selected function overloads and original pipeable declarations. Callable references support transparent callee wrappers. Indexer operations use the opening bracket's source token; index argument identifiers retain their ordinary definition/reference meaning.

Reference searches seed from the selected annotation ID or annotations on the resolved backing symbol, not the exposed spelling. Equal-spelled operations on unrelated targets stay separate. Ordinary backing calls/import references are merged with extension uses and deduplicated. Operator declaration/use queries are symmetric. Document highlights reuse this engine and respect the caller's file restriction. Declaration inclusion is handled by the existing LSP conversion.

Global aliases use import-specifier declaration identity, not the global annotation ID alone: one import annotation can register several independent names. Confirmed fallback uses are included while shadowing locals are excluded. An alias query retains ordinary alias-reference semantics; querying the exported target also connects its global registrations and implicit uses. Value and type-position globals are tested.

Only explicit operations in `Plan.Operations` become extension references. Do's synthesized map/flatMap composition and optimized data-first provenance do not invent source references on the macro identifier.

Rename preparation and direct rename both reject extension-backed occurrences/declarations/aliases, affected global bindings and targets, and externally annotated declarations whose metadata would require coordinated edits. The existing LSP rename error (`You cannot rename this element`) is used; no new compiler diagnostic family is needed. Ordinary unrelated/local rename remains supported. Annotation-payload/external-JSON edit generation is not implemented, and reference availability never implies rename safety.

## Integration boundaries

Feature logic lives in dedicated checker and LS `tsplus_*.go` files. Small hooks in ordinary `completions.go`, `hover.go`, `signaturehelp.go`, `definition.go`, `findallreferences.go`, and `rename.go` are necessary to reuse request-owned checkers, upstream completion/display machinery, source-range mapping, reference grouping, and rename validation. Document highlights need no separate feature hook because they already consume the shared reference engine. No AST/type/signature changes or generated protocol assets were required.

## Tests and validation

Twenty-two new top-level tests (with further per-form subtests):

- `tsc/internal/fourslash/tests/tsplusPresentation_test.go`: generic fluent/pipeable/getter/static/callable/index/operator hover, docs, contextual binary operands, self/trace hiding, overload selection, completion applicability/details/native precedence, companions and auto-imports, globals/type and value shadowing, Do bindings, disabled mode, and rest-trace regressions.
- `tsc/internal/fourslash/tests/tsplusNavigation_test.go`: pre-diagnostic LSP definition/reference/highlight requests, declaration/operator symmetry, updated reference membership after edits, rename refusal/ordinary rename eligibility, and hover/signature/completion updates after source edits. The three new protocol baselines were individually reviewed and accepted.
- `tsc/internal/ls/tsplus_navigation_test.go`: original definitions, unrelated same-named operations, callable wrappers, index brackets versus index-argument identifiers, operator symmetry, ordinary explicit calls/imports, declaration filtering, restricted highlights, globals and multiple-specifier identity, direct rename without preparation, no fabricated Do references, probe/display isolation, cancellation, repeated checking, disabled mode, and distinct checkers over shared parsed files with `SingleThreaded: false`.

Passed:

```sh
go -C tsc test ./internal/checker ./internal/compiler ./internal/ls -count=1
go -C tsc test ./internal/ls ./internal/fourslash/tests \
  -run 'TsPlusNavigation|TsPlusPresentation|TestQuickInfoOnMergedInterfacesWithIncrementalEdits' -count=1
TS_TEST_PROGRAM_SINGLE_THREADED=false go -C tsc test -race -count=1 \
  ./internal/checker ./internal/compiler ./internal/ls ./internal/fourslash/tests \
  -run 'TsPlus|TestQuickInfoOnMergedInterfacesWithIncrementalEdits'
```

The first race invocation exceeded its 200-second tool timeout during build; rerunning with a longer allowance passed all four packages.

The initial full fourslash suite was also executed at `027833fde3`. It had **58 failing top-level tests that predate P11**, mostly exact completion lists affected by the added library and library/project-reference baselines. A Go overlay restoring all six modified upstream LS integration files to their pre-P11 versions reproduced the same failing-test set and identical failure-detail messages (excluding timing/order). The new P11 tests pass. At that point, existing failing baselines were not accepted or rewritten; that result was not a passing full-suite claim.

A subsequent [branch-base comparison and root-cause investigation](fourslash-failure-analysis.md) established that these are **TSPlus-introduced failures, not failures at the branch point**: the full suite passes at `d17f410331` and reproduces all 58 at `027833fde3`. P3's automatic library inclusion adds `Derive`/`Do`/`Pipeable` or `PipeableFirst`/`PipeableShift` to 50 inherited exact completion lists. Eight project-state tests (16 leaves) also encounter a mock-library collision: the build harness fills `lib.tsplus.d.ts` with the same mock standard-library declarations as the ordinary default library, producing duplicate declarations and changed build info. Suppressing only implicit tsplus-library loading through a temporary Go overlay makes the ordinary fourslash suite pass with all P11 hooks retained. No implementation or reference-baseline changes were applied by that initial investigation.

The subsequent [fourslash environment isolation](fourslash-isolation.md) now makes inherited fixtures opt out and TSPlus fixtures explicitly opt in, including configured projects and preliminary builds. Normal compiler defaults remain unchanged. The full fourslash suite now passes, as do the compiler/project/LS/options packages and focused race validation. Sixteen state baselines initially recorded the host-injected false option and size increase. The [shared harness-only presentation follow-up](../step-12/cli-isolation.md) restores all sixteen to their pre-isolation bytes and shares the same provenance-aware display policy with CLI tests. Raw options, files, snapshots, and semantic/incremental comparisons remain untouched; explicit ts-plus fixtures stay unfiltered. Full execute/fourslash/options/projection suites and bounded race validation pass against the original references.
