# Namespace-qualified companion lookup

This design lets namespace-qualified expressions resolve synthetic companions without treating interfaces or type aliases as runtime exports. It is a proposed implementation plan. Implementation did not start.

Paths below are relative to the `tsplus` repository unless stated otherwise.

## 1. Goal and acceptance criteria

A synthetic companion is an interface or type alias with an `@@ companion` tag and no runtime value. The compiler replaces its static accesses and calls with references to registered operations.

These expressions must work when `Monoid` is a synthetic companion:

```ts
import * as P from "./typeclass.js";

const sum = P.Monoid<number>({
  combine: (x, y) => x + y,
  nat: 0,
});
const operation = P.Monoid.someStatic;
const nestedOperation = P.Nested.Monoid.someStatic;
```

The implementation meets the goal when all of these conditions hold:

1. Qualified companion calls preserve explicit generic arguments, type inference, and contextual parameter types.
2. Qualified static accesses and calls work through direct exports, barrel exports, aliases, and nested namespaces.
3. Explicit type-only namespace imports and re-exports work for supported companion static accesses and calls. This includes named, star, and namespace re-export paths.
4. Generated JavaScript references the selected operation and does not evaluate the erased companion or its namespace path.
5. Runtime members and lexical shadowing keep their existing precedence. Ordinary runtime values accessed through type-only paths remain errors.
6. In the containing fncts repository, `packages/base/src/data/number/instances.ts:9` compiles without the missing `Monoid` property error or the resulting implicit-`any` parameter errors. No fncts source changes are required.

## 2. Scope and explicit exclusions

The fix covers dot-qualified synthetic companion calls and static accesses. It follows the existing named-companion behavior for explicit type-only paths. Existing class and runtime-value behavior stays unchanged.

The following items are outside this fix:

- Runtime companion objects are not created.
- Companions do not become first-class values. Storing or passing `P.Monoid` remains unsupported.
- Bracket access and optional-chain support are not added.
- Writes, updates, and deletes do not become valid companion operations.
- Editor completion features are not added. Existing semantic symbol queries must remain consistent with checker results.
- Unrelated compiler behavior and existing fncts source edits are not changed.

## 3. Current behavior and relevant code references

`lookupTsPlusCompanion` in `tsc/internal/checker/tsplus_names.go` supplies a fallback for lexical value lookup. It finds a tagged type symbol and resolves aliases to the underlying companion. Ordinary value lookup takes precedence. Existing tests in `tsc/internal/tsplustest/registration_test.go`, under `TestTsPlusNames`, explicitly allow named type-only imports of pure type companions.

`checkPropertyAccessExpression` in `tsc/internal/checker/checker.go` checks a property access receiver before resolving its property. For `P.Monoid`, ordinary property lookup reaches `getPropertyOfTypeEx`, which excludes pure type exports in expression positions. For `import type * as P`, checking the receiver can also report a type-only value-use error before lookup reaches `Monoid`.

`getTypeOfSymbol` and `getTsPlusCompanionType` already provide a synthetic companion type once the correct symbol resolves. `tsPlusCompanionReference` in `tsc/internal/checker/tsplus_members.go` identifies the companion from the expression's symbol, rather than from any structurally compatible value.

`tsPlusCompanionStatic` and `getTsPlusCallSignatures` in the same file select static operations and `__call`. Synthetic companion operations have no runtime receiver. The existing emit preparation and transformer paths consume those selections.

`tsPlusCompanionUse` currently tests only the parent's expression kind and receiver identity. It does not reject an optional-chain parent. As a result, the qualified expression itself can pass that predicate even when its enclosing static access or call is optional.

`resolveTsPlusValueNameNoFallback` in `tsc/internal/checker/tsplus_property_keys.go` already creates a resolver with both fallback hooks and both resolution callbacks disabled. It resolves without diagnostics or reference marking. Reuse this setup rather than duplicating it.

Namespace export tables do not describe every runtime property. A merged variable and namespace can keep runtime properties on the variable's object type and type exports in the namespace table. `getExportsOfModuleWorker` also combines CommonJS `export =` exports with type-only declarations from the original module. Both cases require a runtime-property guard before companion lookup.

The earlier diagnostic reproduction confirmed that named imports work both directly and through a barrel. Namespace imports fail both directly and through a barrel, so a barrel export is not necessary to reproduce the bug.

## 4. Proposed approach, key decisions, and reasons

Add a narrow qualified-companion resolver in `tsc/internal/checker/tsplus_names.go`. Invoke it from `checkPropertyAccessExpression` before ordinary receiver checking.

The resolver follows these steps:

1. Accept only supported dot-qualified companion-use contexts. Add `&& !ast.IsOptionalChain(parent)` to `tsPlusCompanionUse`, so an optional enclosing static access or call cannot activate either named or qualified companion fallback. Also retain the existing optional-chain guards for the expression path itself. Leave unsupported expressions to the ordinary checker without caching a synthetic companion symbol.
2. Generalize `resolveTsPlusValueNameNoFallback` to `resolveTsPlusNameNoFallback(location, name, meaning)`. Preserve its disabled fallback hooks and callbacks, `nameNotFoundMessage = nil`, and `isUse = false`. Update its existing property-key callers to pass `ast.SymbolFlagsValue`, so their behavior does not change.
3. Resolve the root with that helper and `meaning = ast.SymbolFlagsValue | ast.SymbolFlagsNamespace`. Reject missing and unknown symbols. Accept the root only if `c.getSymbolFlags(root)&ast.SymbolFlagsNamespace != 0`. Do not look up namespace meaning alone, because that can skip a local runtime binding and find an outer namespace with the same name. Keep the original root symbol for reference marking after success.
4. At each container, first apply `c.getMergedSymbol` without replacing the container with its alias target. After the runtime-precedence guard in Step 5, look up the next name in `c.getExportsOfSymbol(container)` and apply `c.getMergedSymbol` to the result. Only if that lookup returns `nil` and `container.Flags()&ast.SymbolFlagsAlias != 0`, resolve the alias. Reject `c.unknownSymbol`, apply merge normalization and the runtime-precedence guard to the resolved target, and try its exports. This is the own-exports-first order in `resolveQualifiedName`. It preserves local namespace exports on a symbol that also contains a re-export alias. Require intermediate results to have namespace meaning, and repeat this order for every segment, including ordinary and explicit type-only export paths.
5. Before taking each export-table step, preserve runtime-property precedence at the root and every intermediate container. Inspect the container's effective runtime target, including alias targets and the `export =` target from `c.resolveExternalModuleSymbol`. Keep that runtime inspection separate from Step 4's export lookup order: resolving an alias for this guard must not discard the original container's own exports. Apply the guard whenever `container.Flags()&(ast.SymbolFlagsValue&^ast.SymbolFlagsValueModule) != 0`, using the effective target as `container` for this test. This bitmask includes merged function or class declarations even when they also have `ValueModule`. Apply it regardless of whether the source path uses type-only imports or re-exports. Compute `t := c.getTypeOfSymbol(container)`. If `IsTypeAny(t)` or `t == c.silentNeverType`, abandon companion fallback. Otherwise, look up the next name with `c.getPropertyOfTypeEx(t, name, false, false)`. If a runtime property exists, abandon companion fallback. In either case, let the ordinary checker handle the whole expression. Retain the original external module for typedef exports.
6. Require the terminal symbol, after merge and alias resolution, to be a tagged interface or type alias with no runtime value. If a runtime value exists, leave resolution to the ordinary checker.
7. Only after the complete supported path succeeds, call `c.symbolReferenced(root, ast.SymbolFlagsNamespace)`, cache the terminal symbol on the qualified expression, and return its existing synthetic companion type. Failed probes must not mark references or cache synthetic symbols.

The resolver examines the complete namespace path without checking its prefixes as runtime expressions. This permits a type-only namespace import for a supported companion use without suppressing ordinary type-only diagnostics globally. Intermediate namespaces are lookup containers, not newly permitted runtime values.

The enclosing static access or call then uses the existing companion selection and rewrite paths. Missing members and invalid arguments remain errors. The resolver must not publish an operation before the existing selection machinery accepts it. Failed overload selection must not leave a committed rewrite plan.

Runtime precedence remains unchanged. A local runtime object, a value-bearing declaration, or an ordinary native member must not be replaced by a synthetic companion found elsewhere. This includes merged value-plus-namespace declarations and CommonJS `export =` objects with type-only exports. A class imported through a type-only path does not become a permitted runtime value under this rule.

Reference marking is separate from probing. A successful qualified companion use must count as a namespace reference under `noUnusedLocals`, but an unsuccessful probe must not mark the root on its own. Any ordinary checking after a rejected probe retains its existing reference behavior.

Do not change global value-member filtering or set `includeTypeOnlyMembers` globally for expression lookup. No annotation registry changes, new plan representation, or emitter architecture changes are planned.

## 5. Affected files, interfaces, and compatibility

The planned changes are:

| File | Responsibility |
| --- | --- |
| `tsc/internal/checker/tsplus_names.go` | Reject optional-chain parents in `tsPlusCompanionUse` and add qualified synthetic-companion resolution. |
| `tsc/internal/checker/tsplus_property_keys.go` | Generalize the existing no-fallback name resolver to accept `meaning`, rename it, and update both existing value-only callers. |
| `tsc/internal/checker/checker.go` | Invoke the resolver before checking the namespace receiver as an expression. |
| `tsc/internal/tsplustest/companion_test.go` | Add resolution, lexical shadowing, runtime precedence, and rejection tests. |
| `tsc/internal/tsplustest/members_check_test.go` | Assert inference, symbol identity, operation selection, and absent runtime receivers. |
| `tsc/internal/tsplustest/extension_emit_test.go` | Extend JavaScript execution and declaration round-trip coverage. |
| `tsc/testdata/tests/cases/compiler/tsplusCompanionQualified.ts` (new) | Add a compiler regression fixture. Add its generated reference baselines after review. |
| `docs/tsplus/reference.md` | Document qualified syntax and type-only boundaries. |

No public annotation syntax, runtime API, dependency, or configuration changes are required. No stored data or migration is involved. Preserve the existing local changes in the containing fncts repository.

## 6. Implementation steps and test plan

Follow these steps in order:

1. Add failing regression tests before modifying the checker.
2. Tighten `tsPlusCompanionUse` to reject optional-chain parents. Generalize the existing no-fallback name helper without changing its value-only callers' behavior.
3. Implement qualified-companion lookup with root shadowing, intermediate merge and alias resolution, runtime-property guards, and reference marking only after success. Add its entry-point hook and make sure that symbol queries and repeated checking reuse the same terminal companion symbol without circular resolution.
4. Run the focused checker, selection, emit, and compiler regression tests. Review and accept only the intended baseline changes.
5. Rebuild the compiler and run the containing fncts repository's required validation against the rebuilt binary.

The tests must cover these groups:

- Resolution: direct and nested namespaces, namespace aliases, named export aliases, ordinary barrels, explicit type-only namespace imports, and named, star, and namespace type-only re-exports. Include a merged re-export alias plus local namespace. Assert that local companion exports resolve before alias-target exports, and that a missing local name can still resolve through the alias target. Reject unknown alias targets without caching a synthetic symbol.
- Types: explicit generic arguments, inferred generic arguments, contextual callback parameters, and static value and function reads.
- Precedence: native runtime members, value-bearing declarations, and local bindings that shadow outer namespaces or companions. Include merged `const` plus `namespace` declarations where the object type has a real property with the same name as an exported companion. Include merged function and class declarations with instantiated namespaces, so both the runtime declaration flag and `ValueModule` are present. Test a collision such as a companion named `name` against the runtime function's `name` property. Include CommonJS `export =` objects with companion typedef exports through ordinary and type-only import paths. Exercise both root and intermediate containers, such as `P.X.someStatic` and `P.Sub.X.someStatic`, and assert that the runtime property wins or that ordinary type-only diagnostics remain intact.
- Any-like containers: include an `any`-typed merged value with companion exports and assert that `P.X.someStatic` retains type `any`, with no companion operation selected. Cover the `silentNeverType` guard in a focused checker test if that internal type is reachable in the fixture.
- Rejections: untagged types, bare companion values, missing statics, invalid call arguments, writes, unsupported chains, and ordinary runtime accesses through type-only paths. Explicitly test `P.Monoid?.someStatic` and `P.Monoid?.()` through ordinary and type-only namespace imports. Include the named forms `Monoid?.someStatic` and `Monoid?.()`. Make sure that rejected optional uses retain ordinary diagnostics and do not cache synthetic companion symbols. Disabled tsplus must retain ordinary TypeScript behavior.
- Semantic consistency: silent symbol queries before diagnostics, repeated checking, and failed overload selection must not leave stale symbols or committed operation selections. With `noUnusedLocals: true`, successful qualified companion uses must mark their root as referenced. Failed resolver probes must not mark references on their own. Existing property-key resolution tests must still pass after the helper is generalized.
- Emission: checked, direct, `noCheck`, and declaration modes using existing test patterns. Execute representative CommonJS and ES module output and test declaration round trips. Make sure that no erased namespace receiver remains and that real runtime namespace uses and explicit side-effect imports retain their behavior.

Run these commands from the containing fncts repository root during implementation:

```sh
go -C tsplus/tsc test ./internal/tsplustest
go -C tsplus/tsc test -run='TestLocal/tsplusCompanionQualified' ./internal/testrunner
```

Rebuild the compiler from `tsplus` with the documented build command:

```sh
npx hereby build
```

Then run the required fncts validation from its repository root. The wrapper supports `FNCTS_TSC`, so select the rebuilt local binary explicitly:

```sh
FNCTS_TSC="$PWD/tsplus/built/local/tsc" pnpm build
FNCTS_TSC="$PWD/tsplus/built/local/tsc" pnpm build-pack && CI=1 pnpm --filter @fncts/base test run
```

The original `number/instances.ts:9` call must compile without changing its namespace import. Record unrelated existing failures separately rather than expanding this fix to address them.

## 7. Risks, assumptions, and unresolved questions

The main risks are bypassing runtime shadowing, permitting ordinary values through type-only paths, circular resolution during symbol queries, and stale symbol or operation caches after failed selection. The regression tests target each boundary.

For overload probes, `results[node]` is transactional, but `callReceivers` is an existing scratch map that stays set after a failed probe, and `callFluent` can also change outside rollback. Test the absence of a committed rewrite in `results[node]`, not that these scratch maps are cleared. Changing their lifecycle is outside this fix.

The design assumes that the existing synthetic companion type and nil-receiver operation plans can represent qualified companions without emitter changes. Test this assumption through actual output and execution, rather than checking diagnostics alone. If implementation requires changes outside this scope, request approval before expanding it.

The compiler is a submodule. Rebuilding and explicitly selecting its binary is necessary to avoid validating with an old compiler.

The user selected parity with named companions for explicit type-only imports and re-exports. The remaining scope and implementation plan are proposed for approval. A request to save this document is not permission to implement it. No tests or builds ran during this read-only design phase.
