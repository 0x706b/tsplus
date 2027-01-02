package fourslash_test

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/fourslash"
	. "github.com/0x706b/neoscript/tsc/internal/fourslash/tests/util"
	"github.com/0x706b/neoscript/tsc/internal/testutil"
)

func TestGetOccurrencesOfAnonymousFunction(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `(function [|foo|](): number {
    var x = [|foo|];
    return 0;
})`
	f, done := fourslash.NewFourslash(t, nil /*capabilities*/, content)
	defer done()
	f.VerifyBaselineDocumentHighlights(t, nil /*preferences*/, ToAny(f.Ranges())...)
}
