//// [tests/cases/compiler/hktForallEmitNames.ts] ////

//// [hktForallEmitNames.ts]
interface IO<R, E, A> { env: R; error: E; value: A }
interface Monad<F extends Kind<_>> { flatMap<A, B>(a: F<A>, f: (a: A) => F<B>): F<B> }
interface MonadExcept<F extends Kind<_, _>> extends Monad<F<Forall, _>> {}
export declare const io: MonadExcept<IO<Forall, _, _>>;
export const ioFlatMap = io.flatMap;

interface Either<E, A> { error: E; value: A }
interface Runner<F extends Kind<_>> { run<E>(input: F<E>): E }
export declare const runner: Runner<Either<Forall, _>>;
export const run = runner.run;
export const nested = { run: runner.run };


//// [hktForallEmitNames.js]
export const ioFlatMap = io.flatMap;
export const run = runner.run;
export const nested = { run: runner.run };


//// [hktForallEmitNames.d.ts]
interface IO<R, E, A> {
    env: R;
    error: E;
    value: A;
}
interface Monad<F extends Kind<_>> {
    flatMap<A, B>(a: F<A>, f: (a: A) => F<B>): F<B>;
}
interface MonadExcept<F extends Kind<_, _>> extends Monad<F<Forall, _>> {
}
export declare const io: MonadExcept<IO<Forall, _, _>>;
export declare const ioFlatMap: <R, Forall, A, B>(a: IO<R, Forall, A>, f: (a: A) => IO<R, Forall, B>) => IO<R, Forall, B>;
interface Either<E, A> {
    error: E;
    value: A;
}
interface Runner<F extends Kind<_>> {
    run<E>(input: F<E>): E;
}
export declare const runner: Runner<Either<Forall, _>>;
export declare const run: <E, E_1>(input: Either<E, E_1>) => E_1;
export declare const nested: {
    run: <E, E_1>(input: Either<E, E_1>) => E_1;
};
export {};
