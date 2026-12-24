//// [tests/cases/compiler/hktConstructorArgsErrors.ts] ////

//// [hktConstructorArgsErrors.ts]
export {};
interface Option<A> { readonly some: A }
interface Either<E, A> { readonly left: E; readonly right: A }
interface NumericBox<A extends number> { value: A }
interface EitherT<F extends Kind<_>, E, A> { readonly value: F<Either<E, A>> }
interface Unary<G extends Kind<_>> { value: G<boolean> }
interface Ternary<G extends Kind<_, _, _>> { value: G<string, number, boolean> }

type NotConstructor = Unary<EitherT<number, string, _>>;
type WrongArity = Unary<EitherT<Either, string, _>>;
type Narrow = Unary<EitherT<NumericBox, string, _>>;
type Open = Unary<EitherT<_, string, number>>;
type Bare = Ternary<EitherT>;

interface Bounded<T, F extends Kind<T>, A> { value: A }
type Accepted = Unary<Bounded<number, NumericBox, _>>;
type Rejected = Unary<Bounded<string, NumericBox, _>>;

declare let option: Unary<EitherT<Option, string, _>>;
declare let array: Unary<EitherT<Array, string, _>>;
option = array;
declare let strings: Unary<EitherT<Either<string, _>, number, _>>;
declare let numbers: Unary<EitherT<Either<number, _>, number, _>>;
strings = numbers;


//// [hktConstructorArgsErrors.js]
option = array;
strings = numbers;
export {};
