package fourslash_test

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/fourslash"
	"github.com/0x706b/neoscript/tsc/internal/lsp/lsproto"
	"github.com/0x706b/neoscript/tsc/internal/testutil"
)

func TestNavigateToSymbolIterator(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `// @lib: es5
class C {
    [|[Symbol.iterator]|]() {}
}`
	f, done := fourslash.NewFourslash(t, nil /*capabilities*/, content)
	defer done()
	f.VerifyWorkspaceSymbol(t, []*fourslash.VerifyWorkspaceSymbolCase{
		{
			Pattern:     "iterator",
			Preferences: nil,
			Exact: new([]*lsproto.SymbolInformation{
				{
					Name:          "iterator",
					Kind:          lsproto.SymbolKindMethod,
					Location:      f.Ranges()[0].LSLocation(),
					ContainerName: new("C"),
				},
			}),
		},
	})
}
