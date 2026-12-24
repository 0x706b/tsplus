//// [tests/cases/compiler/hktParserDisabled.ts] ////

//// [hktParserDisabled.ts]
// With the flag omitted, these are ordinary constraints with unresolved names.
interface Functor<F extends Kind<_>> {}
type Bifunctor<F extends Kind<_, _>> = unknown;
type Constrained<F extends Kind<number>> = unknown;


//// [hktParserDisabled.js]
"use strict";
