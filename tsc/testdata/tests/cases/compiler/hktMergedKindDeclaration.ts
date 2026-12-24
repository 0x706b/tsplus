// @experimentalHigherKindedTypes: true
// @strict: true

interface Foo<F> { a: F }
interface Foo<F extends Kind<_>> { b: F<number> }
