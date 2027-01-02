package checker

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func (c *Checker) registerNeoscriptGlobal(a neoscript.Annotation) {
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
		registration := NeoscriptRegistration{Annotation: a, Symbol: symbol, Operation: neoscript.Operation{
			Kind: a.Kind, Annotation: a.ID, Name: specifier.Name().Text(), Declaration: specifier,
			Source: ast.GetSourceFileOfNode(a.Declaration), ExportName: exportName, Location: declaration.ModuleSpecifier.Text(),
		}}
		c.neoscript.registry.globals[specifier.Name().Text()] = registration
		c.neoscript.registry.defining = append(c.neoscript.registry.defining, registration)
	}
}

func (c *Checker) checkNeoscriptGlobalImports(file *ast.SourceFile) {
	for a := range c.neoscript.index.SourceAnnotations(file) {
		if a.Kind == neoscript.AnnotationGlobalImport && a.Declaration != nil {
			module := a.Declaration.AsImportDeclaration().ModuleSpecifier
			if module != nil && tspath.IsExternalModuleNameRelative(module.Text()) {
				c.error(module, diagnostics.Global_import_path_cannot_be_relative)
			}
		}
	}
}

func neoscriptCompanionUse(location *ast.Node) bool {
	if location == nil || location.Parent == nil {
		return false
	}
	parent := location.Parent
	return (ast.IsPropertyAccessExpression(parent) || ast.IsCallExpression(parent)) && parent.Expression() == location && !ast.IsOptionalChain(parent)
}

func (c *Checker) checkNeoscriptQualifiedCompanion(node *ast.Node) *Type {
	if len(c.neoscript.registry.companions) == 0 || !neoscriptCompanionUse(node) || neoscriptUnsupportedMemberChain(node.Parent) || neoscriptMemberWrite(node.Parent) {
		return nil
	}
	var names []string
	rootNode := node
	for ast.IsPropertyAccessExpression(rootNode) {
		if ast.IsOptionalChain(rootNode) || !ast.IsIdentifier(rootNode.Name()) {
			return nil
		}
		names = append(names, rootNode.Name().Text())
		rootNode = rootNode.Expression()
	}
	if !ast.IsIdentifier(rootNode) {
		return nil
	}
	root := c.resolveNeoscriptNameNoFallback(rootNode, rootNode.Text(), ast.SymbolFlagsValue|ast.SymbolFlagsNamespace)
	if root == nil || root == c.unknownSymbol || c.getSymbolFlags(root)&ast.SymbolFlagsNamespace == 0 {
		return nil
	}
	container := root
	for i, name := range slices.Backward(names) {
		container = c.getMergedSymbol(container)
		if c.neoscriptQualifiedRuntimeWins(container, name) {
			return nil
		}
		next := c.getMergedSymbol(c.getExportsOfSymbol(container).Get(name))
		if next == nil && container.Flags()&ast.SymbolFlagsAlias != 0 {
			target := c.resolveAlias(container)
			if target == c.unknownSymbol {
				return nil
			}
			target = c.getMergedSymbol(target)
			if c.neoscriptQualifiedRuntimeWins(target, name) {
				return nil
			}
			next = c.getMergedSymbol(c.getExportsOfSymbol(target).Get(name))
		}
		if next == nil || next == c.unknownSymbol || (i != 0 && c.getSymbolFlags(next)&ast.SymbolFlagsNamespace == 0) {
			return nil
		}
		container = next
	}
	if container.Flags()&ast.SymbolFlagsValue != 0 {
		return nil
	}
	if container.Flags()&ast.SymbolFlagsAlias != 0 {
		container = c.getMergedSymbol(c.resolveAlias(container))
	}
	if container == c.unknownSymbol {
		return nil
	}
	t := c.getNeoscriptCompanionType(container)
	if t == nil {
		return nil
	}
	c.symbolReferenced(root, ast.SymbolFlagsNamespace)
	c.symbolNodeLinks.Get(node).resolvedSymbol = container
	return t
}

func (c *Checker) neoscriptQualifiedRuntimeWins(container *ast.Symbol, name string) bool {
	container = c.getMergedSymbol(container)
	if c.neoscriptRuntimePropertyWins(container, name) {
		return true
	}
	if container.Flags()&ast.SymbolFlagsAlias != 0 {
		container = c.resolveAlias(container)
	}
	if container == c.unknownSymbol {
		return false
	}
	// Inspect the runtime target without replacing the original export table.
	container = c.resolveExternalModuleSymbol(c.getMergedSymbol(container), false /*dontResolveAlias*/)
	return c.neoscriptRuntimePropertyWins(container, name)
}

func (c *Checker) neoscriptRuntimePropertyWins(container *ast.Symbol, name string) bool {
	if container.Flags()&(ast.SymbolFlagsValue&^ast.SymbolFlagsValueModule) == 0 {
		return false
	}
	t := c.getTypeOfSymbol(container)
	return IsTypeAny(t) || t == c.silentNeverType || c.getPropertyOfTypeEx(t, name, false, false) != nil || c.getApplicableIndexInfoForName(c.getApparentType(t), name) != nil
}

func (c *Checker) getNeoscriptCompanionType(symbol *ast.Symbol) *Type {
	if symbol.Flags()&ast.SymbolFlagsValue == 0 && symbol.Flags()&(ast.SymbolFlagsInterface|ast.SymbolFlagsTypeAlias) != 0 && len(c.neoscript.registry.companions[symbol]) != 0 {
		return c.getDeclaredTypeOfSymbol(symbol)
	}
	return nil
}

func (c *Checker) lookupNeoscriptCompanion(location *ast.Node, symbols ast.SymbolTable, name string, meaning ast.SymbolFlags) *ast.Symbol {
	if len(c.neoscript.registry.companions) == 0 || meaning&ast.SymbolFlagsValue == 0 || !neoscriptCompanionUse(location) {
		return nil
	}
	symbol := c.getSymbol(symbols, name, ast.SymbolFlagsType)
	if symbol != nil && len(c.NeoscriptCompanionTags(symbol)) != 0 {
		if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
			return c.resolveAlias(symbol)
		}
		return symbol
	}
	return nil
}

func (c *Checker) resolveNeoscriptName(location *ast.Node, name string, meaning ast.SymbolFlags, excludeGlobals bool) *ast.Symbol {
	if location == nil || excludeGlobals {
		return nil
	}
	registration, ok := c.neoscript.registry.globals[name]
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
	if target.Flags()&meaning == 0 && !(meaning&ast.SymbolFlagsValue != 0 && neoscriptCompanionUse(location) && len(c.NeoscriptCompanionTags(target)) != 0) {
		return nil
	}
	// Name provenance, like the ordinary resolved-symbol cache, is independent
	// of overload applicability. Only adaptation plans require candidate commit.
	// Accessibility probes may use a containing declaration as the location.
	// Only a lexical identifier can require a generated reference at runtime.
	if ast.IsIdentifier(location) && location.Text() == name {
		c.neoscript.registry.globalUses[location] = registration
		c.stageNeoscriptGlobal(location)
	}
	if target.Flags()&ast.SymbolFlagsValue == 0 && meaning&ast.SymbolFlagsValue != 0 && neoscriptCompanionUse(location) {
		return target
	}
	return registration.Symbol
}

func (c *Checker) neoscriptErasedGlobalUse(node *ast.Node) bool {
	for node.Parent != nil && (ast.IsQualifiedName(node.Parent) || ast.IsPropertyAccessExpression(node.Parent)) {
		node = node.Parent
	}
	return ast.IsPartOfTypeNode(node) || IsInTypeQuery(node) || c.isInAmbientOrTypeNode(node)
}

// A fallback use gets its own generated import in the consuming file. It must
// not affect elision of the original alias in an unrelated registration file.
func (c *Checker) isNeoscriptGlobalAliasUse(symbol *ast.Symbol, location *ast.Node) bool {
	registration, ok := c.neoscript.registry.globalUses[location]
	return ok && registration.Symbol == symbol
}

func (c *Checker) stageNeoscriptGlobal(node *ast.Node) {
	if registration, ok := c.neoscript.registry.globalUses[node]; ok && c.neoscript.candidate != nil {
		result := c.neoscript.results[node].clone()
		for candidate := c.neoscript.candidate; candidate != nil; candidate = candidate.parent {
			if pending, found := candidate.get(node); found {
				result = pending.clone()
				break
			}
		}
		result.Plan.Globals = []neoscript.Global{{Identifier: node, Operation: registration.Operation}}
		c.neoscript.candidate.set(node, result)
	}
}

// NeoscriptGlobalAtLocation exposes successful fallback provenance even when a
// prior silent symbol query populated the ordinary name-resolution cache.
func (c *Checker) NeoscriptGlobalAtLocation(node *ast.Node) (NeoscriptRegistration, bool) {
	registration, ok := c.neoscript.registry.globalUses[node]
	return registration, ok
}
