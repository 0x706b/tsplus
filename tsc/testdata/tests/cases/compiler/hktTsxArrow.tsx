// @experimentalHigherKindedTypes: true
// @jsx: preserve
// @strict: true

const identity = <F extends Kind<_>, A>(x: F<A>) => x;
const single = <F extends Kind<_>>(x: F<number>) => x;
declare namespace JSX { interface Element {} }
declare function View<T>(props: { value: T }): JSX.Element;
const element = <View<number> value={1} />;
