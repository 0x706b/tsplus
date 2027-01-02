package parser_test

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
)

func neoscriptParse(text string, kind core.ScriptKind) *ast.SourceFile {
	return parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/annotations.ts"}, text, kind)
}

func neoscriptCodes(diagnostics []*ast.Diagnostic) []int32 {
	codes := make([]int32, len(diagnostics))
	for i, diagnostic := range diagnostics {
		codes[i] = diagnostic.Code()
	}
	slices.Sort(codes)
	return codes
}

func TestNeoscriptAnnotationGrammar(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		tag          string
		kind         neoscript.AnnotationKind
		target, name string
	}{
		{"fluent Box map 2junk surplus", neoscript.AnnotationFluent, "Box", "map"},
		{"pipeable Box map", neoscript.AnnotationPipeable, "Box", "map"},
		{"operator Box arbitrary", neoscript.AnnotationOperator, "Box", "arbitrary"},
		{"pipeable-operator Box +", neoscript.AnnotationPipeableOperator, "Box", "+"},
		{"static Box make", neoscript.AnnotationStatic, "Box", "make"},
		{"getter Box value", neoscript.AnnotationGetter, "Box", "value"},
		{"unify Box", neoscript.AnnotationUnifier, "Box", ""},
		{"index Box", neoscript.AnnotationIndexer, "Box", ""},
		{"pipeable-index Box", neoscript.AnnotationPipeableIndexer, "Box", ""},
		{"macro identity extra", neoscript.AnnotationMacro, "identity", "identity"},
		{"derive", neoscript.AnnotationDerive, "", ""},
		{"tailRec", neoscript.AnnotationTailRec, "", ""},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			t.Parallel()

			text := "/** @@ " + tc.tag + " */ export function operation() {}"
			file := neoscriptParse(text, core.ScriptKindTS)
			records, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
			if len(diags) != 0 || len(records) != 1 {
				t.Fatalf("records=%+v diagnostics=%v", records, neoscriptCodes(diags))
			}
			r := records[0]
			if r.Kind != tc.kind || r.Target != tc.target || r.Name != tc.name || r.Payload != tc.tag || r.Declaration != file.Statements.Nodes[0] {
				t.Fatalf("record=%+v", r)
			}
			if !strings.HasPrefix(text[r.Span.Pos():r.Span.End()], "@@") {
				t.Fatalf("bad span: %+v", r.Span)
			}
		})
	}
}

func TestNeoscriptPriorityCompatibility(t *testing.T) {
	t.Parallel()

	// Expected values also verified against the pinned source parser.
	for _, tc := range []struct {
		priority string
		want     float64
		valid    bool
	}{
		{"", 0, true},
		{"-2", 0, true},
		{"-Infinity", 0, true},
		{"Infinity", math.Inf(1), true},
		{"+InfinitySuffix", math.Inf(1), true},
		{"2junk", 2, true},
		{".5e2tail", 50, true},
		{"2.5e+oops", 2.5, true},
		{"1e9999", math.Inf(1), true},
		{"0x10", 0, true},
		{"NaN", 0, false},
		{"garbage", 0, false},
		{".e2", 0, false},
		{" 2", 0, true},
		{"\t2", 2, true},
	} {
		t.Run(tc.priority, func(t *testing.T) {
			t.Parallel()

			file := neoscriptParse("/** @@ fluent Box map "+tc.priority+" */ export const op = 1;", core.ScriptKindTS)
			records, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
			if tc.valid {
				if len(diags) != 0 || len(records) != 1 || records[0].Priority != tc.want {
					t.Fatalf("records=%+v diagnostics=%v", records, neoscriptCodes(diags))
				}
			} else if !slices.Equal(neoscriptCodes(diags), []int32{50007}) || len(records) != 0 {
				t.Fatalf("records=%+v diagnostics=%v", records, neoscriptCodes(diags))
			}
		})
	}
}

func TestNeoscriptMalformedAnnotations(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		tag, declaration string
		code             int32
	}{
		{"fluent", "function f() {}", 50007},
		{"fluent  Box map", "const f = 0;", 50007},
		{"fluent\tBox map", "function f() {}", 0},
		{"static Box", "class C {}", 50006},
		{"pipeable Box", "const f = 0;", 50017},
		{"getter", "function f() {}", 50008},
		{"operator", "function f() {}", 50009},
		{"pipeable-operator", "function f() {}", 50009},
		{"type", "interface T {}", 50010},
		{"companion", "type T = {};", 50013},
		{"no-inherit", "class C {}", 50024},
		{"derive", "class C {}", 50023},
		{"derive structural", "interface T {}", 50023},
		{"derive structural", "type T = {};", 50023},
		{"derive nominal", "type T = {};", 0},
		{"unify", "function f() {}", 50011},
		{"index", "const f = 0;", 50012},
		{"pipeable-index", "const f = 0;", 50012},
		{"macro", "function f() {}", 50014},
		{"unknown", "const f = 0;", 0},
		{"fluent", "interface T {}", 0},
	} {
		t.Run(tc.tag+tc.declaration, func(t *testing.T) {
			t.Parallel()

			text := "/** @@ " + tc.tag + " */ export " + tc.declaration
			file := neoscriptParse(text, core.ScriptKindTS)
			_, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
			want := []int32{}
			if tc.code != 0 {
				want = append(want, tc.code)
			}
			if !slices.Equal(neoscriptCodes(diags), want) {
				t.Fatalf("got %v want %v", neoscriptCodes(diags), want)
			}
			for _, d := range diags {
				if d.File() != file || !strings.HasPrefix(text[d.Pos():d.End()], "@@") {
					t.Fatalf("bad diagnostic span: %v", d)
				}
			}
			if len(file.Diagnostics()) != 0 {
				t.Fatalf("annotation pass changed ordinary parse diagnostics: %v", file.Diagnostics())
			}
		})
	}
}

func TestNeoscriptAttachmentAndBlocks(t *testing.T) {
	t.Parallel()

	text := `
/** @@ fluent Box first */
/** @@ getter Box second
 * @@ fluent
 * @@ macro identity
 */
export let value = 1;
/** @@ fluent */ export const a = 1, b = 2;
export const c = /** @@ fluent */ (x: number) => x;
export const d = /** @@ fluent */ function(x: number) { return x; };
/** @@ type Box */ export const C = class {};
/** @@ type Box */ export interface Box {}
/** @@ companion Box */ export type Companion = {};
/** @@ static Box make */ export class Factory {}
/** @@ fluent Box destructured */ export const { field } = { field: 1 };
/** @@ unify Box */ export const unifyVariable = 0;
`
	file := neoscriptParse(text, core.ScriptKindTS)
	records, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
	if !slices.Equal(neoscriptCodes(diags), []int32{50007}) {
		t.Fatalf("diagnostics=%v", neoscriptCodes(diags))
	}
	if len(records) != 8 {
		t.Fatalf("records=%+v", records)
	}
	value := file.Statements.Nodes[0].AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes[0]
	if records[0].Declaration != value || records[1].Declaration != value || records[2].Declaration != value {
		t.Fatal("variable tags must attach from statement to sole declaration")
	}
	if records[0].Name != "first" || records[1].Name != "second" || records[2].Name != "identity" {
		t.Fatal("block/tag order changed")
	}
	if records[6].InProgramRegistry || records[7].InProgramRegistry {
		t.Fatal("destructuring and variable unify are not registry entries")
	}
}

func TestNeoscriptCollectionBoundaries(t *testing.T) {
	t.Parallel()

	text := `
/** @@ fluent Box top */ function top() {}
export { top };
/** @@ fluentSuffix */ const prefix = 1;
/** @@ type Box */ interface TopType {}
/** @@ no-inherit Box */ interface Exclusion {}
export namespace Public {
    /** @@ type Box */ interface NestedType {}
    /** @@ static Box make */ class NestedClass {}
    /** @@ fluent Box hidden */ function hidden() {}
    /** @@ fluent Box visible */ export function visible() {}
    namespace Inner {
        /** @@ type Box */ interface DeepType {}
    }
}
namespace Private {
    /** @@ type Box */ interface PrivateType {}
}
declare global {
    /** @@ type Box */ interface GlobalType {}
}
export namespace A.B {
    /** @@ type Box */ export interface DottedType {}
}
function outer() {
    /** @@ fluent Box local */ function local() {}
    /** @@ type Box */ interface LocalType {}
}
`
	file := neoscriptParse(text, core.ScriptKindTS)
	records, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
	if !slices.Equal(neoscriptCodes(diags), []int32{50021, 50021, 50021, 50021, 50021}) {
		for _, d := range diags {
			t.Logf("diagnostic on %q", text[d.Pos():d.End()])
		}
		for _, r := range records {
			t.Logf("record %q registered=%v", r.Declaration.Name().Text(), r.InProgramRegistry)
		}
		t.Fatalf("diagnostics=%v", neoscriptCodes(diags))
	}
	var registered []string
	for _, r := range records {
		if r.InProgramRegistry {
			registered = append(registered, r.Declaration.Name().Text())
		}
	}
	if !slices.Equal(registered, []string{"NestedType", "NestedClass", "visible", "DeepType", "GlobalType"}) {
		t.Fatalf("registry=%v", registered)
	}
	for _, d := range diags {
		name := text[d.Pos():d.End()]
		if !slices.Contains([]string{"top", "prefix", "TopType", "hidden", "PrivateType"}, name) {
			t.Fatalf("unexpected export diagnostic on %q", name)
		}
	}
}

func TestNeoscriptParametersSignaturesAndGlobals(t *testing.T) {
	t.Parallel()

	text := `
export function f(/** @@ auto */ this: {}, /** @@ auto */ a: number, b: number, /** @@ auto */ c: number) {}
export const arrow = (/** @@ auto */ a: number, b: number) => a;
export interface Callable {
    /** @@ macroPrefix Bind */ (): void;
    /** @@ macro */ (x: number): void;
    /** @@ macro */ new(): Callable;
    method(/** @@ auto */ a: number, b: number): void;
}
/** @@ global */ import { A as Alias } from "pkg";
/** @@ globalPrefix */ import Default, { B } from "pkg";
/** @@ global */ import * as NS from "pkg";
/** @@ global */ import DefaultOnly from "pkg";
/** @@ global */ import "pkg";
/** @@ global */ import {} from "pkg";
`
	file := neoscriptParse(text, core.ScriptKindTS)
	records, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
	if !slices.Equal(neoscriptCodes(diags), []int32{50014, 60005, 60005, 60005}) {
		t.Fatalf("diagnostics=%v", neoscriptCodes(diags))
	}
	counts := make(map[neoscript.AnnotationKind]int)
	for _, r := range records {
		counts[r.Kind]++
		if r.Kind == neoscript.AnnotationAuto && r.Declaration.Name().Text() == "this" {
			t.Fatal("this parameter must bypass auto extraction")
		}
		if r.Kind == neoscript.AnnotationMacro && r.Name != "Bind" {
			t.Fatalf("macro=%+v", r)
		}
		if r.Kind == neoscript.AnnotationGlobalImport && (r.Target != "pkg" || !r.InProgramRegistry) {
			t.Fatalf("global=%+v", r)
		}
	}
	if counts[neoscript.AnnotationAuto] != 4 || counts[neoscript.AnnotationMacro] != 1 || counts[neoscript.AnnotationGlobalImport] != 3 {
		t.Fatalf("counts=%v", counts)
	}
}

func TestNeoscriptImplicitFactory(t *testing.T) {
	t.Parallel()
	const source = `
/** @@ implicit */ export declare function factory<E>(): E;
/** @@ implicit local */ export declare function local<E>(): E;
{ /** @@ implicit */ function nested<E>(): E { throw 0; } }
`
	records, diags := parser.ExtractNeoscriptAnnotations(neoscriptParse(source, core.ScriptKindTS), true, false)
	if len(diags) != 0 || len(records) != 0 {
		t.Fatalf("flag off: records=%+v diagnostics=%v", records, neoscriptCodes(diags))
	}
	records, diags = parser.ExtractNeoscriptAnnotations(neoscriptParse(source, core.ScriptKindTS), true, true)
	if len(diags) != 0 || len(records) != 1 || records[0].Kind != neoscript.AnnotationImplicit || !records[0].InProgramRegistry || records[0].Declaration.Name().Text() != "factory" {
		t.Fatalf("records=%+v diagnostics=%v", records, neoscriptCodes(diags))
	}
}

func TestNeoscriptImplicitLocationAndTailRec(t *testing.T) {
	t.Parallel()

	text := `
/** @@ implicit */ export const global = 1;
/** @@ implicit anything */ export let another = 1;
/** @@ implicit local */ const local = 1;
/** @@ implicit locality */ const locality = 1;
/** @@ implicit  local */ const spaces = 1;
/** @@ implicit local extra */ const extra = 1;
/** @@ implicit */ export function ignored() {}
/** @@ tailRec extra */ export function notExact() {}
/** @@ tailRec */ function exact() {}
/** @@ locationBroken */
/** @@ location "pkg" suffix */ export function location() {}
/** @@ location "" */ export interface EmptyLocation {}
/** @@ derive nominal extra */ export class Nominal {}
`
	file := neoscriptParse(text, core.ScriptKindTS)
	records, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
	if len(diags) != 0 || len(records) != 8 {
		t.Fatalf("records=%+v diagnostics=%v", records, neoscriptCodes(diags))
	}
	if records[0].Kind != neoscript.AnnotationImplicit || !records[0].InProgramRegistry || records[2].Kind != neoscript.AnnotationImplicitLocal || records[2].InProgramRegistry {
		t.Fatal("implicit distinction lost")
	}
	if records[3].Kind != neoscript.AnnotationTailRec || records[3].Declaration.Name().Text() != "exact" {
		t.Fatal("tailRec must be exact")
	}
	if records[4].Payload != "locationBroken" || records[4].Location != "" || records[5].Location != "pkg" || records[6].Location != "" {
		t.Fatal("location precedence information lost")
	}
}

func TestNeoscriptJSDocPathsAndRepeatedExtraction(t *testing.T) {
	t.Parallel()

	for _, kind := range []core.ScriptKind{core.ScriptKindTS, core.ScriptKindTSX, core.ScriptKindJS, core.ScriptKindJSX} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			t.Parallel()

			text := `/** @see example
 * @@ fluent Box map 3
 * @@ fluent Box linked {@link Box}
 */ export function map() {}`
			file := neoscriptParse(text, kind)
			before := slices.Clone(file.Diagnostics())
			want, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
			if len(diags) != 0 || len(want) != 1 || want[0].Priority != 3 {
				t.Fatalf("records=%+v diagnostics=%v", want, neoscriptCodes(diags))
			}
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					got, repeatedDiags := parser.ExtractNeoscriptAnnotations(file, true, false)
					if !reflect.DeepEqual(got, want) || len(repeatedDiags) != 0 {
						t.Errorf("repeated/concurrent extraction changed records")
					}
				})
			}
			wg.Wait()
			if !slices.Equal(before, file.Diagnostics()) {
				t.Fatal("ordinary parse diagnostics changed")
			}
			reparsed := neoscriptParse(text, kind)
			got, _ := parser.ExtractNeoscriptAnnotations(reparsed, true, false)
			if len(got) != len(want) || got[0].Span != want[0].Span || got[0].Declaration == want[0].Declaration {
				t.Fatal("reparse retained old node identity")
			}
		})
	}
}

func TestNeoscriptDoubleAtTag(t *testing.T) {
	t.Parallel()

	for _, kind := range []core.ScriptKind{core.ScriptKindTS, core.ScriptKindTSX, core.ScriptKindJS, core.ScriptKindJSX} {
		file := neoscriptParse("/** @@ fluent Box map */ function map() {}", kind)
		tags := file.Statements.Nodes[0].JSDoc(file)[0].AsJSDoc().Tags
		if len(file.Diagnostics()) != 0 || tags == nil || len(tags.Nodes) != 1 {
			t.Fatalf("kind %v: expected one tag and no parse errors", kind)
		}
		tag := tags.Nodes[0]
		name := tag.TagName()
		if tag.Kind != ast.KindJSDocUnknownTag || tag.Pos() != 4 || name.Text() != "@" || name.Pos() != 5 || name.End() != 6 {
			t.Fatalf("kind %v: unexpected tag %v at %v with name %q at %v", kind, tag.Kind, tag.Loc, name.Text(), name.Loc)
		}
	}
}

func TestNeoscriptDoubleAtBoundaries(t *testing.T) {
	t.Parallel()

	for _, comment := range []string{
		"@neoscript fluent Box map", "@neoscript getter @@fluent", "@@fluent Box map", "@@hasInstance",
		"@@@ fluent", "@@@@@@ fluent", "email@@example.com", "email@@ fluent",
		"`@@ fluent`", "```ts\n * @@ fluent\n * ```",
	} {
		file := neoscriptParse("/** "+comment+" */ export function map() {}", core.ScriptKindTS)
		tags := file.Statements.Nodes[0].JSDoc(file)[0].AsJSDoc().Tags
		if tags != nil {
			for _, tag := range tags.Nodes {
				if tag.TagName().Text() == "@" {
					t.Errorf("unexpected @@ tag in %q", comment)
				}
			}
		}
		if records, diags := parser.ExtractNeoscriptAnnotations(file, true, false); len(records) != 0 || len(diags) != 0 {
			t.Errorf("%q: records=%v diagnostics=%v", comment, records, neoscriptCodes(diags))
		}
	}

	for _, comment := range []string{"/** @@ */", "/** @@*/", "/** @@\n */"} {
		file := neoscriptParse(comment+" function f() {}", core.ScriptKindJS)
		tags := file.Statements.Nodes[0].JSDoc(file)[0].AsJSDoc().Tags
		if len(file.Diagnostics()) != 0 || tags == nil || len(tags.Nodes) != 1 || tags.Nodes[0].TagName().Text() != "@" || tags.Nodes[0].CommentList() != nil {
			t.Errorf("%q: expected one empty @@ tag without parse errors", comment)
		}
		if records, diags := parser.ExtractNeoscriptAnnotations(file, true, false); len(records) != 0 || len(diags) != 0 {
			t.Errorf("%q: expected no annotations or diagnostics", comment)
		}
	}
}

func TestNeoscriptTypeAnnotationForms(t *testing.T) {
	t.Parallel()

	for _, declaration := range []string{"interface T {}", "class T {}", "type T = {};"} {
		for _, tag := range []struct {
			payload string
			kind    neoscript.AnnotationKind
		}{
			{"type Box", neoscript.AnnotationType},
			{"companion Box", neoscript.AnnotationCompanion},
			{"no-inherit Box", neoscript.AnnotationNoInherit},
		} {
			file := neoscriptParse("/** @@ "+tag.payload+" */ export "+declaration, core.ScriptKindTS)
			records, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
			if len(diags) != 0 || len(records) != 1 || records[0].Kind != tag.kind || records[0].Target != "Box" || !records[0].InProgramRegistry {
				t.Fatalf("%s %s: records=%+v diagnostics=%v", declaration, tag.payload, records, neoscriptCodes(diags))
			}
		}
	}
}

func TestNeoscriptLocalValidationAndCommentOwnership(t *testing.T) {
	t.Parallel()

	file := neoscriptParse(`
function outer() {
    /** @@ fluent */ function local() {}
    /** @@ type */ interface LocalType {}
    /** @@ fluent */ const a = 1, b = 2;
}
namespace Inline { /** @@ type Box */ interface NotAttached {} }
/** @@ static Box make */ export default class {}
/** @@ fluent Box map */ export var variable = 0;
`, core.ScriptKindTS)
	records, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
	if !slices.Equal(neoscriptCodes(diags), []int32{50007, 50010}) || len(records) != 2 || records[0].InProgramRegistry || !records[1].InProgramRegistry {
		t.Fatalf("records=%+v diagnostics=%v", records, neoscriptCodes(diags))
	}
}

func TestNeoscriptUnicodeSpans(t *testing.T) {
	t.Parallel()

	text := "/** 日本語 @@ fluent */ function 名() {}"
	file := neoscriptParse(text, core.ScriptKindTS)
	_, diags := parser.ExtractNeoscriptAnnotations(file, true, false)
	if !slices.Equal(neoscriptCodes(diags), []int32{50007, 50021}) {
		t.Fatalf("diagnostics=%v", neoscriptCodes(diags))
	}
	for _, d := range diags {
		span := text[d.Pos():d.End()]
		if d.Code() == 50021 && span != "名" || d.Code() == 50007 && !strings.HasPrefix(span, "@@") {
			t.Fatalf("invalid byte span %q", span)
		}
	}
}

func TestNeoscriptDisabledAndJSON(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		text    string
		kind    core.ScriptKind
		enabled bool
	}{
		{"/** @@ fluent */ function f() {}", core.ScriptKindTS, false},
		{"{\"@@ fluent\": 1}", core.ScriptKindJSON, true},
		{"export const value = 1;", core.ScriptKindTS, true},
	} {
		file := neoscriptParse(tc.text, tc.kind)
		records, diags := parser.ExtractNeoscriptAnnotations(file, tc.enabled, false)
		if len(records) != 0 || len(diags) != 0 {
			t.Fatalf("records=%+v diagnostics=%v", records, neoscriptCodes(diags))
		}
	}
}
