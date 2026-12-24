// @experimentalHigherKindedTypes: true
// @strict: true

// @filename: main.ts
export interface Nested<F extends Kind<_>> {
    callback: <G extends Kind<_>, A>(x: F<A>) => G<A>;
}

export interface Plain<T> {
    callback: <G extends Kind<_>>(x: T) => G<T>;
}

export type OuterKind = Nested<Array>["callback"];
export type OuterType = Plain<number>["callback"];

export interface Dependent<T> {
    callback: <G extends Kind<T>>() => G<never>;
}

export interface MultiSlot<T> {
    callback: <G extends Kind<_, T>>() => G<string, never>;
}

export type Dep = Dependent<number>["callback"];
export type Multi = MultiSlot<number>["callback"];

// @filename: shadowed.ts
export interface Kind<T> {
    value: T;
}

export interface Shadowed<T> {
    callback: <G extends Kind<T>>(x: T) => G;
}

export type ShadowedOut = Shadowed<number>["callback"];

// @filename: outside.ts
export interface Outside<T> {
    callback: (x: T) => Kind<_>;
}

export type OutsideOut = Outside<number>["callback"];
