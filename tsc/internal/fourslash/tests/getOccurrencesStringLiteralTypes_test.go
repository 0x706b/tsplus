package fourslash_test

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/fourslash"
	. "github.com/0x706b/neoscript/tsc/internal/fourslash/tests/util"
	"github.com/0x706b/neoscript/tsc/internal/testutil"
)

func TestGetOccurrencesStringLiteralTypes(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `function foo(a: "[|option 1|]") { }
foo("[|option 1|]");`
	f, done := fourslash.NewFourslash(t, nil /*capabilities*/, content)
	defer done()
	f.VerifyBaselineDocumentHighlights(t, nil /*preferences*/, ToAny(f.Ranges())...)
}
