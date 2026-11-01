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
	removeComments bool
}

func NewDeclarationMetadataTransformer(context *printer.EmitContext, records []tsplus.Annotation, locations map[*ast.Node]string, removeComments bool) *DeclarationMetadataTransformer {
	tx := &DeclarationMetadataTransformer{records: map[*ast.Node][]tsplus.Annotation{}, locations: locations, removeComments: removeComments}
	for _, record := range records {
		node := record.Declaration
		if ast.IsVariableDeclaration(node) && node.Parent != nil && node.Parent.Parent != nil {
			node = node.Parent.Parent
		}
		tx.records[node] = append(tx.records[node], record)
	}
	tx.NewTransformer(tx.visit, context)
	return tx
}

func (tx *DeclarationMetadataTransformer) GetDiagnostics() []*ast.Diagnostic { return nil }

func (tx *DeclarationMetadataTransformer) visit(node *ast.Node) *ast.Node {
	original := tx.EmitContext().MostOriginal(node)
	records := tx.records[original]
	node = tx.Visitor().VisitEachChild(node)
	if len(records) == 0 {
		return node
	}
	var text string
	hasSourceLocation := false
	for _, record := range records {
		if record.Kind == tsplus.AnnotationLocation && record.ID.Origin == tsplus.OriginSource {
			hasSourceLocation = true
		}
		if record.Kind != tsplus.AnnotationLocation && (tx.removeComments || record.ID.Origin == tsplus.OriginExternal) {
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
