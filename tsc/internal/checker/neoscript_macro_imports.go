package checker

import "github.com/microsoft/TypeScript/tsc/internal/ast"

// Resolve metadata-only identifier uses without marking writes as reads or
// rechecking property expressions during active flow analysis.
func (c *Checker) neoscriptPreparedIdentifierSymbol(node *ast.Node) *ast.Symbol {
	if symbol := c.getResolvedSymbolOrNil(node); symbol != nil {
		return symbol
	}
	if ast.IsDeclarationNameOrImportPropertyName(node) {
		return c.getSymbolOfDeclaration(node.Parent)
	}
	if ast.IsRightSideOfQualifiedNameOrPropertyAccess(node) {
		return c.getResolvedSymbolOrNil(node.Parent)
	}
	return c.resolveName(node, node.Text(), ast.SymbolFlagsAll, nil, false /*isUse*/, false /*excludeGlobals*/)
}

// Retain alias identity for transform-time liveness. This is metadata only: it
// does not mark an alias referenced or change ordinary name resolution.
func (c *Checker) neoscriptImportBinding(node *ast.Node) *ast.Node {
	if !ast.IsIdentifier(node) || node.Parent == nil || ast.IsPartOfTypeNode(node) || IsInTypeQuery(node) || c.isInAmbientOrTypeNode(node) {
		return nil
	}
	switch node.Parent.Kind {
	case ast.KindImportSpecifier, ast.KindImportClause, ast.KindNamespaceImport:
		return nil
	}
	var symbol *ast.Symbol
	if ast.IsShorthandPropertyAssignment(node.Parent) {
		symbol = c.GetShorthandAssignmentValueSymbol(node.Parent)
	} else if ast.IsExportSpecifier(node.Parent) {
		if ast.IsPartOfTypeOnlyImportOrExportDeclaration(node.Parent) {
			return nil
		}
		symbol = c.GetExportSpecifierLocalTargetSymbol(node.Parent)
	} else {
		symbol = c.neoscriptPreparedIdentifierSymbol(node)
	}
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsAlias == 0 {
		return nil
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil && len(symbol.Declarations()) > 0 {
		declaration = symbol.Declarations()[0]
	}
	if declaration != nil {
		switch declaration.Kind {
		case ast.KindImportSpecifier, ast.KindImportClause, ast.KindNamespaceImport:
			return declaration
		}
	}
	return nil
}
