package tsplustransforms

import (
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
	// Metadata addresses parsed declarations, but is attached to serialized
	// statements. Record variable ownership from each annotation's source tree
	// rather than relying on parents on original or emit-local nodes. Serialized
	// signatures can carry metadata from other files, so include those sources.
	variableStatements := map[*ast.Node]*ast.Node{}
	collectedSources := map[*ast.SourceFile]bool{}
	var collect func(*ast.Node) bool
	collect = func(node *ast.Node) bool {
		if ast.IsVariableStatement(node) {
			for _, declaration := range node.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
				variableStatements[declaration] = node
			}
		}
		node.ForEachChild(collect)
		return false
	}
	globalImports := map[*ast.Node]bool{}
	for _, record := range records {
		node := record.Declaration
		if record.Kind == tsplus.AnnotationGlobalImport && !globalImports[node] {
			globalImports[node] = true
			tx.globalImports = append(tx.globalImports, node)
		}
		if ast.IsVariableDeclaration(node) {
			ownerSource := record.ID.File.Source
			if !collectedSources[ownerSource] {
				collect(ownerSource.AsNode())
				collectedSources[ownerSource] = true
			}
		}
		if statement := variableStatements[node]; statement != nil {
			node = statement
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
	var text strings.Builder
	hasSourceLocation := false
	for _, record := range records {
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
