package checker

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/binder"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

type tsPlusRegistryTestProgram struct {
	Program
	index *tsplus.Index
}

func (p tsPlusRegistryTestProgram) TsPlusAnnotations() *tsplus.Index { return p.index }

func tsPlusRegistryTestFile(t *testing.T, path, text string) (*ast.SourceFile, tsplus.FileAnnotations) {
	t.Helper()
	file := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: tspath.RootedFilePathFromNormalized(path)}, text, core.ScriptKindTS)
	annotations, diagnostics := parser.ExtractTsPlusAnnotations(file, true, false)
	if len(diagnostics) != 0 {
		t.Fatalf("extract annotations from %s: %v", path, diagnostics)
	}
	binder.BindSourceFile(file)
	return file, tsplus.NewFileAnnotations(tsplus.FileKey{Source: file}, annotations, nil)
}

func TestTsPlusQualifiedCompanionFailedProbes(t *testing.T) {
	t.Parallel()

	file, annotations := tsPlusRegistryTestFile(t, "/main.ts", `export namespace P {
/** @@ companion Ops */ export interface Box {}
}
P.Missing.empty;
P.Box?.empty;
`)
	c := &Checker{
		ctx: t.Context(), compilerOptions: &core.CompilerOptions{}, globals: ast.NewSymbolTable(),
		program: tsPlusRegistryTestProgram{index: tsplus.NewIndex([]tsplus.FileAnnotations{annotations})},
	}
	c.initializeTsPlus()
	root := c.getSymbolOfDeclaration(file.Statements.Nodes[0])
	for _, statement := range file.Statements.Nodes[1:] {
		node := statement.Expression().Expression()
		if c.checkTsPlusQualifiedCompanion(node) != nil {
			t.Fatal("failed probe returned a synthetic type")
		}
		if c.symbolNodeLinks.Get(node).resolvedSymbol != nil || c.symbolReferenceLinks.Get(root).referenceKinds != 0 {
			t.Fatal("failed probe cached a symbol or referenced its root")
		}
	}
}

func TestTsPlusRegistryLookupBucketsIgnoreUnrelatedRegistrations(t *testing.T) {
	t.Parallel()

	const source = `/** @@ pipeable Box first 10
 * @@ pipeable Box second 0 */
export declare function pipeable(n: number): (self: number) => number;
/** @@ pipeable-operator Box + */
export declare function add(n: number): (self: number) => number;
/** @@ pipeable-index Box */
export declare function at(n: number): (self: number) => number;
/** @@ getter Box value */
export declare function earlier(self: number): number;
/** @@ getter Box value */
export declare function later(self: number): number;
/** @@ derive Evidence<_> 1 */
export declare function ordinary<T>(...args: [T]): T;
/** @@ derive Evidence lazy */
export declare function lazy<T>(...args: [T]): T;
/** @@ derive Evidence<_> 0
 * @@ implicit */
export declare const implicit: number;
export namespace Nested {
    /** @@ derive Evidence<_> 0 */
    export declare function notTopLevel<T>(...args: [T]): T;
}
`
	for _, unrelated := range []int{0, 64} {
		t.Run(strconv.Itoa(unrelated), func(t *testing.T) {
			t.Parallel()

			file, annotations := tsPlusRegistryTestFile(t, "/main.ts", source)
			var noise strings.Builder
			for i := range unrelated {
				fmt.Fprintf(&noise, "/** @@ pipeable Box first\n * @@ derive Other%d<_> 0 */\nexport declare function other%d(n: number): (self: number) => number;\n", i, i)
				fmt.Fprintf(&noise, "/** @@ getter Box value */\nexport declare function getter%d(self: number): number;\n", i)
			}
			otherFile, otherAnnotations := tsPlusRegistryTestFile(t, "/other.ts", noise.String())
			c := &Checker{ctx: t.Context(), program: tsPlusRegistryTestProgram{index: tsplus.NewIndex([]tsplus.FileAnnotations{annotations, otherAnnotations})}}
			c.initializeTsPlus()
			r := &c.tsPlus.registry

			pipeables := r.pipeablesBySymbol[c.getSymbolOfDeclaration(file.Statements.Nodes[0])]
			if len(pipeables) != 2 || pipeables[0].Annotation.Name != "first" || pipeables[1].Annotation.Name != "second" {
				t.Fatalf("per-symbol pipeable candidates: %v", pipeables)
			}
			var kinds []tsplus.AnnotationKind
			for _, registration := range r.pipeablesBySource[file] {
				kinds = append(kinds, registration.Annotation.Kind)
			}
			if !slices.Equal(kinds, []tsplus.AnnotationKind{tsplus.AnnotationPipeable, tsplus.AnnotationPipeable, tsplus.AnnotationPipeableOperator, tsplus.AnnotationPipeableIndexer}) {
				t.Fatalf("per-source pipeable candidates: %v", kinds)
			}
			getters := r.gettersBySource[file]
			if len(getters) != 2 || getters[0].Symbol.Name() != "earlier" || getters[1].Symbol.Name() != "later" {
				t.Fatalf("per-source getter candidates: %v", getters)
			}
			if len(r.pipeablesBySource[otherFile]) != unrelated || len(r.gettersBySource[otherFile]) != unrelated {
				t.Fatal("unrelated declarations were not registered")
			}

			rules := r.deriveRulesByTarget["Evidence"]
			if len(r.deriveRulesByTarget) != unrelated+1 || len(rules) != 2 || rules[0].registration.Symbol.Name() != "ordinary" || !rules[1].lazy {
				t.Fatalf("per-target derivation candidates: %v", rules)
			}

			// An uninspectable stand-in verifies the guard precedes even reading the first constituent.
			union := &Type{flags: TypeFlagsUnion}
			if c.unifyTsPlusUnion(union) != union {
				t.Fatal("changed a union with no registered unifiers")
			}
		})
	}
}
