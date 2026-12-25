# Design: Close tsplus derivation gaps 1–3

Status: Prepared for review. This document and [Tasks](./tasks.md) plan the accepted [Requirements](./requirements.md). They do not authorize implementation, commits, or history rewriting.

## 1. Scope and approach

Keep the existing derivation pipeline and extend three points: literal plans, object property keys, and rule argument transformation. Do not change rule precedence, infer a schema for index keys, or modify downstream fncts packages.

The user selected conservative symbol-key resolution. A separate ordinary runtime import can establish a route regardless of how the requested type arrived. Without that import, `@@ location` and `importMap` are usable only when tsplus can prove that the consumer's type route does not cross a type-only barrel. Unknown routes fail derivation. The proof remains local to tsplus and does not change the compiler's general type representation or inference machinery.

Paths below are relative to the compiler checkout. Source references describe revision `ecdd93f70c2c84a53c038011a3db755253e7df4e`.

## 2. Existing pipeline and change boundaries

| Stage | Existing implementation | Planned change |
| --- | --- | --- |
| Request and evidence search | `checker/tsplus_derivation.go`, `deriveTsPlusCall`, `deriveTsPlusAuto`, `tsPlusDeriver.derive` | Preserve evidence/rule precedence. Extend structural synthesis and resolve key references before accepting a plan. |
| Rule argument transformation | `checker/tsplus_derivation.go:534–580` | Add `index` beside `_`, `[]`, `|`, and `&`. |
| Plan ownership and references | `tsplus/plans.go`, `Derivation.Clone`, `NodePlan.ReferencedOperations` | Copy key descriptors and enumerate exported key operations. |
| Export preparation | `checker/tsplus_exports.go` | Visit key operations with key-specific runtime-export filtering. |
| Unused-reference marking | `checker/tsplus_derivation.go`, `markTsPlusEvidenceReferences` | Mark local key roots only from selected plans. |
| Runtime import discovery | `compiler/tsplus_emit.go` | Reuse existing processing through `AnnotationDerive` operations. No new import collector. |
| JavaScript lowering | `transformers/tsplustransforms/evidence.go`, `fluent.go` | Emit typed literals and computed symbol names using existing namespace imports. |

All implementation paths in this table start with `tsc/internal/`. No parser change is needed: `tsPlusRulePattern` already accepts the `index` action text. No compiler option, dependency, diagnostic code, or new AST node kind is needed.

## 3. Plan representation and ownership

Requirements: R1, R2, R4.2–R4.4.

In `tsc/internal/tsplus/plans.go`, replace `Derivation.Number bool` with `LiteralKind DerivationLiteralKind`. Define these variants:

- `DerivationLiteralString`.
- `DerivationLiteralNumber`.
- `DerivationLiteralBigInt`.
- `DerivationLiteralBoolean`.
- `DerivationLiteralNull`.

Keep `Name string` as the literal spelling or string value. `LiteralKind` matters only for `DerivationLiteral`. Existing derivation descriptions continue to use `Name`.

Add `PropertyKey *DerivationPropertyKey` to `Derivation`. Each object property's child plan owns its descriptor, independent of the child's derivation kind. Keep `Property string` for ordinary string keys.

| Key kind | Stored data | Emitted expression |
| --- | --- | --- |
| `PropertyKeyWellKnown` | `Name string`, such as `iterator` | `Symbol.iterator` |
| `PropertyKeyLocal` | `Expression *ast.Node`, the checked root identifier, and `Members []string` | `root.member...` |
| `PropertyKeyExported` | `Operation tsplus.Operation` and `Members []string` | `moduleNamespace[exportName].member...` |

Use `PropertyKeyKind` for the descriptor discriminator. An exported operation records `Kind: tsplus.AnnotationDerive`, `Source`, `Declaration`, the actual `ExportName`, and a nonempty validated `Location`. `Declaration` identifies either the exported namespace/class root or a leaf that is directly re-exported as a module value. `Members` contains only the path below that selected export.

`Derivation.Clone` copies the descriptor and clones `Members`, as well as the existing recursive inputs. Parsed AST nodes, source files, and declaration pointers remain shared immutable references. `Operation` is copied by value. Extend the existing prepared-file ownership test so that mutating an original or retrieved descriptor cannot affect a later plan read.

`NodePlan.ReferencedOperations` yields an exported key's operation wherever it appears in evidence or auto-argument trees. It must still stop immediately when the consumer returns false. Local and well-known keys do not yield operations.

## 4. Literal synthesis and lowering

Requirements: R1.1–R1.5.

Add the following structural cases after the existing evidence and rule search:

| Checker type | Plan value |
| --- | --- |
| String literal | `Value().(string)` with string kind |
| Number literal | `Value().(jsnum.Number).String()` with number kind |
| Bigint literal | `pseudoBigIntToString(Value().(jsnum.PseudoBigInt)) + "n"` with bigint kind |
| Boolean literal | `Value().(bool)` converted to `"true"` or `"false"`, with boolean kind |
| Null | `"null"` with null kind |

Read the boolean value rather than compare the type pointer with `c.trueType`: fresh and regular boolean literal types differ.

In `FluentTransformer.derivation`, use string, numeric, and bigint factories for their respective kinds. For number and bigint spellings that start with `-`, remove that prefix and wrap the nonnegative literal in `NewPrefixUnaryExpression(ast.KindMinusToken, operand)`. Emit boolean and null kinds with keyword expressions. Do not change the general compiler literal resolver.

Runtime equality tests cover both direct requests and the required mixed object. Separately inspect emitted literal syntax so that a passing runtime comparison alone does not stand in for the unary-minus requirement. The test harness JSON-encodes assertion results, so compare bigints inside JavaScript and return booleans rather than return raw bigints.

## 5. Resolve symbol identity and local paths

Requirements: R2, R3.1–R3.7, R3.9, R4.4.

Keep the existing object-synthesis guards for arrays, tuples, call/construct signatures, and index signatures. Replace the unconditional late-bound-property rejection with a small `resolveSymbolPropertyKey` helper on `tsPlusDeriver`. It returns a validated descriptor or failure. Do not put scope or export lookup in the transformer.

### 5.1 Recover the key symbol

For a late-bound property, use the checker name-type machinery already used by `getLiteralTypeFromProperty` in `checker.go:28102–28124`. Require `TypeFlagsUniqueESSymbol`, then obtain the unique-symbol type's value symbol and its value declaration. This uses resolved property metadata rather than printing the internal late-bound name or assuming one original declaration for mapped properties.

Reject missing, ambiguous, or unsupported identities through the existing `d.fail(t, chain, false)` path. Resolve the key before deriving the property's value, then attach the descriptor to that child plan. Do not silently drop the property.

### 5.2 Well-known keys

Recognize a well-known key only when its declaration belongs to the default-library global `SymbolConstructor`, not a user interface with that name. Resolve `Symbol` in value scope at `d.location` and compare its merged symbol identity with `getGlobalESSymbolConstructorSymbolOrNil`.

Use `c.createNameResolver()` with `ResolveFallback` and `LookupFallback` disabled, as in `checker/tsplus_names.go:90–95`. A shadowing value makes the proof fail. Do not introduce a generated alias for `Symbol`.

### 5.3 Same-file constants, namespaces, and classes

First try a direct value reference to the symbol's name at the call. If that reference resolves to the same symbol, validate its runtime declaration and use that identifier. This permits a namespace's own lexical member when derivation occurs in the scope that can actually name it.

Otherwise reconstruct the path from the symbol's declaration to a lexical namespace/class root:

1. For each namespace-owned member, find its runtime export by symbol identity. Normalize with `getExportSymbolOfValueSymbolIfExported`, inspect the namespace export table, and record the actual exported spelling. Do not rely on an `ExportValue` flag on the declaration's symbol.
2. For each class-owned member, require a static readonly value and use `c.isPropertyAccessible(d.location, false, false, containingType, member)` for an access check without an unrelated diagnostic. Private identifier paths such as `#key` remain unsupported. An inaccessible `private` or `protected` member fails.
3. Reject same-file ambient declarations and ambient roots with `isInAmbientOrTypeNode`. A lexical constant or concrete static symbol field must have a runtime initializer.
4. Resolve the root's name at the call with the fallback-free resolver and compare symbol identity. Reject escaped local roots and shadowed roots.
5. Apply `isBlockScopedNameDeclaredBeforeUse` to the required runtime declarations at the actual call location. Add a key-specific eager-initialization check rather than reuse `tsPlusInitializing`: that helper treats every descendant of a declaration, including a deferred method body, as initialization and expands variable ownership to an entire statement.

For the key-specific check, walk from the call toward the exact required declaration. Reaching that declaration through eager syntax means initialization-time use. Stop with a deferred result when crossing a non-immediately-invoked function body or an instance field initializer. An immediately invoked function, class static initializer, static block, or computed class name remains eager. Test the declaration boundary before classifying its own initializer as deferred, so a field cannot accept a reference during its own initialization. Do not treat a completed sibling constant in the same variable statement as still initializing.

Use the compiler's existing before-use semantics, including its treatment of deferred function bodies. A derivation in an ordinary class method can use an initialized `C.key`; a direct eager derivation during the required class/root or key initializer is rejected. This is not a new whole-program evaluation-order analysis and does not trace calls into deferred methods.

### 5.4 Mark selected local references

Extend `markTsPlusEvidenceReferences` to mark the root symbol of `PropertyKeyLocal` with `ast.SymbolFlagsValue`. Include auto-argument evidence and namespace/class roots. Do this during the existing selected-plan traversal, not during speculative candidate search.

Do not register key roots as new `DerivationLocal` evidence aliases merely because they are keys. A root may already have a selected evidence alias because another request derives that same value. The emitted key must honor that existing alias while retaining the identity validated at the call site.

## 6. Cross-file routes and type-only barriers

Requirements: R2.2–R2.4, R3.7–R3.8, R3.10–R3.13, R4.1–R4.3, R4.5–R4.6.

Reuse the namespace/class path validation above, but allow ambient value declarations from external `.d.ts` files. Reject type-only property signatures that do not describe a supported runtime value. Declaration files are library contracts, not proof that a JavaScript implementation exists on disk.

### 6.1 Runtime export predicate

Use one key-specific predicate wherever a namespace segment or module export is selected:

- The export resolves by identity to the required value or root.
- `c.getTypeOnlyAliasDeclarationEx(exported, ast.SymbolFlagsValue) == nil`.
- After populating the module exports, `typeOnlyExportStarMap[exportName]` has no entry for that export.

This rejects explicit, star, and transitive type-only re-exports. Match before collapsing aliases for the provenance checks. Preserve renamed and string-literal export names.

### 6.2 Prefer an ordinary runtime import

Inspect `file.Imports()` and the owning declaration of each module specifier. Only an ordinary runtime-capable import is a route: a side-effect import, a non-type-only namespace import, or a clause with at least one non-type-only binding that resolves to a value. Skip `import type` clauses, explicitly type-only specifiers, and named/default imports whose bindings resolve only to types. Do not treat an export declaration or import-type node in this list as an ordinary runtime import.

Resolve each candidate module and inspect its runtime exports. Prefer an exported root with its validated `Members`; also permit a directly re-exported leaf with an empty member path. The import need not already bind the key's export by name, because the existing namespace-import emitter can reference another runtime export of the same imported module. Preserve the consumer's original module specifier, including its `.js` spelling.

An ordinary import whose module exposes the key only as a type is not a valid route. A separate ordinary import of a runtime-exporting module can supply a valid route even when the requested type comes through a type-only barrel.

### 6.3 Recover only provable consumer routes

Only attempt fallback after the ordinary-import search fails. Introduce a tsplus-local three-state result: `clear`, `type-only-export`, or `unknown`. Do not store this state on general checker types or serialized emit plans.

The initial implementation proves routes for explicit `Derive<T>()` requests when the synthesized object can be tied to that exact type argument through direct named references and non-transforming, nongeneric local aliases. Follow the consumer-side reference and immediate alias edges, not merely the final declaration symbol. Inspect explicit re-export declarations and the per-module star-export metadata. An `import type` edge is not itself a barrier; an `export type` re-export edge is.

A proof must connect the reference to the requested object and the defining key module. If a local alias wraps a generic transformation, a type comes only from inference, the relevant origin is an instantiated rule dependency, a cycle occurs, or an alias edge cannot be inspected, return `unknown` instead of guessing. A type declaration that obtains its key through another untraced module is also `unknown`. Do not scan every imported module and veto the request because an unrelated module happens to re-export the same key as a type.

A direct type-only import of `T` from its defining module can therefore be `clear`, while importing `T` through a type-only barrel is blocked. If a later implementation can prove more syntax without changing this contract, it must add a regression test for that proof. This spec does not require broader provenance transport through inference or mapped types.

For `type-only-export` and `unknown`, stop: neither `@@ location` nor `importMap` may bypass the result. Omitted `@@ auto` arguments and transformed dependencies use the same fail-closed rule when no exact origin is available. A separate ordinary runtime import remains the supported route for these cases.

### 6.4 Explicit fallback locations

For a `clear` route, try a recorded `@@ location` on the exported root. Otherwise consult `TsPlusImportLocation` only when tsplus is enabled and `c.compilerOptions.TsPlusConfig` is nonempty. Require a nil diagnostic and a nonempty mapped result.

`Program.TsPlusAnnotations` initializes the mapping data for enabled tsplus, and `loadMaps` only loads maps through `TsPlusConfig`. This guard avoids accepting the host's unconfigured raw-path fallback. Do not compare the mapped text to the input path: an explicit mapping may legitimately produce the same spelling.

Resolve the selected location using the existing module resolver and `TsPlusResolveEmitModule`. Require an existing program module and a matching runtime export before accepting the key. Missing mappings, unresolved modules, and nonmatching or type-only exports fail through `d.fail`; do not stage an unrelated mapping diagnostic instead of `TS60000` or `TS60001`.

No new compiler-host interface is needed. Leave `Program.TsPlusImportLocation`, its other callers, and extension import ABI behavior unchanged. A location from `@@ location` that does not validate is a failure, not permission to silently pick a different defining module.

### 6.5 Export preparation and import discovery

Visit exported key descriptors in `prepareTsPlusExportReferences`. Add a key-only runtime-export mode to the private export lookup, leaving existing operation callers in their current permissive mode. Apply runtime filtering to preferred-name and alias-name matches. The checker already validates the selected module and name before creating the descriptor; export preparation must preserve that route and must not replace it with a defining-file fallback.

Yield each descriptor operation through `ReferencedOperations`. `AnnotationDerive` is already a runtime reference in `compiler/tsplus_emit.go:12–14`. Every accepted exported key has `Location`, so the existing emitter does not need to infer a raw-file location for it. Existing script-scope import restrictions and namespace-import reuse still apply.

## 7. Computed key lowering

Requirements: R2, R4.2, R4.5.

Add a small `propertyKeyName` helper to the existing evidence transformer. For a symbol descriptor, construct the expression from the validated root and member path, then wrap it in `NewComputedPropertyName`.

For exported keys, call `tx.namespace(op.Location)`, append `op.ExportName`, and then append `Members`. Use element access with a string literal when a segment is not valid identifier text. A small member-access helper in `fluent.go` can reuse its existing scanner test for both this path and the final export access in `implementation`.

Do not call `tx.implementation` for a key. Its same-file path creates a thunk, and its cross-file path adds syntactic namespace ancestry that is wrong when `ExportName` already names a barrel export. The source proposal's general `externalMember` extraction is unnecessary; reuse `tx.namespace` directly and leave extension namespace semantics intact.

For local keys, store the original parsed root identifier and pass it through the existing transformer visitor before appending members. Its prepared `LocalAliases` entry, if present, selects the same `localEvidenceName` used for its declaration and ordinary references. Do not construct a fresh identifier from its text and bypass that substitution. This honors an alias already selected by another derivation without creating aliases for key resolution or rescuing shadowing.

Add a regression in which a function-local implicit `key` is selected by `Derive<typeof key>()` and also supplies `Derive<{ [key]: "x" }>()`. Test both request orders so correctness does not depend on a prior visit populating the transformer's alias cache. For a well-known key, emit the validated global `Symbol` reference and its member.

When no descriptor exists, retain the existing string-property path and the computed string special case for `"__proto__"`.

## 8. Index action

Requirements: R5, R6.

Add `case "index"` to the rule argument action switch:

1. Obtain `infos := c.getIndexInfosOfType(arg)`.
2. If it is empty, set the transformed argument to nil so that this rule does not match.
3. For each info, create property symbols named `key` and `value` with `ast.SymbolFlagsProperty`, without optional flags. Set their `resolvedType` links to `info.keyType` and `info.valueType`.
4. Put those symbols in an `ast.SymbolTable` and create the entry with `c.newAnonymousType(nil, members, nil, nil, nil)`.
5. Set the transformed argument to `c.createTupleType(entries)`.

Existing symbol/type construction patterns appear in `checker/jsx.go:750–751` and `checker/types_test.go:357–359`. Preserve each key type exactly, including template literal and unique-symbol key types reported by the checker. Preserve the checker-reported entry order; do not sort, merge, or define a new public ordering guarantee. The action exposes only key/value types, not readonly index metadata or named fields that coexist with indexes.

The existing rule machinery instantiates the provider, checks constraints and return assignability, derives its fixed rest-tuple dependencies, and emits the resulting tuple/object values. Do not change `inferProvider`, rule priorities, recursive-rule handling, or dependency tuple restrictions. Keep the `len(c.getIndexInfosOfType(t)) == 0` condition on structural object synthesis.

Tests must supply independent evidence for broad or template literal key types. Adding `index` does not make `Derive<string>()` or a general template literal type structurally derivable. Use a provider return type assignable to the requested evidence, such as `Evidence<any>`, in action-shape tests so unrelated return-inference behavior does not obscure the result.

## 9. Failure behavior and compatibility

Keep `tsPlusDeriver.fail` unchanged. Failed keys, blocked/unknown routes, and unsupported index-bearing synthesis use `TS60000` at the root and `TS60001` for dependencies. Existing cyclic failures keep `TS60002`. Do not defer a known missing reference until JavaScript execution.

Evidence and applicable rules can still satisfy a request before structural key or index synthesis is attempted. Existing string/number values, tuple/intersection behavior, `"__proto__"`, old rule actions, and unrelated extension imports remain unchanged.

The conservative route proof is an intentional limitation, not a promise to recover every valid type path. Cross-file inference, mapped types, and rule dependencies may require an ordinary runtime import even when a configured fallback exists. The reference documentation must state this limit.

## 10. Verification strategy

Use the existing in-memory multi-file harness in `tsc/internal/tsplustest/compiler_test.go`. It captures diagnostics and output, executes Node under CommonJS and ESNext, and supports declaration-consumer programs. Add focused sibling derivation test files rather than grow the shared harness unless a test actually needs a small helper.

| Test group | Required observations | Requirements |
| --- | --- | --- |
| Literal values | Required direct values, nested/mixed object, string/number regressions, null implicit precedence, minus-unary syntax | R1, R7.1 |
| Local symbols | Lexical/module constants, namespace/class roots, well-known keys, mixed string/symbol keys, unchanged `__proto__`, root reference marking, existing evidence aliases, deferred class methods versus eager initialization | R2, R3.1–R3.6, R3.9, R4.4 |
| Imported symbols | Ordinary relative imports without mappings, renamed exports, direct leaf re-exports, namespace/class chains, existing namespace-import reuse | R2.2–R2.4, R4.1–R4.2 |
| Declaration consumers | Exported values and roots through `.d.ts`, including `RemoveComments`, with runtime identity checks | R3.11, R4.3 |
| Route policy | Direct `import type` plus valid explicit fallback; type-only named/star/transitive barrel failures; separate runtime import override; unknown transformed request rejection; unrelated imported barrel does not veto a clear route | R3.8, R3.10, R3.13, R4.5–R4.6 |
| Unavailable keys | Escaped/shadowed roots, shadowed `Symbol`, declaration order/initialization, ambient local paths, unexported or inaccessible paths, missing map and unresolved location | R3, R7.3 |
| Index rules | Exact required key/value entry types, template/string/number/multiple signatures, no-index nonmatch with fallback, missing dependency evidence, priority and old action compatibility | R5, R6, R7.4 |
| Plan ownership | Descriptor/member deep copies, evidence/auto traversal, coexistence with rule/lazy operations, early iterator termination | R4.2–R4.4 |

Run runtime cases and diagnostic cases under both module formats. Root and dependency rejection fixtures must assert the expected derivation diagnostic set and exclude unrelated semantic errors. For bigint results, return equality booleans. For symbol results, use `obj[key] === "x"` and inspect the actual symbol keys, not stringified object output.

Parse captured JavaScript for focused negative-literal and computed-key assertions using the existing parser APIs. Re-parsing establishes emitted syntax, not the exact factory calls, so review the transform implementation as well. Do not create a new general AST-test framework.

Add a minimal failing regression before each behavior change. Update the old `symbol-property` failure case only when its replacement success test exists. Extend `tsplus/metadata_test.go` for ownership and iterator coverage.

From this checkout, implementation validation includes:

```sh
go -C ./tsc test ./internal/tsplus/... ./internal/tsplustest/...
npx hereby check:format
```

Focused runs use `go -C ./tsc test -run='<test name>' ./internal/tsplustest`. The Go test command builds its packages before running them. If a compiler binary is needed, `npx hereby build` builds it separately. This plan does not require a downstream fncts build or changes to its packages.

## 11. Changed files and delivery constraints

| File | Responsibility |
| --- | --- |
| `tsc/internal/tsplus/plans.go` | Literal kind, property descriptor, cloning, referenced operations |
| `tsc/internal/tsplus/metadata_test.go` | Ownership and operation enumeration regression tests |
| `tsc/internal/checker/tsplus_derivation.go` | Literal cases, index action, symbol-key integration, committed reference marking |
| `tsc/internal/checker/tsplus_property_keys.go` (new) | Cohesive key/path resolution and conservative consumer-route proof; keep the large derivation function readable |
| `tsc/internal/checker/tsplus_exports.go` | Key-specific runtime export matching and preparation |
| `tsc/internal/transformers/tsplustransforms/evidence.go` | Literal and computed-key emission |
| `tsc/internal/transformers/tsplustransforms/fluent.go` | Reuse a small member-access helper without changing extension behavior |
| `tsc/internal/tsplustest/derivation_rules_test.go` and focused sibling test files | Update the former rejection and add runtime/diagnostic/declaration tests |
| `docs/tsplus/reference.md` | `index`, new literal support, symbol routes and conservative limits |

The helper file stays in the existing checker package. It is not a new subsystem. No production change is planned in `compiler/tsplus_inputs.go`, `compiler/tsplus_emit.go`, the parser, general type inference, or fncts packages.

Before any requested implementation commits, follow [rebasing.md](../../rebasing.md). Functional commits must remain below the branding/process and generated module-path commits. Do not run reset/rebase commands merely to prepare this spec, and do not commit unless requested.

## 12. Planning validation

This design uses read-only inspection of the compiler, plan ownership, import handling, and test harness. The user resolved the provenance blocker by selecting fail-closed fallback handling. Read-only design and task-coverage reviews identified evidence-alias and deferred-initialization issues; the corrected design received a follow-up review with no remaining findings. No remaining scope decision blocks task planning.

No compiler source changed and no builds or tests ran during design preparation. Implementation must establish the proposed behavior with the tests above; static inspection is not proof of runtime correctness.
