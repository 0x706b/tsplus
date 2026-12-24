//// [tests/cases/compiler/hktForallOptional.ts] ////

//// [hktForallOptional.ts]
interface Duo<E, A> { err: E; val: A }
interface OptionalOps<F extends Kind<_>> {
    run?(x: F<number>): number;
    explicit?: ((x: F<number>) => number) | undefined;
    required(x: F<number>): number;
    nullable?: ((x: F<number>) => number) | null;
    explicitNullable?: ((x: F<number>) => number) | null | undefined;
}
declare const ops: OptionalOps<Duo<Forall, _>>;
declare const input: Duo<string, number>;
const run = ops.run;
const result = ops.run?.(input);
ops.run(input);
ops.run = undefined;
ops.explicit = undefined;
ops.required = undefined;
const nullable = ops.nullable;
const optionalResult = ops.nullable?.(input);
ops.nullable(input);
ops.nullable = null;
ops.nullable = undefined;
ops.explicitNullable = undefined;


//// [hktForallOptional.js]
"use strict";
const run = ops.run;
const result = ops.run?.(input);
ops.run(input);
ops.run = undefined;
ops.explicit = undefined;
ops.required = undefined;
const nullable = ops.nullable;
const optionalResult = ops.nullable?.(input);
ops.nullable(input);
ops.nullable = null;
ops.nullable = undefined;
ops.explicitNullable = undefined;
