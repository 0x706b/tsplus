package neoscripttransforms

import (
	"iter"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
)

// DeclarationMetadataTransformer attaches metadata to emit-local nodes after
// declaration serialization, independently of JavaScript lowering.
type DeclarationMetadataTransformer struct {
	transformers.Transformer
	index          *neoscript.Index
	records        map[*ast.Node][]neoscript.Annotation
	locations      map[*ast.Node]string
	source         *ast.SourceFile
	removeComments bool
	globalImports  []*ast.Node
	externalModule bool
	globalUses     map[*ast.Node]neoscript.Operation
	diagnostics    []*ast.Diagnostic
	inHeritage     bool
}

func NewDeclarationMetadataTransformer(context *printer.EmitContext, source *ast.SourceFile, index *neoscript.Index, additional []neoscript.Annotation, locations map[*ast.Node]string, globals []neoscript.Global, externalModule, removeComments bool) *DeclarationMetadataTransformer {
	tx := &DeclarationMetadataTransformer{index: index, records: map[*ast.Node][]neoscript.Annotation{}, source: source, locations: locations, externalModule: externalModule, globalUses: map[*ast.Node]neoscript.Operation{}, removeComments: removeComments}
	for _, global := range globals {
		tx.globalUses[global.Identifier] = global.Operation
	}
	globalImports := map[*ast.Node]bool{}
	addGlobalImport := func(record neoscript.Annotation) {
		if record.Kind == neoscript.AnnotationGlobalImport && !globalImports[record.Declaration] {
			globalImports[record.Declaration] = true
			tx.globalImports = append(tx.globalImports, record.Declaration)
		}
	}
	for record := range index.SourceAnnotations(source) {
		addGlobalImport(record)
	}
	// Generated pipeable metadata belongs to this emission, not the program index.
	for _, record := range additional {
		addGlobalImport(record)
		owner := record.DeclarationOwner()
		tx.records[owner] = append(tx.records[owner], record)
	}
	tx.NewTransformer(tx.visit, context)
	return tx
}

func (tx *DeclarationMetadataTransformer) GetDiagnostics() []*ast.Diagnostic { return tx.diagnostics }

func (tx *DeclarationMetadataTransformer) declarationRecords(original *ast.Node) iter.Seq[neoscript.Annotation] {
	return func(yield func(neoscript.Annotation) bool) {
		// Inferred signatures can retain original declarations from another source.
		// Only auto/macro metadata follows those identities across file boundaries.
		for record := range tx.index.DeclarationAnnotations(original) {
			if record.Kind.IsDeclarationMetadata() && (record.ID.File.Source == tx.source || record.Kind == neoscript.AnnotationAuto || record.Kind == neoscript.AnnotationMacro) {
				if !yield(record) {
					return
				}
			}
		}
		for _, record := range tx.records[original] {
			if !yield(record) {
				return
			}
		}
	}
}

func (tx *DeclarationMetadataTransformer) visit(node *ast.Node) *ast.Node {
	original := tx.EmitContext().MostOriginal(node)
	wasInHeritage := tx.inHeritage
	tx.inHeritage = tx.inHeritage || ast.IsHeritageClause(node)
	node = tx.Visitor().VisitEachChild(node)
	if !tx.externalModule && !tx.inHeritage {
		node = tx.inlineGlobalType(node)
	}
	tx.inHeritage = wasInHeritage
	var text strings.Builder
	hasSourceLocation := false
	for record := range tx.declarationRecords(original) {
		if record.Kind == neoscript.AnnotationLocation && record.ID.Origin == neoscript.OriginSource {
			hasSourceLocation = true
		}
		if (record.Kind != neoscript.AnnotationLocation || tx.locations[original] == "") && (tx.removeComments || record.ID.Origin == neoscript.OriginExternal || record.ID.File.Source != tx.source) {
			text.WriteString("\n * @@ ")
			text.WriteString(record.Payload)
		}
	}
	if location := tx.locations[original]; location != "" && (tx.removeComments || !hasSourceLocation) {
		text.WriteString("\n * @@ location ")
		text.WriteString(strconv.Quote(location))
	}
	if text.Len() == 0 {
		return node
	}
	comment := printer.SynthesizedComment{Kind: ast.KindMultiLineCommentTrivia, Loc: core.NewTextRange(-1, -1), Text: "*" + text.String() + "\n ", HasTrailingNewLine: true, Semantic: true}
	tx.EmitContext().SetSyntheticLeadingComments(node, append(tx.EmitContext().GetSyntheticLeadingComments(node), comment))
	return node
}
