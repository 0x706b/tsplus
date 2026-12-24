//// [tests/cases/compiler/hktSubtypeAndAnonymousAssignability.ts] ////

//// [hktSubtypeAndAnonymousAssignability.ts]
interface Box<A> { value: A }
interface Either<E, A> { error: E; value: A }
interface Witness<F extends Kind<_>> { value: F<number> }
interface SubWitness<F extends Kind<_>> extends Witness<F> {}
declare const sub: SubWitness<Either<"a", _>>;
const wide: Witness<Either<string, _>> = sub;
const anon: { value: Box<number> } = { value: { value: 1 } };
const boxed: Witness<Box> = anon;


//// [hktSubtypeAndAnonymousAssignability.js]
"use strict";
const wide = sub;
const anon = { value: { value: 1 } };
const boxed = anon;
