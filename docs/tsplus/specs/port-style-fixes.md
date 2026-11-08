# ts-plus port style fixes: items 1–10

This draft covers the ten required fixes in the [port style review](port-style-review.md). Each requirement number matches a review item. Items 11–16, new language features, and unrelated changes are out of scope.

## Requirements

Compiler users need JavaScript that behaves like their source code. Build users need a retry to fail if the configuration still contains the same error. Library users need JavaScript and declaration files to name the same dependencies. A declaration file (`.d.ts`) describes the types a library provides.

Editor users need current extension information and complete Find References results. An extension adds an operation to an existing type.

### R1. Keep the receiver of a superclass method

`Pipeable` saves a function for a later call. The receiver is the value that becomes `this` in that call. A getter runs when code reads a property.

Acceptance criteria:

- WHEN the compiler rewrites `Pipeable(super.f)` THEN it SHALL produce JavaScript that Node can load.
- WHEN code calls the saved function THEN the function SHALL call the superclass method with the captured `this` as its receiver.
- WHEN `Pipeable` captures a function through a getter THEN the generated code SHALL run the getter once, at capture time.

### R2. Return when a tail-recursive function reaches its end

A tail call is a call whose result the function returns directly. A tail-recursive function makes a tail call to itself. A union lists the types a value can have. The switch in this case covers all values in the declared union.

Acceptance criteria:

- WHEN a rewritten function reaches the end of its body THEN it SHALL return `undefined` instead of starting another loop iteration.
- WHEN JavaScript passes a value with no matching case THEN the rewritten function SHALL return as the original did.
- WHEN the function takes a rewritten recursive tail call THEN it SHALL start the next iteration with the new arguments.

### R3. Fail each build that lists an unsupported plugin

The solution builder builds projects and their dependencies. It reads file timestamps and `.tsbuildinfo`, the file that stores the build state. A composite project can serve as another project's dependency. A transformer plugin changes code before the compiler writes it. Emit is the compiler step that writes output files.

Acceptance criteria:

- WHEN a previously built composite project adds unsupported Node transformer plugins THEN `--build` SHALL fail with TS50104 and leave the existing output files unchanged.
- WHEN TS50104 blocks emit THEN the builder SHALL leave the output timestamps unchanged. This includes the timestamp of `.tsbuildinfo`.
- WHEN a separate `--build` run uses the same rejected configuration THEN it SHALL fail with TS50104 again. This applies even when `tsPlusEnabled` is `false`.

### R4. Reject a resource whose scope crosses a `Bind`

Scope is where a declaration applies. A `using` declaration releases its resource when its scope ends. After a `Bind`, a new function can run the rest of the `Do` block. This function is the continuation.

The checker determines the types that code uses. A lowering plan describes how to rewrite source code.

Acceptance criteria:

- IF a `Bind` splits the scope of a `using` declaration between two functions THEN the checker SHALL report an error on that declaration.
- WHEN the checker reports this error THEN it SHALL NOT publish a lowering plan for that `Do` call.
- IF the resource scope ends before the `Bind` THEN this rule SHALL NOT reject the declaration.
- IF the resource scope starts and ends in the final continuation THEN this rule SHALL NOT reject the declaration.

### R5. Recognize direct `eval` with parentheses

Direct `eval` runs a string as code in the current scope. A wrapper adds syntax around an expression. Some wrappers, such as type assertions, disappear from the JavaScript output.

This rule applies to the existing checks for derivation, `Do`, trace, and tail recursion. Derivation finds a value that provides a required type. Trace records the location of a call.

Acceptance criteria:

- WHEN one of these checks finds `(eval)(...)` in its current search area THEN it SHALL apply the safeguard for `eval(...)`.
- WHEN a wrapper disappears from the output and leaves the call direct THEN these checks SHALL still recognize direct `eval`.
- WHEN the call is optional or indirect THEN these checks SHALL NOT classify it as direct `eval`. For example, `eval?.(...)` is optional and `(0, eval)(...)` is indirect.

### R6. Import a global only when the declaration file uses it

A ts-plus global is a name that ts-plus provides without a local import. Declaration files omit function bodies. An unrelated public name can have the same spelling as a global. An inline import names a dependency inside a type.

Acceptance criteria:

- IF a global appears only in a function body that declaration emit removes THEN that use SHALL NOT cause an import.
- WHEN an explicit or inferred public type uses a ts-plus global THEN the declaration file SHALL refer to the correct module and export.
- WHEN the source file is a script rather than a module THEN declaration emit SHALL keep its existing inline imports and diagnostics.

### R7. Find packages under a Unicode path

Use two copies of the same installed package. Put `K` in one parent path. Use an otherwise identical ASCII path for the other copy.

Acceptance criteria:

WHEN the compiler checks both paths THEN it SHALL find the same package and `tsPlusTypes` entries.

WHEN the compiler splits a resolved path at `/node_modules/` THEN it SHALL keep the package name and path from the original string.

### R8. Watch ts-plus inputs outside the workspace

A file watcher tells the editor which changes to report. A relative watch pattern matches files under a base directory. A file URI identifies that directory.

Acceptance criteria:

- WHEN the editor supports relative watch patterns THEN the server SHALL use file URI bases for local ts-plus inputs outside the workspace.
- IF the input file is directly under the filesystem root THEN the server SHALL register an exact watch for that file. It SHALL NOT watch the whole root recursively.
- WHEN the editor reports a change that matches the external watch THEN the server SHALL refresh the affected ts-plus information. Editor results SHALL reflect the new file contents.

### R9. Use the same `location` rule in both outputs

An annotation gives the compiler instructions about source code. A `@tsplus location` tag names a module for an import that the compiler adds. An import map matches source files to import paths. The compiler can use the map when the tag gives no path.

Acceptance criteria:

- WHEN a declaration has several matching location tags THEN the compiler SHALL use the first match in both outputs. The first match is the earliest tag in annotation order.
- IF the first match gives an empty path or uses the wrong syntax THEN both outputs SHALL ignore later tags. Both SHALL use the normal rule for finding an import path without a tag.
- IF the first match has a valid path THEN both outputs SHALL use that path instead of later tags or the import map.

### R10. Find references to calls with no callee name

The `__call` extension lets code call a value that does not normally allow calls. The callee is the expression that the call invokes. In `makeBox()(1)`, the callee of the outer call is `makeBox()`.

Acceptance criteria:

- WHEN `makeBox()(1)` uses the `__call` extension that Find References searches for THEN the result SHALL highlight the outer opening parenthesis.
- WHEN the callee has a name or property name THEN Find References SHALL keep the existing highlight. This also applies when the callee uses a supported wrapper.
- IF a call does not use the searched extension THEN Find References SHALL NOT list that call as a reference to the extension.

## Design

Keep the division of work in the [port implementation records](../README.md). The program owns source annotations. Each checker owns its types and selections. Emit plans tell the transformers how to write the output. They do not retain checker state. Code and test paths below are relative to `typescript-go/tsc/internal`.

### R1 design: Capture the superclass member and `this`

In `transformers/tsplustransforms/pipeable_macro.go`, handle `super` dot and bracket access before the code that captures ordinary receivers. Follow the built-in pattern in `estransforms/esdecorator.go` under `transformers`. Capture the member expression after the transformer visits it. Keep the expression where JavaScript permits `super`. Use `this` as the receiver. Do not use `super` as a value on its own.

Keep the current rules for ordinary member capture. Keep the current rewrites for ts-plus members.

### R2 design: Return at the end of the loop

In `transformers/tsplustransforms/tailrec.go`, add `return;` at the end of the generated loop body. Keep the labeled `continue` for each rewritten tail call. Keep explicit returns and throws. Keep the checker rules that decide which functions qualify for the rewrite.

### R3 design: Leave timestamps alone when TS50104 blocks emit

If TS50104 blocks emit, skip the timestamp update for unchanged outputs in `execute/build/buildtask.go`. Use the existing condition or result for plugin rejection. Keep the current timestamp rules for other reasons to skip emit.

Keep the existing option error path in `execute/incremental/program.go`. That path skips declaration diagnostics for individual files. It also skips writes to `.tsbuildinfo`.

### R4 design: Find resource scopes that span a continuation

Collect the recognized `Bind` steps in `checker/tsplus_do.go`. Then find resource declarations in the `Do` block before a step that creates a continuation. A nested block that ends before the step keeps its own cleanup. A terminal `return Bind(...)` does not create a continuation.

If a resource scope crosses the split, report a dedicated ts-plus error. Use the existing path that rejects the lowering plan. Keep the current rules for resource cleanup. Do not add support for async `Do`.

### R5 design: Share the test for direct `eval`

Use one call test in `checker/tsplus_derivation.go` and its neighbors `tsplus_do.go`, `tsplus_trace.go`, and `tsplus_tailrec.go`. Reuse the tail-recursion code that skips parentheses and wrappers that disappear from the output. Exclude optional calls. Keep the area that each caller searches. Keep the action that each caller takes when it finds direct `eval`.

### R6 design: Match each reference to its source occurrence

In `transformers/tsplustransforms/declaration_imports.go`, match each global reference in the output to the recorded identifier in the source. For scripts, the code already uses `MostOriginal` to look up a name in `globalUses`. If the declaration writer creates a name for an inferred type, keep that link to the source. If no source node represents the reference, attach the selected global registration to the generated name.

Keep the test for conflicting local names separate from reference matching. Remove duplicate imports separately.

### R7 design: Search and split the same path string

In `compiler/tsplus_inputs.go`, find the last exact `/node_modules/` marker in the string that `tsPlusPackageDirectory` splits. The caller already requires that exact marker. Keep scoped package names, which start with `@`.

A symlink points to another file or directory. If a package path uses a symlink, keep the path with the symlink name.

### R8 design: Register watches for files outside the workspace

Use the existing code for external watches in `project/tsplus.go` and `project/watch.go`. For an exact file watch, use the parent directory URI as the base. Use a pattern that matches only that file. Keep the directory watches that detect when missing inputs appear. Do not add a recursive watch at the root.

If a client does not support relative patterns, keep the current way to register its watches. Keep the rules that exclude network paths. Keep the types of file changes that the watches report. Keep the rules for duplicate watches and for paths that point to the same file.

### R9 design: Stop at the first location record

Use one rule to select a location in `checker/tsplus_registry.go` and `compiler/tsplus_emit.go`. Read from the existing annotation index. Keep the existing test that matches a record to its declaration. Stop at the first matching location record even if its path is empty.

If the first record gives no path or no record matches, use the existing defaults for external annotations. Keep the normal import map behavior and the diagnostic for a missing entry. Keep the parser and map format unchanged.

### R10 design: Match the opening parenthesis to its own call

In `ls/tsplus_navigation.go`, unwrap the callee. If the result is neither an identifier nor a property access, use the opening parenthesis of the call. In `checker/tsplus_services.go`, run the type checker on that call. Look up the extension that the checker selects for that same call.

If another call uses the result, do not move the reference to that other call. Keep the existing test for whether a call uses the extension. Keep the rules that remove duplicate references.

## Implementation plan and tests

Each task pairs a fix with a regression test. A regression test fails if a fixed bug returns. Use the existing test helpers and sample files. Add a failing test before you fix the bug.

Start with the build retry. Its first failure alone does not reveal the bug. The other fixes can proceed in any order before the final test run.

Use these tasks:

- [ ] T3 / R3: Add a build retry test in `execute/tsctests/tsplus_plugins_test.go`.

  Build a composite project successfully with `tsPlusEnabled: false`. Record the contents and timestamps of its JavaScript, declarations, and `.tsbuildinfo`. Advance the test clock. Then add `compilerOptions.transformers`.

  Run `--build` twice as separate commands over the same files. After each run, make sure that the exit status reports failure. Make sure that the compiler reports TS50104. Make sure that the output contents and timestamps stay the same.

- [ ] T1 / R1: Test a saved superclass method in `tsplustest/pipeable_macro_test.go`.

  Make the method read instance state so that the test detects a wrong receiver. Use a counter to make sure that the getter runs once, before the call to the saved function. Test both dot and bracket access. Compile the sample code. Run the generated JavaScript in Node.

- [ ] T2 / R2: Test the end of a rewritten function in `tsplustest`.

  Set a timeout for the test. In Node, call the rewritten function from JavaScript with a value outside the union. Make sure that the call returns `undefined`. In the same test, make sure that the recursive path still returns the expected result.

- [ ] T4 / R4: Test resource cleanup in `tsplustest/do_test.go`.

  Use a `Bind` that runs its continuation later. Make sure that the checker rejects a resource that stays in scope across the split. In a valid case, make sure that a nested block releases its resource before the continuation. Make sure that the final continuation releases the resource that it declares.

- [ ] T5 / R5: Add `(eval)` cases to the derivation, `Do`, trace, and tail-recursion tests.

  Make sure that each feature handles `(eval)(...)` and `eval(...)` in the same way. Make sure that the shared call test excludes optional and indirect calls. For derivation, expect the existing diagnostic that prevents the compiler from renaming the local variable.

- [ ] T6 / R6: Test declaration imports in `tsplustest/declaration_edges_test.go`.

  Use global `useWorld` only in a function body. Name an unrelated public parameter `useWorld`. Make sure that the declaration file does not import `useWorld` for that body reference. Test both explicit and inferred public types that use a global. Make sure that their declaration files keep the required import. Run the type checker on code that uses the generated declarations.

- [ ] T7 / R7: Test both package paths in `compiler/tsplus_inputs_test.go`.

  Run the same test under an ASCII directory and under `K`. Make sure that the compiler finds the expected `tsPlusTypes` input in both cases. Make sure that it resolves the extension in both cases. Keep the tests for scoped packages and symlinks.

- [ ] T8 / R8: Test registration and file changes in the project watcher tests.

  Enable relative pattern support. Open `/p` with `tsPlusConfig: "../maps.data"`. Inspect the `workspace/didChangeWatchedFiles` registration. Make sure that it uses the parent directory's file URI and an exact `maps.data` pattern. Make sure that the server does not register a recursive watch at the root.

  Change the file. Deliver the matching event. Compare the editor results with those from a fresh project.

  Disable relative pattern support in a separate case. Test the existing way to register watches for that client.

- [ ] T9 / R9: Compare import paths in both outputs in `tsplustest`.

  Compile a sample that uses the same exported extension in JavaScript and in declarations. Test two valid tags. Test a first tag with an empty path or the wrong syntax. Follow it with a valid tag. Make sure that each output contains the expected module path. Agreement alone does not prove that either path is correct.

- [ ] T10 / R10: Test the reference ranges in `ls/tsplus_navigation_test.go`.

  Make sure that Find References highlights the outer `(` in `makeBox()(1)`. Include an unnamed callee that does not use `__call`. Keep the expected highlights for named, property, and wrapped callees. Start a search at the returned token. Make sure that it finds the same group of references to the extension.

- [ ] T11 / R1–R10: Run the affected test suites.

  After the focused tests pass, use the [required P14 Node test job](../implementation/step-14/implementation.md) for the full run. Keep the existing tests for checked emit, direct emit, and `noCheck`. Before you run Go commands locally, set `GOCACHE` to an absolute path in a temporary directory for this session. Reuse the cache during the session. Remove that directory when the session ends.

The watcher test covers the registration request and the response to a file change. It does not test whether VS Code sends the event. This spec does not change the limits of clients that lack relative watch patterns.
