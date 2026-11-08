package tsplustransforms

import (
	"iter"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// DeclarationMetadataTransformer attaches metadata to emit-local nodes after
// declaration serialization, independently of JavaScript lowering.
type DeclarationMetadataTransformer struct {
	transformers.Transformer
	index          *tsplus.Index
	records        map[*ast.Node][]tsplus.Annotation
	locations      map[*ast.Node]string
	source         *ast.SourceFile
	removeComments bool
	globalImports  []*ast.Node
	externalModule bool
	globalUses     map[*ast.Node]tsplus.Operation
	diagnostics    []*ast.Diagnostic
	inHeritage     bool
}

func NewDeclarationMetadataTransformer(context *printer.EmitContext, source *ast.SourceFile, index *tsplus.Index, additional []tsplus.Annotation, locations map[*ast.Node]string, globals []tsplus.Global, externalModule, removeComments bool) *DeclarationMetadataTransformer {
	tx := &DeclarationMetadataTransformer{index: index, records: map[*ast.Node][]tsplus.Annotation{}, source: source, locations: locations, externalModule: externalModule, globalUses: map[*ast.Node]tsplus.Operation{}, removeComments: removeComments}
	for _, global := range globals {
		tx.globalUses[global.Identifier] = global.Operation
	}
	globalImports := map[*ast.Node]bool{}
	addGlobalImport := func(record tsplus.Annotation) {
		if record.Kind == tsplus.AnnotationGlobalImport && !globalImports[record.Declaration] {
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

func (tx *DeclarationMetadataTransformer) declarationRecords(original *ast.Node) iter.Seq[tsplus.Annotation] {
	return func(yield func(tsplus.Annotation) bool) {
		// Inferred signatures can retain original declarations from another source.
		// Only auto/macro metadata follows those identities across file boundaries.
		for record := range tx.index.DeclarationAnnotations(original) {
			if record.Kind.IsDeclarationMetadata() && (record.ID.File.Source == tx.source || record.Kind == tsplus.AnnotationAuto || record.Kind == tsplus.AnnotationMacro) {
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
		if record.Kind == tsplus.AnnotationLocation && record.ID.Origin == tsplus.OriginSource {
			hasSourceLocation = true
		}
		if (record.Kind != tsplus.AnnotationLocation || tx.locations[original] == "") && (tx.removeComments || record.ID.Origin == tsplus.OriginExternal || record.ID.File.Source != tx.source) {
			text.WriteString("\n * @tsplus ")
			text.WriteString(record.Payload)
		}
	}
	if location := tx.locations[original]; location != "" && (tx.removeComments || !hasSourceLocation) {
		text.WriteString("\n * @tsplus location ")
		text.WriteString(strconv.Quote(location))
	}
	if text.Len() == 0 {
		return node
	}
	comment := printer.SynthesizedComment{Kind: ast.KindMultiLineCommentTrivia, Loc: core.NewTextRange(-1, -1), Text: "*" + text.String() + "\n ", HasTrailingNewLine: true, Semantic: true}
	tx.EmitContext().SetSyntheticLeadingComments(node, append(tx.EmitContext().GetSyntheticLeadingComments(node), comment))
	return node
}
