package fourslash_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/fourslash"
	"github.com/microsoft/TypeScript/tsc/internal/testutil"
)

func TestTsPlusNamedDoBeforeDiagnostics(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, `// @strict: true
// @tsPlusEnabled: true
// @Filename: lib.ts
/** @tsplus type Box */
export interface Box<A> { value:A }
export declare function box<A>(a:A):Box<A>;
/** @tsplus fluent Box map */
export declare function map<A,B>(self:Box<A>,f:(a:A)=>B):Box<B>;
/** @tsplus fluent Box flatMap */
export declare function flatMap<A,B>(self:Box<A>,f:(a:A)=>Box<B>):Box<B>;
export type NamedDo = <A>(f:(_: {
/** @tsplus macro Bind */ <X>(a:X):X
})=>A)=>A;
/** @tsplus macro Do */
export declare const sequence: NamedDo;
// @Filename: main.ts
import {sequence,box} from "./lib";
const result = sequence($=>{const n=$(box(1));return /*binding*/n+1});
`)
	defer done()
	f.VerifyQuickInfoAt(t, "binding", "const n: number", "")
	f.VerifyNoErrors(t)
}
