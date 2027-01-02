package fourslash_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/fourslash"
	"github.com/microsoft/TypeScript/tsc/internal/ls/lsutil"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/testutil"
)

const neoscriptPresentationLibrary = `// @strict: true
// @neoscriptEnabled: true
// @Filename: lib.ts
/** @@ type Box
 * @@ companion BoxOps
 */
export interface Box<A> { value: A; native: string }
/** Maps the contents.
 * @@ fluent Box map
 */
export declare function map<A, B>(self: Box<A>, f: (value: A) => B): Box<B>;
/** Curried mapping.
 * @@ pipeable Box transform
 */
export declare function transform<A, B>(f: (value: A) => B): (self: Box<A>) => Box<B>;
/** Reads the contents.
 * @@ getter Box content
 */
export declare function content<A>(self: Box<A>): A;
/** Creates a box.
 * @@ static BoxOps make
 */
export declare function make<A>(value: A): Box<A>;
/** @@ static BoxOps __call */
export declare function call<A>(value: A): Box<A>;
/** @@ static Box version */
export declare const version: "v1";
/** Native properties win.
 * @@ getter Box native
 */
export declare function native(self: Box<unknown>): number;
/** Combines boxes.
 * @@ operator Box +
 */
export declare function combine<A>(left: Box<A>, right: Box<A>): Box<A>;
/** @@ operator Box - */
export declare function mapOperator<A, B>(left: Box<A>, f: (value: A) => B): Box<B>;
/** Traced mapping.
 * @@ fluent Box traced
 */
export declare function traced<A, B>(self: Box<A>, f: (value: A) => B, __neoscriptTrace?: string): Box<B>;
/** @@ type Other */
export interface Other { other: true }
/** @@ fluent Other unavailable */
export declare function unavailable(self: Other): void;
// @Filename: main.ts
import { Box } from "./lib";
declare const box: Box<number>;
`

func TestNeoscriptPresentationHover(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, neoscriptPresentationLibrary+`
const mapped = box./*map*/map(n => n.toFixed());
const transformed = box./*transform*/transform(n => n.toFixed());
const read = box./*getter*/content;
const made = Box./*static*/make("text");
const version = box./*value*/version;
const native = box./*native*/native;
const combined = box /*operator*/+ box;
const traced = box./*trace*/traced(n => n.toFixed());
const operatorMapped = box - (/*operatorParameter*/n => n.toFixed());
`)
	defer done()
	// These are deliberately the first semantic requests, before diagnostics.
	f.VerifyQuickInfoAt(t, "map", "(method) map(f: (value: number) => string): Box<string>", "Maps the contents.\n\n*@@* — fluent Box map")
	f.VerifyQuickInfoAt(t, "transform", "(method) transform(f: (value: number) => string): Box<string>", "Curried mapping.\n\n*@@* — pipeable Box transform")
	f.VerifyQuickInfoAt(t, "getter", "(property) content: number", "Reads the contents.\n\n*@@* — getter Box content")
	f.VerifyQuickInfoAt(t, "static", "(method) make(value: string): Box<string>", "Creates a box.\n\n*@@* — static BoxOps make")
	f.VerifyQuickInfoAt(t, "value", "(property) version: \"v1\"", "\n\n*@@* — static Box version")
	f.VerifyQuickInfoAt(t, "native", "(property) Box<A>.native: string", "")
	f.VerifyQuickInfoAt(t, "operator", "(operator) +(left: Box<number>, right: Box<number>): Box<number>", "Combines boxes.\n\n*@@* — operator Box +")
	f.VerifyQuickInfoAt(t, "trace", "(method) traced(f: (value: number) => string): Box<string>", "Traced mapping.\n\n*@@* — fluent Box traced")
	f.VerifyQuickInfoAt(t, "operatorParameter", "(parameter) n: number", "")
	f.VerifyNoErrors(t)
}

func TestNeoscriptPresentationSignatureHelp(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, neoscriptPresentationLibrary+`
box.map(/*map*/n => n.toFixed());
box.transform(/*transform*/n => n.toFixed());
box.traced(/*trace*/n => n.toFixed());
box.traced(n => n.toFixed(), /*supplied*/"trace");
Box.make(/*static*/"text");
`)
	defer done()
	for _, test := range []struct {
		marker, text, docs string
		parameters         int
	}{
		{"map", "map(f: (value: number) => string): Box<string>", "Maps the contents.", 1},
		{"transform", "transform(f: (value: number) => string): Box<string>", "Curried mapping.", 1},
		{"trace", "traced(f: (value: number) => string): Box<string>", "Traced mapping.", 1},
		{"supplied", "traced(f: (value: number) => string, __neoscriptTrace?: string): Box<string>", "Traced mapping.", 2},
		{"static", "make(value: string): Box<string>", "Creates a box.", 1},
	} {
		f.GoToMarker(t, test.marker)
		f.VerifySignatureHelp(t, fourslash.VerifySignatureHelpOptions{Text: test.text, DocComment: test.docs, ParameterCount: test.parameters})
	}
	f.VerifyNoErrors(t)
}

func TestNeoscriptPresentationCompletions(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, neoscriptPresentationLibrary+`
box./*members*/map(n => n);
Box./*companion*/make(1);
/*scope*/Box;
`)
	defer done()
	f.VerifyCompletions(t, "members", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{
		Exact: []fourslash.CompletionsExpectedItem{"content", "map", "native", "traced", "transform", "value", "version"},
	}})
	f.VerifyCompletions(t, "companion", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{
		Includes: []fourslash.CompletionsExpectedItem{"make"}, Excludes: []string{"__call", "map", "unavailable"},
	}})
	f.VerifyCompletions(t, "members", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{
		Includes: []fourslash.CompletionsExpectedItem{&lsproto.CompletionItem{
			Label:  "content",
			Detail: new("(property) content: number"),
			Documentation: &lsproto.StringOrMarkupContent{MarkupContent: &lsproto.MarkupContent{
				Kind:  lsproto.MarkupKindMarkdown,
				Value: "Reads the contents.\n\n*@@* — getter Box content",
			}},
		}},
	}})
	f.VerifyCompletions(t, "scope", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{
		Includes: []fourslash.CompletionsExpectedItem{"Box"},
	}})
}

func TestNeoscriptPresentationDo(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, `// @strict: true
// @neoscriptEnabled: true
/** @@ type DoBox */
export interface Box<A> { run: () => A }
export declare function box<A>(value: A): Box<A>;
/** @@ fluent DoBox map */
export declare function map<A, B>(self: Box<A>, f: (value: A) => B): Box<B>;
/** @@ fluent DoBox flatMap */
export declare function flatMap<A, B>(self: Box<A>, f: (value: A) => Box<B>): Box<B>;
const result = Do($ => {
    const n = $(box(1));
    return /*binding*/n + 1;
});
const value = /*result*/result;
`)
	defer done()
	f.VerifyQuickInfoAt(t, "binding", "const n: number", "")
	f.VerifyQuickInfoAt(t, "result", "const result: Box<number>", "")
	f.VerifyNoErrors(t)
}

func TestNeoscriptPresentationGlobals(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, `// @strict: true
// @neoscriptEnabled: true
// @Filename: node_modules/pkg/index.d.ts
/** Global documentation. */
export declare const original: number;
export interface Shape { value: number }
// @Filename: globals.ts
/** @@ global */
import { original as registered, Shape } from "pkg";
export {};
// @Filename: main.ts
export const global = /*global*/registered;
/*completion*/registered;
type GlobalShape = /*typeGlobal*/Shape;
function valueShadow() {
    const registered = "local";
    return /*valueShadow*/registered;
}
function typeShadow() {
    interface registered { field: true }
    /*typeCompletion*/registered;
}
`)
	defer done()
	f.VerifyCompletions(t, "completion", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{Includes: []fourslash.CompletionsExpectedItem{"registered"}}})
	f.VerifyCompletions(t, "typeGlobal", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{Includes: []fourslash.CompletionsExpectedItem{"Shape"}}})
	f.VerifyQuickInfoAt(t, "global", "(alias) const original: number", "Global documentation.")
	f.VerifyQuickInfoAt(t, "valueShadow", "const registered: \"local\"", "")
	f.VerifyCompletions(t, "valueShadow", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{
		Includes: []fourslash.CompletionsExpectedItem{&lsproto.CompletionItem{Label: "registered", Detail: new("const registered: \"local\"")}},
		Excludes: []string{"registered"},
	}})
	f.VerifyCompletions(t, "typeCompletion", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{Excludes: []string{"registered"}}})
}

func TestNeoscriptPresentationOverloads(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, neoscriptPresentationLibrary+`
/** Chooses a value.
 * @@ fluent Box choose
 */
export declare function choose(self: Box<number>, value: number, __neoscriptTrace?: string): number;
export declare function choose(self: Box<number>, value: string, __neoscriptTrace?: string): string;
box.choose(/*overload*/"text");
`)
	defer done()
	f.GoToMarker(t, "overload")
	f.VerifySignatureHelp(t, fourslash.VerifySignatureHelpOptions{
		Text: "choose(value: string): string", ParameterCount: 1, OverloadsCount: 2,
	})
	f.VerifyNoErrors(t)
}

func TestNeoscriptPresentationDisabled(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, `// @strict: true
// @neoscriptEnabled: false
/** @@ type Box
 * @@ companion BoxOps
 */
export interface Box<A> { value: A }
/** @@ fluent Box map */
export declare function map<A, B>(self: Box<A>, f: (value: A) => B): Box<B>;
/** @@ static BoxOps make */
export declare function make<A>(value: A): Box<A>;
declare const box: Box<number>;
box./*members*/value;
/*scope*/box;
export declare function native(value: number, __neoscriptTrace?: string): number;
/*hover*/native(/*signature*/1);
`)
	defer done()
	f.VerifyCompletions(t, "members", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{
		Exact: []fourslash.CompletionsExpectedItem{"value"},
	}})
	f.VerifyCompletions(t, "scope", &fourslash.CompletionsExpectedList{ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}}, Items: &fourslash.CompletionsExpectedItems{
		Excludes: []string{"Box"},
	}})
	f.VerifyQuickInfoAt(t, "hover", "function native(value: number, __neoscriptTrace?: string): number", "")
	f.GoToMarker(t, "signature")
	f.VerifySignatureHelp(t, fourslash.VerifySignatureHelpOptions{
		Text: "native(value: number, __neoscriptTrace?: string): number", ParameterCount: 2,
	})
	f.VerifyNoErrors(t)
}

func TestNeoscriptPresentationCallableAndIndex(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, neoscriptPresentationLibrary+`
/** Calls an instance.
 * @@ fluent Box __call */
export declare function invoke<A>(self: Box<A>): A;
/** Reads an index.
 * @@ index Box */
export declare function at<A>(self: Box<A>, key: string): A;
const called = /*callable*/box(/*help*/);
const made = /*companionCall*/Box(1);
const indexed = box /*index*/["value"];
`)
	defer done()
	f.VerifyQuickInfoAt(t, "callable", "(call) box(): number", "Calls an instance.\n\n*@@* — fluent Box __call")
	f.VerifyQuickInfoAt(t, "companionCall", "(call) Box(value: number): Box<number>", "\n\n*@@* — static BoxOps __call")
	f.VerifyQuickInfoAt(t, "index", "(index) (self: Box<number>, key: string): number", "Reads an index.\n\n*@@* — index Box")
	f.GoToMarker(t, "help")
	f.VerifySignatureHelp(t, fourslash.VerifySignatureHelpOptions{Text: "box(): number", ParameterCount: 0})
	f.VerifyNoErrors(t)
}

func TestNeoscriptPresentationRestTraceIsOrdinary(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, `// @strict: true
// @neoscriptEnabled: true
export declare function /*hover*/f(...__neoscriptTrace: string[]): void;
export declare function g(value: number, ...__neoscriptTrace: string[]): void;
f(/*rest*/);
g(1, /*trailing*/);
`)
	defer done()
	f.VerifyQuickInfoAt(t, "hover", "function f(...__neoscriptTrace: string[]): void", "")
	f.GoToMarker(t, "rest")
	f.VerifySignatureHelp(t, fourslash.VerifySignatureHelpOptions{Text: "f(...__neoscriptTrace: string[]): void", ParameterCount: 1})
	f.GoToMarker(t, "trailing")
	f.VerifySignatureHelp(t, fourslash.VerifySignatureHelpOptions{Text: "g(value: number, ...__neoscriptTrace: string[]): void", ParameterCount: 2})
	f.VerifyNoErrors(t)
}

func TestNeoscriptPresentationCompanionAutoImport(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, `// @strict: true
// @neoscriptEnabled: true
// @Filename: lib.ts
/** @@ companion BoxOps */
export interface Box<A> { value: A }
export interface BoxTypeOnly<A> { value: A }
/** @@ static BoxOps make */
export declare function make<A>(value: A): Box<A>;
// @Filename: main.ts
export {};
Bo/*completion*/;
`)
	defer done()
	f.VerifyCompletions(t, "completion", &fourslash.CompletionsExpectedList{
		UserPreferences: &lsutil.UserPreferences{IncludeCompletionsForModuleExports: core.TSTrue},
		ItemDefaults:    &fourslash.CompletionsExpectedItemDefaults{CommitCharacters: &[]string{".", ",", ";"}, EditRange: fourslash.Ignored{}},
		Items: &fourslash.CompletionsExpectedItems{
			Includes: []fourslash.CompletionsExpectedItem{"Box"},
			Excludes: []string{"BoxTypeOnly"},
		},
	})
}
