package fourslash_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/fourslash"
	"github.com/microsoft/TypeScript/tsc/internal/testutil"
)

func TestNeoscriptOrdinaryBaseline(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `// @strict: true
// @neoscriptEnabled: true
interface Box<T> { value: T }
function map<T, U>(self: Box<T>, f: (value: T) => U): Box<U> {
    return { value: f(self.value) };
}
const result = map({ value: 2 }, /*parameter*/n => n + 1);
const value = /*result*/result.value;
`
	f, done := fourslash.NewFourslash(t, nil, content)
	defer done()
	f.VerifyQuickInfoAt(t, "parameter", "(parameter) n: number", "")
	f.VerifyQuickInfoAt(t, "result", "const result: Box<number>", "")
	f.VerifyNoErrors(t)
}
