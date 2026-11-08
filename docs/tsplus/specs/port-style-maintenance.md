# ts-plus port maintenance: items 11–16

This draft covers the [six maintenance fixes](../reviews/port-style-review.md#maintenance-fixes) in the port style review. The [spec for items 1–10](port-style-fixes.md) stays separate. This work adds no language features or ways to configure the compiler.

## Requirements

Project developers need builds and editor requests to do less work. Library authors need the same types, extension choices, and output. An extension adds an operation to a type. The compiler must report the same errors at the same locations, except for the cases in R15.

### R11. Reuse external metadata

An annotation gives instructions to the compiler. External metadata supplies annotations from a JSON file. Scope is the part of the code where a name applies. A module is code with its own scope. Each entry gives a module name and a list of definitions. The loader reads these files for one program.

The loader must meet these requirements:

- WHEN source files share a metadata file THEN the loader SHALL order its entries once per program.
- WHEN the search reaches an entry THEN the loader SHALL read its definition list at most once per program. The loader SHALL look for errors in the list only on that first read.
- WHEN the loader searches for a match THEN it SHALL try the entries in the existing order. The loader SHALL resolve names separately for each source file. The loader SHALL stop at the first match.
- IF the search never reaches an invalid entry THEN the loader SHALL NOT report an error for that entry. IF an input changes THEN the loader for the new program SHALL use the changed input.

### R12. Limit lookup to matching extensions

The checker decides which types and operations code uses. The registry holds the extensions that the checker can use. A symbol is the checker record for a declared name. The receiver is the value that an extension operates on. A pipeable call supplies other arguments before the receiver.

A derivation rule tells the checker how to supply a value. A union lists possible types. A unifier is a rule that combines types in a union.

The checker must meet these requirements:

- WHEN the checker looks for a pipeable record THEN it SHALL examine only pipeable records for that symbol. The checker SHALL keep the current order. The checker SHALL keep the current rules for when to stop or try another record.
- WHEN the checker looks for derivation rules THEN it SHALL read the rule text once per checker. For each request, it SHALL examine only rules for the targets in that request. The checker SHALL keep the current priorities and the order for ties.
- IF the registry has no unifier THEN the checker SHALL NOT scan declarations for one. IF the registry has a unifier THEN the checker SHALL keep the current rules for union selection and replacement.

### R13. Limit declaration checks to the current file

A global import supplies a name without a local import. A getter is an extension that runs on property access. A tail call is a call whose result the function returns directly. Tail recursion uses tail calls to the same function.

Some checks need only annotations. Others need the symbols that the registry associates with those annotations. The checker must meet these requirements:

- WHEN the checker examines global imports or getters THEN it SHALL use only records for the current file.
- WHEN the checker examines pipeables or tail recursion THEN it SHALL use only records for the current file. R15 covers the separate safety scan that uses the whole program.
- IF another extension takes precedence or no call uses the declaration THEN the checker SHALL still report the same declaration errors. The checker SHALL keep the order of checks within the file.

### R14. Find variable statements only when needed

Emit is the compiler step that writes output. A declaration file (`.d.ts`) describes types that other code can use. A syntax tree shows the structure of the source code. A node represents one part of that tree. Some nodes have no link to the parent node that contains them. The annotation index helps the compiler find annotation records.

The program and declaration emit must meet these requirements:

- WHEN the program builds the annotation index THEN it SHALL NOT scan syntax trees to find the statement for every variable.
- WHEN declaration emit writes an annotation for a variable THEN it SHALL write the annotation once on the correct statement. This rule SHALL also apply to nodes that lack parent links.
- WHEN `Pipeable` creates an annotation for a variable with no source annotation THEN declaration emit SHALL write it on the correct statement. This rule SHALL also apply if the compiler removes source comments.

### R15. Share tail recursion safety checks

The compiler can turn a tail call to the same function into a loop. Direct `eval` runs a string as code in the current scope. An assignment target is the name or expression that receives the new value. A script is a file outside a module.

The checker must meet these requirements:

- IF the checks on the function reject it or find no tail call THEN the checker SHALL skip the safety lookup. The checker SHALL still report errors from the checks on the function. The checker SHALL omit errors from the skipped lookup.
- WHEN the first function needs the safety lookup THEN the checker SHALL scan the program's source files once. The scan SHALL exclude declaration files. Later functions in the same checker SHALL reuse the results.
- IF an assignment target in any scanned file refers to the recursive symbol THEN the checker SHALL reject the rewrite. IF the target refers to a different symbol with the same name THEN the checker SHALL NOT reject the rewrite for that assignment.
- IF the function's own file contains direct `eval` THEN the checker SHALL reject the rewrite. IF only another file contains direct `eval` THEN that call SHALL NOT cause rejection.
- IF code can use the global object to replace a script's top-level function THEN the checker SHALL still reject the rewrite.

### R16. Assemble `Do` blocks without repeated copying

In a `Do` block, `Bind` supplies a result to later statements. A continuation is the function that runs those statements. A terminal bind is a final `return Bind(...)`.

The compiler must meet these requirements:

- WHEN the compiler rewrites `Do` THEN the work on the statement lists SHALL grow in proportion to the number of statements. The compiler SHALL NOT copy the list each time it adds a statement.
- WHEN the new code runs THEN it SHALL keep the same statement order and results. This rule SHALL also apply to nested `Do` blocks and terminal binds.

## Design

Keep the program index read-only after the program builds it. Keep symbols and results in the checker that owns them. Keep data that can change during emit local to each output. All Go paths below start at `typescript-go/tsc/internal/`.

### R11. Save ordered entries in the input loader

A cache stores results for reuse. In `compiler/tsplus_inputs.go`, add a cache to `tsPlusInputs`. Use the same file key as `readJSON`. Store each module name with its location in the metadata file. Store each list of definitions after the loader reads it. Mark lists that the loader already read, even if they are empty or invalid.

When the loader first visits the file, order the entries. When the loader first visits a list, read the definitions before you resolve the module name. Keep the rules in `tsPlusJSONProperties` for duplicate keys and numeric keys. Do not read lists beyond the first match to fill the cache.

If the loader cannot read the file, stop the search as before. If the top-level value is not an object, stop the search as before.

Keep both attempts to resolve the module name. Keep the input records that let changes trigger a rebuild. After a match, collect and test the annotations for that source file as before. Do not share the cache across programs.

### R12. Add lookups to the checker registry

In `checker/tsplus_registry.go`, group pipeable records by symbol. Keep the original registry order in each group.

A signature describes a function's parameters and result. An alias is another name for the same declaration. A backing function runs when the generated code calls it.

In `selectTsPlusPipeableBacking`, try generated signatures first. Then resolve the alias as before. If a pipeable record is invalid, stop the search. Otherwise, keep the first usable backing function.

A target key identifies a type that a rule can handle. In `checker/tsplus_derivation.go`, read the text of each eligible top-level `derive` record once. Group the rules by the target key in the rule text. Keep declarations with `implicit` out of the groups. Keep the order of the keys that the checker tries. Keep the order of records for each key.

For each request, use only the first ordinary rule per declaration across all keys. Sort ordinary rules by priority as before. Keep the original order for equal priorities. A lazy rule defers evaluation. Keep the last matching lazy rule.

If the registry has no unifier, return before you examine the union in `checker/tsplus_unification.go`. If the registry has a unifier, keep the lookup on the first type in the union. Keep the existing rules for which unifiers qualify. A fluent extension lets code call a function like a method. Keep the separate lookup for fluent implementations when the checker handles `Pipeable`.

### R13. Use records from the current file

In `checker/tsplus_names.go` and `checker/tsplus_tailrec.go`, use `Index.SourceAnnotations(file)`. Keep the existing filters in both files. In `checker/tsplus_registry.go`, group getter and pipeable records by source file as the registry processes them. Include pipeable operators. Include pipeable indexers, which are extensions for bracket syntax.

Use those groups in `checker/tsplus_members.go` and `checker/tsplus_pipeable.go`. Take records from the full set of definitions. Do not limit the groups to the entries that win selection. Keep the checks at the same point in file checking.

### R14. Keep statement links for annotated variables only

In `parser/tsplus.go` and `parser/tsplus_external.go`, record the variable statement when you collect its annotation. Both files already have that statement at that point. Use the links for declaration lookups in `tsplus/metadata.go`. Remove the separate scan for all variable statements. Do not add parent links to shared syntax nodes.

A bound declaration links to a symbol. For generated `Pipeable` records, use the bound variable's parent links to find the statement in `compiler/tsplus_emit.go`. Use that statement for location lookup. Attach the annotation to the same statement in `transformers/tsplustransforms/declarations.go`.

Keep generated records local to each output. Keep the index lookups for signatures from other files. For `location`, keep the rule that uses the first match.

### R15. Build the safety lookup on first use

In `checker/tsplus_tailrec.go`, finish the checks on the function before you request the safety lookup. When a function first needs the lookup, scan the program's source files once for that checker. Use `ast.IsAssignmentTarget` to find assignment nodes. Group those nodes by the symbol from `getSymbolAtLocation`.

Use `tsPlusIsDirectEval` to find direct `eval` calls. Group those call nodes by source file. The helper excludes optional and indirect calls. Keep the nodes so that error messages can point to the assignment or call.

Keep the cancellation checks during the scan. Publish the lookup only after the scan finishes. If the scan stops early, do not keep partial results. Do not use the built-in local assignment marker instead. It does not track the same symbols or source locations.

Keep the separate rule for functions that a script exposes through the global object. Keep the rule for direct `eval` in the function body. If the lookup finds a reason to reject the rewrite, do not record a plan for it.

### R16. Reverse each finished statement group once

In `transformers/tsplustransforms/do.go`, keep the backward scan. Add ordinary statements to the end of the current group. Before you build a continuation or the final body, reverse the group.

A slice is a list that uses an array. When a node takes the list, start the next group with a new slice. The node keeps the array. Later changes to that array can change a finished body.

Keep the current rule for an empty body. Keep the rule for a single return. Keep the rule for a terminal bind.

## Implementation plan and tests

Each task tests behavior and shows what work the change removes. Reuse existing test helpers. Prefer counts of work or comparisons across input sizes to time limits.

A benchmark measures how a program uses resources. A memory allocation reserves space for data. If you add a benchmark, report its time and memory allocations. Do not add a new measurement tool.

Complete these tasks:

- [ ] T11 / R11: Add the cache.

  Extend `compiler/tsplus_inputs_test.go`. Use two source files that find different first matches in one metadata file. Put an invalid list before both matches. Put another invalid list after both matches.

  Make sure that the first list produces one error before the compiler removes duplicates. Make sure that the later list produces none. Keep the tests for duplicate keys and input changes.

- [ ] T12 / R12: Add the registry lookups.

  Add the early return for a registry without unifiers. Extend the existing pipeable, derivation, and unification tests under `tsplustest/`. Test a pipeable call through an alias. Test competing rules with equal priorities. Keep the tests for lazy rules and the order of unifier selection.

  Add unrelated registrations with the relevant inputs fixed. Make sure that the pipeable lookup examines no extra records. Make sure that the derivation lookup examines no extra rules. Make sure that the checker skips the declaration scan for a union if the registry has no unifier.

- [ ] T13 / R13: Limit the four declaration checks to the current file.

  Use `tsplustest/members_edges_test.go` and `tsplustest/pipeable_diagnostics_test.go` to test invalid declarations that no call uses. Include a pipeable that loses selection to a data-first extension. A data-first extension takes its receiver first. Make sure that annotations in other files add no records to the checks for the current file. Keep the error tests for relative global imports and tail recursion.

- [ ] T14 / R14: Remove the scan for variable statements.

  In `tsplus/declaration_index_test.go`, test the statement links that the extractors supply for nodes without parents. Make sure that a file without annotations needs no links for its variables. Run the tests in `tsplustest/pipeable_macro_test.go` and `tsplustest/declaration_edges_test.go`.

  Keep the test that compiles code against declarations with generated `Pipeable` annotations. Keep the tests for repeated and parallel emit. Keep the test for signatures that the compiler derives from another file.

- [ ] T15 / R15: After T13, add the safety lookup on first use.

  Extend `tsplustest/tailrec_test.go`. Test an assignment to the recursive symbol from a nested function. Include an assignment that unpacks an array or object. Include a write to a different symbol with the same name. Test `(eval)(...)` outside the function in the same file. Make sure that direct `eval` in a different file does not cause rejection.

  Make sure that the compiler does not rewrite rejected functions when it emits directly with `noCheck`. Show that the checker scans once for several eligible functions. Show that it skips the scan if no function qualifies.

- [ ] T16 / R16: Add statements to the end of each group.

  Reverse each group before you use it as a body. Extend `tsplustest/do_test.go` with several binds and a long group of ordinary statements. Include a nested `Do` case. Keep the terminal bind case.

  Run the JavaScript in Node. Make sure that each statement runs once in order. Compare memory allocations as the group grows.

- [ ] After the focused tests for T11–T16 pass, run the affected suites.

  Keep tests for checked emit. Keep tests for direct emit, which starts without a prior check. Keep tests with `noCheck`, which skips full type checking. Run the tests that execute JavaScript in Node in the [required P14 job](../implementation/step-14/implementation.md).

  Before you run Go commands locally, set `GOCACHE` to the absolute path of a temporary directory. Reuse that directory for this session. Remove it when the session ends.

This spec sets no speed target for the whole compiler. Measure each changed path before you report a speedup.
