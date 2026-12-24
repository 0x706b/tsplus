package ls

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/astnav"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/ls/lsconv"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
)

func TestHigherKindedTypesMarkerQueries(t *testing.T) {
	t.Parallel()
	for _, enabled := range []core.Tristate{core.TSTrue, core.TSFalse, core.TSUnknown} {
		t.Run(enabled.String(), func(t *testing.T) {
			t.Parallel()
			f := newNavigationFixture(t, map[string]string{"/main.ts": `
interface Either<E, A> { error: E; value: A }
interface Monad<F extends Kind<_>> {}
interface Higher<F extends Kind<_>, A> {}
declare function use<F extends Kind<_>>(): void;
declare class Factory<F extends Kind<_>> {}
class Base<T> {}
class Derived<F extends Kind<_>> extends Base<string> {}
interface K<F extends /*kind*/Kind</*out*/Out</*wrapped*/_>, /*in*/In<_>, /*inout*/InOut<_>, /*hole*/_>> {}
interface Invalid<F extends Kind</*bare*/InOut, /*arity*/InOut</*arityHole*/_, number>>> {}
interface NestedWrapper<F extends Kind<Out<Array</*nestedWrapped*/_>>>> {}
type Ref = Monad<Either</*forall*/Forall, /*partial*/_>>;
type Abstract<F extends Kind<_, _>> = Monad<F</*abstractForall*/Forall, /*abstractHole*/_>>;
type PartialImport = Monad<import("./types").Either</*importPartialForall*/Forall, /*importPartialHole*/_>>;
type Default<F extends Kind<_> = Either</*defaultForall*/Forall, /*defaultHole*/_>> = F;
use<Either</*callForall*/Forall, /*callHole*/_>>();
new Factory<Either</*newForall*/Forall, /*newHole*/_>>();
new Derived<Either</*derivedForall*/Forall, /*derivedHole*/_>>();
declare const NullableDerived: typeof Derived | undefined;
new NullableDerived<Either</*nullableForall*/Forall, /*nullableHole*/_>>();
class ConstructorBase<F extends Kind<_>> {}
class NonGeneric extends ConstructorBase<Either<string, _>> {}
new NonGeneric<Either</*nonGenericForall*/Forall, /*nonGenericHole*/_>>();
declare function overloaded<T>(kind: "ordinary"): void;
declare function overloaded<F extends Kind<_>>(kind: "constructor"): void;
overloaded<Either</*overloadForall*/Forall, /*overloadHole*/_>>("constructor");
overloaded<Either</*ordinaryOverloadForall*/Forall, /*ordinaryOverloadHole*/_>>("ordinary");
declare const optional: typeof overloaded | undefined;
optional?.<Either</*optionalForall*/Forall, /*optionalHole*/_>>("constructor");
optional?.<Either</*optionalOrdinaryForall*/Forall, /*optionalOrdinaryHole*/_>>("ordinary");
interface Heritage extends Monad<Either</*heritageForall*/Forall, /*heritageHole*/_>> {}
class HeritageClass extends Factory<Either</*classForall*/Forall, /*classHole*/_>> {}
type Imported = import("./types").Monad<Either</*importForall*/Forall, /*importHole*/_>>;
type Nested = Monad<Higher</*directForall*/Forall, /*nestedHole*/_>>;
type Direct = Monad</*directHole*/_>;
type Ordinary = Either</*ordinaryForall*/Forall, /*ordinaryHole*/_>;
interface Root<F extends /*root*/Ki> {}
interface Slots<F extends Kind</*slot*/Missing>> {}
interface NotKind<F extends Either</*notKind*/Missing, number>> {}
type PartialSlot = Monad<Either</*partialSlot*/Missing, _>>;
type DirectSlot = Monad</*directSlot*/Missing>;
namespace Shadow {
    type Kind<T> = T;
    interface K<F extends /*shadowKind*/Kind</*shadowKindHole*/_>> {}
}
namespace Wrappers {
    type Out<T> = T[]; type In<T> = T[]; type InOut<T> = T[]; type _ = string;
    interface K<F extends Kind</*shadowOut*/Out</*shadowWrapped*/_>, /*shadowIn*/In<_>, /*shadowInOut*/InOut<_>, /*contextHole*/_>> {}
}
namespace Quantifier {
    type Forall = string;
    type Ref = Monad<Either</*shadowForall*/Forall, _>>;
}
`, "/types.ts": `export interface Monad<F extends Kind<_>> {} export interface Either<E, A> {}`}, &core.CompilerOptions{ExperimentalHigherKindedTypes: enabled})
			file := f.markers["kind"].file
			c, release := f.l.program.GetTypeCheckerForFile(t.Context(), file)
			defer release()
			if got := c.GetHKTMarkerAtNode(nil); got != checker.HKTMarkerNone {
				t.Fatalf("nil marker: %v", got)
			}
			if got := c.GetHKTCompletionMarkers(nil); got != nil {
				t.Fatalf("nil completions: %v", got)
			}
			if got := c.GetHKTMarkerAtNode(file.AsNode()); got != checker.HKTMarkerNone {
				t.Fatalf("non-identifier marker: %v", got)
			}
			tokens := f.l.collectSemanticTokens(t.Context(), c, file, f.l.program)
			for name, want := range map[string]checker.HKTMarkerKind{
				"kind": checker.HKTMarkerKindConstraint, "out": checker.HKTMarkerOut,
				"in": checker.HKTMarkerIn, "inout": checker.HKTMarkerInOut,
				"wrapped": checker.HKTMarkerPlaceholder, "hole": checker.HKTMarkerPlaceholder,
				"forall": checker.HKTMarkerForall, "partial": checker.HKTMarkerPlaceholder,
				"abstractForall": checker.HKTMarkerForall, "abstractHole": checker.HKTMarkerPlaceholder,
				"importPartialForall": checker.HKTMarkerForall, "importPartialHole": checker.HKTMarkerPlaceholder,
				"classForall": checker.HKTMarkerForall, "classHole": checker.HKTMarkerPlaceholder,
				"defaultForall": checker.HKTMarkerForall, "defaultHole": checker.HKTMarkerPlaceholder,
				"callForall": checker.HKTMarkerForall, "callHole": checker.HKTMarkerPlaceholder,
				"newForall": checker.HKTMarkerForall, "newHole": checker.HKTMarkerPlaceholder,
				"derivedForall": checker.HKTMarkerForall, "derivedHole": checker.HKTMarkerPlaceholder,
				"nullableForall": checker.HKTMarkerForall, "nullableHole": checker.HKTMarkerPlaceholder,
				"optionalForall": checker.HKTMarkerForall, "optionalHole": checker.HKTMarkerPlaceholder,
				"optionalOrdinaryForall": checker.HKTMarkerNone, "optionalOrdinaryHole": checker.HKTMarkerNone,
				"nonGenericForall": checker.HKTMarkerNone, "nonGenericHole": checker.HKTMarkerNone,
				"overloadForall": checker.HKTMarkerForall, "overloadHole": checker.HKTMarkerPlaceholder,
				"ordinaryOverloadForall": checker.HKTMarkerNone, "ordinaryOverloadHole": checker.HKTMarkerNone,
				"heritageForall": checker.HKTMarkerForall, "heritageHole": checker.HKTMarkerPlaceholder,
				"importForall": checker.HKTMarkerForall, "importHole": checker.HKTMarkerPlaceholder,
				"nestedHole": checker.HKTMarkerPlaceholder, "contextHole": checker.HKTMarkerPlaceholder,
				"bare": checker.HKTMarkerNone, "arity": checker.HKTMarkerNone,
				"arityHole": checker.HKTMarkerNone, "nestedWrapped": checker.HKTMarkerNone,
				"directForall": checker.HKTMarkerNone, "directHole": checker.HKTMarkerNone,
				"ordinaryForall": checker.HKTMarkerNone, "ordinaryHole": checker.HKTMarkerNone,
				"shadowKind": checker.HKTMarkerNone, "shadowKindHole": checker.HKTMarkerNone,
				"shadowOut": checker.HKTMarkerNone, "shadowIn": checker.HKTMarkerNone,
				"shadowInOut": checker.HKTMarkerNone, "shadowWrapped": checker.HKTMarkerNone,
				"shadowForall": checker.HKTMarkerNone,
			} {
				if enabled != core.TSTrue {
					want = checker.HKTMarkerNone
				}
				node := astnav.GetTokenAtPosition(file, f.markers[name].pos)
				if got := c.GetHKTMarkerAtNode(node); got != want {
					t.Errorf("marker %s: got %v, want %v", name, got, want)
				}
				index := slices.IndexFunc(tokens, func(token semanticToken) bool { return token.node == node })
				if want != checker.HKTMarkerNone {
					wantType := tokenTypeKeyword
					if want == checker.HKTMarkerKindConstraint {
						wantType = tokenTypeType
					} else if want == checker.HKTMarkerPlaceholder {
						wantType = tokenTypeTypeParameter
					}
					if index < 0 {
						t.Errorf("missing semantic token %s", name)
					} else if token := tokens[index]; token.tokenType != wantType || token.tokenModifier != 0 {
						t.Errorf("semantic token %s: got %v modifiers %v, want %v", name, token.tokenType, token.tokenModifier, wantType)
					}
				} else if index >= 0 && (tokens[index].tokenType == tokenTypeKeyword || tokens[index].tokenType == tokenTypeTypeParameter) {
					t.Errorf("unexpected marker token %s: %v", name, tokens[index].tokenType)
				}
				for _, vs := range []bool{false, true} {
					info := getQuickInfoAndDeclarationAtLocation(c, c.GetSymbolAtLocation(node), node, nil, vs, getMeaningFromLocation(node))
					got := info.displayParts.String()
					if want != checker.HKTMarkerNone {
						expected := newDisplayPartsWriter(false)
						writeHKTMarkerQuickInfo(expected, want)
						if got != expected.String() {
							t.Errorf("hover %s (VS %v): got %q, want %q", name, vs, got, expected.String())
						}
					} else if strings.Contains(got, "(kind variance)") || strings.Contains(got, "(type constructor kind)") || strings.Contains(got, "(quantified type parameter)") || strings.Contains(got, "(type placeholder)") {
						t.Errorf("unexpected marker hover %s: %q", name, got)
					}
				}
			}
			for name, want := range map[string][]checker.HKTMarkerKind{
				"root":          {checker.HKTMarkerKindConstraint},
				"slot":          {checker.HKTMarkerOut, checker.HKTMarkerIn, checker.HKTMarkerInOut, checker.HKTMarkerPlaceholder},
				"partialSlot":   {checker.HKTMarkerPlaceholder, checker.HKTMarkerForall},
				"defaultForall": {checker.HKTMarkerPlaceholder, checker.HKTMarkerForall},
				"callForall":    {checker.HKTMarkerPlaceholder, checker.HKTMarkerForall},
				"newForall":     {checker.HKTMarkerPlaceholder, checker.HKTMarkerForall},
				"directSlot":    nil, "notKind": nil, "wrapped": nil,
				"ordinaryHole": nil, "directForall": nil,
				"shadowKind": nil, "shadowWrapped": nil,
				"shadowForall": {checker.HKTMarkerPlaceholder},
			} {
				if enabled != core.TSTrue {
					want = nil
				}
				node := astnav.GetTokenAtPosition(file, f.markers[name].pos)
				if got := c.GetHKTCompletionMarkers(node); !slices.Equal(got, want) {
					t.Errorf("completions %s: got %v, want %v", name, got, want)
				}
			}
		})
	}
}

func TestHigherKindedTypesCompletionQueries(t *testing.T) {
	t.Parallel()
	kind := []checker.HKTMarkerKind{checker.HKTMarkerKindConstraint}
	slots := []checker.HKTMarkerKind{checker.HKTMarkerOut, checker.HKTMarkerIn, checker.HKTMarkerInOut, checker.HKTMarkerPlaceholder}
	partial := []checker.HKTMarkerKind{checker.HKTMarkerPlaceholder, checker.HKTMarkerForall}
	for _, test := range []struct {
		name, code string
		want       []checker.HKTMarkerKind
	}{
		{"root", `interface X<F extends /*cursor*/> {}`, kind},
		{"prefix", `interface X<F extends Ki/*cursor*/> {}`, kind},
		{"kind", `interface X<F extends Kind</*cursor*/>> {}`, slots},
		{"kindPrefix", `interface X<F extends Kind<Ou/*cursor*/>> {}`, slots},
		{"kindComma", `interface X<F extends Kind<_, /*cursor*/>> {}`, slots},
		{"wrapper", `interface X<F extends Kind<Out</*cursor*/>>> {}`, nil},
		{"nonKind", `interface X<F extends Array</*cursor*/>> {}`, nil},
		{"ordinary", `const x: /*cursor*/`, nil},
		{"outer", `type X = Monad</*cursor*/>;`, nil},
		{"outerCall", `use</*cursor*/>();`, nil},
		{"outerNew", `new Factory</*cursor*/>();`, nil},
		{"outerDefault", `type X<F extends Kind<_> = /*cursor*/> = F;`, nil},
		{"partial", `type X = Monad<Either</*cursor*/, _>>;`, partial},
		{"partialComma", `type X = Monad<Either<string, /*cursor*/>>;`, partial},
		{"default", `type X<F extends Kind<_> = Either</*cursor*/, _>> = F;`, partial},
		{"call", `use<Either</*cursor*/, _>>();`, partial},
		{"new", `new Factory<Either</*cursor*/, _>>();`, partial},
		{"derived", `class Base<T> {} class Derived<F extends Kind<_>> extends Base<string> {} new Derived<Either</*cursor*/, _>>();`, partial},
		{"nullableDerived", `class Base<T> {} class Derived<F extends Kind<_>> extends Base<string> {} declare const C: typeof Derived | undefined; new C<Either</*cursor*/, _>>();`, partial},
		{"optionalCall", `declare const optional: typeof use | undefined; optional?.<Either</*cursor*/, _>>();`, partial},
		{"ordinaryDerived", `class Base<F extends Kind<_>> {} class Derived<T> extends Base<Either<string, _>> {} new Derived<Either</*cursor*/, _>>();`, nil},
		{"nonGenericDerived", `class Base<F extends Kind<_>> {} class Derived extends Base<Either<string, _>> {} new Derived<Either</*cursor*/, _>>();`, nil},
		{"overloadedCall", `declare function overloaded<T>(kind: "ordinary"): void; declare function overloaded<F extends Kind<_>>(kind: "constructor"): void; overloaded<Either</*cursor*/, _>>("constructor");`, partial},
		{"ordinaryOverloadedCall", `declare function overloaded<T>(kind: "ordinary"): void; declare function overloaded<F extends Kind<_>>(kind: "constructor"): void; overloaded<Either</*cursor*/, _>>("ordinary");`, nil},
		{"heritage", `interface X extends Monad<Either</*cursor*/, _>> {}`, partial},
		{"classHeritage", `class X extends Factory<Either</*cursor*/, _>> {}`, partial},
		{"abstract", `type X<F extends Kind<_, _>> = Monad<F</*cursor*/, _>>;`, partial},
		{"partialImport", `type X = Monad<import("./types").Either</*cursor*/, _>>;`, partial},
		{"import", `type X = import("./types").Monad<Either</*cursor*/, _>>;`, partial},
		{"nestedConstructor", `type X = Monad<Higher</*cursor*/, _>>;`, nil},
		{"nestedPartial", `type X = Monad<Higher<Either</*cursor*/, _>, _>>;`, partial},
		{"shadowKind", `type Kind<T> = T; interface X<F extends /*cursor*/> {}`, nil},
		{"shadowWrappers", `type Out<T> = T; type In<T> = T; type InOut<T> = T; interface X<F extends Kind</*cursor*/>> {}`, []checker.HKTMarkerKind{checker.HKTMarkerPlaceholder}},
		{"shadowForall", `type Forall = string; type X = Monad<Either</*cursor*/, _>>;`, []checker.HKTMarkerKind{checker.HKTMarkerPlaceholder}},
		{"importedKind", `import type { Kind } from "./markers"; interface X<F extends /*cursor*/> {}`, nil},
		{"importedWrappers", `import type { Out, In, InOut } from "./markers"; interface X<F extends Kind</*cursor*/>> {}`, []checker.HKTMarkerKind{checker.HKTMarkerPlaceholder}},
		{"importedForall", `import type { Forall } from "./markers"; type X = Monad<Either</*cursor*/, _>>;`, []checker.HKTMarkerKind{checker.HKTMarkerPlaceholder}},
	} {
		for _, enabled := range []core.Tristate{core.TSTrue, core.TSFalse, core.TSUnknown} {
			t.Run(test.name+"/"+enabled.String(), func(t *testing.T) {
				t.Parallel()
				wantMarkers := test.want
				if enabled != core.TSTrue {
					wantMarkers = nil
				}
				f := newNavigationFixture(t, map[string]string{"/main.ts": `
interface Either<E, A> {}
interface Monad<F extends Kind<_>> {}
interface Higher<F extends Kind<_>, A> {}
declare function use<F extends Kind<_>>(): void;
declare class Factory<F extends Kind<_>> {}
` + test.code, "/types.ts": `export interface Monad<F extends Kind<_>> {} export interface Either<E, A> {}`, "/markers.ts": `export type Kind<T> = T; export type Out<T> = T; export type In<T> = T; export type InOut<T> = T; export type Forall = string;`}, &core.CompilerOptions{ExperimentalHigherKindedTypes: enabled})
				file := f.markers["cursor"].file
				c, release := f.l.program.GetTypeCheckerForFile(t.Context(), file)
				node, _ := getRelevantTokens(f.markers["cursor"].pos, file)
				if got := c.GetHKTCompletionMarkers(node); !slices.Equal(got, wantMarkers) {
					t.Errorf("got %v, want %v (context %s, parent %s)", got, wantMarkers, node.Kind, node.Parent.Kind)
				}
				release()
				f.l.activeConfig.IncludeCompletionsForModuleExports = core.TSFalse
				pos, _ := f.l.converters.ToLSPPosition(file, core.TextPos(f.markers["cursor"].pos))
				response, err := f.l.ProvideCompletion(t.Context(), lsconv.FileNameToDocumentURI(file.FileName()), pos, nil)
				if err != nil {
					t.Fatal(err)
				}
				for marker, label := range map[checker.HKTMarkerKind]string{
					checker.HKTMarkerKindConstraint: "Kind", checker.HKTMarkerOut: "Out", checker.HKTMarkerIn: "In",
					checker.HKTMarkerInOut: "InOut", checker.HKTMarkerForall: "Forall", checker.HKTMarkerPlaceholder: "_",
				} {
					kind := lsproto.CompletionItemKindKeyword
					if marker == checker.HKTMarkerKindConstraint || marker == checker.HKTMarkerPlaceholder {
						kind = lsproto.CompletionItemKindTypeParameter
					}
					count := 0
					if response.List != nil {
						for _, item := range response.List.Items {
							if item.Label == label && item.Kind != nil && *item.Kind == kind {
								count++
							}
						}
					}
					want := 0
					if slices.Contains(wantMarkers, marker) {
						want = 1
					}
					if count != want {
						t.Errorf("completion %s: got %d items, want %d", label, count, want)
					}
				}
			})
		}
	}
}

func TestHigherKindedTypesCompletionDeduplication(t *testing.T) {
	t.Parallel()
	f := newNavigationFixture(t, map[string]string{"/main.ts": `type _ = string; interface X<F extends Kind</*cursor*/>> {}`}, &core.CompilerOptions{ExperimentalHigherKindedTypes: core.TSTrue})
	f.l.activeConfig.IncludeCompletionsForModuleExports = core.TSFalse
	marker := f.markers["cursor"]
	pos, _ := f.l.converters.ToLSPPosition(marker.file, core.TextPos(marker.pos))
	response, err := f.l.ProvideCompletion(t.Context(), lsconv.FileNameToDocumentURI(marker.file.FileName()), pos, nil)
	if err != nil || response.List == nil {
		t.Fatalf("completion list: %v", err)
	}
	for _, label := range []string{"Out", "In", "InOut", "_"} {
		count := 0
		for _, item := range response.List.Items {
			if item.Label == label {
				count++
			}
		}
		if count != 1 {
			t.Errorf("completion %s: got %d items, want 1", label, count)
		}
	}
}

func TestHigherKindedTypesDisplayHelpers(t *testing.T) {
	t.Parallel()
	f := newNavigationFixture(t, map[string]string{"/main.ts": `interface X</*param*/F extends Kind<Out<_>, In<_>, _>> {}`}, &core.CompilerOptions{ExperimentalHigherKindedTypes: core.TSTrue})
	c, release := f.l.program.GetTypeCheckerForFile(t.Context(), f.markers["param"].file)
	defer release()
	kps := c.GetKindParametersOfTypeParameter(c.GetTypeAtLocation(f.node("param")))
	for _, vs := range []bool{false, true} {
		dpw := newDisplayPartsWriter(vs)
		writeKindConstraint(c, dpw, func(*checker.Type, *ast.Node, checker.TypeFormatFlags) { t.Fatal("unexpected constraint") }, kps, typeFormatFlags)
		if got, want := dpw.String(), " extends Kind<Out<_>, In<_>, _>"; got != want {
			t.Errorf("constraint: got %q, want %q", got, want)
		}
		if !vs && len(dpw.GetRuns()) != 0 {
			t.Error("plain writer produced classified runs")
		}
		if vs {
			for text, want := range map[string]lsproto.ClassificationTypeName{
				"Kind": lsproto.ClassificationTypeNameInterfaceName,
				"Out":  lsproto.ClassificationTypeNameKeyword, "In": lsproto.ClassificationTypeNameKeyword,
				"_": lsproto.ClassificationTypeNameTypeParameterName,
			} {
				found := false
				for _, run := range dpw.GetRuns() {
					if run.Text == text {
						found = true
						if run.ClassificationTypeName != string(want) {
							t.Errorf("classification %s: got %q, want %q", text, run.ClassificationTypeName, want)
						}
					}
				}
				if !found {
					t.Errorf("missing classified run %s", text)
				}
			}
		}
	}
	for marker, want := range map[checker.HKTMarkerKind]string{
		checker.HKTMarkerKindConstraint: "(type constructor kind) Kind",
		checker.HKTMarkerOut:            "(kind variance) Out", checker.HKTMarkerIn: "(kind variance) In",
		checker.HKTMarkerInOut: "(kind variance) InOut", checker.HKTMarkerForall: "(quantified type parameter) Forall",
		checker.HKTMarkerPlaceholder: "(type placeholder) _",
	} {
		for _, vs := range []bool{false, true} {
			dpw := newDisplayPartsWriter(vs)
			if !writeHKTMarkerQuickInfo(dpw, marker) || dpw.String() != want {
				t.Errorf("quick info %v: got %q, want %q", marker, dpw.String(), want)
			}
		}
	}
	if writeHKTMarkerQuickInfo(newDisplayPartsWriter(false), checker.HKTMarkerNone) {
		t.Error("unexpected quick info for no marker")
	}
	items := getHKTCompletionItems(c, f.node("param").Parent.AsTypeParameterDeclaration().Constraint.TypeArguments()[0])
	for i, label := range []string{"Out", "In", "InOut", "_"} {
		if len(items) != 4 {
			t.Fatalf("got %d completion items, want 4", len(items))
		}
		wantKind := lsproto.CompletionItemKindKeyword
		if label == "_" {
			wantKind = lsproto.CompletionItemKindTypeParameter
		}
		if item := items[i]; item.Label != label || item.Kind == nil || *item.Kind != wantKind || item.SortText == nil || *item.SortText != string(SortTextLocationPriority) {
			t.Errorf("completion %s: %+v", label, item)
		}
	}
}

func TestHigherKindedTypesImportedMarkers(t *testing.T) {
	t.Parallel()
	f := newNavigationFixture(t, map[string]string{
		"/main.ts": `
import type { Out, In, InOut, Forall, _ } from "./markers";
interface K<F extends Kind</*out*/Out</*wrapped*/_>, /*in*/In<_>, /*inout*/InOut<_>, /*hole*/_>> {}
interface Either<E, A> {}
interface Monad<F extends Kind<_>> {}
type T = Monad<Either</*forall*/Forall, _>>;
`,
		"/kind.ts":    `import type { Kind } from "./markers"; interface K<F extends /*kind*/Kind<_>> {}`,
		"/markers.ts": `export type Kind<T> = T; export type Out<T> = T[]; export type In<T> = T[]; export type InOut<T> = T[]; export type Forall = string; export type _ = string;`,
	}, &core.CompilerOptions{ExperimentalHigherKindedTypes: core.TSTrue})
	for _, name := range []string{"kind", "out", "in", "inout", "forall", "wrapped", "hole"} {
		marker := f.markers[name]
		node := f.node(name)
		c, release := f.l.program.GetTypeCheckerForFile(t.Context(), marker.file)
		want := checker.HKTMarkerNone
		if name == "hole" {
			want = checker.HKTMarkerPlaceholder
		}
		if got := c.GetHKTMarkerAtNode(node); got != want {
			t.Errorf("imported marker %s: got %v, want %v", name, got, want)
		}
		tokens := f.l.collectSemanticTokens(t.Context(), c, marker.file, f.l.program)
		index := slices.IndexFunc(tokens, func(token semanticToken) bool { return token.node == node })
		wantToken := tokenTypeType
		if name == "hole" {
			wantToken = tokenTypeTypeParameter
		}
		if index < 0 || tokens[index].tokenType != wantToken {
			t.Errorf("imported token %s: want %v, got index %d in %v", name, wantToken, index, tokens)
		}
		release()
		pos, _ := f.l.converters.ToLSPPosition(marker.file, core.TextPos(marker.pos))
		response, err := f.l.ProvideHover(t.Context(), &lsproto.HoverParams{TextDocument: lsproto.TextDocumentIdentifier{Uri: lsconv.FileNameToDocumentURI(marker.file.FileName())}, Position: pos})
		if err != nil || response.Hover == nil {
			t.Fatalf("imported hover %s: %v", name, err)
		}
		got := response.Hover.Contents.MarkupContent.Value
		if name == "hole" {
			if !strings.Contains(got, "(type placeholder) _") {
				t.Errorf("context-only imported _: %q", got)
			}
		} else if !strings.Contains(got, "type "+node.Text()) || strings.Contains(got, "unresolved") {
			t.Errorf("expected user type hover %s: %q", name, got)
		}
	}
}

func TestHigherKindedTypesPublicHover(t *testing.T) {
	t.Parallel()
	f := newNavigationFixture(t, map[string]string{"/main.ts": `
interface K</*param*/F extends /*kind*/Kind</*out*/Out</*hole*/_>, /*in*/In<_>, /*inout*/InOut<_>>> {}
interface Either<E, A> {}
interface Monad<F extends Kind<_>> {}
type T<F extends Kind<_> = Either</*forall*/Forall, _>> = F;
declare function use<F extends Kind<_>>(): void;
use<Either</*call*/Forall, _>>();
declare class Factory<F extends Kind<_>> {}
new Factory<Either</*new*/Forall, _>>();
`}, &core.CompilerOptions{ExperimentalHigherKindedTypes: core.TSTrue})
	for _, vs := range []bool{false, true} {
		ctx := lsproto.WithClientCapabilities(t.Context(), &lsproto.ResolvedClientCapabilities{VSSupportsVisualStudioExtensions: vs})
		for name, want := range map[string]string{
			"param": "(type parameter) F extends Kind<Out<_>, In<_>, _>",
			"kind":  "(type constructor kind) Kind", "out": "(kind variance) Out",
			"in": "(kind variance) In", "inout": "(kind variance) InOut",
			"hole": "(type placeholder) _", "forall": "(quantified type parameter) Forall",
			"call": "(quantified type parameter) Forall", "new": "(quantified type parameter) Forall",
		} {
			marker := f.markers[name]
			pos, _ := f.l.converters.ToLSPPosition(marker.file, core.TextPos(marker.pos))
			response, err := f.l.ProvideHover(ctx, &lsproto.HoverParams{TextDocument: lsproto.TextDocumentIdentifier{Uri: lsconv.FileNameToDocumentURI(marker.file.FileName())}, Position: pos})
			if err != nil || response.Hover == nil {
				t.Fatalf("hover %s: %v", name, err)
			}
			if got := response.Hover.Contents.MarkupContent.Value; !strings.Contains(got, want) {
				t.Errorf("hover %s: got %q, want %q", name, got, want)
			}
			if vs != (response.Hover.VSRawContent != nil) {
				t.Errorf("hover %s: VS raw content presence does not match capability %v", name, vs)
			}
			if vs && name == "param" {
				var runs []*lsproto.VSClassifiedTextRun
				var collect func(*lsproto.VSContainerElement)
				collect = func(container *lsproto.VSContainerElement) {
					for _, element := range container.Elements {
						if element.ClassifiedTextElement != nil {
							runs = append(runs, element.ClassifiedTextElement.Runs...)
						}
						if element.ContainerElement != nil {
							collect(element.ContainerElement)
						}
					}
				}
				if response.Hover.VSRawContent == nil {
					t.Fatal("missing VS hover content")
				}
				collect(response.Hover.VSRawContent)
				for text, classification := range map[string]lsproto.ClassificationTypeName{
					"Kind": lsproto.ClassificationTypeNameInterfaceName, "Out": lsproto.ClassificationTypeNameKeyword,
					"In": lsproto.ClassificationTypeNameKeyword, "_": lsproto.ClassificationTypeNameTypeParameterName,
				} {
					if !slices.ContainsFunc(runs, func(run *lsproto.VSClassifiedTextRun) bool {
						return run.Text == text && run.ClassificationTypeName == string(classification)
					}) {
						t.Errorf("missing VS hover classification %s as %s", text, classification)
					}
				}
			}
		}
	}
}

func TestHigherKindedTypesSignatureHelpAndInlayHints(t *testing.T) {
	t.Parallel()
	f := newNavigationFixture(t, map[string]string{"/main.ts": `
interface Box<A> { value: A }
interface Either<E, A> { error: E; value: A }
interface Monad<F extends Kind<_>> { pure<A>(a: A): F<A> }
declare const instance: Monad<Either<Forall, _>>;
declare function use<F extends Kind<Out<_>> = Box>(value: F<number>): F<number>;
use</*typeCall*/Box>({ value: 1 });
use(/*valueCall*/{ value: 1 });
const fn/*fn*/ = use;
const partial/*partial*/ = instance;
function deferred<F extends Kind<Out<_>>>(value: F<string>) {
    const result/*result*/ = value;
    return result;
}
`}, &core.CompilerOptions{ExperimentalHigherKindedTypes: core.TSTrue})
	file := f.markers["typeCall"].file
	uri := lsconv.FileNameToDocumentURI(file.FileName())
	for name, want := range map[string]struct{ label, parameter string }{
		"typeCall":  {"use<F extends Kind<Out<_>> = Box>(value: Box<number>): Box<number>", "F extends Kind<Out<_>> = Box"},
		"valueCall": {"use(value: Box<number>): Box<number>", "value: Box<number>"},
	} {
		pos, _ := f.l.converters.ToLSPPosition(file, core.TextPos(f.markers[name].pos))
		response, err := f.l.ProvideSignatureHelp(t.Context(), uri, pos, nil)
		if err != nil || response.SignatureHelp == nil || len(response.SignatureHelp.Signatures) == 0 {
			t.Fatalf("signature %s: %v", name, err)
		}
		sig := response.SignatureHelp.Signatures[0]
		if sig.Label != want.label {
			t.Errorf("signature %s: %q", name, sig.Label)
		}
		if sig.Parameters == nil || len(*sig.Parameters) == 0 {
			t.Fatalf("signature %s: missing parameters", name)
		}
		label := (*sig.Parameters)[0].Label
		var got string
		if label.String != nil {
			got = *label.String
		} else if label.Tuple != nil {
			got = sig.Label[label.Tuple[0]:label.Tuple[1]]
		}
		if got != want.parameter {
			t.Errorf("signature parameter %s: got %q, want %q", name, got, want.parameter)
		}
	}
	f.l.activeConfig.InlayHintsPreferences.IncludeInlayVariableTypeHints = core.TSTrue
	end, _ := f.l.converters.ToLSPPosition(file, core.TextPos(len(file.Text())))
	response, err := f.l.ProvideInlayHint(t.Context(), &lsproto.InlayHintParams{TextDocument: lsproto.TextDocumentIdentifier{Uri: uri}, Range: lsproto.Range{End: end}})
	if err != nil || response.InlayHints == nil {
		t.Fatalf("inlay hints: %v", err)
	}
	for name, want := range map[string]string{
		"fn":      ": <F extends Kind<Out<_>> = Box>(value: F<number>) => F<number>",
		"partial": ": Monad<Either<Forall,_>>", "result": ": F<string>",
	} {
		pos, _ := f.l.converters.ToLSPPosition(file, core.TextPos(f.markers[name].pos))
		found := false
		for _, hint := range *response.InlayHints {
			if hint.Position != pos {
				continue
			}
			found = true
			var got strings.Builder
			if hint.Label.String != nil {
				got.WriteString(*hint.Label.String)
			} else if hint.Label.InlayHintLabelParts != nil {
				for _, part := range *hint.Label.InlayHintLabelParts {
					got.WriteString(part.Value)
				}
			}
			if got.String() != want {
				t.Errorf("inlay %s: got %q, want %q", name, got.String(), want)
			}
		}
		if !found {
			t.Errorf("missing inlay hint %s", name)
		}
	}
}

func TestHigherKindedTypes(t *testing.T) {
	t.Parallel()
	f := newNavigationFixture(t, map[string]string{"/main.ts": `
interface /*decl*/Kinds<F extends Kind<_>, G extends Kind<_, _>, /*param*/H extends Kind<string>> {}
interface /*variance*/Variance<F extends Kind<Out<_>>, G extends Kind<In<_>>, H extends Kind<Out<number>>, I extends Kind<InOut<_>>> {}
function choose<F extends Kind<Out<_>>>(a: F<string>, b: F<number>, flag: boolean) {
    const /*union*/result = flag ? a : b;
    return result;
}
declare function use<F extends Kind<_>>(value: F<number>): void;
interface Box<A> { value: A }
interface Either<E, A> { error: E; value: A }
interface Monad<F extends Kind<_>> { pure<A>(a: A): F<A>; flatMap<A, B>(a: F<A>, f: (a: A) => F<B>): F<B> }
interface IO<R, E, A> { env: R; error: E; value: A }
interface MonadExcept<F extends Kind<_, _>> extends Monad<F<Forall, _>> {}
declare const io: MonadExcept<IO<Forall, _, _>>;
io./*flatMap*/flatMap;
interface Runner<F extends Kind<_>> { run<E>(input: F<E>): E }
declare const runner: Runner<Either<Forall, _>>;
runner./*run*/run;
interface /*bound*/Bound<T extends Monad<Either<Forall, _>>> {}
declare const /*instance*/instance: Monad<Either<Forall, _>>;
use</*call*/Box>({ value: 1 });
`}, &core.CompilerOptions{ExperimentalHigherKindedTypes: core.TSTrue})
	file := f.markers["decl"].file
	if ds := f.l.program.GetSyntacticDiagnostics(t.Context(), file); len(ds) != 0 {
		t.Fatalf("syntax diagnostics: %v", ds)
	}
	uri := lsconv.FileNameToDocumentURI(file.FileName())
	position := func(name string) lsproto.Position {
		pos, _ := f.l.converters.ToLSPPosition(file, core.TextPos(f.markers[name].pos))
		return pos
	}
	for name, want := range map[string]string{
		"decl":     "Kinds<F extends Kind<_>, G extends Kind<_, _>, H extends Kind<string>>",
		"param":    "(type parameter) H extends Kind<string>",
		"variance": "Variance<F extends Kind<Out<_>>, G extends Kind<In<_>>, H extends Kind<Out<number>>, I extends Kind<_>>",
		"union":    "const result: F<string | number>",
		"flatMap":  "flatMap<R, Forall, A, B>(a: IO<R, Forall, A>, f: (a: A) => IO<R, Forall, B>): IO<R, Forall, B>",
		"run":      "run<E, E_1>(input: Either<E, E_1>): E_1",
		"bound":    "T extends Monad<Either<Forall, _>>",
		"instance": "const instance: Monad<Either<Forall, _>>",
	} {
		response, err := f.l.ProvideHover(t.Context(), &lsproto.HoverParams{
			TextDocument: lsproto.TextDocumentIdentifier{Uri: uri}, Position: position(name),
		})
		if err != nil || response.Hover == nil {
			t.Fatalf("hover at %s: %v", name, err)
		}
		if got := response.Hover.Contents.MarkupContent.Value; !strings.Contains(got, want) {
			t.Errorf("hover at %s: got %q, want %q", name, got, want)
		}
	}
	response, err := f.l.ProvideSignatureHelp(t.Context(), uri, position("call"), nil)
	if err != nil || response.SignatureHelp == nil || len(response.SignatureHelp.Signatures) == 0 {
		t.Fatalf("missing signature help: %v", err)
	}
	if got := response.SignatureHelp.Signatures[0].Label; !strings.Contains(got, "use<F extends Kind<_>>") {
		t.Errorf("signature help: %q", got)
	}
}

func TestHigherKindedTypesDiagnosticsAfterDeclarationAndHover(t *testing.T) {
	t.Parallel()
	f := newNavigationFixture(t, map[string]string{"/main.ts": `
export type Either<E, A> = { _tag: "Left"; left: E } | { _tag: "Right"; right: A };
export interface Functor<F extends Kind<_>> {
	map<A, B>(fa: F<A>, f: (a: A) => B): F<B>;
}
export type EitherT<F extends Kind<_>, E, A> = F<Either<E, A>>;

export function /*fn*/bimap<F extends Kind<_>>(F: Functor<F>) {
	return <E, A, E1, B>(f: (e: E) => E1, g: (a: A) => B): ((self: EitherT<F, E, A>) => EitherT<F, E1, B>) =>
		(self) => F.map(self, (e): Either<E1, B> => e._tag === "Left" ? { _tag: "Left", left: f(e.left) } : { _tag: "Right", right: g(e.right) });
}

export type Box<A> = { value: A };
export function /*bareDefault*/boxIdentity() {
	return <F extends Kind<_> = Box>(x: F<number>): F<number> => x;
}
export function /*partialDefault*/eitherIdentity() {
	return <F extends Kind<_> = Either<string, _>>(x: F<number>): F<number> => x;
}

export function /*partial*/wrap<E>() {
	return <A>(x: EitherT<Either<E, _>, E, A>): EitherT<Either<E, _>, E, A> => x;
}
`}, &core.CompilerOptions{
		ExperimentalHigherKindedTypes: core.TSTrue,
		Declaration:                   core.TSTrue,
		Strict:                        core.TSTrue,
	})
	file := f.markers["fn"].file
	uri := lsconv.FileNameToDocumentURI(file.FileName())
	assertNoDiagnostics := func(stage string) {
		t.Helper()
		resp, err := f.l.ProvideDiagnostics(t.Context(), uri)
		if err != nil {
			t.Fatalf("%s: ProvideDiagnostics error: %v", stage, err)
		}
		if items := resp.FullDocumentDiagnosticReport.Items; len(items) != 0 {
			for _, item := range items {
				t.Logf("%s: %s", stage, item.AsString())
			}
			t.Fatalf("%s: expected 0 diagnostics, got %d", stage, len(items))
		}
	}
	assertNoDiagnostics("initial")
	assertNoDiagnostics("after declaration emit")

	for _, name := range []string{"fn", "partial", "bareDefault", "partialDefault"} {
		pos, _ := f.l.converters.ToLSPPosition(file, core.TextPos(f.markers[name].pos))
		hover, err := f.l.ProvideHover(t.Context(), &lsproto.HoverParams{
			TextDocument: lsproto.TextDocumentIdentifier{Uri: uri},
			Position:     pos,
		})
		if err != nil || hover.Hover == nil {
			t.Fatalf("hover at %s: %v", name, err)
		}
	}
	assertNoDiagnostics("after hover")
}
