# neoscript reference manual

This manual covers the neoscript features in this TypeScript-Go checkout. Write annotations in JSDoc comments. Separate `@@` from the command with whitespace, as in `/** @@ type Box */`. The compiler reads the annotations and writes ordinary JavaScript. It does not add properties to JavaScript objects or change their prototypes.

## Compiler and project options

These options belong in `compilerOptions` in `tsconfig.json`. The standard TypeScript compiler does not implement them. In this checkout, `go build -o built/local/tsc ./tsc/cmd/tsc` builds the compiler from the repository root with Go 1.27 or later.

| Option          | Value                              | Default and behavior                                                                               |
| --------------- | ---------------------------------- | -------------------------------------------------------------------------------------------------- |
| `neoscriptEnabled` | Boolean                            | On by default. `false` disables neoscript for the project.                                           |
| `neoscriptConfig`  | Path to a JSON file                | No mapping file by default. Relative paths start from the directory that contains `tsconfig.json`. |
| `neoscriptTypes`   | List of JSON paths or module names | No extra annotation files by default. This option does not disable package discovery.              |

When neoscript is on, the compiler includes `lib.neoscript.d.ts`, even with an explicit `lib` list. `noLib` prevents automatic inclusion. The library declares `Do`, `Derive`, and `Pipeable`. The compiler rewrites their calls instead of looking for JavaScript implementations of those names.

Only declarations in the project can supply extensions or evidence. An import, `files`, or `include` can bring a declaration into the project. Installing a package does not by itself register its extensions.

## Type tags and extensions

| Syntax you want to use               | Extension type                              |
| ------------------------------------ | ------------------------------------------- |
| `box.map(f)`                         | [Fluent methods](#fluent-methods)           |
| `box.mapWith(f)` or `mapWith(f)(box)` | [Pipeable methods](#pipeable-methods)       |
| `box.item`                           | [Getters](#getters)                         |
| `Box.of(2)` or `Box.empty`            | [Static members](#static-members)           |
| `Box(2)` or `box(f)`                  | [Callable extensions](#callable-extensions) |
| `box[0]`                             | [Index extensions](#index-extensions)       |
| `box + other`                        | [Operator extensions](#operator-extensions) |

To change an inferred union type rather than add an operation, see [Union unification](#union-unification).

### Extension declarations

A tag is a text label that links a type to extensions. A receiver is the value an operation acts on, such as `box` in `box.map(f)`. A companion is a name for operations on the type itself, as in `Box.of(2)`. A companion does not require a JavaScript object named `Box`.

| Annotation                | Effect                                                                         |
| ------------------------- | ------------------------------------------------------------------------------ |
| `@@ type <tag>`      | Adds a tag to a class, interface, or type alias.                               |
| `@@ companion <tag>` | Gives a class, interface, or type alias a companion tag for static extensions. |
| `@@ no-inherit <tag>` | Excludes an inherited tag from a class, interface, or type alias.              |

A derived type can inherit tags from its base types. A library can tag built-in types such as `String` or `Array` through their interface declarations. A type does not get a tag just because its properties match those of a tagged type.

Export the declaration that supplies an extension. If a variable supplies the extension, put it in its own declaration statement. The exposed name in the annotation can differ from the name of the export. If you use an extension from another file or emit its declarations, set a [module path](#generated-imports-and-traces).

The examples below use this type and value in the same file:

```ts
/**
 * @@ type demo/Box
 * @@ companion demo/BoxOps
 */
export interface Box<A> {
  readonly value: A;
}

const box: Box<number> = { value: 2 };
```

### Fluent methods

Use `@@ fluent <tag> <name>` for a method call whose implementation takes the receiver first. Here, `box.map(f)` calls `transform(box, f)`.

```ts
/** @@ fluent demo/Box map */
export function transform<A, B>(self: Box<A>, f: (value: A) => B): Box<B> {
  return { value: f(self.value) };
}

box.map(n => n + 1); // { value: 3 }
```

### Pipeable methods

Use `@@ pipeable <tag> <name>` when the implementation returns a function that takes only the receiver. Here, `box.mapWith(f)` calls `mapWith(f)(box)`.

```ts
/** @@ pipeable demo/Box mapWith */
export function mapWith<A, B>(f: (value: A) => B) {
  return (self: Box<A>): Box<B> => ({ value: f(self.value) });
}

box.mapWith((n: number) => n + 1); // { value: 3 }
mapWith((n: number) => n + 1)(box); // { value: 3 }
```

To turn the receiver-first `transform` from the fluent example into a pipeable function, use `Pipeable`:

```ts
const mapFromTransform = Pipeable(transform);
mapFromTransform((n: number) => n + 1)(box); // { value: 3 }
```

Use a single named variable declaration for the result of `Pipeable`. The input function must have one call signature and cannot take rest parameters or an explicit `this` parameter.

### Getters

Use `@@ getter <tag> <name>` to run a function when code reads a property. Here, `box.item` calls `readItem(box)`. The function takes the receiver and can also take a [trace parameter](#built-in-rewrites).

```ts
/** @@ getter demo/Box item */
export function readItem<A>(self: Box<A>): A {
  return self.value;
}

box.item; // 2
```

### Static members

Use `@@ static <companion-tag> <name>` to expose a function or value on a companion. Here, `Box.of(2)` calls `makeBox(2)`, and `Box.empty` reads the export `emptyBox`.

```ts
/** @@ static demo/BoxOps of */
export function makeBox<A>(value: A): Box<A> {
  return { value };
}

/** @@ static demo/BoxOps empty */
export const emptyBox: Box<undefined> = { value: undefined };

Box.of(2); // { value: 2 }
Box.empty; // { value: undefined }
```

Use an instance type tag instead of a companion tag to expose a static member on an instance. Unlike a getter or fluent method, the implementation does not receive the instance.

```ts
/** @@ static demo/Box zero */
export const zero = 0;

box.zero; // 0
```

### Callable extensions

Use `__call` as the exposed name to call a companion or instance directly. A static `__call` receives only the written arguments, so `Box(2)` calls `callBox(2)`. A fluent `__call` takes the instance first, so `box(f)` calls `applyBox(box, f)`.

```ts
/** @@ static demo/BoxOps __call */
export function callBox<A>(value: A): Box<A> {
  return { value };
}

/** @@ fluent demo/Box __call */
export function applyBox<A, B>(self: Box<A>, f: (value: A) => B): B {
  return f(self.value);
}

Box(2); // { value: 2 }
box(n => n + 1); // 3
```

### Namespace-qualified companions

An interface or type alias with an `@@ companion` tag and no runtime value is a synthetic companion. Namespace imports expose its registered static members and calls through dot-qualified paths:

```ts
import * as P from "./box.js";
import type * as T from "./box.js";

P.Box.of(2);
P.Box<number>(2);
T.Box.empty;
```

These paths also work through ordinary barrels, namespace aliases, named export aliases, and nested namespaces. For example, if a barrel exports `box.js` as `Data`, a namespace import named `Library` can use `Library.Data.Box.of(2)`. Explicit type-only namespace imports and named, star, or namespace type-only re-exports support the same synthetic companion operations as named imports. Ordinary runtime values and classes accessed through type-only paths still produce errors.

The compiler emits a reference to the selected operation without evaluating the erased companion path. A local runtime binding or a matching runtime property takes precedence over synthetic companion lookup, including properties on merged functions, classes, and namespace values.

A synthetic companion is not a first-class runtime value, so storing or passing `P.Box` remains an error. Companion lookup does not enable bracket access, optional chains, assignments, updates, or deletes. Missing static members and invalid call arguments remain errors.

### Index extensions

Use `@@ index <tag>` for a read such as `box[0]`. The implementation takes the receiver first and the index second.

```ts
/** @@ index demo/Box */
export function at<A>(self: Box<A>, index: number): A | undefined {
  return index === 0 ? self.value : undefined;
}

box[0]; // at(box, 0) returns 2.
```

If the implementation takes the index first and returns a function that takes the receiver, use `@@ pipeable-index <tag>` instead:

```ts
/** @@ pipeable-index demo/Box */
export function atIndex(index: number) {
  return <A>(self: Box<A>): A | undefined => index === 0 ? self.value : undefined;
}

box[0]; // atIndex(0)(box) returns 2.
```

An index extension can take precedence over ordinary index lookup for a read. It does not provide a writable target for `box[0] = value`.

### Operator extensions

Use `@@ operator <tag> <symbol>` for a binary operator, which takes two operands. The implementation takes the left operand first and the right operand second. For `@@ pipeable-operator <tag> <symbol>`, the first call takes the right operand and returns a function that takes the left operand.

```ts
/** @@ operator demo/Box + */
export function add(left: Box<number>, right: Box<number>): number {
  return left.value + right.value;
}

/** @@ pipeable-operator demo/Box - */
export function subtract(right: Box<number>) {
  return (left: Box<number>): number => left.value - right.value;
}

box + Box.of(3); // 5
box - Box.of(3); // -1
```

The compiler evaluates the operands from left to right in both forms. It looks for extensions on the left operand before the right. If it tries an extension signature and none match, it reports an error instead of using the ordinary operator. An extension for `&&`, `||`, or `??` evaluates both operands even if the ordinary operator skips the right operand.

| Operator group      | Supported symbols                      |
| ------------------- | -------------------------------------- |
| Arithmetic          | `+` `-` `*` `**` `/` `%`               |
| Comparison          | `<` `<=` `>` `>=` `==` `===` `!=` `!==` |
| Bitwise and shift   | `&` `\|` `^` `<<` `>>` `>>>`          |
| Logical and nullish | `&&` `\|\|` `??`                      |

### Selection and limits

Ordinary named properties and call signatures take precedence over extensions. For `box.name(...)`, the compiler tries fluent methods before getters and instance static extensions. If a fluent method exists but none of its signatures match the call, the compiler reports an error. If both fluent and pipeable annotations use the same tag and name, the fluent declarations take precedence.

The `fluent`, `pipeable`, `operator`, and `pipeable-operator` annotations accept an optional priority as their last part. For example, `@@ fluent demo/Box map -1` gives `map` priority `-1`. Lower numbers come first, and the default is `0`. Equal priorities keep the registration order within each group. For equally ranked operator entries, receiver-first entries come before pipeable entries.

Extension access and calls do not support optional chains such as `box?.map(f)`.

### Union unification

A union is a type such as `A | B`. Use `@@ unify <tag>` to register a function whose return type describes a common type for an inferred union. The compiler looks for a unifier on the first member of the union. It does not apply this rule to a named union alias.

Here, the two variants share the shape of `Box`. Both tags select the same unifier. The compiler uses its return type but does not call it or change the JavaScript value.

```ts
/** @@ type demo/TextBox */
export interface TextBox {
  readonly value: string;
}

/** @@ type demo/NumberBox */
export interface NumberBox {
  readonly value: number;
}

/**
 * @@ unify demo/TextBox
 * @@ unify demo/NumberBox
 */
export declare function unifyBox<T extends TextBox | NumberBox>(self: T): Box<T["value"]>;

const textBox: TextBox = { value: "two" };
const numberBox: NumberBox = { value: 2 };
export const either = Math.random() < 0.5 ? textBox : numberBox; // Box<string | number>
```

## Evidence, derivation, and arguments

Evidence is a value that supplies an operation for a type. For example, a `Show<number>` value can supply a function that turns a number into text. Derivation means finding or building a value from its type.

| Form                       | Effect                                                                                                                                    |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| `Derive<T>()`              | Requests a value of type `T`. For example, `Derive<{ label: "ready" }>()` produces `{ label: "ready" }`.                                  |
| `@@ implicit`         | Makes an exported variable available as evidence.                                                                                         |
| `@@ implicit local`   | Makes a local variable available as evidence in its scope. Function parameters in scope can also supply evidence without this annotation. |
| `@@ derive nominal`   | Uses the class or interface name instead of property names to match evidence.                                                             |
| `@@ derive Show<_> 0`     | Registers an exported rule that builds `Show<T>` from evidence for its inputs. Lower priority numbers come first.                         |
| `@@ derive Show<index> 0` | Registers an exported rule that matches types with index signatures and passes a tuple of `{ key: K; value: V }` entries.                 |
| `@@ derive Show lazy`     | Registers a rule that supplies a reference back to the result during recursive derivation.                                                |
| `/** @@ auto */`      | Marks a parameter that the compiler fills through derivation if the caller omits the argument.                                            |

The compiler can build values for supported literal, object, tuple, and intersection types when no evidence or rule takes precedence. For literals, the compiler builds string, number, bigint, and boolean (`true` and `false`) values, plus `null`. An in-scope `@@ implicit` for `null` still takes precedence. An intersection combines requirements from types, as in `A & B`. If no evidence or rule supplies a broad type such as `number`, `Derive<number>()` fails. `Derive<T>("explain")` reports how the compiler derives `T` as a compiler error, even if derivation succeeds.

When the compiler builds an object, it supports `unique symbol` property keys alongside string keys. Supported symbol keys come from these sources:

- A local or module `const` that is in scope and initialized before the call.
- A well-known `Symbol.*` property when nothing in scope shadows the global `Symbol`.
- An exported namespace member or an accessible `static readonly` class member in the same file or another module.

If a symbol key is not available at runtime at the call site, derivation fails. This includes out-of-scope or shadowed symbols, symbols used before their declaration or during initialization, same-file `declare` statements, unexported namespace members, and inaccessible or `#private` class members.

For a symbol key from another module, the module must export the symbol as a runtime value (not only through `export type`). An ordinary value import works without extra configuration. If you use `import type` instead, `@@ location` or `importMap` in `neoscriptConfig` works only for a direct `Derive<T>()` call whose type does not come through a type-only re-export. For generic, mapped, inferred, or `@@ auto` cases, add an ordinary runtime import for the key module.

A rule receives its evidence in a rest parameter with a tuple type. A rule action specifies what to derive for a type argument. `_` uses the original type and `[]` requires a tuple. `|` uses a tuple of union members and `&` uses a tuple of intersection members. `index` matches a type with one or more index signatures and passes a tuple of `{ key: K; value: V }` entries. It keeps each key type, such as template literal types, and does not match types without index signatures. Rules that use `index` still need evidence for the key and value types. Without a matching provider or rule, object derivation still rejects types with index signatures. A rule can use `no-recursion` to disallow cycles through that rule. The [derivation tests](../../tsc/internal/neoscripttest/derivation_rules_test.go) show the rule signatures and recursive cases.

Auto parameters follow ordinary parameters. A final `__neoscriptTrace` parameter can follow the auto parameters. The compiler first picks a signature and determines its type arguments. If derivation then fails, it does not retry another overload. The compiler type-checks explicit arguments as usual. It does not replace an explicit `undefined` or fill in fields of an object that the caller supplies.

If you omit `/** @@ auto */ a?: A`, the compiler tries to derive `A`. If evidence or one of its dependencies is missing, the compiler leaves out the argument so that `arguments.length` does not increase. If a later auto argument or trace needs its original position, the compiler passes `void 0` in the gap. The `?` permits omission. An explicit `| undefined` stays part of the requested type and does not make a required parameter optional.

For an inline object type, the compiler tries each field first:

```ts
interface Logger { log(message: string): void }
interface Clock { now(): number }

function report(/** @@ auto */ services: { logger: Logger; clock?: Clock }) {
    return "clock" in services;
}

function run(logger: Logger) {
    return report();
}
```

Here `logger` supplies the required field. The compiler renames the parameter and emits `report({ "logger": implicit_logger_1 })`. The object has no `clock` property. If a second function takes both `logger: Logger` and `clock: Clock`, its call to `report()` becomes `report({ "logger": implicit_logger_2, "clock": implicit_clock_1 })`.

If all required fields succeed and the compiler derives at least one field, it creates a fresh object even if a matching object exists. If a required field lacks evidence or no optional field succeeds in an object with only optional fields, the compiler looks for a matching object and passes it unchanged. Without a match, the compiler omits an optional argument. For a required argument, it passes `{}` if all fields are optional and reports an error if a required field lacks evidence.

Empty object types, types with call, construct, or index signatures, named types, interfaces, and direct `Derive<T>()` calls keep their usual lookup order. Only missing evidence permits omission or fallback. The compiler still reports invalid rules, unsupported cycles, and other errors that it encounters during derivation.

A lazy argument is an argument that the called function can evaluate later. When a parameter uses a generic function type tagged `neoscript/LazyArgument`, the compiler can wrap a matching value expression in an arrow function:

```ts
/** @@ type neoscript/LazyArgument */
export interface Lazy<A> {
  (): A;
}

export function evaluate<A>(read: Lazy<A>): A {
  return read();
}

evaluate(1 + 2); // The compiler passes () => 1 + 2.
evaluate(() => 1 + 2); // The compiler passes the function as written.
```

Automatic wrapping does not apply to `any`, `never`, or spread elements. The compiler cannot move an `await` or `yield` into the new function. If conversion fails, supply an explicit function. If an `await` or `yield` needs its surrounding context, evaluate it before the call.

## `Do`, macros, traces, and tail calls

### `Do` blocks

`Do` lets you write a chain of monadic operations as a block. A monadic operation returns a result in a context, such as a value that can be absent. For example, `Option<A>` represents either a value of type `A` (`some`) or no value (`none`).

For `Option`, `map` transforms a present value with a function that returns a plain value. `flatMap` passes that value to another operation that returns an `Option`. Both skip their callback when the input is `none`.

```ts
/** @@ type demo/Option */
export type Option<A> =
  | { readonly kind: "some"; readonly value: A }
  | { readonly kind: "none" };

/** @@ fluent demo/Option map */
export function mapOption<A, B>(self: Option<A>, f: (value: A) => B): Option<B> {
  return self.kind === "some" ? { kind: "some", value: f(self.value) } : self;
}

/** @@ fluent demo/Option flatMap */
export function flatMapOption<A, B>(self: Option<A>, f: (value: A) => Option<B>): Option<B> {
  return self.kind === "some" ? f(self.value) : self;
}
```

This block parses a number, computes its reciprocal, and formats the result. The one callback parameter, `$`, is the bind function. In `const value = $(parseNumber(text))`, the rest of the block gets a `number` only if parsing produces one. The result of the whole block is still an `Option<string>`.

```ts
function parseNumber(text: string): Option<number> {
  const value = Number(text);
  return text.trim() !== "" && Number.isFinite(value)
    ? { kind: "some", value }
    : { kind: "none" };
}

function reciprocal(value: number): Option<number> {
  return value === 0 ? { kind: "none" } : { kind: "some", value: 1 / value };
}

function describeReciprocal(text: string): Option<string> {
  return Do($ => {
    const value = $(parseNumber(text));
    const inverse = $(reciprocal(value));
    return inverse.toFixed(2);
  });
}

describeReciprocal("4"); // { kind: "some", value: "0.25" }
describeReciprocal("0"); // { kind: "none" }
describeReciprocal("not a number"); // { kind: "none" }
```

The compiler uses `flatMap` for the first bind because the next step returns another `Option`. It uses `map` for the last bind because `toFixed` returns a plain string. The same sequence written without `Do` is:

```ts
function describeReciprocalExplicit(text: string): Option<string> {
  return flatMapOption(parseNumber(text), value =>
    mapOption(reciprocal(value), inverse => inverse.toFixed(2))
  );
}
```

If parsing returns `none`, `flatMapOption` skips `reciprocal`. If `reciprocal` returns `none`, `mapOption` skips formatting. The library defines this behavior, not `Do`. The compiler needs a `map` and a `flatMap` extension that each accept every bound operation in the block.

To end with an operation that already returns an `Option`, use a final bind such as `return $(reciprocal(value))`. The compiler then uses that last operation directly instead of adding a final `map`.

The callback must be a synchronous block arrow function with at least one bind. Use each bind as a direct call in a top-level single-variable initializer, an expression statement, or the final `return`. The block cannot contain an early or nested return, `await`, or `yield` as part of the sequence. See the [complete `Do` examples](../../tsc/internal/neoscripttest/do_test.go) for more library definitions and calls.

### Built-in rewrites

A macro is a built-in rule that rewrites code at compile time. The annotation selects the rule, not the name at the call site. A library cannot use `@@ macro` to add its own rewrite rules.

| Annotation               | Result                                                                                                                                 |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------- |
| `@@ macro identity` | Replaces a call with its single argument. The argument cannot use spread syntax.                                                       |
| `@@ macro remove`   | Drops the call without evaluating its arguments.                                                                                       |
| `@@ macro pipe`     | Passes a starting value through functions in order, as in `pipe(value, f, g)`. The call cannot use spread syntax or optional chaining. |

A trace records a source location. A final optional parameter named `__neoscriptTrace` receives a `file:line:column` string when the compiler fills it. An enclosing function can pass its own trace down to the call. An explicit argument takes precedence. A rest parameter with that name does not request a trace.

A tail call returns the result of another call directly. `@@ tailRec` turns supported calls from a function to itself into a loop. The annotation applies to a synchronous function declaration or a `const` arrow function. `return count(n - 1)` is a direct self-call. `return 1 + count(n - 1)` is not. The compiler also rejects recursive calls inside `try` blocks and calls with spread arguments.

## Module paths and external annotations

### Generated imports and traces

For an extension in a different file, the compiler needs a path to its JavaScript implementation. `@@ location "module/path"` takes precedence over `importMap`. If neither supplies a required path, the compiler reports an error. A relative location must resolve from every consumer that uses it. A package path must point to a module that the package exports.

A mapping file replaces parts of source paths. This example shows the format of the file selected by `neoscriptConfig`:

```json
{
  "importMap": { "^.*/box\\.ts$": "./box.js" },
  "traceMap": { "^.*/demo/": "demo/" }
}
```

`importMap` supplies module paths and `traceMap` changes the file part of a trace. Each map uses the first matching pattern. Patterns and source paths must use ASCII. Patterns must match some text. They cannot test nearby text without matching it or match a copy of an earlier group. If `traceMap` does not match, the trace keeps the original source path.

### Global imports and annotation files

A global import makes a name available throughout the project without a local import at each use. This example supplies `globalItem`:

```ts
/** @@ global */
import { item as globalItem } from "your-package";
```

Only named imports from non-relative module paths are registered. Local names take precedence. When two global imports supply the same name, the last registration wins. If the compiler needs to add an import to a script, the consumer must be a module instead. An `export {}` declaration makes a file a module.

An external annotation file adds tags to declarations without editing their source. Relative entries in `compilerOptions.neoscriptTypes` start from the directory that contains `tsconfig.json`. Libraries can also list a path or a list of paths in `package.json` under `neoscriptTypes`. A separate package such as `@neoscript-types/scope__pkg` can supply annotations for `@scope/pkg`.

The JSON object maps module paths to arrays of declaration records. Each record names the declaration, its kind, and its annotations:

```json
{
  "./box": [
    {
      "definitionName": "Box",
      "definitionKind": "interface",
      "extensions": [{ "kind": "type", "typeName": "demo/Box" }]
    }
  ]
}
```

Declaration kinds are `const`, `function`, `interface`, `class`, and `type`. An extension record uses `kind` and `typeName`, with `name` and `priority` where the annotation takes them. `priority` is a string in JSON. The first annotation file that matches a module supplies its external annotations. A declaration with a source `@@` annotation keeps its source annotations instead.

## Output and editor support

A declaration file (`.d.ts`) describes a library's types for other projects. With `declaration: true`, the compiler keeps the annotations that consumers need in those files. A published library needs both its declarations and its JavaScript at the module paths used by its extensions.

For an editor that accepts a custom language server, `tsc --lsp` starts the server from this build. It supplies completion, hover, signature help, definitions, references, and highlights for supported extensions. Signature help shows the arguments for a call. Rename does not cover every extension use or update annotation text.

Project-based compilation is required for rewrites that depend on project types. Tools that translate one file at a time do not perform those rewrites. This port rejects a nonempty legacy `transformers` configuration because it cannot run those JavaScript or TypeScript plugins.
