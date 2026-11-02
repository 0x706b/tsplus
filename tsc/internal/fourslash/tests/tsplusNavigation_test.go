package fourslash_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/fourslash"
	"github.com/microsoft/TypeScript/tsc/internal/testutil"
)

func TestTsPlusNavigationProtocol(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, `// @strict: true
// @tsPlusEnabled: true
// @Filename: lib.ts
/** @tsplus type ProtocolBox */
export interface Box<A> { value: A }
/** @tsplus fluent ProtocolBox map */
export declare function /*mapDecl*/map<A, B>(self: Box<A>, f: (a: A) => B): Box<B>;
/** @tsplus operator ProtocolBox + */
export declare function /*plusDecl*/plus(self: Box<number>, other: Box<number>): Box<number>;
// @Filename: main.ts
import { Box } from "./lib";
declare const box: Box<number>;
const first = box.map(n => n + 1);
const second = box./*second*/map(n => n + 2);
const sum = box /*operator*/+ box;
`)
	defer done()
	f.VerifyBaselineGoToDefinition(t, true, "second", "operator")
	f.VerifyBaselineFindAllReferences(t, "mapDecl", "plusDecl", "operator")
	f.VerifyBaselineDocumentHighlights(t, nil, "second", "operator")
	f.GoToFile(t, "main.ts")
	f.ReplaceLine(t, 2, "const first = box.value;")
	f.VerifyBaselineGoToDefinition(t, true, "second")
	f.VerifyBaselineFindAllReferences(t, "mapDecl")
	f.VerifyBaselineDocumentHighlights(t, nil, "second")
}

func TestTsPlusNavigationEditsAndRename(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `// @strict: true
// @tsPlusEnabled: true
/** @tsplus type EditBox */
export interface Box<A> { value: A }
/** @tsplus fluent EditBox map */
export declare function map<A, B>(self: Box<A>, f: (a: A) => B): Box<B>;
declare const box: Box<number>;
const result = box./*method*/map(n => n.toFixed());
const value = /*result*/result;
const /*local*/ordinary = 1;
const use = ordinary;
box./*afterMethod*/map(/*afterHelp*/n => n);
`
	f, done := fourslash.NewFourslash(t, nil, content)
	defer done()
	// Semantic requests precede diagnostics and are repeated against edited snapshots.
	f.VerifyQuickInfoAt(t, "method", "(method) map(f: (a: number) => string): Box<string>", "\n\n*@tsplus* — fluent EditBox map")
	f.GoToMarker(t, "method")
	f.VerifyRenameFailed(t, nil)
	f.ReplaceLine(t, 4, "declare const box: Box<string>;")
	f.ReplaceLine(t, 5, "const result = box.map(n => n.length);")
	f.VerifyQuickInfoAt(t, "result", "const result: Box<number>", "")
	f.VerifyQuickInfoAt(t, "afterMethod", "(method) map(f: (a: string) => string): Box<string>", "\n\n*@tsplus* — fluent EditBox map")
	f.GoToMarker(t, "afterHelp")
	f.VerifySignatureHelp(t, fourslash.VerifySignatureHelpOptions{Text: "map(f: (a: string) => string): Box<string>", ParameterCount: 1})
	f.VerifyCompletions(t, "afterMethod", &fourslash.CompletionsExpectedList{
		ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}},
		Items:        &fourslash.CompletionsExpectedItems{Includes: []fourslash.CompletionsExpectedItem{"map", "value"}, Excludes: []string{"__call"}},
	})
	f.GoToMarker(t, "local")
	f.VerifyRenameSucceeded(t, nil)
}
