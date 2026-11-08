# Demand-driven ts-plus references

This implements finding #4 in the [architecture review](../architecture-review.md).

## Research and boundary

The previous `Checker.TsPlusReferenceNodes` identified a reference family, called
`checkSourceFile` for every supplied source file, and recursively visited every
AST. Both cold and warm requests took this route. Ordinary reference discovery
instead uses `SourceFile.GetNameTable` and `getPossibleSymbolReferencePositions`
before verifying candidate tokens semantically.

The language service now owns ts-plus candidate discovery in
`tsc/internal/ls/tsplus_navigation.go`:

- Named extension and global-import families use the same name-table and source
  position filters as ordinary references. A supplementary search for `\u`
  sequences preserves decoded identifier matches that the ordinary raw-text
  helper misses, without walking complete ASTs.
- Operator families search for their annotated operator spelling and retain only
  exact binary-operator tokens. Comments, literals, unary operators, and longer
  operator tokens are excluded by source-token identity and ownership.
- Index families enumerate opening brackets owned by element-access expressions.
  The index argument keeps its ordinary identifier meaning.
- Callable extension families have no fixed receiver spelling. They enumerate
  opening parentheses owned by call expressions, then inspect the identifier or
  property-name target, including targets wrapped in parentheses, assertions,
  non-null assertions, or `satisfies`. The literal name `__call` also remains
  a named candidate so bare getter/static accesses are not lost.

The checker exposes a checker-lifetime `TsPlusReferenceSearch` containing the
family's declarations, candidate spellings/shapes, and private annotation/global
identities. `TsPlusReferenceMatches` prepares only the supplied candidate's
contextual owner and tests selected annotation identity or global provenance.
It neither accepts a source-file list nor checks/traverses complete files.

Declaration nodes are included directly, results retain source-file/source order,
and the existing ordinary reference pipeline supplies explicit implementation
calls and imports. Merging/deduplication, rename restrictions, highlights,
cancellation handling, and checker acquisition ownership remain in place.

## Regression coverage

`tsc/internal/ls/tsplus_references_test.go` and
`tsplus_references_completeness_test.go` add:

- A cold search that leaves unrelated getter expressions unselected in both the
  candidate's file and an unrelated file. Explicit preparation afterward proves
  that each expression would publish a selection if checked.
- Direct candidate-filter assertions for named, operator, index, and callable
  families, including comments, strings, grouping/array syntax, unary operators,
  and a file with no candidates.
- Operator and index reference symmetry from declarations and each use, before
  and after semantic diagnostics, with native-expression decoys.
- Escaped fluent/global identifiers and bare getter/static `__call` members,
  queried from declarations and uses before and after diagnostics.

Existing navigation regressions also cover named-family identity, globals and
shadowing, explicit calls/imports, call-target wrappers, cancellation,
pre-diagnostic editor requests, highlights, and edited snapshots.

## Validation

From the `typescript-go` repository root, using a temporary session-specific
absolute `GOCACHE`:

```sh
go test ./tsc/internal/checker ./tsc/internal/ls ./tsc/internal/tsplustest ./tsc/internal/tsplus -count=1
go test ./tsc/internal/fourslash/tests -run 'TsPlus|TSPlus' -count=1
```

Both commands passed. An independent read-only review identified the escaped
identifier and bare `__call` completeness cases above; their fixes and regressions
were re-reviewed with no remaining issues found.

This change does not establish a request-latency benchmark. Punctuation families
still search source text in each supplied file, and a relevant candidate can
require checking its enclosing contextual expression. The improvement is the
removal of unconditional whole-file semantic checking and full AST traversal,
not a claim that all reference requests are file-local or constant-time.
