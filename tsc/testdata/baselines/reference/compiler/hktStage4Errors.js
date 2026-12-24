//// [tests/cases/compiler/hktStage4Errors.ts] ////

//// [hktStage4Errors.ts]
interface Either<E, A> { left: E; right: A }
type Triple<A, B, C = boolean> = [A, B, C];
interface Monad<F extends Kind<_>> { of<A>(a: A): F<A> }
interface Constrained<E extends string, A extends E> { value: A }
type BadFixed = Monad<Constrained<number, _>>;
type Missing = Monad<Either<NotFound, _>>;
type Dependent = Monad<Constrained<"a", _>>;
type Short = Monad<Triple<string, _>>;
type Long = Monad<Either<string, _, _>>;
type Closed = Monad<Either<string, number>>;
declare const strings: Monad<Either<string, _>>;
const numbers: Monad<Either<number, _>> = strings;
const reversed: Monad<Either<_, string>> = strings;
type Producer<F extends Kind<_>> = F;
declare function useMonad<F extends Kind<_>>(): Monad<F>;
const invalid = useMonad<Triple<string, _>>();
const invalidFixed = useMonad<Constrained<number, _>>;


//// [hktStage4Errors.js]
"use strict";
const numbers = strings;
const reversed = strings;
const invalid = useMonad();
const invalidFixed = useMonad;
