//// [tests/cases/compiler/hktStage2.ts] ////

//// [box.ts]
export interface Box<A> { value: A }

//// [main.ts]
import { Box, Box as Renamed } from "./box";

interface Container<A> { value: A }
type NumericBox<A extends number> = Box<A>;
type Either<E, A> = { left: E } | { right: A };
interface Bifunctor<F extends Kind<_, _>> {
    bimap<E, A, G, B>(fa: F<E, A>, left: (e: E) => G, right: (a: A) => B): F<G, B>;
}
declare const bi: Bifunctor<Either>;
const mapped = bi.bimap<string, number, number, string>({ left: "a" }, s => s.length, n => n.toString());
type TooFew = Bifunctor<Box>;
type Pair<A extends string, B extends number> = [A, B];
type ApplyPair<F extends Kind<string, number>> = F<"a", 1>;
type ValidPair = ApplyPair<Pair>;
type WrongSecond<F extends Kind<string, number>> = F<"a", string>;
type NeedsWider<F extends Kind<string, _>> = F<"a", boolean>;
type BadPair = NeedsWider<Pair>;

interface Functor<F extends Kind<_>> {
    map<A, B>(fa: F<A>, f: (a: A) => B): F<B>;
}
declare const boxes: Functor<Box>;
const same: Functor<Renamed> = boxes;
const distinct: Functor<Container> = boxes;
type BoxAlias<A> = Box<A>;
const distinctAlias: Functor<BoxAlias> = boxes;
const structural: Container<number> = {} as Box<number>;

class Numeric<A extends number> { value!: A }
type ApplyNumber<F extends Kind<number>> = F<42>;
type Broad = ApplyNumber<Box>;
type BadArity = ApplyNumber<Either>;
type ApplyTo<T, F extends Kind<T>> = F<T>;
type ValidDomain = ApplyTo<number, Numeric>;
type InvalidDomain = ApplyTo<string, Numeric>;
type Exact = ApplyNumber<Numeric>;
type Narrow = Functor<NumericBox>;
type WrongDomain = ApplyNumber<Uppercase>;
type Forward<F extends Kind<number>> = Functor<F>;
type BadArgument<F extends Kind<number>> = F<string>;

function deferred<F extends Kind<_>, G extends Kind<_>>(x: F<1>, y: F<number>) {
    const wider: F<number> = x;
    const narrower: F<1> = y;
    const different: G<1> = x;
}


//// [box.js]
export {};
//// [main.js]
const mapped = bi.bimap({ left: "a" }, s => s.length, n => n.toString());
const same = boxes;
const distinct = boxes;
const distinctAlias = boxes;
const structural = {};
class Numeric {
    value;
}
function deferred(x, y) {
    const wider = x;
    const narrower = y;
    const different = x;
}
export {};
