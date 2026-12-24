// @experimentalHigherKindedTypes: true
// @strict: true
// @declaration: true
// @module: esnext
// @moduleResolution: bundler

// @filename: lib2.ts
export interface Box<A = string> { value: A }
export interface Either<E, A> { error: E; value: A }

// @filename: main.ts
import { Box, Either } from './lib2';
export type Use<F extends Kind<_> = Box> = F<number>;
export type Invalid<F extends Kind<_> = Either> = F<number>;
export type WithError<F extends Kind<_> = Either<string, _>> = F<number>;
export const ordinary: Use = { value: 1 };
export const wrong: Use = { value: 'wrong' };
export const imported: Use<import('./lib2').Box> = ordinary;
export const partial: Use<import('./lib2').Either<string, _>> = { error: '', value: 1 };
interface Wrap<T> { make<F extends Kind<T>>(): F<T> }
interface NumBox<A extends number> { value: A }
declare const a: Wrap<number>;
export const result = a.make<NumBox>();
export const m = a.make;
interface Arity<F extends Kind<_>> {}
interface Arity<F extends Kind<_, _>> {}
interface Bound<F extends Kind<string>> {}
interface Bound<F extends Kind<number>> {}
class Base<F extends Kind<_>> { constructor(readonly value: F<number>) {} }
class Plain<A> { constructor(readonly value: A) {} }
class Sub extends Base<Box> {}
class SubPlain extends Base<Plain> {}
const getBase = () => Base;
class SubExpression extends getBase()<Plain> {}
class SubPartial extends Base<Either<string, _>> {}
new Sub(ordinary);
new SubPlain(new Plain(1));
new SubPartial(partial);
new Sub({ value: 'wrong' });
