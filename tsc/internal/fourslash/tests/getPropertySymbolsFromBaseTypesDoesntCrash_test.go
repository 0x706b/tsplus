package fourslash_test

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/fourslash"
	. "github.com/0x706b/neoscript/tsc/internal/fourslash/tests/util"
	"github.com/0x706b/neoscript/tsc/internal/testutil"
)

func TestGetPropertySymbolsFromBaseTypesDoesntCrash(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `// @Filename: file1.ts
class ClassA implements IInterface {
    private [|value|]: number;
}`
	f, done := fourslash.NewFourslash(t, nil /*capabilities*/, content)
	defer done()
	f.VerifyBaselineDocumentHighlights(t, nil /*preferences*/, ToAny(f.Ranges())...)
}
