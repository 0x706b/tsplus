//// [tests/cases/compiler/hktConstructorResolution.ts] ////

//// [lib2.ts]
export interface Box<A = string> { value: A }
export interface Either<E, A> { error: E; value: A }

//// [main.ts]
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


//// [lib2.js]
export {};
//// [main.js]
export const ordinary = { value: 1 };
export const wrong = { value: 'wrong' };
export const imported = ordinary;
export const partial = { error: '', value: 1 };
export const result = a.make();
export const m = a.make;
class Base {
    value;
    constructor(value) {
        this.value = value;
    }
}
class Plain {
    value;
    constructor(value) {
        this.value = value;
    }
}
class Sub extends Base {
}
class SubPlain extends Base {
}
const getBase = () => Base;
class SubExpression extends getBase() {
}
class SubPartial extends Base {
}
new Sub(ordinary);
new SubPlain(new Plain(1));
new SubPartial(partial);
new Sub({ value: 'wrong' });


//// [lib2.d.ts]
export interface Box<A = string> {
    value: A;
}
export interface Either<E, A> {
    error: E;
    value: A;
}
//// [main.d.ts]
import { Box, Either } from './lib2';
export type Use<F extends Kind<_> = Box> = F<number>;
export type Invalid<F extends Kind<_> = Either> = F<number>;
export type WithError<F extends Kind<_> = Either<string, _>> = F<number>;
export declare const ordinary: Use;
export declare const wrong: Use;
export declare const imported: Use<import('./lib2').Box>;
export declare const partial: Use<import('./lib2').Either<string, _>>;
interface NumBox<A extends number> {
    value: A;
}
export declare const result: NumBox<number>;
export declare const m: <F extends Kind<number>>() => F<number>;
export {};
