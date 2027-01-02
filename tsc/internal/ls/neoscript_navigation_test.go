package ls

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/astnav"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/ls/lsconv"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

type neoscriptNavigationMarker struct {
	file *ast.SourceFile
	pos  int
}

type neoscriptNavigationFixture struct {
	l       *LanguageService
	markers map[string]neoscriptNavigationMarker
}

type neoscriptNavigationHost struct {
	Host
	files map[string]string
}

func (h neoscriptNavigationHost) ReadFile(path tspath.RootedFilePath) (string, bool) {
	text, ok := h.files[path.AsString()]
	return text, ok
}

func newNeoscriptNavigationFixture(t *testing.T, inputs map[string]string, disabled bool) neoscriptNavigationFixture {
	t.Helper()
	return newNavigationFixture(t, inputs, &core.CompilerOptions{NeoscriptEnabled: core.IfElse(disabled, core.TSFalse, core.TSTrue)})
}

func newNavigationFixture(t *testing.T, inputs map[string]string, options *core.CompilerOptions) neoscriptNavigationFixture {
	t.Helper()
	markerPattern := regexp.MustCompile(`/\*([a-zA-Z][a-zA-Z0-9]*)\*/`)
	type position struct {
		file   string
		offset int
	}
	positions := map[string]position{}
	files := map[string]string{}
	var roots []string
	for name, text := range inputs {
		var b strings.Builder
		last := 0
		for _, match := range markerPattern.FindAllStringSubmatchIndex(text, -1) {
			b.WriteString(text[last:match[0]])
			positions[text[match[2]:match[3]]] = position{name, b.Len()}
			last = match[1]
		}
		b.WriteString(text[last:])
		files[name] = b.String()
		if !strings.Contains(name, "node_modules") {
			roots = append(roots, `"`+strings.TrimPrefix(name, "/")+`"`)
		}
	}
	slices.Sort(roots)
	files["/tsconfig.json"] = fmt.Sprintf(`{"compilerOptions":{"strict":true,"target":"esnext","module":"esnext","moduleResolution":"bundler"},"files":[%s]}`, strings.Join(roots, ","))
	fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
	host := compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)
	config, errors := tsoptions.GetParsedCommandLineOfConfigFile("/tsconfig.json", options, nil, tsoptions.NewDefaultParseConfigHost(fs), nil)
	if len(errors) != 0 {
		t.Fatalf("config errors: %v", errors)
	}
	program, err := compiler.NewProgram(t.Context(), compiler.ProgramOptions{Config: config, Host: host, SingleThreaded: core.TSFalse})
	if err != nil {
		t.Fatal(err)
	}
	program.BindSourceFiles()
	converters := lsconv.NewConverters(lsproto.PositionEncodingKindUTF8, func(name tspath.RootedFilePath) *lsconv.LSPLineMap {
		return lsconv.ComputeLSPLineStarts(program.GetSourceFile(name).Text())
	})
	fixture := neoscriptNavigationFixture{l: &LanguageService{program: program, converters: converters, host: neoscriptNavigationHost{files: files}}, markers: map[string]neoscriptNavigationMarker{}}
	for name, pos := range positions {
		fixture.markers[name] = neoscriptNavigationMarker{program.GetSourceFile(tspath.RootedFilePathFromNormalized(pos.file)), pos.offset}
	}
	return fixture
}

func (f neoscriptNavigationFixture) node(name string) *ast.Node {
	marker := f.markers[name]
	return astnav.GetTouchingPropertyName(marker.file, marker.pos)
}

func (f neoscriptNavigationFixture) verifyReferences(t *testing.T, query string, expected ...string) []*SymbolAndEntries {
	t.Helper()
	marker := f.markers[query]
	groups := f.l.getReferencedSymbolsForNode(t.Context(), marker.pos, f.node(query), f.l.program, f.l.program.SourceFiles(), refOptions{use: referenceUseReferences})
	var actual []string
	for _, group := range groups {
		for _, entry := range group.references {
			if entry.node == nil {
				continue
			}
			file := ast.GetSourceFileOfNode(entry.node)
			actual = append(actual, fmt.Sprintf("%s:%d", file.FileName(), scanner.GetTokenPosOfNode(entry.node, file, false)))
		}
	}
	var want []string
	for _, name := range expected {
		pos := f.markers[name]
		want = append(want, fmt.Sprintf("%s:%d", pos.file.FileName(), pos.pos))
	}
	slices.Sort(actual)
	slices.Sort(want)
	if !slices.Equal(actual, want) {
		t.Fatalf("references at %s:\ngot %v\nwant %v", query, actual, want)
	}
	return groups
}

func (f neoscriptNavigationFixture) verifyDefinition(t *testing.T, query, target string) {
	t.Helper()
	marker := f.markers[query]
	response := f.l.provideDefinitionAtPosition(t.Context(), f.l.program, marker.file, core.TextPos(marker.pos), true)
	if response.DefinitionLinks == nil || len(*response.DefinitionLinks) != 1 {
		t.Fatalf("definition at %s: %+v", query, response)
	}
	link := (*response.DefinitionLinks)[0]
	want := f.markers[target]
	position, _ := f.l.converters.ToLSPPosition(want.file, core.TextPos(want.pos))
	if link.TargetUri != lsconv.FileNameToDocumentURI(want.file.FileName()) || link.TargetSelectionRange.Start != position {
		t.Fatalf("definition at %s: got %s:%v, want %s:%v", query, link.TargetUri, link.TargetSelectionRange.Start, want.file.FileName(), position)
	}
}

const neoscriptNavigationModel = `/** @@ type NavBox
 * @@ companion NavBoxOps */
export interface Box<A> { value: A }
/** @@ type NavOther */
export interface Other { other: true }
/** @@ fluent NavBox map */
export declare function /*mapDecl*/map<A, B>(self: Box<A>, f: (a: A) => B): Box<B>;
/** @@ fluent NavOther map */
export declare function /*otherDecl*/otherMap(self: Other, f: (a: Other) => number): number;
/** @@ getter NavBox get */
export declare function /*getDecl*/get<A>(self: Box<A>): A;
/** @@ static NavBoxOps make */
export declare function /*makeDecl*/make<A>(value: A): Box<A>;
/** @@ operator NavBox + */
export declare function /*plusDecl*/plus(self: Box<number>, right: Box<number>): Box<number>;
/** @@ pipeable NavBox inc */
export declare function /*incDecl*/inc(n: number): (self: Box<number>) => Box<number>;
/** @@ fluent NavBox __call */
export declare function /*callDecl*/call<A>(self: Box<A>): A;
/** @@ index NavBox */
export declare function /*indexDecl*/index<A>(self: Box<A>, key: string): A;
`

const neoscriptNavigationUses = `import { Box, Other, map, plus } from "./model";
export declare const /*boxDecl*/box: Box<number>;
declare const other: Other;
export const mapped = box./*mapUse*/map(n => n + 1);
export const again = box./*mapUse2*/map(n => n);
export const unrelated = other./*otherUse*/map(n => 1);
export const native = ({ map: () => 1 })./*nativeUse*/map();
export const got = box./*getUse*/get;
export const made = Box./*makeUse*/make(1);
export const summed = box /*plusUse*/+ box;
export const direct = /*plusDirect*/plus(box, box);
export const curried = box./*incUse*/inc(1);
export const called = /*callUse*/box();
export const wrapped = (/*wrappedUse*/box)();
export const asserted = /*assertedUse*/box!();
export const indexed = box /*indexUse*/["key"];
export const key = "key";
export const indexedVar = box /*indexUse2*/[/*keyUse*/key];
export const ordinary = /*boxUse*/box.value;
export const explicit = /*mapDirect*/map(box, n => n);
`

func TestNeoscriptNavigationIdentityAndDefinitions(t *testing.T) {
	t.Parallel()
	for query, target := range map[string]string{"mapUse": "mapDecl", "getUse": "getDecl", "makeUse": "makeDecl", "plusUse": "plusDecl", "incUse": "incDecl", "callUse": "callDecl", "wrappedUse": "callDecl", "assertedUse": "callDecl", "indexUse": "indexDecl", "keyUse": "key", "boxUse": "boxDecl"} {
		t.Run(query, func(t *testing.T) {
			t.Parallel()

			inputs := map[string]string{"/model.ts": neoscriptNavigationModel, "/use.ts": neoscriptNavigationUses}
			// The ordinary key declaration is queried independently of the index operation.
			inputs["/use.ts"] = strings.Replace(inputs["/use.ts"], "export const key =", "export const /*key*/key =", 1)
			f := newNeoscriptNavigationFixture(t, inputs, false)
			f.verifyDefinition(t, query, target)
		})
	}
}

func TestNeoscriptNavigationReferenceSymmetry(t *testing.T) {
	t.Parallel()
	families := []struct{ queries, expected []string }{
		{[]string{"mapDecl", "mapUse"}, []string{"mapDecl", "mapUse", "mapUse2", "mapDirect"}},
		{[]string{"otherDecl", "otherUse"}, []string{"otherDecl", "otherUse"}},
		{[]string{"plusDecl", "plusUse"}, []string{"plusDecl", "plusUse", "plusDirect"}},
		{[]string{"incDecl", "incUse"}, []string{"incDecl", "incUse"}},
		{[]string{"callDecl", "callUse", "wrappedUse"}, []string{"callDecl", "callUse", "wrappedUse", "assertedUse"}},
		{[]string{"indexDecl", "indexUse"}, []string{"indexDecl", "indexUse", "indexUse2"}},
	}
	for _, family := range families {
		for _, query := range family.queries {
			t.Run(query, func(t *testing.T) {
				t.Parallel()

				// Avoid ordinary import-specifier references in the exact expected token list.
				uses := strings.Replace(neoscriptNavigationUses, "import { Box, Other, map, plus }", "import { Box, Other }", 1)
				uses = strings.ReplaceAll(uses, "/*plusDirect*/plus(box, box)", "0")
				uses = strings.ReplaceAll(uses, "/*mapDirect*/map(box, n => n)", "0")
				f := newNeoscriptNavigationFixture(t, map[string]string{"/model.ts": neoscriptNavigationModel, "/use.ts": uses}, false)
				want := slices.DeleteFunc(slices.Clone(family.expected), func(s string) bool { return s == "mapDirect" || s == "plusDirect" })
				f.verifyReferences(t, query, want...)
			})
		}
	}
}

func TestNeoscriptNavigationUnnamedCallReferences(t *testing.T) {
	t.Parallel()

	inputs := map[string]string{"/use.ts": `/** @@ type NavBox */
export interface Box { value: number }
/** @@ type NavResult */
export interface Result { done: boolean }
/** @@ fluent NavBox __call */
export declare function /*callBox*/callBox(self: Box, n: number): Result;
/** @@ fluent NavResult __call */
export declare function /*callResult*/callResult(self: Result): number;
declare function makeBox(): Box;
declare function makeNative(): (n: number) => number;
declare const box: Box, holder: { box: Box };
makeBox()/*unnamed*/(1);
makeBox()/*nested*/(1)/*result*/();
makeNative()(1);
/*named*/box(1);
holder./*property*/box(1);
(/*wrapped*/box!)(1);
`}
	boxReferences := []string{"callBox", "unnamed", "nested", "named", "property", "wrapped"}
	widths := map[string]int{
		"callBox": len("callBox"), "callResult": len("callResult"),
		"named": len("box"), "property": len("box"), "wrapped": len("box"),
		"unnamed": 1, "nested": 1, "result": 1,
	}
	for _, test := range []struct {
		query string
		want  []string
	}{
		{"callBox", boxReferences},
		{"unnamed", boxReferences},
		{"nested", boxReferences},
		{"result", []string{"callResult", "result"}},
	} {
		t.Run(test.query, func(t *testing.T) {
			t.Parallel()

			f := newNeoscriptNavigationFixture(t, inputs, false)
			marker := f.markers[test.query]
			uri := lsconv.FileNameToDocumentURI(marker.file.FileName())
			position, _ := f.l.converters.ToLSPPosition(marker.file, core.TextPos(marker.pos))
			response, err := f.l.ProvideReferences(t.Context(), &lsproto.ReferenceParams{
				TextDocument: lsproto.TextDocumentIdentifier{Uri: uri}, Position: position,
				Context: &lsproto.ReferenceContext{IncludeDeclaration: true},
			}, nil)
			if err != nil || response.Locations == nil {
				t.Fatalf("references: %+v, %v", response, err)
			}
			if len(*response.Locations) != len(test.want) {
				t.Fatalf("got %v, want references at %v", *response.Locations, test.want)
			}
			for _, name := range test.want {
				want := f.markers[name]
				start, _ := f.l.converters.ToLSPPosition(want.file, core.TextPos(want.pos))
				end, _ := f.l.converters.ToLSPPosition(want.file, core.TextPos(want.pos+widths[name]))
				location := lsproto.Location{Uri: uri, Range: lsproto.Range{Start: start, End: end}}
				if !slices.Contains(*response.Locations, location) {
					t.Errorf("missing %s at %v in %v", name, location, *response.Locations)
				}
			}
		})
	}
}

func TestNeoscriptNavigationReferenceOptionsAndHighlights(t *testing.T) {
	t.Parallel()

	f := newNeoscriptNavigationFixture(t, map[string]string{"/model.ts": neoscriptNavigationModel, "/use.ts": `import { Box } from "./model"; declare const box: Box<number>; box./*use*/map(n => n); box./*use2*/map(n => n);`}, false)
	groups := f.verifyReferences(t, "use", "mapDecl", "use", "use2")
	response, err := f.l.symbolAndEntriesToReferences(t.Context(), &lsproto.ReferenceParams{Context: &lsproto.ReferenceContext{IncludeDeclaration: false}}, SymbolAndEntriesData{SymbolsAndEntries: groups}, symbolEntryTransformOptions{})
	if err != nil || response.Locations == nil || len(*response.Locations) != 2 {
		t.Fatalf("exclude declaration: %+v %v", response, err)
	}
	marker := f.markers["use"]
	highlights := f.l.getSemanticDocumentHighlights(t.Context(), marker.pos, f.node("use"), f.l.program, []*ast.SourceFile{marker.file})
	if len(highlights) != 1 || len(highlights[0].Highlights) != 2 {
		t.Fatalf("restricted highlights: %+v", highlights)
	}
}

func TestNeoscriptNavigationRenameSafety(t *testing.T) {
	t.Parallel()

	f := newNeoscriptNavigationFixture(t, map[string]string{"/model.ts": neoscriptNavigationModel, "/use.ts": neoscriptNavigationUses + `export const /*local*/local = 1; export const x = local;`}, false)
	for _, query := range []string{"mapDecl", "mapUse", "incUse", "makeUse", "plusDecl", "callUse"} {
		node := f.node(query)
		marker := f.markers[query]
		info, _ := f.l.getRenameInfoForNode(t.Context(), "renamed", node, marker.file, f.l.program)
		if info.CanRename {
			t.Fatalf("unsafe rename allowed: %s", query)
		}
		response, err := f.l.symbolAndEntriesToRename(t.Context(), &lsproto.RenameParams{NewName: "renamed"}, SymbolAndEntriesData{OriginalNode: node}, symbolEntryTransformOptions{})
		if err != nil || response.WorkspaceEdit != nil {
			t.Fatalf("direct rename allowed: %s %+v %v", query, response, err)
		}
	}
	marker := f.markers["local"]
	if info, _ := f.l.getRenameInfoForNode(t.Context(), "renamed", f.node("local"), marker.file, f.l.program); !info.CanRename {
		t.Fatal("ordinary local rename rejected")
	}
	groups := f.l.getReferencedSymbolsForNode(t.Context(), marker.pos, f.node("local"), f.l.program, f.l.program.SourceFiles(), refOptions{use: referenceUseRename})
	response, err := f.l.symbolAndEntriesToRename(t.Context(), &lsproto.RenameParams{NewName: "renamed"}, SymbolAndEntriesData{OriginalNode: f.node("local"), SymbolsAndEntries: groups}, symbolEntryTransformOptions{})
	if err != nil || response.WorkspaceEdit == nil || response.WorkspaceEdit.Changes == nil {
		t.Fatalf("ordinary rename edits missing: %+v %v", response, err)
	}
	edits := (*response.WorkspaceEdit.Changes)[lsconv.FileNameToDocumentURI(marker.file.FileName())]
	if len(edits) != 2 || edits[0].NewText != "renamed" || edits[1].NewText != "renamed" {
		t.Fatalf("ordinary rename edits: %+v", edits)
	}
}

func TestNeoscriptNavigationExplicitReferencesAndRechecking(t *testing.T) {
	t.Parallel()

	f := newNeoscriptNavigationFixture(t, map[string]string{"/model.ts": neoscriptNavigationModel, "/use.ts": `import { Box, /*import*/plus } from "./model"; declare const box: Box<number>;
export const a = box /*operator*/+ box; export const b = /*direct*/plus(box, box);`}, false)
	for _, query := range []string{"plusDecl", "operator"} {
		f.verifyReferences(t, query, "plusDecl", "import", "operator", "direct")
	}
	f.l.program.GetSemanticDiagnostics(t.Context(), nil)
	f.verifyReferences(t, "operator", "plusDecl", "import", "operator", "direct")
}

func TestNeoscriptNavigationProbeIsolation(t *testing.T) {
	t.Parallel()

	f := newNeoscriptNavigationFixture(t, map[string]string{"/model.ts": neoscriptNavigationModel, "/use.ts": neoscriptNavigationUses}, false)
	c, done := f.l.program.GetTypeChecker(t.Context())
	defer done()
	call := f.node("mapUse").Parent.Parent
	c.NeoscriptCompletionSymbols(f.node("boxUse"))
	if _, ok := c.NeoscriptResult(call); ok {
		t.Fatal("completion enumeration published a call selection")
	}
	_, candidates := checker.GetResolvedSignatureForSignatureHelp(call, 1, c)
	if len(candidates) == 0 {
		t.Fatal("missing signature help candidates")
	}
	if _, ok := c.NeoscriptResult(call); ok {
		t.Fatal("signature-help probe published a call selection")
	}
	if err := c.PrepareNeoscriptLocation(t.Context(), f.node("mapUse")); err != nil {
		t.Fatal(err)
	}
	selection, ok := c.NeoscriptSelectionAtLocation(f.node("mapUse"))
	if !ok {
		t.Fatal("probe prevented subsequent selection")
	}
	original := selection.Editor
	display := c.NeoscriptDisplaySignature(original, true, -1)
	if original.ThisParameter() == nil || display.ThisParameter() != nil || c.GetReturnTypeOfSignature(original) != c.GetReturnTypeOfSignature(display) {
		t.Fatal("display signature changed semantic state")
	}
}

func TestNeoscriptNavigationGlobals(t *testing.T) {
	t.Parallel()

	f := newNeoscriptNavigationFixture(t, map[string]string{
		"/world.ts": `declare module "world" { export const /*firstDecl*/first: number; export const /*secondDecl*/second: string; export interface /*shapeDecl*/Shape { value: number } }`,
		"/registration.ts": `/** @@ global */
import { /*firstImport*/first as /*firstAlias*/WorldFirst, second as /*secondAlias*/WorldSecond, Shape as /*shapeAlias*/GlobalShape } from "world"; export {};`,
		"/use.ts": `export const a = /*firstUse*/WorldFirst; export const b = /*firstUse2*/WorldFirst; export const c = /*secondUse*/WorldSecond;
function shadow() { const /*shadowDecl*/WorldFirst = "local"; return /*shadowUse*/WorldFirst; }
export type T = /*shapeUse*/GlobalShape; export type T2 = /*shapeUse2*/GlobalShape;`,
	}, false)
	f.verifyDefinition(t, "firstUse", "firstDecl")
	f.verifyDefinition(t, "secondUse", "secondDecl")
	f.verifyDefinition(t, "shadowUse", "shadowDecl")
	f.verifyDefinition(t, "shapeUse", "shapeDecl")
	f.verifyReferences(t, "shapeUse", "shapeAlias", "shapeUse", "shapeUse2")
	f.verifyReferences(t, "firstUse", "firstAlias", "firstUse", "firstUse2")
	f.verifyReferences(t, "secondUse", "secondAlias", "secondUse")
	f.verifyReferences(t, "firstDecl", "firstDecl", "firstImport", "firstAlias", "firstUse", "firstUse2")
	for _, query := range []string{"firstUse", "firstAlias", "firstDecl"} {
		marker := f.markers[query]
		if info, _ := f.l.getRenameInfoForNode(t.Context(), "Renamed", f.node(query), marker.file, f.l.program); info.CanRename {
			t.Fatalf("global rename allowed: %s", query)
		}
	}
	marker := f.markers["shadowUse"]
	if info, _ := f.l.getRenameInfoForNode(t.Context(), "Renamed", f.node("shadowUse"), marker.file, f.l.program); !info.CanRename {
		t.Fatal("shadowing local rename rejected")
	}
}

func TestNeoscriptNavigationDoDoesNotInventReferences(t *testing.T) {
	t.Parallel()

	f := newNeoscriptNavigationFixture(t, map[string]string{"/do.ts": `/** @@ type DoNav */
export interface Effect<A> { run: () => A }
export declare function effect<A>(a: A): Effect<A>;
/** @@ fluent DoNav map */
export declare function /*mapDecl*/map<A, B>(self: Effect<A>, f: (a: A) => B): Effect<B>;
/** @@ fluent DoNav flatMap */
export declare function flatMap<A, B>(self: Effect<A>, f: (a: A) => Effect<B>): Effect<B>;
export const result = /*do*/Do($ => { const n = $(effect(1)); return /*binding*/n + 1; });
export const explicit = effect(2)./*mapUse*/map(n => n + 1);`}, false)
	c, done := f.l.program.GetTypeChecker(t.Context())
	if err := c.PrepareNeoscriptLocation(t.Context(), f.node("binding")); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.NeoscriptSelectionAtLocation(f.node("do")); ok {
		t.Fatal("Do composition reported as explicit operation")
	}
	done()
	f.verifyReferences(t, "mapDecl", "mapDecl", "mapUse")
}

func TestNeoscriptNavigationOrdinaryAndDisabled(t *testing.T) {
	t.Parallel()

	f := newNeoscriptNavigationFixture(t, map[string]string{"/model.ts": neoscriptNavigationModel, "/use.ts": neoscriptNavigationUses}, true)
	c, done := f.l.program.GetTypeChecker(t.Context())
	defer done()
	if err := c.PrepareNeoscriptLocation(t.Context(), f.node("mapUse")); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.NeoscriptSelectionAtLocation(f.node("mapUse")); ok {
		t.Fatal("disabled extension selected")
	}
	f2 := newNeoscriptNavigationFixture(t, map[string]string{"/model.ts": neoscriptNavigationModel, "/use.ts": neoscriptNavigationUses}, false)
	f2.verifyDefinition(t, "boxUse", "boxDecl")
}

func TestNeoscriptNavigationCancellationAndCheckers(t *testing.T) {
	t.Parallel()

	f := newNeoscriptNavigationFixture(t, map[string]string{"/model.ts": neoscriptNavigationModel, "/use.ts": neoscriptNavigationUses}, false)
	var checkers []*checker.Checker
	var mu sync.Mutex
	f.l.program.ForEachCheckerParallel(func(_ int, c *checker.Checker) {
		mu.Lock()
		checkers = append(checkers, c)
		mu.Unlock()
	})
	if len(checkers) < 2 {
		t.Fatal("expected independent checkers")
	}
	first, second := checkers[0], checkers[1]
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := first.PrepareNeoscriptLocation(ctx, f.node("mapUse")); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request: %v", err)
	}
	for _, c := range []*checker.Checker{first, second} {
		if err := c.PrepareNeoscriptLocation(t.Context(), f.node("mapUse")); err != nil {
			t.Fatal(err)
		}
		if selection, ok := c.NeoscriptSelectionAtLocation(f.node("mapUse")); !ok || selection.Operation.Declaration.Name().Text() != "map" {
			t.Fatal("missing independent selection")
		}
	}
}
