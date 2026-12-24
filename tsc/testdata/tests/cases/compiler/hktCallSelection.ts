// @experimentalHigherKindedTypes: true
// @strict: true
// @declaration: true

interface Numeric<T extends number> { value: T }
declare const numeric: Numeric<number>;
declare function use<F extends Kind<_>, T>(x: F<T>): F<T>;
use(numeric);
declare function choose<F extends Kind<_>, T>(x: F<T>): 'wrong';
declare function choose(x: unknown): 'fallback';
export const selected = choose(numeric);
declare function failed<F extends Kind<_>, T>(x: F<T>): 'bad';
declare function failed(x: string): 'other';
failed(numeric);
declare function bounded<T, F extends Kind<T>>(x: T, y: F<T>): T;
export const valid = bounded(1, numeric);

declare function create<F extends Kind<_>>(): F<number>;
export const missing = create();
declare function bare<F extends Kind<_>>(): F;
export const escaped = bare<Pair<string, _>>();
interface Pair<E, A> { error: E; value: A }
declare const nested: Pair<string, Pair<boolean, number>>;
declare function first<F extends Kind<_>, G extends Kind<_>, T>(x: F<G<T>>): T;
declare function second<G extends Kind<_>, F extends Kind<_>, T>(x: F<G<T>>): T;
export const one = first(nested);
export const two = second(nested);

declare function pick<F extends Kind<_>, A>(x: F<A>): A;
declare function pick<T>(x: number): T;
export const ordinary = pick<Numeric<string>>(1);
export const instantiated = pick<Numeric<string>>;
