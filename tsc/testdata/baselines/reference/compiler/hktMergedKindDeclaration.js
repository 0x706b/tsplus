//// [tests/cases/compiler/hktMergedKindDeclaration.ts] ////

//// [hktMergedKindDeclaration.ts]
interface Foo<F> { a: F }
interface Foo<F extends Kind<_>> { b: F<number> }


//// [hktMergedKindDeclaration.js]
"use strict";
