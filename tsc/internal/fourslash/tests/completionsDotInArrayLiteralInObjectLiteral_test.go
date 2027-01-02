package fourslash_test

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/fourslash"
	"github.com/0x706b/neoscript/tsc/internal/lsp/lsproto"
	"github.com/0x706b/neoscript/tsc/internal/testutil"
)

func TestCompletionsDotInArrayLiteralInObjectLiteral(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `const o = { x: [[|.|][||]/**/`
	f, done := fourslash.NewFourslash(t, nil /*capabilities*/, content)
	defer done()
	f.VerifyNonSuggestionDiagnostics(t, []*lsproto.Diagnostic{
		{
			Code:    &lsproto.IntegerOrString{Integer: new(int32(1109))},
			Message: lsproto.StringOrMarkupContent{String: new("Expression expected.")},
			Range:   f.Ranges()[0].LSRange,
		},
		{
			Code:    &lsproto.IntegerOrString{Integer: new(int32(1003))},
			Message: lsproto.StringOrMarkupContent{String: new("Identifier expected.")},
			Range:   f.Ranges()[1].LSRange,
		},
	})
	f.VerifyCompletions(t, "", nil)
}
