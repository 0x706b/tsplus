package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func (c *Checker) registerTsPlusGlobal(a tsplus.Annotation) {
	declaration := a.Declaration.AsImportDeclaration()
	if declaration.ImportClause == nil || declaration.ModuleSpecifier == nil {
		return
	}
	clause := declaration.ImportClause.AsImportClause()
	if clause.NamedBindings == nil || clause.NamedBindings.Kind != ast.KindNamedImports {
		return
	}
	if tspath.IsExternalModuleNameRelative(declaration.ModuleSpecifier.Text()) {
		return
	}
	for _, specifier := range clause.NamedBindings.AsNamedImports().Elements.Nodes {
		symbol := c.getSymbolOfDeclaration(specifier)
		if symbol == nil {
			continue
		}
		exportName := specifier.Name().Text()
		if specifier.AsImportSpecifier().PropertyName != nil {
			exportName = specifier.AsImportSpecifier().PropertyName.Text()
		}
		registration := TsPlusRegistration{Annotation: a, Symbol: symbol, Operation: tsplus.Operation{
			Kind: a.Kind, Annotation: a.ID, Name: specifier.Name().Text(), Declaration: specifier,
			Source: ast.GetSourceFileOfNode(a.Declaration), ExportName: exportName, Location: declaration.ModuleSpecifier.Text(),
		}}
		c.tsPlus.registry.globals[specifier.Name().Text()] = registration
		c.tsPlus.registry.defining = append(c.tsPlus.registry.defining, registration)
	}
}

func (c *Checker) checkTsPlusGlobalImports(file *ast.SourceFile) {
	for _, declaration := range c.tsPlus.declarations {
		a := declaration.annotation
		if a.Kind == tsplus.AnnotationGlobalImport && a.Declaration != nil && ast.GetSourceFileOfNode(a.Declaration) == file {
			module := a.Declaration.AsImportDeclaration().ModuleSpecifier
			if module != nil && tspath.IsExternalModuleNameRelative(module.Text()) {
				c.error(module, diagnostics.Global_import_path_cannot_be_relative)
			}
		}
	}
}

func tsPlusCompanionUse(location *ast.Node) bool {
	if location == nil || location.Parent == nil {
		return false
	}
	parent := location.Parent
	return (ast.IsPropertyAccessExpression(parent) || ast.IsCallExpression(parent)) && parent.Expression() == location
}

func (c *Checker) getTsPlusCompanionType(symbol *ast.Symbol) *Type {
	if symbol.Flags()&ast.SymbolFlagsValue == 0 && symbol.Flags()&(ast.SymbolFlagsInterface|ast.SymbolFlagsTypeAlias) != 0 && len(c.tsPlus.registry.companions[symbol]) != 0 {
		return c.getDeclaredTypeOfSymbol(symbol)
	}
	return nil
}

func (c *Checker) lookupTsPlusCompanion(location *ast.Node, symbols ast.SymbolTable, name string, meaning ast.SymbolFlags) *ast.Symbol {
	if len(c.tsPlus.registry.companions) == 0 || meaning&ast.SymbolFlagsValue == 0 || !tsPlusCompanionUse(location) {
		return nil
	}
	symbol := c.getSymbol(symbols, name, ast.SymbolFlagsType)
	if symbol != nil && len(c.TsPlusCompanionTags(symbol)) != 0 {
		if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
			return c.resolveAlias(symbol)
		}
		return symbol
	}
	return nil
}

func (c *Checker) resolveTsPlusName(location *ast.Node, name string, meaning ast.SymbolFlags, excludeGlobals bool) *ast.Symbol {
	if location == nil || excludeGlobals {
		return nil
	}
	registration, ok := c.tsPlus.registry.globals[name]
	if !ok {
		return nil
	}
	// Probe all ordinary meanings with fallback disabled. Even a local type
	// hides a world value; per-scope companion lookup already ran above.
	resolver := c.createNameResolver()
	resolver.ResolveFallback = nil
	resolver.LookupFallback = nil
	resolver.OnFailedToResolveSymbol = nil
	resolver.OnSuccessfullyResolvedSymbol = nil
	ordinary := resolver.Resolve(location, name, ast.SymbolFlagsAll, nil, false, excludeGlobals)
	if ordinary != nil {
		return nil
	}
	target := c.resolveAlias(registration.Symbol)
	if target == c.unknownSymbol {
		return nil
	}
	if target.Flags()&meaning == 0 && !(meaning&ast.SymbolFlagsValue != 0 && tsPlusCompanionUse(location) && len(c.TsPlusCompanionTags(target)) != 0) {
		return nil
	}
	// Name provenance, like the ordinary resolved-symbol cache, is independent
	// of overload applicability. Only adaptation plans require candidate commit.
	// Accessibility probes may use a containing declaration as the location.
	// Only a lexical identifier can require a generated reference at runtime.
	if ast.IsIdentifier(location) && location.Text() == name {
		c.tsPlus.registry.globalUses[location] = registration
		c.stageTsPlusGlobal(location)
	}
	if target.Flags()&ast.SymbolFlagsValue == 0 && meaning&ast.SymbolFlagsValue != 0 && tsPlusCompanionUse(location) {
		return target
	}
	return registration.Symbol
}

func (c *Checker) tsPlusErasedGlobalUse(node *ast.Node) bool {
	for node.Parent != nil && (ast.IsQualifiedName(node.Parent) || ast.IsPropertyAccessExpression(node.Parent)) {
		node = node.Parent
	}
	return ast.IsPartOfTypeNode(node) || IsInTypeQuery(node) || c.isInAmbientOrTypeNode(node)
}

// A fallback use gets its own generated import in the consuming file. It must
// not affect elision of the original alias in an unrelated registration file.
func (c *Checker) isTsPlusGlobalAliasUse(symbol *ast.Symbol, location *ast.Node) bool {
	registration, ok := c.tsPlus.registry.globalUses[location]
	return ok && registration.Symbol == symbol
}

func (c *Checker) stageTsPlusGlobal(node *ast.Node) {
	if registration, ok := c.tsPlus.registry.globalUses[node]; ok && c.tsPlus.candidate != nil {
		result := c.tsPlus.results[node].clone()
		for candidate := c.tsPlus.candidate; candidate != nil; candidate = candidate.parent {
			if pending, found := candidate.pending[node]; found {
				result = pending.clone()
				break
			}
		}
		result.Plan.Globals = []tsplus.Global{{Identifier: node, Operation: registration.Operation}}
		c.tsPlus.candidate.set(node, result)
	}
}

// TsPlusGlobalAtLocation exposes successful fallback provenance even when a
// prior silent symbol query populated the ordinary name-resolution cache.
func (c *Checker) TsPlusGlobalAtLocation(node *ast.Node) (TsPlusRegistration, bool) {
	registration, ok := c.tsPlus.registry.globalUses[node]
	return registration, ok
}
