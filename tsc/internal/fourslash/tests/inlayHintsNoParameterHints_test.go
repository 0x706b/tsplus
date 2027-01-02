package fourslash_test

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/fourslash"
	"github.com/0x706b/neoscript/tsc/internal/ls/lsutil"
	"github.com/0x706b/neoscript/tsc/internal/testutil"
)

func TestInlayHintsNoParameterHints(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `function foo (a: number, b: number) {}
foo(1, 2);`
	f, done := fourslash.NewFourslash(t, nil /*capabilities*/, content)
	defer done()
	f.VerifyBaselineInlayHints(t, nil /*span*/, &lsutil.UserPreferences{IncludeInlayParameterNameHints: lsutil.IncludeInlayParameterNameHintsNone})
}
