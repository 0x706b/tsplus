# ts-plus port code and style review

What this change does: The port adds ts-plus features to TypeScript-Go. An annotation is a comment that gives the compiler an instruction. The compiler reads these annotations to check types, write output files, and answer editor requests.

## Scope

The review covers all 15 phases, P0 through P14, and their follow-up changes. It compares `d2f96c5349` with upstream `6161772c13` and the [implementation records](README.md). It does not repeat problems that the port fixed after the [earlier architecture review](architecture-review.md).

The review assumes a workspace with several packages, frequent editor requests, and incremental builds. An incremental build reuses results from an earlier build. The type checker decides what types and operations the code uses. The emit step writes JavaScript and declaration files, which describe the types available to other code.

Keep the existing division of work. The program stores annotations. Each checker stores its own types and results. The plans for emit do not hold checker state. The main problems appear where code scans the whole program to answer a local question or applies a built-in compiler rule differently.

| Phases | What the review covered |
| --- | --- |
| P0–P1 | Test setup, who owns annotations and results, and how later requests reuse results. Keep the round-trip tests that build and use the output in checked, direct, and `noCheck` modes. Keep program state separate from checker state. |
| P2–P4 | How the compiler reads and orders annotations, finds external files and packages, registers extensions, and finds tagged types and global names. See 7, 9, 11, and 13. |
| P5–P8 | Method-style extensions, member and operator selection, pipeable calls, and automatic selection of required values. The review also covers deferred and automatic arguments, `Do` and `Bind`, and trace information. See 1, 4, 5, 12, and 16. |
| P9–P11 | The information and imports in declaration files, conversion of recursive calls to loops, and editor display and navigation. See 2, 6, 10, 14, and 15. |
| P12–P14 | Build reuse, file change notifications, plugin rejection, packaging, test setup, and performance tests. See 3 and 8. Put the new runtime cases in the required P14 job that runs tests with Node. |

## Must fix

### 1. `Pipeable(super.f)` writes JavaScript that Node cannot load (P8)

[Code that rewrites `Pipeable`](../../tsc/internal/transformers/tsplustransforms/pipeable_macro.go#L33-L49) · [Built-in method handling](../../tsc/internal/transformers/estransforms/esdecorator.go#L2400-L2407)

- What this is: `Pipeable` saves a method and its receiver for a later call. The receiver is the object that becomes `this` in the method.
- Problem: The compiler handles `super.f` like `obj.f`. It passes `super` on its own to a generated arrow function. Node rejects the file with `SyntaxError: 'super' keyword unexpected here`.
- Fix: Follow the built-in method handling. Save `super.f` as the function and `this` as the receiver. Add a test that compiles and runs a call to a superclass method.
- If we skip it: A valid TypeScript method reference can stop Node from loading the whole module.

### 2. The compiler can turn a return into an endless loop (P10)

[Code that tests whether the function ends](../../tsc/internal/checker/tsplus_tailrec.go#L223-L260) · [Code that builds the loop](../../tsc/internal/transformers/tsplustransforms/tailrec.go#L115-L125) · [Built-in switch coverage test](../../tsc/internal/checker/flow.go#L1948-L1992)

- What this is: A tail call is a call whose result the function returns directly. The compiler replaces a recursive tail call with a labeled `continue` inside a `while (true)` loop.
- Problem: The built-in switch coverage test uses the TypeScript type. It does not cover other values that JavaScript can pass. A function with cases for `"done" | "next"` normally returns `undefined` for `"outside"`. After the rewrite, the function reached the end of the loop and started it again with the same value. The test process timed out.
- Fix: Add `return;` at the end of the generated loop body. Restart the loop only for an explicit tail call.
- If we skip it: A JavaScript caller can hang the process where the original function returns.

### 3. A build reports success on retry after it rejects a plugin (P12–P13)

[Early stop in emit](../../tsc/internal/execute/incremental/program.go#L242-L247) · [Timestamp update](../../tsc/internal/execute/build/buildtask.go#L277-L283) · [Timestamp for the saved build data](../../tsc/internal/execute/build/buildtask.go#L761-L795)

- What this is: A transformer plugin changes code before the compiler writes it. TypeScript-Go rejects Node transformer plugins and leaves outputs untouched. The solution builder handles projects that can depend on one another. It uses file timestamps to decide what to rebuild.
- Problem: The command-line test first built a composite project with `tsPlusEnabled: false`. A composite project can serve as a dependency of another TypeScript project. The test then added `compilerOptions.transformers` and ran `--build` twice. The first run reported TS50104 but updated the timestamp on the old `.tsbuildinfo` file. The second run treated that saved build data as current and reported success.
- Fix: If this error blocks emit, leave output timestamps unchanged. Test two separate `--build` runs after a successful build.
- If we skip it: An automated build can accept an unsupported configuration and use old output files.

### 4. `Do` closes a resource before later code uses it (P8)

[Rules for names and blocks in `Do`](../../tsc/internal/checker/tsplus_do.go#L295-L310) · [Code that builds the callback](../../tsc/internal/transformers/tsplustransforms/do.go#L35-L56) · [Built-in resource cleanup](../../tsc/internal/transformers/estransforms/using.go#L192-L207)

- What this is: `Do` moves the statements after a `Bind` into a callback. A callback is a function that other code calls. Here, it runs the rest of the block. Scope is the part of the code where a declaration applies.
- Problem: The compiler allows `using` because the declaration belongs to a block. A `using` declaration before a bind that runs later stays in the outer block. The built-in cleanup runs when that block ends, before the callback uses the resource. The test recorded `dispose` before `read`.
- Fix: If a resource declaration in the `Do` block stays in scope across a bind, reject it. Leave nested blocks that end before the bind alone.
- If we skip it: The callback can try to use a closed resource.

### 5. Three checks miss direct `eval` when it has parentheses (P7–P8)

[Scan before choosing a value](../../tsc/internal/checker/tsplus_derivation.go#L341-L351) · [`Do` check](../../tsc/internal/checker/tsplus_do.go#L269-L276) · [Trace check](../../tsc/internal/checker/tsplus_trace.go#L21-L27) · [Tail-recursion check](../../tsc/internal/checker/tsplus_tailrec.go#L210-L217)

- What this is: Direct `eval` runs code from a string in the current scope. The compiler looks for it before it renames a local name or moves code to a new scope.
- Problem: The scan recognizes the name `eval` on its own, but not `(eval)`. For `function f(e: {n: number}) { const d = Derive<{n: number}>(); return (eval)("e.n") + d.n; }`, the compiler renamed `e`. Node then reported `ReferenceError: e is not defined`. The tail-recursion check already looks past parentheses and other syntax that does not change the call at runtime.
- Fix: Use the same direct `eval` test in all four places. Do not treat optional calls as direct `eval`. Add a case with parentheses to the existing tests.
- If we skip it: Adding parentheses around `eval` can stop the compiler from protecting local names.

### 6. A name used only inside a function adds an unrelated import to a declaration file (P9)

[Code that collects global names](../../tsc/internal/checker/tsplus_declarations.go#L11-L31) · [Filter that compares names by spelling](../../tsc/internal/transformers/tsplustransforms/declaration_imports.go#L72-L82) · [Code that writes imports](../../tsc/internal/transformers/tsplustransforms/declaration_imports.go#L132-L150)

- What this is: Declaration files need imports for global names that appear in public types. Here, a global name is one that ts-plus makes available without a local import.
- Problem: The compiler records global names from function bodies even though those bodies do not appear in declaration files. It then looks for any surviving name with the same spelling. In the test, one body used global `useWorld()` and an unrelated public function had a parameter named `useWorld`. The `.d.ts` file contained `import { useWorld } from "world";`.
- Fix: Match the name to its original source occurrence, not to its spelling. The path for script declarations already uses the original source node. Keep that link when the compiler creates a new name for a type it works out from the code.
- If we skip it: A project that uses the declaration file can need a package whose types the file does not use.

### 7. Lowercasing a path can hide the package name (P3)

[Code that splits package paths](../../tsc/internal/compiler/tsplus_inputs.go#L347-L356) · [Built-in path handling](../../tsc/internal/module/util.go#L28-L46)

- What this is: The compiler finds the package that contains a file. It then reads the package's `tsPlusTypes` information.
- Problem: The compiler finds the byte position of `/node_modules/` in a lowercased copy of the path. It then cuts the original path at that position. The lowercase form of `K` is `k`, which takes fewer bytes. The test found the extension under a directory called `plain`. The same project under `K` lost the extension and reported TS2339.
- Fix: Find `/node_modules/` and cut the path in the same string, as the built-in code does. The caller already requires that exact lowercase directory name. Add a package test with `K` in the parent path.
- If we skip it: Moving a project can change which extensions the compiler finds.

### 8. The editor can miss changes to files outside its workspace (P12)

[ts-plus file watcher](../../tsc/internal/project/tsplus.go#L11-L34) · [Built-in handling for external paths](../../tsc/internal/project/watch.go#L174-L202) · [Code that registers watches with the editor](../../tsc/internal/project/watch.go#L224-L257)

- What this is: A file watcher reports changes to files. The compiler needs these reports for maps and annotation files outside the workspace.
- Problem: The port puts external paths in `patternsInsideWorkspace`. That produces plain file patterns that VS Code uses only inside open workspace folders. For `/p` with `tsPlusConfig: "../maps.data"`, the general external watch rule also excludes the root directory. The existing test sends the file change directly. It does not test whether the editor will send it.
- Fix: A file URI gives the address of a file or directory. If the editor supports relative patterns, base the external file patterns on a file URI. Near the filesystem root, watch the exact file instead of the whole root. Test both the watch request and the response to a file change.
- If we skip it: An open editor can keep using old extension information after an external file changes.

### 9. JavaScript and declaration files can point to different implementations (P2, P4, P9)

[Rule for reading location tags](../../tsc/internal/parser/tsplus.go#L356-L361) · [Tag choice in the checker](../../tsc/internal/checker/tsplus_registry.go#L64-L77) · [Tag choice in declaration emit](../../tsc/internal/compiler/tsplus_emit.go#L144-L157)

- What this is: `@tsplus location` gives a generated extension call its import path. An import map supplies a path when a tag does not supply one.
- Problem: The rule for reading tags keeps an empty first match so it takes priority over later tags. Declaration emit stops at the first match. The checker skips empty tags and replaces earlier entries with later ones. With `locationBroken` before `location "other"`, JavaScript can import `other` while the declaration file uses the configured import map.
- Fix: Use the same first-match rule for both outputs. Keep an empty first match. Add a test that compares the two import paths.
- If we skip it: The compiled code and a project that uses only its declaration files can refer to different implementations.

### 10. Find References misses calls such as `makeBox()(1)` (P11)

[Code that finds possible call references](../../tsc/internal/ls/tsplus_navigation.go#L137-L148) · [Code that selects calling extensions](../../tsc/internal/checker/tsplus_members.go#L229-L286)

- What this is: An extension registered as `__call` lets code call a value whose type does not normally allow calls.
- Problem: The checker accepts `makeBox()(1)`. Find References skips the outer call because `makeBox()` is neither a name nor a property access. For bracket access, the editor already uses the bracket to mark a reference that has no name.
- Fix: If the value being called has no name or property name, highlight the outer opening parenthesis. Map that parenthesis to the outer call before the checker tests whether the reference matches. Keep the current highlights for names and property names.
- If we skip it: A library author can miss code that uses a calling extension.

## Maintenance fixes

### 11. The compiler reads the same metadata entries again for each source file (P3)

[Loop over external metadata](../../tsc/internal/compiler/tsplus_inputs.go#L375-L406) · [Built-in cache for package information](../../tsc/internal/module/resolver.go#L1985-L2024)

- What this is: Multiple source files can use one annotation file. A cache saves a result so later work can reuse it.
- Problem: The loader saves the parsed JSON, but it sorts the module entries and reads their definition lists again for each source file. A file with 100 ordered entries and 100 matching source files can make the loader read 5,050 lists. Bad entries also produce the same error repeatedly. The compiler removes those duplicates later.
- Fix: Save the ordered entries per metadata file. Read each definition list once. Keep the search for a matching module specific to each source file. Stop at the first match as before.
- If we skip it: Large shared annotation files make the compiler repeat work and use more memory for each new program.

### 12. Common type checks search every registered extension (P6–P8)

[Lookup for a pipeable implementation](../../tsc/internal/checker/tsplus_pipeable_macro.go#L174-L207) · [Rules for choosing a value](../../tsc/internal/checker/tsplus_derivation.go#L404-L435) · [Rules for merging alternatives](../../tsc/internal/checker/tsplus_unification.go#L7-L26) · [Existing lookup by kind, target, and name](../../tsc/internal/checker/tsplus_registry.go#L195-L215)

- What this is: A union is a type with several possible alternatives. The checker looks for extension records when it checks calls, finds values that code asks it to supply, or creates unions. A map lets it go straight to matching records. The checker already uses maps for most extension lookups.
- Problem: An ordinary call can search every record to learn that it has no pipeable implementation. The search for an automatic value repeats the scan and reads the rule text again for each possible match. The checker also scans declarations for new unions even if the project has no rule to merge them.
- Fix: A symbol is the compiler record for a declared name. Look up pipeable implementations by symbol. Save the decoded rules for automatic values by target. If no union rules exist, skip that scan. Keep the current order for tied priorities and first matches.
- If we skip it: Annotations in a dependency can slow checks for unrelated calls and unions.

### 13. Checks for one file examine records from every file (P4, P6, P10)

[Global import check](../../tsc/internal/checker/tsplus_names.go#L40-L49) · [Getter check](../../tsc/internal/checker/tsplus_members.go#L213-L224) · [Pipeable check](../../tsc/internal/checker/tsplus_pipeable.go#L77-L90) · [Tail-recursion check](../../tsc/internal/checker/tsplus_tailrec.go#L9-L18)

- What this is: These checks report declaration errors for one file. The built-in import check starts from the import statement itself.
- Problem: Each ts-plus check scans a list for the whole checker and filters it by file. For 1,000 files and 10,000 records, one check can examine 10 million records. It still scans the list when a file has no matching annotations.
- Fix: If a check needs only source annotations, use `Index.SourceAnnotations(file)`. Some checks need records linked to their symbols. Group those records by file when building the registry.
- If we skip it: The checker keeps scanning irrelevant records even after the program builds its lookup tables.

### 14. The compiler scans files for declaration output even when it writes none (P9/P12 follow-up)

[Table that links variables to their statements](../../tsc/internal/tsplus/metadata.go#L124-L150) · [Code that makes the project available to the editor](../../tsc/internal/project/projectcollectionbuilder.go#L1513-L1523) · [Built-in lookup for the containing declaration](../../tsc/internal/transformers/declarations/diagnostics.go#L552-L560)

- What this is: To write some annotations, declaration emit needs the variable statement that contains the original declaration. Some parsed parts of the source do not link back to the statement that contains them.
- Problem: A syntax tree is the compiler's structured form of the source code. Before the editor can use the project, the compiler scans each file's whole tree and records every variable's statement. The compiler does this on each replacement program, even in a `noEmit` workspace with no annotations.
- Fix: Record the containing statement when the compiler reads a source annotation. If the compiler generates a `Pipeable` annotation, find its statement from the bound declaration when preparing declaration emit. Keep the tests for source nodes without parent links and for generated information.
- If we skip it: Editor projects spend time and memory preparing for declaration output they never write.

### 15. Each tail-recursion check scans the whole workspace for assignments (P10)

[Scan for assignments to the function name](../../tsc/internal/checker/tsplus_tailrec.go#L157-L180) · [Built-in assignment information for each symbol](../../tsc/internal/checker/flow.go#L2681-L2687)

- What this is: The compiler must not replace a recursive call with a loop if the function name can point to a different function.
- Problem: For each function it checks, the compiler scans all source files except declaration files. It scans them even if it already rejected the function or found no tail call. Twenty functions can cause twenty scans of the same workspace.
- Fix: If the function already fails or has no tail call, skip the scan. Record assignments by symbol and direct `eval` calls by file once. Keep the rule that rejects global script functions that other code can replace.
- If we skip it: Adding annotations to recursive functions makes the compiler scan unrelated files, even when it has nothing to rewrite.

### 16. `Do` copies the same statements again and again (P8)

[Loop over `Do` statements](../../tsc/internal/transformers/tsplustransforms/do.go#L35-L51) · [Nearby code that adds items and then reverses the list](../../tsc/internal/transformers/tsplustransforms/fluent.go#L89-L103)

- What this is: The compiler works backward through a `Do` block so each callback receives the statements after its bind.
- Problem: To add a statement at the front, the compiler makes a new list and copies the statements it already collected. It copies 499,500 statement references for a group of 1,000 statements before it builds the final block.
- Fix: Add statements at the end of the list while working backward. Reverse each finished group once. Start a new list after the syntax tree takes the group.
- If we skip it: Long or generated `Do` blocks take much more time and memory to write as JavaScript.

## Test results and limits

The focused Go tests passed for type checking, compilation, error messages, editor features, project handling, and command-line builds and watches. The full annotation package and the `tsplustest` package also passed. The run required Node integration tests. The existing tests did not catch the failures in this review.

Separate runs of the compiler and Node reproduced findings 1–7. For finding 6, the output declaration file contained the extra import. Findings 8–16 come from reading the source. The review did not measure how much the problems slow the compiler.

Verdict: Fix 1–10 first. Keep the current division of work between the program, the checker, and emit. Make the fixes where the problems occur instead of adding a new compiler layer.

Lean: Reusing the direct `eval` test can remove three lines. The scan can stop when it finds a match. The larger savings come from doing less repeated work.

Not checked: The full CI runs, tests for conflicts between simultaneous operations, tests on all platforms, and live VS Code file notifications. The review did not take new performance measurements. A separate build to retest declaration imports and location tags timed out.
