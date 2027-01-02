package fourslash_test

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/core"
	"github.com/0x706b/neoscript/tsc/internal/fourslash"
	"github.com/0x706b/neoscript/tsc/internal/ls/lsutil"
	"github.com/0x706b/neoscript/tsc/internal/testutil"
)

func TestInlayHintsIdentifierLocation(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `interface Foo {}
const p = (a: Foo[]) => a;`
	f, done := fourslash.NewFourslash(t, nil /*capabilities*/, content)
	defer done()
	f.VerifyBaselineInlayHints(t, nil /*span*/, &lsutil.UserPreferences{IncludeInlayVariableTypeHints: core.TSTrue})
}
