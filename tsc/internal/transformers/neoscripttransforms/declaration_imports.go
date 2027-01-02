package neoscripttransforms

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
)

// Inline import types retain a script declaration file's global scope.
func (tx *DeclarationMetadataTransformer) inlineGlobalType(node *ast.Node) *ast.Node {
	var name *ast.Node
	var args *ast.NodeList
	isTypeOf := false
	switch node.Kind {
	case ast.KindTypeReference:
		name = node.AsTypeReferenceNode().TypeName
		args = node.AsTypeReferenceNode().TypeArguments
	case ast.KindTypeQuery:
		name = node.AsTypeQueryNode().ExprName
		args = node.AsTypeQueryNode().TypeArguments
		isTypeOf = true
	default:
		return node
	}
	first := ast.GetFirstIdentifier(name)
	op, ok := tx.globalUses[tx.EmitContext().MostOriginal(first)]
	if !ok {
		return node
	}
	spec := op.Declaration.AsImportSpecifier()
	if spec.PropertyName != nil && ast.IsStringLiteral(spec.PropertyName) {
		return node
	}
	var qualifier func(*ast.Node) *ast.Node
	qualifier = func(n *ast.Node) *ast.Node {
		if ast.IsIdentifier(n) {
			return tx.Factory().NewIdentifier(op.ExportName)
		}
		q := n.AsQualifiedName()
		return tx.Factory().NewQualifiedName(qualifier(q.Left), q.Right)
	}
	result := tx.Factory().NewImportTypeNode(isTypeOf, tx.Factory().NewLiteralTypeNode(tx.Factory().NewStringLiteral(op.Location, ast.TokenFlagsNone)), nil, qualifier(name), args)
	tx.EmitContext().SetOriginal(result, node)
	tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)
	return result
}

// Declaration imports are materialized after serialization so they are not
// elided using the original source file's (different) local alias table.
func (tx *DeclarationMetadataTransformer) TransformSourceFile(file *ast.SourceFile) *ast.SourceFile {
	output := tx.Transformer.TransformSourceFile(file)
	if !tx.externalModule {
		var check func(*ast.Node) bool
		check = func(node *ast.Node) bool {
			if _, found := tx.globalUses[tx.EmitContext().MostOriginal(node)]; found {
				tx.diagnostics = append(tx.diagnostics, ast.NewCompilerDiagnostic(diagnostics.A_global_import_in_this_declaration_position_requires_module_scope_add_export_to_the_source_file))
				return false
			}
			node.ForEachChild(check)
			return false
		}
		check(output.AsNode())
		return output
	}
	globalImports := map[*ast.Node]bool{}
	for _, original := range tx.globalImports {
		globalImports[original] = true
	}
	bindings := map[string]bool{}
	var usedGlobals []neoscript.Operation
	var visit func(*ast.Node) bool
	visit = func(n *ast.Node) bool {
		if ast.IsIdentifier(n) {
			if op, found := tx.EmitContext().NeoscriptDeclarationGlobal(n); found {
				usedGlobals = append(usedGlobals, op)
			} else if op, found := tx.globalUses[tx.EmitContext().MostOriginal(n)]; found {
				usedGlobals = append(usedGlobals, op)
			}
		}
		n.ForEachChild(visit)
		return false
	}
	visit(output.AsNode())
	recordImport := func(n *ast.Node) {
		if !ast.IsImportDeclaration(n) {
			return
		}
		clause := n.AsImportDeclaration().ImportClause
		if clause == nil {
			return
		}
		c := clause.AsImportClause()
		if c.Name() != nil {
			bindings[c.Name().Text()] = true
		}
		if c.NamedBindings == nil {
			return
		}
		if ast.IsNamedImports(c.NamedBindings) {
			for _, spec := range c.NamedBindings.AsNamedImports().Elements.Nodes {
				bindings[spec.Name().Text()] = true
			}
		} else if ast.IsNamespaceImport(c.NamedBindings) {
			bindings[c.NamedBindings.Name().Text()] = true
		}
	}
	var statements []*ast.Node
	for _, n := range output.Statements.Nodes {
		if globalImports[tx.EmitContext().MostOriginal(n)] {
			continue
		}
		statements = append(statements, n)
		recordImport(n)
	}
	var imports []*ast.Node
	for _, original := range tx.globalImports {
		n := tx.Visitor().VisitNode(tx.Factory().DeepCloneNode(original))
		if !tx.removeComments {
			var comments []printer.SynthesizedComment
			// JSDoc node positions include preceding trivia; comment ranges start
			// at the opening delimiter needed when copying the comment body.
			for _, doc := range parser.GetJSDocCommentRanges(tx.Factory().AsNodeFactory(), nil, original, tx.source.Text()) {
				text := tx.source.Text()[doc.Pos()+2 : doc.End()-2]
				comments = append(comments, printer.SynthesizedComment{Kind: ast.KindMultiLineCommentTrivia, Loc: core.NewTextRange(-1, -1), Text: text, HasTrailingNewLine: true})
			}
			tx.EmitContext().SetCommentRange(n, core.NewTextRange(-1, -1))
			tx.EmitContext().SetSyntheticLeadingComments(n, comments)
		}
		imports = append(imports, n)
		recordImport(n)
	}
	modules := []string{}
	specifiers := map[string][]*ast.Node{}
	for _, op := range usedGlobals {
		if bindings[op.Name] {
			continue
		}
		bindings[op.Name] = true
		if _, ok := specifiers[op.Location]; !ok {
			modules = append(modules, op.Location)
		}
		var property *ast.Node
		if op.ExportName != op.Name {
			property = tx.Factory().DeepCloneNode(op.Declaration.AsImportSpecifier().PropertyName)
		}
		specifiers[op.Location] = append(specifiers[op.Location], tx.Factory().NewImportSpecifier(false, property, tx.Factory().NewIdentifier(op.Name)))
	}
	for _, module := range modules {
		clause := tx.Factory().NewImportClause(ast.KindUnknown, nil, tx.Factory().NewNamedImports(tx.Factory().NewNodeList(specifiers[module])))
		imports = append(imports, tx.Factory().NewImportDeclaration(nil, clause, tx.Factory().NewStringLiteral(module, ast.TokenFlagsNone), nil))
	}
	if len(imports) == 0 {
		return output
	}
	return tx.Factory().UpdateSourceFile(output, newNodeListWithLoc(tx.Factory(), append(imports, statements...), output.Statements), output.EndOfFileToken).AsSourceFile()
}
