package fourslash_test

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/fourslash"
	. "github.com/0x706b/neoscript/tsc/internal/fourslash/tests/util"
	"github.com/0x706b/neoscript/tsc/internal/lsp/lsproto"
	"github.com/0x706b/neoscript/tsc/internal/testutil"
)

func TestCompletionOfAwaitPromise7(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `async function foo(x: Promise<string>) {
    console.log
    [|x./**/|]
}`
	f, done := fourslash.NewFourslash(t, nil /*capabilities*/, content)
	defer done()
	f.VerifyCompletions(t, "", &fourslash.CompletionsExpectedList{
		IsIncomplete: false,
		ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{
			CommitCharacters: &DefaultCommitCharacters,
			EditRange:        Ignored,
		},
		Items: &fourslash.CompletionsExpectedItems{
			Includes: []fourslash.CompletionsExpectedItem{
				"then",
				&lsproto.CompletionItem{
					Label:      "trim",
					InsertText: new(";(await x).trim"),
					TextEdit: &lsproto.TextEditOrInsertReplaceEdit{
						TextEdit: &lsproto.TextEdit{
							NewText: ";(await x).trim",
							Range:   f.Ranges()[0].LSRange,
						},
					},
				},
			},
		},
	})
}
