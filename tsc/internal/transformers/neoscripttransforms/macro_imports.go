package neoscripttransforms

import "github.com/microsoft/TypeScript/tsc/internal/ast"

// Only bindings with discarded macro uses are candidates for cleanup. Surviving
// value references are tracked by resolved alias identity, not local spelling.
func (tx *FluentTransformer) discardMacroImports(node *ast.Node) {
	if node == nil {
		return
	}
	var visit func(*ast.Node) bool
	visit = func(n *ast.Node) bool {
		if binding := tx.plans[n].ImportBinding; binding != nil {
			tx.erasedImports[binding] = true
		}
		n.ForEachChild(visit)
		return false
	}
	visit(node)
}

func (tx *FluentTransformer) cleanMacroImports(file *ast.SourceFile) *ast.SourceFile {
	if len(tx.erasedImports) == 0 {
		return file
	}
	for path, binding := range tx.reused {
		if tx.imports[path] != nil {
			tx.importUses[binding] = true
		}
	}
	erased := func(n *ast.Node) bool {
		return n != nil && tx.erasedImports[tx.EmitContext().MostOriginal(n)] && !tx.importUses[tx.EmitContext().MostOriginal(n)]
	}
	var statements []*ast.Node
	for _, statement := range file.Statements.Nodes {
		if !ast.IsImportDeclaration(statement) || statement.AsImportDeclaration().ImportClause == nil {
			statements = append(statements, statement)
			continue
		}
		decl := statement.AsImportDeclaration()
		clause := decl.ImportClause.AsImportClause()
		name := clause.Name()
		bindings := clause.NamedBindings
		changed := false
		if erased(clause.AsNode()) {
			name = nil
			changed = true
		}
		if bindings != nil && ast.IsNamespaceImport(bindings) {
			if erased(bindings) {
				bindings = nil
				changed = true
			}
		} else if bindings != nil && ast.IsNamedImports(bindings) {
			var elements []*ast.Node
			for _, element := range bindings.AsNamedImports().Elements.Nodes {
				if erased(element) {
					changed = true
				} else {
					elements = append(elements, element)
				}
			}
			if len(elements) == 0 {
				bindings = nil
			} else if changed {
				bindings = tx.Factory().UpdateNamedImports(bindings.AsNamedImports(), newNodeListWithLoc(tx.Factory(), elements, bindings.AsNamedImports().Elements))
			}
		}
		if !changed {
			statements = append(statements, statement)
			continue
		}
		if name == nil && bindings == nil {
			if tx.verbatim {
				statements = append(statements, tx.Factory().UpdateImportDeclaration(decl, decl.Modifiers(), nil, decl.ModuleSpecifier, decl.Attributes))
			}
			continue
		}
		updated := tx.Factory().UpdateImportClause(clause, clause.PhaseModifier, name, bindings)
		statements = append(statements, tx.Factory().UpdateImportDeclaration(decl, decl.Modifiers(), updated, decl.ModuleSpecifier, decl.Attributes))
	}
	return tx.Factory().UpdateSourceFile(file, newNodeListWithLoc(tx.Factory(), statements, file.Statements), file.EndOfFileToken).AsSourceFile()
}
