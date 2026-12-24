// @experimentalHigherKindedTypes: true
// @strict: true
// @declaration: true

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
