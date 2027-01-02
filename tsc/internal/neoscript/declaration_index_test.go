package neoscript_test

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func TestDeclarationIndex(t *testing.T) {
	t.Parallel()

	source := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/library.ts"}, `/** @@ macro identity
 * @@ location "./first.js"
 * @@ location "./later.js" */
export const first = (n: number) => n;
export const second = 2;`, core.ScriptKindTS)
	other := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/other.ts"}, "export function other() {}", core.ScriptKindTS)
	plain := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/plain.ts"}, "export const a = 1, b = 2;", core.ScriptKindTS)
	metadata := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/metadata.json"}, `{"./library.js":[]}`, core.ScriptKindJSON)
	span := core.NewTextRange(1, 13)
	for _, statement := range source.Statements.Nodes {
		statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes[0].Parent = nil
	}
	sourceRecords, sourceErrors := parser.ExtractNeoscriptAnnotations(source, true, false)
	externalRecords, externalErrors := parser.ExtractNeoscriptExternalAnnotations(source, metadata, "./library.js", span, []neoscript.ExternalDefinition{
		{Name: "second", Kind: "const", Tags: []neoscript.ExternalTag{{Payload: "macro remove", Span: span}}},
	})
	if len(sourceErrors)+len(externalErrors) != 0 {
		t.Fatalf("unexpected diagnostics: %v %v", sourceErrors, externalErrors)
	}
	plainRecords, _ := parser.ExtractNeoscriptAnnotations(plain, true, false)
	index := neoscript.NewIndex([]neoscript.FileAnnotations{
		neoscript.NewFileAnnotations(neoscript.FileKey{Source: source}, sourceRecords, externalRecords),
		neoscript.NewFileAnnotations(neoscript.FileKey{Source: other}, []neoscript.Annotation{{Kind: neoscript.AnnotationAuto, Declaration: other.Statements.Nodes[0]}}, nil),
		neoscript.NewFileAnnotations(neoscript.FileKey{Source: plain}, plainRecords, nil),
	})
	if !index.HasSignatureMetadata() || neoscript.NewIndex(nil).HasSignatureMetadata() {
		t.Fatal("incorrect inferred-signature metadata presence")
	}
	if got := slices.Collect(index.SourceAnnotations(source)); len(got) != 5 || got[0].Payload != "macro identity" || got[1].Payload != "macro remove" || got[2].Kind != neoscript.AnnotationLocation {
		t.Fatalf("lost source ordering or overlays: %+v", got)
	}
	for i, want := range []struct {
		count    int
		location string
	}{{3, "./first.js"}, {2, "./library.js"}} {
		statement := source.Statements.Nodes[i]
		declaration := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes[0]
		if declaration.Parent != nil {
			t.Fatal("extractors must not add parent pointers to the parse tree")
		}
		if len(slices.Collect(index.DeclarationAnnotations(declaration))) != 0 {
			t.Fatal("variable metadata must attach only to its statement")
		}
		got := slices.Collect(index.DeclarationAnnotations(statement))
		if len(got) != want.count {
			t.Fatalf("lost grouped variable metadata: %+v", got)
		}
		for _, record := range got {
			if record.Declaration != declaration || record.VariableStatement != statement {
				t.Fatalf("wrong variable statement link: %+v", record)
			}
		}
		if location := index.DeclarationLocation(got[0]); location != want.location {
			t.Fatalf("location = %q, want %q", location, want.location)
		}
	}
	if len(plainRecords) != 0 || len(slices.Collect(index.SourceAnnotations(plain))) != 0 || len(slices.Collect(index.DeclarationAnnotations(plain.Statements.Nodes[0]))) != 0 {
		t.Fatal("unannotated variables must not produce metadata")
	}
	if got := slices.Collect(index.DeclarationAnnotations(other.Statements.Nodes[0])); len(got) != 1 || got[0].Kind != neoscript.AnnotationAuto || got[0].DeclarationOwner() != other.Statements.Nodes[0] {
		t.Fatalf("foreign signature metadata is unavailable by identity: %+v", got)
	}
	// Iterators return values, not mutable index-owned storage.
	statement := source.Statements.Nodes[0]
	recordsCopy := slices.Collect(index.DeclarationAnnotations(statement))
	recordsCopy[0].Payload = "changed"
	if got := slices.Collect(index.DeclarationAnnotations(statement))[0].Payload; got != "macro identity" {
		t.Fatalf("lookup exposed mutable storage: %s", got)
	}
}

// Lookups for one output must not scan annotations belonging to unrelated files.
func BenchmarkDeclarationIndexLookup(b *testing.B) {
	for _, count := range []int{1, 100, 10000} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			files := make([]neoscript.FileAnnotations, count)
			var source *ast.SourceFile
			var declaration *ast.Node
			for i := range files {
				file := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: tspath.RootedFilePathFromNormalized(fmt.Sprintf("/file%d.ts", i))}, "export function value() {}", core.ScriptKindTS)
				node := file.Statements.Nodes[0]
				files[i] = neoscript.NewFileAnnotations(neoscript.FileKey{Source: file}, []neoscript.Annotation{{Kind: neoscript.AnnotationMacro, Declaration: node}}, nil)
				if i == 0 {
					source, declaration = file, node
				}
			}
			index := neoscript.NewIndex(files)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				found := 0
				for range index.SourceAnnotations(source) {
					found++
				}
				for range index.DeclarationAnnotations(declaration) {
					found++
				}
				if found != 2 {
					b.Fatalf("unexpected lookup size: %d", found)
				}
			}
		})
	}
}
