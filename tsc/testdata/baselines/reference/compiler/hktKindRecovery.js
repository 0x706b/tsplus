//// [tests/cases/compiler/hktKindRecovery.ts] ////

//// [hktKindRecovery.ts]
type Invalid<F extends Kind<BadType>> = F<number>;
type MissingArguments<F extends Kind> = F;
type Recovered<F extends Kind<_>> = F<number>;


//// [hktKindRecovery.js]
"use strict";
