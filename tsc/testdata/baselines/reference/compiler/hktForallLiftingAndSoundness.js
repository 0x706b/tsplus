//// [tests/cases/compiler/hktForallLiftingAndSoundness.ts] ////

//// [hktForallLiftingAndSoundness.ts]
interface IO<R, E, A> { env: R; error: E; value: A }
interface Either<E, A> { error: E; value: A }
interface EitherT<F extends Kind<_>, E, A> { inner: F<Either<E, A>> }
interface Functor<F extends Kind<_>> { map<A, B>(fa: F<A>, f: (a: A) => B): F<B> }
declare const stacked: Functor<EitherT<IO<Forall, string, _>, number, _>>;
const map = stacked.map;

interface Box<E extends string, A> { error: E; value: A }
interface Runner<F extends Kind<_>> {
    <A>(fa: F<A>): A;
    new <A>(fa: F<A>): Box<string, A>;
    run<A>(fa: F<A>): A;
}
declare const runner: Runner<Either<Forall, _>>;
declare const input: Either<string, number>;
const result = runner(input);
const built = new runner(input);
const method = runner.run(input);
const run = runner.run;

interface Cell<F extends Kind<_>> { value: F<number> }
declare const cell: Cell<Either<Forall, _>>;
const unsafeCell: Cell<Either<string, _>> = cell;
declare const bounded: Cell<Box<Forall, _>>;
const unsafeBound: Cell<Box<string, _>> = bounded;
const same: Cell<Box<Forall, _>> = bounded;
interface Derived<F extends Kind<_>> extends Cell<F> {}
declare const derived: Derived<Box<Forall, _>>;
const unsafeBase: Cell<Box<string, _>> = derived;
interface Monad<F extends Kind<_>> { pure<A>(a: A): F<A> }
interface SubMonad<F extends Kind<_>> extends Monad<F> {}
declare const sub: SubMonad<Either<Forall, _>>;
const safe: Monad<Either<string, _>> = sub;
interface Dict<F extends Kind<_>> { [key: string]: F<number> }
declare const dict: Dict<Box<Forall, _>>;
const unsafeIndex: Dict<Box<string, _>> = dict;
interface Hybrid<F extends Kind<_>> { run: { <A>(fa: F<A>): A; value: F<number> } }
declare const hybrid: Hybrid<Box<Forall, _>>;
const unsafeHybrid: Hybrid<Box<string, _>> = hybrid;

type Chain<T> = { next?: Chain<T>; current: T };
interface Outer<F extends Kind<_>> {
    nested: Cell<F>;
    wrap(): Cell<F>;
    bound(): <E>(x: Either<E, number>) => E;
    recurse(): Chain<F<number>>;
    get(): F<number>;
}
declare const outer: Outer<Either<Forall, _>>;
const nested = outer.nested;
const wrap = outer.wrap;
const wrapped = wrap();
const bound = outer.bound;
const inherited = sub.pure;
const recurse = outer.recurse;
const get = outer.get;
const chosen = get<string>();

interface Ops<F extends Kind<_>> extends Monad<F> {
    context(this: F<number>): void;
    constrained<T extends F<number>>(x: T): T;
    defaulted<T = F<number>>(): T;
    test(x: unknown): x is F<number>;
    assert(x: unknown): asserts x is F<number>;
    present(x: unknown): asserts x;
    maker: { new (x: F<number>): F<number> };
    both: { (x: F<number>): number; new (x: F<number>): F<number> };
    mixed(x: string): string;
    mixed(x: F<number>): number;
}
declare const ops: Ops<Either<Forall, _>>;
const context = ops.context;
const constrained = ops.constrained;
const defaulted = ops.defaulted;
const test = ops.test;
const assertValue = ops.assert;
const present = ops.present;
const maker = ops.maker;
const both = ops.both;
const mixed = ops.mixed;
const made = new maker(input);
const called = both(input);
const constructed = new both(input);
const simple = mixed("text");
const lifted = mixed(input);

interface InterfaceOps<F extends Kind<_>> { run(x: F<number>): void }
type AliasOps<F extends Kind<_>> = { run(x: F<number>): void };
type TaggedOps<F extends Kind<_>> = { run(x: F<number>): void } & { tag: string };
type MaybeOps<F extends Kind<_>> = { run(x: F<number>): void } | null;
declare const iface: InterfaceOps<Either<Forall, _>>;
declare const aliasOps: AliasOps<Either<Forall, _>>;
declare const tagged: TaggedOps<Either<Forall, _>>;
declare const maybe: MaybeOps<Either<Forall, _>>;
const interfaceRun = iface.run;
const aliasRun = aliasOps.run;
const taggedRun = tagged.run;
const tag = tagged.tag;
if (maybe) {
    const narrowedRun = maybe.run;
    narrowedRun(input);
}

type AliasCell<F extends Kind<_>> = { value: F<number>; label: string };
type TaggedCell<F extends Kind<_>> = { value: F<number> } & { tag: string };
type MaybeCell<F extends Kind<_>> = { value: F<number>; label: string } | null;
declare const direct: AliasCell<Box<Forall, _>>;
const badDirect: AliasCell<Box<string, _>> = direct;
const sameDirect: AliasCell<Box<Forall, _>> = direct;
declare const taggedCell: TaggedCell<Box<Forall, _>>;
const cellTag = taggedCell.tag;
const badTagged: TaggedCell<Box<string, _>> = taggedCell;
declare const maybeCell: MaybeCell<Box<Forall, _>>;
const badMaybe: MaybeCell<Box<string, _>> = maybeCell;
if (maybeCell) {
    const label = maybeCell.label;
    const badNarrowed: NonNullable<MaybeCell<Box<string, _>>> = maybeCell;
}
const badInherited: Derived<Box<string, _>> = derived;
declare const boundedOps: AliasOps<Box<Forall, _>>;
const safeOps: AliasOps<Box<string, _>> = boundedOps;

type Whole = AliasCell<Box<Forall, _>>;
type Concrete = AliasCell<Box<string, _>>;
declare const whole: Whole;
const badSourceAlias: AliasCell<Box<string, _>> = whole;
const badTargetAlias: Concrete = direct;
const badBothAliases: Concrete = whole;
const unchanged: Whole = direct;

function captured<T>() {
    type Local<F extends Kind<_>> = { value: F<number>; outer: T };
    type Renamed = Local<Box<Forall, _>>;
    function compare(w: Renamed, d: Local<Box<Forall, _>>) {
        const bad: Local<Box<string, _>> = w;
        const same: Renamed = d;
        const reverse: Local<Box<Forall, _>> = w;
    }
}

interface MappedOps<F extends Kind<_>> {
    get(): Readonly<F<number>>;
    take(x: Readonly<F<number>>): void;
}
declare const mapped: MappedOps<Either<Forall, _>>;
const mappedGet = mapped.get;
const mappedTake = mapped.take;
const readonlyResult = mappedGet<string>();
mappedTake(input);

type Keyed<E extends string, A> = { [K in E]: A };
declare const keyed: MappedOps<Keyed<Forall, _>>;
const keyedGet = keyed.get;
const keyedTake = keyed.take;
const keyedResult = keyedGet<"foo">();
keyedTake<"foo">({ foo: 1 });


//// [hktForallLiftingAndSoundness.js]
"use strict";
const map = stacked.map;
const result = runner(input);
const built = new runner(input);
const method = runner.run(input);
const run = runner.run;
const unsafeCell = cell;
const unsafeBound = bounded;
const same = bounded;
const unsafeBase = derived;
const safe = sub;
const unsafeIndex = dict;
const unsafeHybrid = hybrid;
const nested = outer.nested;
const wrap = outer.wrap;
const wrapped = wrap();
const bound = outer.bound;
const inherited = sub.pure;
const recurse = outer.recurse;
const get = outer.get;
const chosen = get();
const context = ops.context;
const constrained = ops.constrained;
const defaulted = ops.defaulted;
const test = ops.test;
const assertValue = ops.assert;
const present = ops.present;
const maker = ops.maker;
const both = ops.both;
const mixed = ops.mixed;
const made = new maker(input);
const called = both(input);
const constructed = new both(input);
const simple = mixed("text");
const lifted = mixed(input);
const interfaceRun = iface.run;
const aliasRun = aliasOps.run;
const taggedRun = tagged.run;
const tag = tagged.tag;
if (maybe) {
    const narrowedRun = maybe.run;
    narrowedRun(input);
}
const badDirect = direct;
const sameDirect = direct;
const cellTag = taggedCell.tag;
const badTagged = taggedCell;
const badMaybe = maybeCell;
if (maybeCell) {
    const label = maybeCell.label;
    const badNarrowed = maybeCell;
}
const badInherited = derived;
const safeOps = boundedOps;
const badSourceAlias = whole;
const badTargetAlias = direct;
const badBothAliases = whole;
const unchanged = direct;
function captured() {
    function compare(w, d) {
        const bad = w;
        const same = d;
        const reverse = w;
    }
}
const mappedGet = mapped.get;
const mappedTake = mapped.take;
const readonlyResult = mappedGet();
mappedTake(input);
const keyedGet = keyed.get;
const keyedTake = keyed.take;
const keyedResult = keyedGet();
keyedTake({ foo: 1 });
