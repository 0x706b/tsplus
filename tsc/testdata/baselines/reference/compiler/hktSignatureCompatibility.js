//// [tests/cases/compiler/hktSignatureCompatibility.ts] ////

//// [hktSignatureCompatibility.ts]
interface Box<A> { value: A }
type Producer = <F extends Kind<Out<_>>>(x: F<string>) => void;
type Consumer = <F extends Kind<In<_>>>(x: F<string>) => void;
declare const producer: Producer;
const unrestricted: <F extends Kind<_>>(x: F<string>) => void = producer;
declare const strings: <F extends Kind<string>>(x: F<never>) => void;
const numbers: <F extends Kind<number>>(x: F<never>) => void = strings;

declare const mixed: Producer | Consumer;
declare const box: Box<string>;
mixed(box);
type First = <T, F extends Kind<T>>(x: F<T>) => void;
type Second = <U, G extends Kind<U>>(x: G<U>) => void;
declare const same: First | Second;
same<string, Box>({ value: "test" });


//// [hktSignatureCompatibility.js]
"use strict";
const unrestricted = producer;
const numbers = strings;
mixed(box);
same({ value: "test" });
