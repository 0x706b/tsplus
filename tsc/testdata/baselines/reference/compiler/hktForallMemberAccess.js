//// [tests/cases/compiler/hktForallMemberAccess.ts] ////

//// [lookup.ts]
export type ImportedValue<T extends { value: unknown }> = T["value"];
export type ImportedLabel<T extends { label: unknown }> = T["label"];

//// [main.ts]
interface Duo<E, A> { err: E; val: A }
interface Cell<F extends Kind<_>> { value: F<number>; label: string; get(): F<number> }
interface Derived<F extends Kind<_>> extends Cell<F> {}
interface Outer<F extends Kind<_>> { nested: Cell<F>; wrap(): Cell<F> }
interface Dict<F extends Kind<_>> { [key: string]: F<number> }
type AliasCell<F extends Kind<_>> = { value: F<number>; label: string };
type TaggedCell<F extends Kind<_>> = { value: F<number> } & { tag: string };
type MaybeCell<F extends Kind<_>> = { value: F<number>; label: string } | null;
type Whole = AliasCell<Duo<Forall, _>>;
declare const cell: Cell<Duo<Forall, _>>;
declare const derived: Derived<Duo<Forall, _>>;
declare const outer: Outer<Duo<Forall, _>>;
declare const dict: Dict<Duo<Forall, _>>;
declare const alias: Whole;
declare const tagged: TaggedCell<Duo<Forall, _>>;
declare const maybe: MaybeCell<Duo<Forall, _>>;
const whole: Whole = alias;
const label = cell.label;
const stringResult = cell.get<string>();
const numberResult = cell.get<number>();
const nested = outer.nested;
const wrapped = outer.wrap();
const maybeLabel = maybe?.label;
const tag = tagged.tag;
cell.value;
cell["value"];
cell.value.val;
cell.value = { err: "oops", val: 1 };
cell["value"] = { err: "oops", val: 1 };
const { value } = cell;
let assigned: unknown;
({ value: assigned } = cell);
derived.value;
outer.nested.value;
outer.wrap().value;
dict.item;
dict["item"];
declare const key: string;
dict[key];
dict[key] = { err: "oops", val: 1 };
alias.value;
tagged.value;
maybe?.value;
if (maybe) maybe.value;

interface Hybrid<F extends Kind<_>> {
    run: { <A>(x: F<A>): A; value: F<number> };
    maker: { new (x: F<number>): F<number>; value: F<number> };
    optional?: { (x: F<number>): number; value: F<number> };
    overloaded: { (x: string): string; (x: F<number>): number; value: F<number> };
}
declare const hybrid: Hybrid<Duo<Forall, _>>;
declare const input: Duo<string, number>;
const called = hybrid.run(input);
const bracket = hybrid["run"](input);
const made = new hybrid.maker(input);
const parens = (hybrid.run)(input);
const constructed = new (hybrid.maker)(input);
const optional = hybrid.optional?.(input);
const optionalChain = hybrid?.run(input);
const first = hybrid.overloaded("ok");
const second = hybrid.overloaded(input);
hybrid.run(42);
cell.value();
new hybrid.run(input);
hybrid.maker(input);
const extracted = hybrid.run;
const constructorValue = hybrid.maker;
const { run } = hybrid;
declare function accept(x: unknown): void;
accept(hybrid.run);
hybrid.run.value;
const overloads = hybrid.overloaded;

export const exportedCopy = { ...cell };
const localCopy = { ...alias };
const indexCopy = { ...dict };
const unionCopy = { ...maybe };
const { label: safeLabel, ...rest } = cell;
const { value: unsafeRead, ...safeRest } = alias;
const { ...indexRest } = dict;
let target: unknown;
let other: unknown;
({ label: other, ...target } = cell);
({ value: other, ...target } = alias);
declare const union: Whole | { label: string };
const { label: unionLabel, ...unionRest } = union;
const safeCopy = { ...safeRest };
const copiedLabel = safeCopy.label;

import type { ImportedValue } from "./lookup";
type Value<T extends { value: unknown }> = T["value"];
type InterfaceWhole = Cell<Duo<Forall, _>>;
declare const wholeInterface: InterfaceWhole;
declare const wholeAlias: Whole;
type Direct = Whole["value"];
type DirectInterface = InterfaceWhole["value"];
type Deferred = Value<Whole>;
type Again = Value<Whole>;
type DeferredInterface = Value<InterfaceWhole>;
type Imported = ImportedValue<Whole>;
type InlineImport = import("./lookup").ImportedValue<Whole>;
type SafeImport = import("./lookup").ImportedLabel<Whole>;
type SafeLabel = Whole["label"];
type SafeInterfaceLabel = InterfaceWhole["label"];
type Concrete = Value<Cell<Duo<string, _>>>;
type ConcreteAlias = Value<AliasCell<Duo<string, _>>>;
type Nested = Outer<Duo<Forall, _>>["nested"];
declare function choose<T extends { value: unknown }>(obj: T, value: Value<T>): 1;
declare function choose(obj: unknown, value: string): 2;
const fallback = choose(wholeAlias, "ok");

type Wrapped<T> = AliasCell<Duo<Forall, _>>;
declare const wrappedCell: Wrapped<string>;
const wrappedLabel = wrappedCell.label;
wrappedCell.value;
type WrappedValue = Wrapped<string>["value"];

function copy<T extends InterfaceWhole>(x: T) { return { ...x }; }
function restOf<T extends InterfaceWhole>(x: T) {
    const { label, ...rest } = x;
    return rest;
}
function excluded<T extends InterfaceWhole>(x: T) {
    const { value, ...safe } = x;
    return safe;
}
function read<T extends InterfaceWhole>(x: T) { return x.value; }
function bracketRead<T extends InterfaceWhole>(x: T) { return x["value"]; }
function bracketWrite<T extends InterfaceWhole>(x: T) { x["value"] = { err: "oops", val: 1 }; }
function bracketLabel<T extends InterfaceWhole>(x: T) { return x["label"]; }
function copyTagged<T extends InterfaceWhole>(x: T & { tag: string }) { return { ...x }; }
function restTagged<T extends InterfaceWhole>(x: T & { tag: string }) {
    const { ...r } = x;
    return r;
}
function excludedTagged<T extends InterfaceWhole>(x: T & { tag: string }) {
    const { value, ...safe } = x;
    return safe.tag;
}

function factory<F extends Kind<_>>() {
    type Local = { value: F<number>; get(): F<number> };
    type WrappedLocal = Local;
    return null! as WrappedLocal;
}
const local = factory<Duo<Forall, _>>();
const localGet = local.get;
const localResult = localGet<string>();
local.value;
const localSpread = { ...local };


//// [lookup.js]
//// [main.js]
const whole = alias;
const label = cell.label;
const stringResult = cell.get();
const numberResult = cell.get();
const nested = outer.nested;
const wrapped = outer.wrap();
const maybeLabel = maybe?.label;
const tag = tagged.tag;
cell.value;
cell["value"];
cell.value.val;
cell.value = { err: "oops", val: 1 };
cell["value"] = { err: "oops", val: 1 };
const { value } = cell;
let assigned;
({ value: assigned } = cell);
derived.value;
outer.nested.value;
outer.wrap().value;
dict.item;
dict["item"];
dict[key];
dict[key] = { err: "oops", val: 1 };
alias.value;
tagged.value;
maybe?.value;
if (maybe)
    maybe.value;
const called = hybrid.run(input);
const bracket = hybrid["run"](input);
const made = new hybrid.maker(input);
const parens = (hybrid.run)(input);
const constructed = new (hybrid.maker)(input);
const optional = hybrid.optional?.(input);
const optionalChain = hybrid?.run(input);
const first = hybrid.overloaded("ok");
const second = hybrid.overloaded(input);
hybrid.run(42);
cell.value();
new hybrid.run(input);
hybrid.maker(input);
const extracted = hybrid.run;
const constructorValue = hybrid.maker;
const { run } = hybrid;
accept(hybrid.run);
hybrid.run.value;
const overloads = hybrid.overloaded;
export const exportedCopy = { ...cell };
const localCopy = { ...alias };
const indexCopy = { ...dict };
const unionCopy = { ...maybe };
const { label: safeLabel, ...rest } = cell;
const { value: unsafeRead, ...safeRest } = alias;
const { ...indexRest } = dict;
let target;
let other;
({ label: other, ...target } = cell);
({ value: other, ...target } = alias);
const { label: unionLabel, ...unionRest } = union;
const safeCopy = { ...safeRest };
const copiedLabel = safeCopy.label;
const fallback = choose(wholeAlias, "ok");
const wrappedLabel = wrappedCell.label;
wrappedCell.value;
function copy(x) { return { ...x }; }
function restOf(x) {
    const { label, ...rest } = x;
    return rest;
}
function excluded(x) {
    const { value, ...safe } = x;
    return safe;
}
function read(x) { return x.value; }
function bracketRead(x) { return x["value"]; }
function bracketWrite(x) { x["value"] = { err: "oops", val: 1 }; }
function bracketLabel(x) { return x["label"]; }
function copyTagged(x) { return { ...x }; }
function restTagged(x) {
    const { ...r } = x;
    return r;
}
function excludedTagged(x) {
    const { value, ...safe } = x;
    return safe.tag;
}
function factory() {
    return null;
}
const local = factory();
const localGet = local.get;
const localResult = localGet();
local.value;
const localSpread = { ...local };
