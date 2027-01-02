package neoscripttest

import (
	"os"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptSupertypeImplicits(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name         string
		hkt          core.Tristate
		source, want string
	}{
		{"higher-kinded", core.TSTrue, `
interface Option<A> { value?: A }
/** @@ derive nominal */
interface Functor<F extends Kind<_>> { id: number; lift(n: number): F<number> }
/** @@ derive nominal */
interface Monad<F extends Kind<_>> extends Functor<F> { bind: true }
/** @@ implicit */
export const instance: Monad<Option> = { id: 1, lift: value => ({value}), bind: true };
function local<F extends Kind<_>>(M: Monad<F>) { return Derive<Functor<F>>().id; }
export const result = [Derive<Functor<Option>>().id, local<Option>({...instance, id: 2})];`, "[1,2]"},
		{"ordinary", core.TSFalse, `
/** @@ derive nominal */
interface Eq<A> { value: A }
/** @@ derive nominal */
interface Ord<A> extends Eq<A> { compare: true }
/** @@ implicit */
export const instance: Ord<number> = { value: 3, compare: true };
export const result = Derive<Eq<number>>().value;`, "3"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			options := &core.CompilerOptions{
				Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue,
				OutDir: "/out", Types: []string{}, NeoscriptEnabled: core.TSTrue, ExperimentalHigherKindedTypes: test.hkt,
			}
			p := newProgram(t, map[string]string{"/src/main.ts": test.source}, []string{"/src/main.ts"}, options)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			if got := execute(t, emit(t, p), options.Module, "m.result"); got != test.want {
				t.Fatalf("got %s, want %s", got, test.want)
			}
		})
	}
}

func TestNeoscriptQuantifiedEvidence(t *testing.T) {
	t.Parallel()
	options := &core.CompilerOptions{
		Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue,
		OutDir: "/out", Types: []string{}, NeoscriptEnabled: core.TSTrue, ExperimentalHigherKindedTypes: core.TSTrue,
	}
	const source = `
interface Either<E, A> { error: E; value: A }
interface IO<R, E, A> extends Either<E, A> { run: (r: R) => A }
interface Option<A> { some: A }
type EitherT<F extends Kind<Out<_>>, E, A> = F<Either<E, A>>;
/** @@ derive nominal */
interface Functor<F extends Kind<Out<_>>> { map<A, B>(a: F<A>, f: (a: A) => B): F<B> }
/** @@ derive nominal */
interface Applicative<F extends Kind<Out<_>>> extends Functor<F> { pure<A>(a: A): F<A> }
/** @@ derive nominal */
interface Monad<F extends Kind<Out<_>>> extends Applicative<F> { flatMap<A, B>(a: F<A>, f: (a: A) => F<B>): F<B> }
/** @@ derive nominal */
interface MonadExcept<F extends Kind<Out<_>, Out<_>>> extends Monad<F<Forall, _>> {
    read<E, A>(a: F<E, A>): Either<E, A>;
}
/** @@ implicit */
export const direct: MonadExcept<Either> = { read: (a: unknown) => a } as MonadExcept<Either>;
/** @@ implicit */
export const io: MonadExcept<IO<Forall, _, _>> = { read: (a: unknown) => a } as MonadExcept<IO<Forall, _, _>>;
/** @@ implicit */
export const transformer: MonadExcept<EitherT<Option, _, _>> = { read: (a: Option<any>) => a.some } as MonadExcept<EitherT<Option, _, _>>;
function either<F extends Kind<Out<_>, Out<_>>, E, A>(a: F<E, A>, /** @@ auto */ m: MonadExcept<F>) {
    return m.read(a);
}
function absolve<F extends Kind<Out<_>, Out<_>>, E, A>(a: F<E, Either<E, A>>, /** @@ auto */ m: MonadExcept<F>) {
    return m.read(a).value;
}
function catchJust<F extends Kind<Out<_>, Out<_>>, E, A>(a: F<E, A>, f: (e: E) => Option<F<E, A>>, /** @@ auto */ m: MonadExcept<F>): F<E, A> {
    return f(m.read(a).error).some;
}
const wrapped: EitherT<Option, string, number> = { some: { error: "e", value: 1 } };
const nested: Either<string, Either<string, number>> = { error: "e", value: wrapped.some };
const first: IO<{ x: number }, string, number> = { error: "oops", value: 2, run: r => r.x };
const second: IO<{ y: number }, string, number> = { error: "ok", value: 3, run: r => r.y };
const merged = catchJust(first, e => ({ some: second }));
export const result = [
    Derive<Functor<Either<string, _>>>() === direct, Derive<Applicative<Either<string, _>>>() === direct,
    Derive<Monad<Either<string, _>>>() === direct, Derive<MonadExcept<IO<Date, _, _>>>() === io,
    Derive<Monad<IO<Date, string, _>>>() === io, either(wrapped).value, absolve(nested).value,
    merged.run({ x: 4, y: 5 })
];`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, options)
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	if got := execute(t, emit(t, p), options.Module, "m.result"); got != "[true,true,true,true,true,1,1,5]" {
		t.Fatalf("unexpected evidence results: %s", got)
	}
}

func TestNeoscriptImplicitFactories(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../../testdata/tests/cases/compiler/hktImplicitFactories.ts")
	if err != nil {
		t.Fatal(err)
	}
	prelude, rest, _ := strings.Cut(string(text), "export const result")
	uses, provider, _ := strings.Cut(rest, "/** @@ implicit")
	uses = "export const result" + uses
	provider = "/** @@ implicit" + provider
	variable := strings.Replace(provider, "function makeEitherMonad<E>(): Monad<Either<E, _>>", "const makeEitherMonad = <E>(): Monad<Either<E, _>> =>", 1)
	const request = `Derive<Monad<Either<string, _>>>()`
	const value = `/** @@ implicit */
export const direct: Monad<Either<string, _>> = { id: 7, lift: n => ({value:n}), pure:true, bind:true };`
	const fallback = "\n" + value + "\nexport const result = " + request + ".id;"
	withParam := func(param string) string {
		return strings.Replace(provider, "makeEitherMonad<E>()", "makeEitherMonad<E>("+param+")", 1)
	}
	for _, test := range []struct{ name, source, want string }{
		{"hoisted", uses + provider, "[1,2,3,4,5,6]"},
		{"variable", variable + uses, "[1,2,3,4,5,6]"},
		{"optional", withParam("n?: number") + uses, "[1,2,3,4,5,6]"},
		{"default", withParam("n = 1") + uses, "[1,2,3,4,5,6]"},
		{"rest", withParam("...args: [number?]") + uses, "[1,2,3,4,5,6]"},
		{"required", withParam("n: number") + fallback, "7"},
		{"receiver", withParam("this: { id: number }") + fallback, "7"},
		{"phantom-constraint", `/** @@ type std/Phantom
 * @@ derive nominal
 */
export interface Phantom<E, A> { value: A }
` + strings.ReplaceAll(strings.Replace(provider, "<E>()", "<E extends number>()", 1)+fallback, "Either<", "Phantom<"), "7"},
		{"rest-required", withParam("...args: [number]") + fallback, "7"},
		{"rest-union", withParam("...args: [number] | [string]") + fallback, "7"},
		{"auto", withParam("/** @@ auto */ n: number") + fallback, "7"},
		{"constraint", strings.Replace(provider, "<E>()", "<E extends number>()", 1) + fallback, "7"},
		{"before-variable", fallback + "\n" + variable, "7"},
		{"local", provider + `function local(ev: Monad<Either<string, _>>) {return ` + request + `.id;}
export const result = local({ id: 8, lift: n => ({value:n}), pure:true, bind:true });`, "8"},
		{"block", "{\n" + strings.Replace(provider, "export function", "function", 1) + "}\n" + fallback, "7"},
		{"initializing", strings.Replace(provider, "id: ++calls", "id: "+request+".id", 1) + strings.Replace(provider, "makeEitherMonad", "backup", 1) + "export const result = makeEitherMonad<string>().id;", "1"},
		{"variable-initializing", strings.Replace(variable, "id: ++calls", "id: "+request+".id", 1) + strings.Replace(provider, "makeEitherMonad", "backup", 1) + "export const result = makeEitherMonad<string>().id;", "1"},
		{"tags", `interface Other<F extends Kind<_>> extends Applicative<F> { bind: true }
` + strings.Replace(provider, ": Monad<", ": Other<", 1) + fallback, "7"},
		{"callable-value", `/** @@ implicit */
export const direct = Object.assign(<E>(): Monad<Either<E, _>> => { throw new Error(); },
    { id: 7, lift: (n: number) => ({value:n}), pure:true as const, bind:true as const }) as Monad<Either<string, _>> & (<E>() => Monad<Either<E, _>>);
export const result = ` + request + `.id;`, "7"},
		{"ordinary", `/** @@ implicit */
export function factory<T>(): { id: T } { throw new Error(); }
/** @@ implicit */
export const ordinary = { id: 7 };
export const result = Derive<{id:number}>().id;`, "7"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			options := &core.CompilerOptions{
				Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue,
				OutDir: "/out", Types: []string{}, NeoscriptEnabled: core.TSTrue, ExperimentalHigherKindedTypes: core.TSTrue,
			}
			p := newProgram(t, map[string]string{"/src/main.ts": prelude + test.source}, []string{"/src/main.ts"}, options)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			js := out["/out/main.js"]
			if strings.HasPrefix(test.want, "[") && strings.Count(js, "neoscript_makeEitherMonad_1()()") != 6 {
				t.Fatalf("expected six factory calls:\n%s", js)
			}
			if strings.Contains(test.source, "export const direct") && (!strings.Contains(js, "neoscript_direct_1().id") || strings.Contains(js, "neoscript_direct_1()()")) {
				t.Fatalf("expected a value reference:\n%s", js)
			}
			if got := execute(t, out, options.Module, "m.result"); got != test.want {
				t.Fatalf("got %s, want %s\n%s", got, test.want, js)
			}
		})
	}
}

func TestNeoscriptOrdinaryImplicitFactoryDeclaration(t *testing.T) {
	t.Parallel()
	const source = `/** @@ implicit */
export function factory<T>(): T { throw new Error(); }`
	for _, flag := range []core.Tristate{core.TSFalse, core.TSTrue} {
		options := &core.CompilerOptions{
			OutDir: "/out", Types: []string{}, Declaration: core.TSTrue,
			NeoscriptEnabled: core.TSTrue, ExperimentalHigherKindedTypes: flag,
		}
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, options)
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		if !strings.Contains(emit(t, p)["/out/main.d.ts"], "function factory<T>()") {
			t.Fatalf("missing factory declaration with flag %v", flag)
		}
	}
}

func TestNeoscriptOrdinaryInferenceWithHigherKindedTypes(t *testing.T) {
	t.Parallel()
	const source = `
interface Base<T> { value: T }
interface Child<T> extends Base<T[]> {}
function extract<T>(x: Base<T>): T { return x.value; }
const child: Child<string> = { value: ["ok"] };
const inferred: string[] = extract(child);
interface Evidence<T> { read(): T }
/** @@ implicit */
export function factory<T>(): Evidence<T> { throw new Error(); }
/** @@ implicit */
export const direct: Evidence<number> = { read: () => 7 };
function read(/** @@ auto */ ev: Evidence<number>) { return ev.read(); }
export const result = [inferred[0], Derive<Evidence<number>>().read(), read()];`
	var previous string
	for _, flag := range []core.Tristate{core.TSFalse, core.TSTrue} {
		options := &core.CompilerOptions{
			Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue,
			OutDir: "/out", Types: []string{}, NeoscriptEnabled: core.TSTrue, ExperimentalHigherKindedTypes: flag,
		}
		p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, options)
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		if got := execute(t, out, options.Module, "m.result"); got != `["ok",7,7]` {
			t.Fatalf("ordinary inference with flag %v: %s", flag, got)
		}
		if previous != "" && previous != out["/out/main.js"] {
			t.Fatal("HKT flag changed ordinary emit")
		}
		previous = out["/out/main.js"]

		invalid := source + `const wrong: number[] = extract(child);`
		p = newProgram(t, map[string]string{"/src/main.ts": invalid}, []string{"/src/main.ts"}, options)
		if ds := diagnostics(t.Context(), p); len(ds) != 1 || ds[0].Code() != 2322 {
			t.Fatalf("expected only an assignment error with flag %v, got %v", flag, ds)
		}
	}
}

func TestHigherKindedDeclarationConsumer(t *testing.T) {
	t.Parallel()
	options := core.CompilerOptions{
		Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue,
		Types: []string{}, ExperimentalHigherKindedTypes: core.TSTrue, SkipLibCheck: core.TSFalse,
	}
	producerOptions := options.Clone()
	producerOptions.Declaration = core.TSTrue
	producerOptions.OutDir = "/out"
	producer := newProgram(t, map[string]string{
		"/src/lib.ts": `export interface Box<A> { value: A }
export interface Either<E, A> { error: E; value: A }`,
		"/src/main.ts": `import { Box, Either } from './lib';
interface Witness<F extends Kind<_>> { make(): F<number> }
export declare const box: Witness<Box>;
export declare const either: Witness<Either<string, _>>;
interface Wrap<T> { make<F extends Kind<T>>(): F<T> }
declare const wrap: Wrap<number>;
export const make = wrap.make;

interface Dep<A, B extends A, C> { key: B; value: C }
interface Functor<F extends Kind<_>> { map<X, Y>(x: F<X>, f: (x: X) => Y): F<Y> }
type My<T> = Functor<Dep<T, Forall, _>>;
declare const strings: My<string>;
export const map = strings.map;
type Ops<F extends Kind<_>> = {
    get(): Readonly<F<number>>;
    take(x: Readonly<F<number>>): void;
    context(this: F<number>): void;
    constrained<T extends F<number>>(x: T): T;
    test(x: unknown): x is F<number>;
    assert(x: unknown): asserts x is F<number>;
    optional?(x: F<number>): number;
    maker: { new (x: F<number>): F<number> };
    both: { (x: F<number>): number; new (x: F<number>): F<number> };
};
export declare const ops: Ops<Either<Forall, _>>;
export const get = ops.get;
export const take = ops.take;
type Keyed<E extends string, A> = { [K in E]: A };
declare const keyed: Ops<Keyed<Forall, _>>;
export const keyedGet = keyed.get;
export const keyedTake = keyed.take;
export const context = ops.context;
export const constrained = ops.constrained;
export const test = ops.test;
export const assertion = ops.assert;
type TaggedOps<F extends Kind<_>> = { run(x: F<number>): void } & { tag: string };
declare const tagged: TaggedOps<Either<Forall, _>>;
export const run = tagged.run;
type MaybeCell<F extends Kind<_>> = { value: F<number>; label: string } | null;
export declare const maybe: MaybeCell<Either<Forall, _>>;
interface Outer<F extends Kind<_>> { wrap(): Witness<F> }
declare const outer: Outer<Either<Forall, _>>;
export const nested = outer.wrap;`,
	}, []string{"/src/main.ts"}, producerOptions)
	requireNoDiagnostics(t, producer.GetSyntacticDiagnostics(t.Context(), nil))
	requireNoDiagnostics(t, diagnostics(t.Context(), producer))

	files := map[string]string{
		"/src/consumer.ts": `import { box, either, make, map, ops, get, take, keyedGet, keyedTake, context, constrained, test, assertion, run, maybe, nested } from '../out/main';
import type { Either } from '../out/lib';
interface Numeric<A extends number> { value: A }
const value: number = box.make().value;
const error: string = either.make().error;
const result: Numeric<number> = make<Numeric>();
const input: Either<string, number> = { error: 'err', value: 1 };
const mapped: string = map({ key: 'ok', value: 1 }, x => x.toString()).value;
const readonlyResult: Readonly<typeof input> = get<string>();
take(input);
const keyedValue: number = keyedGet<"foo">().foo;
keyedTake<"foo">({ foo: 1 });
context.call(input);
const checked: typeof input = constrained<string, typeof input>(input);
declare let candidate: unknown;
if (test<string>(candidate)) {
    const narrowed: typeof input = candidate;
}
const receiver: { assert: typeof assertion } = { assert: assertion };
receiver.assert<string>(candidate);
const asserted: typeof input = candidate;
const optional: number | undefined = ops.optional?.(input);
const made: typeof input = new ops.maker(input);
const called: number = ops.both(input);
const constructed: typeof input = new ops.both(input);
run(input);
run({ error: 42, value: 1 });
const label: string | undefined = maybe?.label;
const inner: typeof input = nested().make<string>();`,
	}
	for name, text := range emit(t, producer) {
		if strings.HasSuffix(name, ".d.ts") {
			files[name] = text
		}
	}
	consumer := newProgram(t, files, []string{"/src/consumer.ts"}, &options)
	requireNoDiagnostics(t, consumer.GetSyntacticDiagnostics(t.Context(), nil))
	requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
}

func TestNeoscriptHigherKindedConstructorArguments(t *testing.T) {
	t.Parallel()
	options := &core.CompilerOptions{
		Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue,
		OutDir: "/out", Types: []string{}, NeoscriptEnabled: core.TSTrue, ExperimentalHigherKindedTypes: core.TSTrue,
		Declaration: core.TSTrue, SkipLibCheck: core.TSFalse,
	}
	producer := newProgram(t, map[string]string{
		"/src/main.ts": `/** @@ type std/Option */
export interface Option<A> { some: A }
/** @@ type std/Either */
export interface Either<E, A> { error?: E; right: A }
/** @@ type std/EitherT
 * @@ derive nominal
 */
export interface EitherT<F extends Kind<_>, E, A> { readonly value: F<Either<E, A>> }
/** @@ type std/Monad
 * @@ derive nominal
 */
export interface Monad<F extends Kind<_>> {
    pure<A>(a: A): F<A>;
    bind<A, B>(fa: F<A>, f: (a: A) => F<B>): F<B>;
}
/** @@ implicit
 * @@ location "./main.js"
 */
export const option: Monad<Option> = {
    pure: some => ({ some }), bind: (fa, f) => f(fa.some)
};
/** @@ implicit
 * @@ location "./main.js"
 */
export const either: Monad<Either<number, _>> = {
    pure: right => ({ right }), bind: (fa, f) => f(fa.right)
};
/** @@ derive std/Monad[std/EitherT]<_> 1
 * @@ location "./main.js"
 */
export function deriveEitherTMonad<F extends Kind<_>, E>(...args: [Monad<F>]): Monad<EitherT<F, E, _>> {
    const base = args[0];
    function wrap<A>(value: F<Either<E, A>>): EitherT<F, E, A> { return { value }; }
    return {
        pure<A>(right: A) { return wrap(base.pure<Either<E, A>>({ right })); },
        bind: (fa, f) => wrap(base.bind(fa.value, a => f(a.right).value))
    };
}
/** @@ fluent global map
 * @@ location "./main.js"
 */
export function map<F extends Kind<_>, A, B>(self: F<A>, f: (a: A) => B, /** @@ auto */ m: Monad<F>): F<B> {
    return m.bind(self, a => m.pure(f(a)));
}
/** @@ fluent global flatMap
 * @@ location "./main.js"
 */
export function flatMap<F extends Kind<_>, A, B>(self: F<A>, f: (a: A) => F<B>, /** @@ auto */ m: Monad<F>): F<B> {
    return m.bind(self, f);
}
function liftA2<F extends Kind<_>, A, B, C>(a: F<A>, b: F<B>, f: (a: A, b: B) => C, /** @@ auto */ m: Monad<F>): F<C> {
    return m.bind(a, x => m.bind(b, y => m.pure(f(x, y))));
}
export const instance = Derive<Monad<EitherT<Option, string, _>>>();
export const stacked = Derive<Monad<EitherT<Either<number, _>, string, _>>>();
const input = instance.pure(20);
const mapped = input.map(n => n + 1);
const chained = mapped.flatMap(n => instance.pure(n * 2));
const bound = Do($ => { const n = $(input); return n + 3; });
const combined = liftA2(input, mapped, (a, b) => a + b);
export const result = [mapped.value.some.right, chained.value.some.right, bound.value.some.right,
    combined.value.some.right, stacked.pure(7).value.right.right];`,
	}, []string{"/src/main.ts"}, options)
	requireNoDiagnostics(t, producer.GetSyntacticDiagnostics(t.Context(), nil))
	requireNoDiagnostics(t, diagnostics(t.Context(), producer))
	out := emit(t, producer)
	if got := execute(t, out, options.Module, "m.result"); got != `[21,42,23,41,7]` {
		t.Fatalf("transformer results=%s\n%s", got, out["/out/main.js"])
	}

	consumer := newProgram(t, map[string]string{
		"/out/main.d.ts": out["/out/main.d.ts"],
		"/src/consumer.ts": `import { instance, stacked, deriveEitherTMonad, option, EitherT, Option } from '../out/main';
const value: EitherT<Option, string, number> = instance.pure(1);
const error: string | undefined = stacked.pure(2).value.right.error;
const generic: number = deriveEitherTMonad<Option, string>(option).pure(3).value.some.right;`,
	}, []string{"/src/consumer.ts"}, options.Clone())
	requireNoDiagnostics(t, consumer.GetSyntacticDiagnostics(t.Context(), nil))
	requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
}

func TestNeoscriptHigherKindedTypes(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../../testdata/tests/cases/compiler/hktNeoscriptIntegration.ts")
	if err != nil {
		t.Fatal(err)
	}
	options := &core.CompilerOptions{
		Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue,
		OutDir: "/out", Types: []string{}, NeoscriptEnabled: core.TSTrue, ExperimentalHigherKindedTypes: core.TSTrue,
	}
	p := newProgram(t, map[string]string{"/src/main.ts": string(text)}, []string{"/src/main.ts"}, options)
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	out := emit(t, p)
	if !strings.Contains(out["/out/main.js"], "neoscript_deriveEitherMonad_1()().name") {
		t.Fatalf("expected the valid Either rule:\n%s", out["/out/main.js"])
	}
	if got := execute(t, out, options.Module, "m.partialResults"); got != `[22,42,42,22]` {
		t.Fatalf("partial applications=%s\n%s", got, out["/out/main.js"])
	}
	if got := execute(t, out, options.Module, "m.result"); got != `[6,7,5,4,"n8"]` {
		t.Fatalf("runtime=%s\n%s", got, out["/out/main.js"])
	}

	subtype := strings.Replace(string(text), "std/Monad[std/Either]<_> 1", "Functor[std/Either]<_> 1", 1)
	subtype = strings.Replace(subtype, "Derive<Monad<Either<string, _>>>().name", "Derive<Functor<Either<string, _>>>().lift(9).value", 1)
	p = newProgram(t, map[string]string{"/src/main.ts": subtype}, []string{"/src/main.ts"}, options)
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	if got := execute(t, emit(t, p), options.Module, "m.ruleResult"); got != "9" {
		t.Fatalf("subtype rule result=%s", got)
	}

	invalid := strings.Replace(string(text), "Derive<Monad<Either<string, _>>>", "Derive<Monad<Either<boolean, _>>>", 1)
	p = newProgram(t, map[string]string{"/src/main.ts": invalid}, []string{"/src/main.ts"}, options)
	if ds := diagnostics(t.Context(), p); len(ds) != 1 || ds[0].Code() != 60001 {
		t.Fatalf("expected only a derivation failure, got %v", ds)
	}
}
