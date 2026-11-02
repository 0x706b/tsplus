package tsplustransforms

import (
	"strconv"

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
	records        map[*ast.Node][]tsplus.Annotation
	locations      map[*ast.Node]string
	source         *ast.SourceFile
	removeComments bool
	globals        []tsplus.Global
	globalImports  []*ast.Node
	externalModule bool
	globalUses     map[*ast.Node]tsplus.Operation
	diagnostics    []*ast.Diagnostic
	inHeritage     bool
}

func NewDeclarationMetadataTransformer(context *printer.EmitContext, source *ast.SourceFile, records []tsplus.Annotation, locations map[*ast.Node]string, globals []tsplus.Global, externalModule, removeComments bool) *DeclarationMetadataTransformer {
	tx := &DeclarationMetadataTransformer{records: map[*ast.Node][]tsplus.Annotation{}, source: source, locations: locations, globals: globals, externalModule: externalModule, globalUses: map[*ast.Node]tsplus.Operation{}, removeComments: removeComments}
	for _, global := range globals {
		tx.globalUses[global.Identifier] = global.Operation
	}
	globalImports := map[*ast.Node]bool{}
	for _, record := range records {
		node := record.Declaration
		if record.Kind == tsplus.AnnotationGlobalImport && !globalImports[node] {
			globalImports[node] = true
			tx.globalImports = append(tx.globalImports, node)
		}
		if ast.IsVariableDeclaration(node) && node.Parent != nil && node.Parent.Parent != nil {
			node = node.Parent.Parent
		}
		tx.records[node] = append(tx.records[node], record)
	}
	tx.NewTransformer(tx.visit, context)
	return tx
}

func (tx *DeclarationMetadataTransformer) GetDiagnostics() []*ast.Diagnostic { return tx.diagnostics }

func (tx *DeclarationMetadataTransformer) visit(node *ast.Node) *ast.Node {
	original := tx.EmitContext().MostOriginal(node)
	records := tx.records[original]
	wasInHeritage := tx.inHeritage
	tx.inHeritage = tx.inHeritage || ast.IsHeritageClause(node)
	node = tx.Visitor().VisitEachChild(node)
	if !tx.externalModule && !tx.inHeritage {
		node = tx.inlineGlobalType(node)
	}
	tx.inHeritage = wasInHeritage
	if len(records) == 0 {
		return node
	}
	var text string
	hasSourceLocation := false
	for _, record := range records {
		if record.Kind == tsplus.AnnotationLocation && record.ID.Origin == tsplus.OriginSource {
			hasSourceLocation = true
		}
		if (record.Kind != tsplus.AnnotationLocation || tx.locations[original] == "") && (tx.removeComments || record.ID.Origin == tsplus.OriginExternal || record.ID.File.Source != tx.source) {
			text += "\n * @tsplus " + record.Payload
		}
	}
	if location := tx.locations[original]; location != "" && (tx.removeComments || !hasSourceLocation) {
		text += "\n * @tsplus location " + strconv.Quote(location)
	}
	if text == "" {
		return node
	}
	comment := printer.SynthesizedComment{Kind: ast.KindMultiLineCommentTrivia, Loc: core.NewTextRange(-1, -1), Text: "*" + text + "\n ", HasTrailingNewLine: true, Semantic: true}
	tx.EmitContext().SetSyntheticLeadingComments(node, append(tx.EmitContext().GetSyntheticLeadingComments(node), comment))
	return node
}
