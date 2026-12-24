// @experimentalHigherKindedTypes: true
// @strict: true

interface Box<A> { value: A }
declare function foo<F extends Kind<_>>(x: string): void;
declare function foo<F extends Kind<_>>(x: number): void;
foo<NonExistent1, NonExistent2>(true);
foo<Box>(true);
foo<Box, MissingType>(true);
foo<MissingType[], Extra>(true);

declare function bar<F extends Kind<_>>(x: F<number>): void;
const missing = bar<NonExistent2, Extra>;
const extra = bar<Box, Extra>;
const value = 42;
const invalid = value<MissingType>;
const unknownFunction = MissingFunction<MissingType>;
