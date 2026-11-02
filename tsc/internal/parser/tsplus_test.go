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
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func tsPlusParse(text string, kind core.ScriptKind) *ast.SourceFile {
	return parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/annotations.ts"}, text, kind)
}

func tsPlusCodes(diagnostics []*ast.Diagnostic) []int32 {
	codes := make([]int32, len(diagnostics))
	for i, diagnostic := range diagnostics {
		codes[i] = diagnostic.Code()
	}
	slices.Sort(codes)
	return codes
}

func TestTsPlusAnnotationGrammar(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		tag          string
		kind         tsplus.AnnotationKind
		target, name string
	}{
		{"fluent Box map 2junk surplus", tsplus.AnnotationFluent, "Box", "map"},
		{"pipeable Box map", tsplus.AnnotationPipeable, "Box", "map"},
		{"operator Box arbitrary", tsplus.AnnotationOperator, "Box", "arbitrary"},
		{"pipeable-operator Box +", tsplus.AnnotationPipeableOperator, "Box", "+"},
		{"static Box make", tsplus.AnnotationStatic, "Box", "make"},
		{"getter Box value", tsplus.AnnotationGetter, "Box", "value"},
		{"unify Box", tsplus.AnnotationUnifier, "Box", ""},
		{"index Box", tsplus.AnnotationIndexer, "Box", ""},
		{"pipeable-index Box", tsplus.AnnotationPipeableIndexer, "Box", ""},
		{"macro identity extra", tsplus.AnnotationMacro, "identity", "identity"},
		{"derive", tsplus.AnnotationDerive, "", ""},
		{"tailRec", tsplus.AnnotationTailRec, "", ""},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			t.Parallel()

			text := "/** @tsplus " + tc.tag + " */ export function operation() {}"
			file := tsPlusParse(text, core.ScriptKindTS)
			records, diags := parser.ExtractTsPlusAnnotations(file, true)
			if len(diags) != 0 || len(records) != 1 {
				t.Fatalf("records=%+v diagnostics=%v", records, tsPlusCodes(diags))
			}
			r := records[0]
			if r.Kind != tc.kind || r.Target != tc.target || r.Name != tc.name || r.Payload != tc.tag || r.Declaration != file.Statements.Nodes[0] {
				t.Fatalf("record=%+v", r)
			}
			if !strings.HasPrefix(text[r.Span.Pos():r.Span.End()], "@tsplus") {
				t.Fatalf("bad span: %+v", r.Span)
			}
		})
	}
}

func TestTsPlusPriorityCompatibility(t *testing.T) {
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

			file := tsPlusParse("/** @tsplus fluent Box map "+tc.priority+" */ export const op = 1;", core.ScriptKindTS)
			records, diags := parser.ExtractTsPlusAnnotations(file, true)
			if tc.valid {
				if len(diags) != 0 || len(records) != 1 || records[0].Priority != tc.want {
					t.Fatalf("records=%+v diagnostics=%v", records, tsPlusCodes(diags))
				}
			} else if !slices.Equal(tsPlusCodes(diags), []int32{50007}) || len(records) != 0 {
				t.Fatalf("records=%+v diagnostics=%v", records, tsPlusCodes(diags))
			}
		})
	}
}

func TestTsPlusMalformedAnnotations(t *testing.T) {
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
		{"derive structural", "type T = {};", 0},
		{"unify", "function f() {}", 50011},
		{"index", "const f = 0;", 50012},
		{"pipeable-index", "const f = 0;", 50012},
		{"macro", "function f() {}", 50014},
		{"unknown", "const f = 0;", 0},
		{"fluent", "interface T {}", 0},
	} {
		t.Run(tc.tag+tc.declaration, func(t *testing.T) {
			t.Parallel()

			text := "/** @tsplus " + tc.tag + " */ export " + tc.declaration
			file := tsPlusParse(text, core.ScriptKindTS)
			_, diags := parser.ExtractTsPlusAnnotations(file, true)
			want := []int32{}
			if tc.code != 0 {
				want = append(want, tc.code)
			}
			if !slices.Equal(tsPlusCodes(diags), want) {
				t.Fatalf("got %v want %v", tsPlusCodes(diags), want)
			}
			for _, d := range diags {
				if d.File() != file || !strings.HasPrefix(text[d.Pos():d.End()], "@tsplus") {
					t.Fatalf("bad diagnostic span: %v", d)
				}
			}
			if len(file.Diagnostics()) != 0 {
				t.Fatalf("annotation pass changed ordinary parse diagnostics: %v", file.Diagnostics())
			}
		})
	}
}

func TestTsPlusAttachmentAndBlocks(t *testing.T) {
	t.Parallel()

	text := `
/** @tsplus fluent Box first */
/** @tsplus getter Box second
 * @tsplus fluent
 * @tsplus macro identity
 */
export let value = 1;
/** @tsplus fluent */ export const a = 1, b = 2;
export const c = /** @tsplus fluent */ (x: number) => x;
export const d = /** @tsplus fluent */ function(x: number) { return x; };
/** @tsplus type Box */ export const C = class {};
/** @tsplus type Box */ export interface Box {}
/** @tsplus companion Box */ export type Companion = {};
/** @tsplus static Box make */ export class Factory {}
/** @tsplus fluent Box destructured */ export const { field } = { field: 1 };
/** @tsplus unify Box */ export const unifyVariable = 0;
`
	file := tsPlusParse(text, core.ScriptKindTS)
	records, diags := parser.ExtractTsPlusAnnotations(file, true)
	if !slices.Equal(tsPlusCodes(diags), []int32{50007}) {
		t.Fatalf("diagnostics=%v", tsPlusCodes(diags))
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

func TestTsPlusCollectionBoundaries(t *testing.T) {
	t.Parallel()

	text := `
/** @tsplus fluent Box top */ function top() {}
export { top };
/** @tsplus fluentSuffix */ const prefix = 1;
/** @tsplus type Box */ interface TopType {}
/** @tsplus no-inherit Box */ interface Exclusion {}
export namespace Public {
    /** @tsplus type Box */ interface NestedType {}
    /** @tsplus static Box make */ class NestedClass {}
    /** @tsplus fluent Box hidden */ function hidden() {}
    /** @tsplus fluent Box visible */ export function visible() {}
    namespace Inner {
        /** @tsplus type Box */ interface DeepType {}
    }
}
namespace Private {
    /** @tsplus type Box */ interface PrivateType {}
}
declare global {
    /** @tsplus type Box */ interface GlobalType {}
}
export namespace A.B {
    /** @tsplus type Box */ export interface DottedType {}
}
function outer() {
    /** @tsplus fluent Box local */ function local() {}
    /** @tsplus type Box */ interface LocalType {}
}
`
	file := tsPlusParse(text, core.ScriptKindTS)
	records, diags := parser.ExtractTsPlusAnnotations(file, true)
	if !slices.Equal(tsPlusCodes(diags), []int32{50021, 50021, 50021, 50021, 50021}) {
		for _, d := range diags {
			t.Logf("diagnostic on %q", text[d.Pos():d.End()])
		}
		for _, r := range records {
			t.Logf("record %q registered=%v", r.Declaration.Name().Text(), r.InProgramRegistry)
		}
		t.Fatalf("diagnostics=%v", tsPlusCodes(diags))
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

func TestTsPlusParametersSignaturesAndGlobals(t *testing.T) {
	t.Parallel()

	text := `
export function f(/** @tsplus auto */ this: {}, /** @tsplus auto */ a: number, b: number, /** @tsplus auto */ c: number) {}
export const arrow = (/** @tsplus auto */ a: number, b: number) => a;
export interface Callable {
    /** @tsplus macroPrefix Bind */ (): void;
    /** @tsplus macro */ (x: number): void;
    /** @tsplus macro */ new(): Callable;
    method(/** @tsplus auto */ a: number, b: number): void;
}
/** @tsplus global */ import { A as Alias } from "pkg";
/** @tsplus globalPrefix */ import Default, { B } from "pkg";
/** @tsplus global */ import * as NS from "pkg";
/** @tsplus global */ import DefaultOnly from "pkg";
/** @tsplus global */ import "pkg";
/** @tsplus global */ import {} from "pkg";
`
	file := tsPlusParse(text, core.ScriptKindTS)
	records, diags := parser.ExtractTsPlusAnnotations(file, true)
	if !slices.Equal(tsPlusCodes(diags), []int32{50014, 60005, 60005, 60005}) {
		t.Fatalf("diagnostics=%v", tsPlusCodes(diags))
	}
	counts := make(map[tsplus.AnnotationKind]int)
	for _, r := range records {
		counts[r.Kind]++
		if r.Kind == tsplus.AnnotationAuto && r.Declaration.Name().Text() == "this" {
			t.Fatal("this parameter must bypass auto extraction")
		}
		if r.Kind == tsplus.AnnotationMacro && r.Name != "Bind" {
			t.Fatalf("macro=%+v", r)
		}
		if r.Kind == tsplus.AnnotationGlobalImport && (r.Target != "pkg" || !r.InProgramRegistry) {
			t.Fatalf("global=%+v", r)
		}
	}
	if counts[tsplus.AnnotationAuto] != 4 || counts[tsplus.AnnotationMacro] != 1 || counts[tsplus.AnnotationGlobalImport] != 3 {
		t.Fatalf("counts=%v", counts)
	}
}

func TestTsPlusImplicitLocationAndTailRec(t *testing.T) {
	t.Parallel()

	text := `
/** @tsplus implicit */ export const global = 1;
/** @tsplus implicit anything */ export let another = 1;
/** @tsplus implicit local */ const local = 1;
/** @tsplus implicit locality */ const locality = 1;
/** @tsplus implicit  local */ const spaces = 1;
/** @tsplus implicit local extra */ const extra = 1;
/** @tsplus implicit */ export function ignored() {}
/** @tsplus tailRec extra */ export function notExact() {}
/** @tsplus tailRec */ function exact() {}
/** @tsplus locationBroken */
/** @tsplus location "pkg" suffix */ export function location() {}
/** @tsplus location "" */ export interface EmptyLocation {}
/** @tsplus derive nominal extra */ export class Nominal {}
`
	file := tsPlusParse(text, core.ScriptKindTS)
	records, diags := parser.ExtractTsPlusAnnotations(file, true)
	if len(diags) != 0 || len(records) != 8 {
		t.Fatalf("records=%+v diagnostics=%v", records, tsPlusCodes(diags))
	}
	if records[0].Kind != tsplus.AnnotationImplicit || !records[0].InProgramRegistry || records[2].Kind != tsplus.AnnotationImplicitLocal || records[2].InProgramRegistry {
		t.Fatal("implicit distinction lost")
	}
	if records[3].Kind != tsplus.AnnotationTailRec || records[3].Declaration.Name().Text() != "exact" {
		t.Fatal("tailRec must be exact")
	}
	if records[4].Payload != "locationBroken" || records[4].Location != "" || records[5].Location != "pkg" || records[6].Location != "" {
		t.Fatal("location precedence information lost")
	}
}

func TestTsPlusJSDocPathsAndRepeatedExtraction(t *testing.T) {
	t.Parallel()

	for _, kind := range []core.ScriptKind{core.ScriptKindTS, core.ScriptKindTSX, core.ScriptKindJS, core.ScriptKindJSX} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			t.Parallel()

			text := `/** @see example
 * @tsplus fluent Box map 3
 * @tsplus fluent Box linked {@link Box}
 */ export function map() {}`
			file := tsPlusParse(text, kind)
			before := slices.Clone(file.Diagnostics())
			want, diags := parser.ExtractTsPlusAnnotations(file, true)
			if len(diags) != 0 || len(want) != 1 || want[0].Priority != 3 {
				t.Fatalf("records=%+v diagnostics=%v", want, tsPlusCodes(diags))
			}
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					got, repeatedDiags := parser.ExtractTsPlusAnnotations(file, true)
					if !reflect.DeepEqual(got, want) || len(repeatedDiags) != 0 {
						t.Errorf("repeated/concurrent extraction changed records")
					}
				})
			}
			wg.Wait()
			if !slices.Equal(before, file.Diagnostics()) {
				t.Fatal("ordinary parse diagnostics changed")
			}
			reparsed := tsPlusParse(text, kind)
			got, _ := parser.ExtractTsPlusAnnotations(reparsed, true)
			if len(got) != len(want) || got[0].Span != want[0].Span || got[0].Declaration == want[0].Declaration {
				t.Fatal("reparse retained old node identity")
			}
		})
	}
}

func TestTsPlusEscapedTagNames(t *testing.T) {
	t.Parallel()

	for _, tagName := range []string{`\u0074splus`, `t\u0073plus`, `\u{74}splus`} {
		file := tsPlusParse("/** @"+tagName+" fluent Box map */ export function valid() {}\n/** @"+tagName+" fluent */ export function invalid() {}", core.ScriptKindTS)
		node := file.Statements.Nodes[0]
		ordinaryDocs := slices.Clone(node.JSDoc(file))
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				records, diags := parser.ExtractTsPlusAnnotations(file, true)
				if len(records) != 1 || records[0].Name != "map" || !slices.Equal(tsPlusCodes(diags), []int32{50007}) {
					t.Errorf("tag=%s records=%+v diagnostics=%v", tagName, records, tsPlusCodes(diags))
				}
			})
		}
		wg.Wait()
		if !slices.Equal(ordinaryDocs, node.JSDoc(file)) {
			t.Fatal("extraction replaced ordinary JSDoc cache")
		}
		ordinary := tsPlusParse("/** @"+tagName+" ordinary */ function f() {}", core.ScriptKindTS)
		ordinaryTagCount := func(file *ast.SourceFile) int {
			count := 0
			for _, doc := range file.Statements.Nodes[0].JSDoc(file) {
				if doc.AsJSDoc().Tags != nil {
					count += len(doc.AsJSDoc().Tags.Nodes)
				}
			}
			return count
		}
		if ordinaryTagCount(ordinary) != ordinaryTagCount(file) {
			t.Fatal("detached mode leaked into ordinary parser reuse")
		}
	}
}

func TestTsPlusTypeAnnotationForms(t *testing.T) {
	t.Parallel()

	for _, declaration := range []string{"interface T {}", "class T {}", "type T = {};"} {
		for _, tag := range []struct {
			payload string
			kind    tsplus.AnnotationKind
		}{
			{"type Box", tsplus.AnnotationType},
			{"companion Box", tsplus.AnnotationCompanion},
			{"no-inherit Box", tsplus.AnnotationNoInherit},
		} {
			file := tsPlusParse("/** @tsplus "+tag.payload+" */ export "+declaration, core.ScriptKindTS)
			records, diags := parser.ExtractTsPlusAnnotations(file, true)
			if len(diags) != 0 || len(records) != 1 || records[0].Kind != tag.kind || records[0].Target != "Box" || !records[0].InProgramRegistry {
				t.Fatalf("%s %s: records=%+v diagnostics=%v", declaration, tag.payload, records, tsPlusCodes(diags))
			}
		}
	}
}

func TestTsPlusLocalValidationAndCommentOwnership(t *testing.T) {
	t.Parallel()

	file := tsPlusParse(`
function outer() {
    /** @tsplus fluent */ function local() {}
    /** @tsplus type */ interface LocalType {}
    /** @tsplus fluent */ const a = 1, b = 2;
}
namespace Inline { /** @tsplus type Box */ interface NotAttached {} }
/** @tsplus static Box make */ export default class {}
/** @tsplus fluent Box map */ export var variable = 0;
`, core.ScriptKindTS)
	records, diags := parser.ExtractTsPlusAnnotations(file, true)
	if !slices.Equal(tsPlusCodes(diags), []int32{50007, 50010}) || len(records) != 2 || records[0].InProgramRegistry || !records[1].InProgramRegistry {
		t.Fatalf("records=%+v diagnostics=%v", records, tsPlusCodes(diags))
	}
}

func TestTsPlusUnicodeSpans(t *testing.T) {
	t.Parallel()

	text := "/** 日本語 @tsplus fluent */ function 名() {}"
	file := tsPlusParse(text, core.ScriptKindTS)
	_, diags := parser.ExtractTsPlusAnnotations(file, true)
	if !slices.Equal(tsPlusCodes(diags), []int32{50007, 50021}) {
		t.Fatalf("diagnostics=%v", tsPlusCodes(diags))
	}
	for _, d := range diags {
		span := text[d.Pos():d.End()]
		if d.Code() == 50021 && span != "名" || d.Code() == 50007 && !strings.HasPrefix(span, "@tsplus") {
			t.Fatalf("invalid byte span %q", span)
		}
	}
}

func TestTsPlusDisabledAndJSON(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		text    string
		kind    core.ScriptKind
		enabled bool
	}{
		{"/** @tsplus fluent */ function f() {}", core.ScriptKindTS, false},
		{"{\"@tsplus fluent\": 1}", core.ScriptKindJSON, true},
		{"export const value = 1;", core.ScriptKindTS, true},
	} {
		file := tsPlusParse(tc.text, tc.kind)
		records, diags := parser.ExtractTsPlusAnnotations(file, tc.enabled)
		if len(records) != 0 || len(diags) != 0 {
			t.Fatalf("records=%+v diagnostics=%v", records, tsPlusCodes(diags))
		}
	}
}
