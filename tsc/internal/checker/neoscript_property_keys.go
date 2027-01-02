package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func (c *Checker) resolveNeoscriptNameNoFallback(location *ast.Node, name string, meaning ast.SymbolFlags) *ast.Symbol {
	resolver := c.createNameResolver()
	resolver.ResolveFallback = nil
	resolver.LookupFallback = nil
	resolver.OnFailedToResolveSymbol = nil
	resolver.OnSuccessfullyResolvedSymbol = nil
	return resolver.Resolve(location, name, meaning, nil, false, false)
}

func neoscriptIsImmediatelyInvokedFunction(fn *ast.Node) bool {
	if fn == nil {
		return false
	}
	node := fn
	for node.Parent != nil && ast.IsOuterExpression(node.Parent, ast.OEKAll) {
		node = node.Parent
	}
	return node.Parent != nil && ast.IsCallOrNewExpression(node.Parent) && ast.SkipOuterExpressions(node.Parent.Expression(), ast.OEKAll) == fn
}

func neoscriptCrossesDeferredBoundary(node, parent *ast.Node) bool {
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction,
		ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor, ast.KindConstructor:
		return node == parent.Body() && !neoscriptIsImmediatelyInvokedFunction(parent)
	case ast.KindParameter:
		return (node == parent.Initializer() || node == parent.Name()) && ast.IsFunctionLikeDeclaration(parent.Parent) && !neoscriptIsImmediatelyInvokedFunction(parent.Parent)
	case ast.KindPropertyDeclaration:
		return node == parent.Initializer() && !ast.HasStaticModifier(parent)
	}
	return false
}

func neoscriptEagerlyInitializingDeclaration(declaration, location *ast.Node) bool {
	if declaration == nil || location == nil {
		return false
	}
	for node := location; node != nil; node = node.Parent {
		if node == declaration {
			return true
		}
		parent := node.Parent
		if parent == nil {
			break
		}
		if parent == declaration {
			return true
		}
		if neoscriptCrossesDeferredBoundary(node, parent) {
			return false
		}
	}
	return false
}

func (c *Checker) neoscriptKeyDeclaredBeforeUse(decl, location *ast.Node) bool {
	if !c.isBlockScopedNameDeclaredBeforeUse(decl, location) {
		return false
	}
	if ast.GetSourceFileOfNode(decl) != ast.GetSourceFileOfNode(location) {
		return true
	}
	if decl.Pos() <= location.Pos() {
		return true
	}
	declContainer := ast.GetEnclosingBlockScopeContainer(decl)
	for node := location; node != nil && node != declContainer; node = node.Parent {
		if neoscriptCrossesDeferredBoundary(node, node.Parent) {
			return true
		}
	}
	return false
}

func neoscriptEnclosingNamespace(decl *ast.Node) *ast.Node {
	if decl == nil {
		return nil
	}
	parent := decl.Parent
	if ast.IsVariableDeclaration(decl) {
		if parent == nil || parent.Parent == nil {
			return nil
		}
		parent = parent.Parent.Parent
	}
	if parent == nil {
		return nil
	}
	if ast.IsModuleBlock(parent) && parent.Parent != nil && ast.IsModuleDeclaration(parent.Parent) {
		return parent.Parent
	}
	if ast.IsModuleDeclaration(decl) && ast.IsModuleDeclaration(parent) {
		return parent
	}
	return nil
}

func (c *Checker) neoscriptIsRuntimeExport(moduleSymbol *ast.Symbol, exportName string, exported, target *ast.Symbol) bool {
	if exported == nil || target == nil {
		return false
	}
	if c.getTypeOnlyAliasDeclarationEx(exported, ast.SymbolFlagsValue) != nil {
		return false
	}
	if moduleSymbol != nil && c.moduleSymbolLinks.Get(moduleSymbol).typeOnlyExportStarMap[exportName] != nil {
		return false
	}
	return c.getSymbolIfSameReference(exported, target) != nil
}

func (c *Checker) neoscriptFindRuntimeExport(moduleSymbol *ast.Symbol, exports ast.SymbolTable, target *ast.Symbol, preferredName string) (string, bool) {
	if exports == nil || target == nil {
		return "", false
	}
	normalized := c.getExportSymbolOfValueSymbolIfExported(target)
	if normalized == nil {
		normalized = target
	}
	if preferredName != "" {
		if exported := exports.Get(preferredName); exported != nil && c.neoscriptIsRuntimeExport(moduleSymbol, preferredName, exported, normalized) {
			return preferredName, true
		}
	}
	for name, exported := range exports.All() {
		if c.neoscriptIsRuntimeExport(moduleSymbol, name, exported, normalized) {
			return name, true
		}
	}
	return "", false
}

type neoscriptKeyStep struct {
	symbol *ast.Symbol
	decl   *ast.Node
	member string
}

// resolveSymbolKeyChain validates the leaf symbol declaration and walks up any
// enclosing class and namespace containers. Returned steps are ordered from
// leaf (index 0) to outermost root (last index); step.member is the property
// name used to access step i-1 from step i (empty on index 0).
// When requireTopLevel is false, walking stops at the first unexported enclosing
// namespace boundary instead of failing, allowing same-file lexical roots to be
// resolved directly.
func (d *neoscriptDeriver) resolveSymbolKeyChain(keySymbol *ast.Symbol, decl *ast.Node, allowAmbient, requireTopLevel bool) ([]neoscriptKeyStep, bool) {
	c := d.c
	if !allowAmbient && c.isInAmbientOrTypeNode(decl) {
		return nil, false
	}

	var steps []neoscriptKeyStep
	currentSymbol := keySymbol
	currentDecl := decl

	switch {
	case ast.IsVariableDeclaration(decl):
		if !allowAmbient && decl.Initializer() == nil {
			return nil, false
		}
		if decl.Name() == nil || !ast.IsIdentifier(decl.Name()) {
			return nil, false
		}
		steps = append(steps, neoscriptKeyStep{symbol: keySymbol, decl: decl})

	case ast.IsPropertyDeclaration(decl):
		if !ast.HasStaticModifier(decl) || !ast.HasSyntacticModifier(decl, ast.ModifierFlagsReadonly) {
			return nil, false
		}
		if !allowAmbient && decl.Initializer() == nil {
			return nil, false
		}
		name := decl.Name()
		if name == nil || ast.IsPrivateIdentifier(name) || (!ast.IsIdentifier(name) && !ast.IsStringLiteral(name)) {
			return nil, false
		}
		classDecl := decl.Parent
		if classDecl == nil || !ast.IsClassDeclaration(classDecl) || classDecl.Name() == nil || !ast.IsIdentifier(classDecl.Name()) {
			return nil, false
		}
		if !allowAmbient && c.isInAmbientOrTypeNode(classDecl) {
			return nil, false
		}
		classSymbol := c.getSymbolOfDeclaration(classDecl)
		if classSymbol == nil {
			return nil, false
		}
		containingType := c.getTypeOfSymbol(classSymbol)
		if !c.isPropertyAccessible(d.location, false, false, containingType, keySymbol) {
			return nil, false
		}
		steps = append(steps, neoscriptKeyStep{symbol: keySymbol, decl: decl})
		steps = append(steps, neoscriptKeyStep{symbol: classSymbol, decl: classDecl, member: name.Text()})
		currentSymbol = classSymbol
		currentDecl = classDecl

	default:
		return nil, false
	}

	for {
		nsDecl := neoscriptEnclosingNamespace(currentDecl)
		if nsDecl == nil {
			break
		}
		if allowAmbient && nsDecl.Name() != nil && ast.IsStringLiteral(nsDecl.Name()) && nsDecl.Flags&ast.NodeFlagsAmbient != 0 {
			// External ambient module declaration (`declare module "lib"`) is a
			// module boundary rather than a runtime namespace segment.
			break
		}
		if nsDecl.Name() == nil || !ast.IsIdentifier(nsDecl.Name()) {
			if !requireTopLevel {
				break
			}
			return nil, false
		}
		if !allowAmbient && c.isInAmbientOrTypeNode(nsDecl) {
			if !requireTopLevel {
				break
			}
			return nil, false
		}
		nsSymbol := c.getSymbolOfDeclaration(nsDecl)
		if nsSymbol == nil {
			if !requireTopLevel {
				break
			}
			return nil, false
		}
		preferred := ""
		if currentDecl.Name() != nil && ast.IsIdentifier(currentDecl.Name()) {
			preferred = currentDecl.Name().Text()
		}
		exportName, ok := c.neoscriptFindRuntimeExport(nil, c.getExportsOfSymbol(nsSymbol), currentSymbol, preferred)
		if !ok {
			if !requireTopLevel {
				break
			}
			return nil, false
		}
		steps = append(steps, neoscriptKeyStep{symbol: nsSymbol, decl: nsDecl, member: exportName})
		currentSymbol = nsSymbol
		currentDecl = nsDecl
	}

	return steps, true
}

func (d *neoscriptDeriver) resolveSymbolPropertyKey(property *ast.Symbol, isRoot bool) *neoscript.DerivationPropertyKey {
	c := d.c
	nameType := c.getLiteralTypeFromProperty(property, TypeFlagsUniqueESSymbol, true)
	if nameType.flags&TypeFlagsUniqueESSymbol == 0 {
		return nil
	}
	keySymbol := nameType.AsUniqueESSymbolType().symbol
	if keySymbol == nil {
		return nil
	}
	decl := keySymbol.ValueDeclaration()
	if decl == nil {
		return nil
	}

	// Well-known symbols from the default-library global SymbolConstructor.
	declFile := ast.GetSourceFileOfNode(decl)
	if decl.Parent != nil && c.isGlobalSymbolConstructor(decl.Parent) && declFile != nil && c.program.IsSourceFileDefaultLibrary(declFile.PathKey()) {
		if decl.Name() == nil || !ast.IsIdentifier(decl.Name()) {
			return nil
		}
		globalSymbol := c.getGlobalESSymbolConstructorSymbolOrNil()
		if globalSymbol == nil {
			return nil
		}
		resolved := c.resolveNeoscriptNameNoFallback(d.location, "Symbol", ast.SymbolFlagsValue)
		if resolved == nil || c.getSymbolIfSameReference(resolved, globalSymbol) == nil {
			return nil
		}
		return &neoscript.DerivationPropertyKey{
			Kind: neoscript.PropertyKeyWellKnown,
			Name: decl.Name().Text(),
		}
	}

	callFile := ast.GetSourceFileOfNode(d.location)
	if declFile == nil || callFile == nil {
		return nil
	}

	if declFile == callFile {
		return d.resolveSameFileSymbolPropertyKey(keySymbol, decl)
	}
	return d.resolveCrossFileSymbolPropertyKey(keySymbol, decl, callFile, declFile, isRoot)
}

func (c *Checker) neoscriptIsOrdinaryRuntimeImport(specifier *ast.Node) bool {
	if specifier == nil || specifier.Parent == nil || !ast.IsImportDeclaration(specifier.Parent) {
		return false
	}
	importDecl := specifier.Parent.AsImportDeclaration()
	if importDecl.ModuleSpecifier != specifier {
		return false
	}
	clause := importDecl.ImportClause
	if clause == nil {
		// Side-effect import: import "./mod.js";
		return true
	}
	ic := clause.AsImportClause()
	if ic.IsTypeOnly() {
		return false
	}
	if ic.Name() != nil {
		if sym := c.getSymbolOfDeclaration(clause); sym != nil {
			target := c.resolveAlias(sym)
			if target != nil && target != c.unknownSymbol && target.Flags()&ast.SymbolFlagsValue != 0 && c.getTypeOnlyAliasDeclarationEx(sym, ast.SymbolFlagsValue) == nil {
				return true
			}
		}
	}
	if ic.NamedBindings != nil {
		if ast.IsNamespaceImport(ic.NamedBindings) {
			return true
		}
		if ast.IsNamedImports(ic.NamedBindings) {
			for _, elem := range ic.NamedBindings.AsNamedImports().Elements.Nodes {
				if elem.AsImportSpecifier().IsTypeOnly {
					continue
				}
				sym := c.getSymbolOfDeclaration(elem)
				if sym == nil {
					continue
				}
				target := c.resolveAlias(sym)
				if target != nil && target != c.unknownSymbol && target.Flags()&ast.SymbolFlagsValue != 0 && c.getTypeOnlyAliasDeclarationEx(sym, ast.SymbolFlagsValue) == nil {
					return true
				}
			}
		}
	}
	return false
}

func (d *neoscriptDeriver) matchModuleKeyExport(moduleSymbol *ast.Symbol, location string, steps []neoscriptKeyStep) *neoscript.DerivationPropertyKey {
	if moduleSymbol == nil || location == "" || len(steps) == 0 {
		return nil
	}
	c := d.c
	exports := c.getExportsOfModule(moduleSymbol)
	if exports == nil {
		return nil
	}

	root := steps[len(steps)-1]
	preferred := ""
	if root.decl.Name() != nil && ast.IsIdentifier(root.decl.Name()) {
		preferred = root.decl.Name().Text()
	}
	if exportName, ok := c.neoscriptFindRuntimeExport(moduleSymbol, exports, root.symbol, preferred); ok {
		var members []string
		for i := len(steps) - 1; i >= 1; i-- {
			members = append(members, steps[i].member)
		}
		return &neoscript.DerivationPropertyKey{
			Kind: neoscript.PropertyKeyExported,
			Operation: neoscript.Operation{
				Kind:        neoscript.AnnotationDerive,
				Declaration: root.decl,
				Source:      ast.GetSourceFileOfNode(root.decl),
				ExportName:  exportName,
				Location:    location,
			},
			Members: members,
		}
	}

	if len(steps) > 1 {
		leaf := steps[0]
		preferredLeaf := ""
		if leaf.decl.Name() != nil && ast.IsIdentifier(leaf.decl.Name()) {
			preferredLeaf = leaf.decl.Name().Text()
		}
		if exportName, ok := c.neoscriptFindRuntimeExport(moduleSymbol, exports, leaf.symbol, preferredLeaf); ok {
			return &neoscript.DerivationPropertyKey{
				Kind: neoscript.PropertyKeyExported,
				Operation: neoscript.Operation{
					Kind:        neoscript.AnnotationDerive,
					Declaration: leaf.decl,
					Source:      ast.GetSourceFileOfNode(leaf.decl),
					ExportName:  exportName,
					Location:    location,
				},
			}
		}
	}

	return nil
}

type neoscriptConsumerRoute uint8

const (
	neoscriptRouteUnknown neoscriptConsumerRoute = iota
	neoscriptRouteClear
	neoscriptRouteTypeOnlyExport
)

func (c *Checker) neoscriptAnnotatedLocation(decl *ast.Node) string {
	for _, a := range c.neoscript.annotations[decl] {
		if a.Kind == neoscript.AnnotationLocation {
			if a.Target != "" {
				return a.Target
			}
			if a.Location != "" {
				return a.Location
			}
		}
	}
	return ""
}

func (c *Checker) resolveNeoscriptFallbackModule(file *ast.SourceFile, location string) *ast.Symbol {
	if location == "" {
		return nil
	}
	for _, specifier := range file.Imports() {
		if specifier.Text() == location {
			if module := c.resolveExternalModuleName(specifier, specifier, true, nil); module != nil {
				return module
			}
		}
	}
	if module := c.resolveExternalModule(file.AsNode(), location, nil, nil, false, nil); module != nil {
		return module
	}
	if host, ok := c.program.(neoscriptImportLocationProgram); ok {
		if source := host.NeoscriptResolveEmitModule(file, location); source != nil {
			return c.getSymbolOfDeclaration(source.AsNode())
		}
	}
	return nil
}

func (d *neoscriptDeriver) proveConsumerRoute(isRoot bool, keySymbol *ast.Symbol, declFile *ast.SourceFile) neoscriptConsumerRoute {
	if !isRoot || !d.isDeriveCall || !ast.IsCallExpression(d.location) {
		return neoscriptRouteUnknown
	}
	typeArgs := d.location.TypeArguments()
	if len(typeArgs) != 1 {
		return neoscriptRouteUnknown
	}
	return d.c.neoscriptTraceTypeNodeRoute(typeArgs[0], keySymbol, declFile, map[*ast.Symbol]bool{})
}

func (c *Checker) neoscriptTraceTypeNodeRoute(node *ast.Node, keySymbol *ast.Symbol, declFile *ast.SourceFile, visited map[*ast.Symbol]bool) neoscriptConsumerRoute {
	for node != nil && ast.IsParenthesizedTypeNode(node) {
		node = node.AsParenthesizedTypeNode().Type
	}
	if node == nil {
		return neoscriptRouteUnknown
	}
	switch node.Kind {
	case ast.KindTypeReference:
		ref := node.AsTypeReferenceNode()
		if ref.TypeArguments != nil && len(ref.TypeArguments.Nodes) > 0 {
			return neoscriptRouteUnknown
		}
		return c.neoscriptTraceEntityNameRoute(ref.TypeName, ast.SymbolFlagsType, keySymbol, declFile, visited)
	case ast.KindTypeLiteral:
		if ast.GetSourceFileOfNode(node) == declFile {
			return neoscriptRouteClear
		}
		return c.neoscriptTraceMembersRoute(node.AsTypeLiteralNode().Members, keySymbol, declFile, visited)
	}
	return neoscriptRouteUnknown
}

func (c *Checker) neoscriptTraceMembersRoute(members *ast.NodeList, keySymbol *ast.Symbol, declFile *ast.SourceFile, visited map[*ast.Symbol]bool) neoscriptConsumerRoute {
	if members == nil {
		return neoscriptRouteUnknown
	}
	for _, member := range members.Nodes {
		if !ast.IsPropertySignatureDeclaration(member) {
			continue
		}
		name := member.Name()
		if name == nil || !ast.IsComputedPropertyName(name) {
			continue
		}
		expr := name.AsComputedPropertyName().Expression
		sym := c.getSymbolAtLocation(expr, true)
		if sym == nil {
			continue
		}
		resolved := sym
		if resolved.Flags()&ast.SymbolFlagsAlias != 0 {
			resolved = c.resolveAlias(resolved)
		}
		if c.getSymbolIfSameReference(resolved, keySymbol) == nil {
			continue
		}
		return c.neoscriptTraceValueExprRoute(expr, keySymbol, declFile, visited)
	}
	return neoscriptRouteUnknown
}

func (c *Checker) neoscriptTraceValueExprRoute(expr *ast.Node, keySymbol *ast.Symbol, declFile *ast.SourceFile, visited map[*ast.Symbol]bool) neoscriptConsumerRoute {
	for expr != nil && ast.IsParenthesizedExpression(expr) {
		expr = expr.AsParenthesizedExpression().Expression
	}
	if expr == nil {
		return neoscriptRouteUnknown
	}
	switch expr.Kind {
	case ast.KindIdentifier:
		sym := c.resolveEntityName(expr, ast.SymbolFlagsValue, true, true, nil)
		if sym == nil {
			return neoscriptRouteUnknown
		}
		return c.neoscriptTraceSymbolRoute(sym, ast.SymbolFlagsValue, keySymbol, declFile, visited)
	case ast.KindPropertyAccessExpression:
		pa := expr.AsPropertyAccessExpression()
		return c.neoscriptTraceQualifiedRoute(pa.Expression, pa.Name().Text(), ast.SymbolFlagsValue, keySymbol, declFile, visited)
	}
	return neoscriptRouteUnknown
}

func (c *Checker) neoscriptTraceEntityNameRoute(name *ast.Node, meaning ast.SymbolFlags, keySymbol *ast.Symbol, declFile *ast.SourceFile, visited map[*ast.Symbol]bool) neoscriptConsumerRoute {
	if name == nil {
		return neoscriptRouteUnknown
	}
	switch name.Kind {
	case ast.KindIdentifier:
		sym := c.resolveEntityName(name, meaning, true, true, nil)
		if sym == nil {
			return neoscriptRouteUnknown
		}
		return c.neoscriptTraceSymbolRoute(sym, meaning, keySymbol, declFile, visited)
	case ast.KindQualifiedName:
		qn := name.AsQualifiedName()
		return c.neoscriptTraceQualifiedRoute(qn.Left, qn.Right.Text(), meaning, keySymbol, declFile, visited)
	}
	return neoscriptRouteUnknown
}

func (c *Checker) neoscriptTraceQualifiedRoute(left *ast.Node, rightName string, meaning ast.SymbolFlags, keySymbol *ast.Symbol, declFile *ast.SourceFile, visited map[*ast.Symbol]bool) neoscriptConsumerRoute {
	container, route := c.neoscriptResolveContainerNoBarrier(left, visited)
	if route != neoscriptRouteClear || container == nil {
		return route
	}
	var exports ast.SymbolTable
	if container.Flags()&ast.SymbolFlagsValueModule != 0 {
		exports = c.getExportsOfModule(container)
		if c.moduleSymbolLinks.Get(container).typeOnlyExportStarMap[rightName] != nil {
			return neoscriptRouteTypeOnlyExport
		}
	} else {
		exports = c.getExportsOfSymbol(container)
	}
	if exports == nil {
		return neoscriptRouteUnknown
	}
	member := exports.Get(rightName)
	if member == nil {
		return neoscriptRouteUnknown
	}
	return c.neoscriptTraceSymbolRoute(member, meaning, keySymbol, declFile, visited)
}

func (c *Checker) neoscriptResolveContainerNoBarrier(node *ast.Node, visited map[*ast.Symbol]bool) (*ast.Symbol, neoscriptConsumerRoute) {
	if node == nil {
		return nil, neoscriptRouteUnknown
	}
	var sym *ast.Symbol
	switch node.Kind {
	case ast.KindIdentifier:
		sym = c.resolveEntityName(node, ast.SymbolFlagsNamespace|ast.SymbolFlagsValue|ast.SymbolFlagsAlias, true, true, nil)
	case ast.KindQualifiedName:
		qn := node.AsQualifiedName()
		parent, route := c.neoscriptResolveContainerNoBarrier(qn.Left, visited)
		if route != neoscriptRouteClear || parent == nil {
			return nil, route
		}
		var exports ast.SymbolTable
		if parent.Flags()&ast.SymbolFlagsValueModule != 0 {
			exports = c.getExportsOfModule(parent)
			if c.moduleSymbolLinks.Get(parent).typeOnlyExportStarMap[qn.Right.Text()] != nil {
				return nil, neoscriptRouteTypeOnlyExport
			}
		} else {
			exports = c.getExportsOfSymbol(parent)
		}
		if exports == nil {
			return nil, neoscriptRouteUnknown
		}
		sym = exports.Get(qn.Right.Text())
	case ast.KindPropertyAccessExpression:
		pa := node.AsPropertyAccessExpression()
		parent, route := c.neoscriptResolveContainerNoBarrier(pa.Expression, visited)
		if route != neoscriptRouteClear || parent == nil {
			return nil, route
		}
		var exports ast.SymbolTable
		if parent.Flags()&ast.SymbolFlagsValueModule != 0 {
			exports = c.getExportsOfModule(parent)
			if c.moduleSymbolLinks.Get(parent).typeOnlyExportStarMap[pa.Name().Text()] != nil {
				return nil, neoscriptRouteTypeOnlyExport
			}
		} else {
			exports = c.getExportsOfSymbol(parent)
		}
		if exports == nil {
			return nil, neoscriptRouteUnknown
		}
		sym = exports.Get(pa.Name().Text())
	default:
		return nil, neoscriptRouteUnknown
	}
	for sym != nil && sym.Flags()&ast.SymbolFlagsAlias != 0 {
		if visited[sym] {
			return nil, neoscriptRouteUnknown
		}
		visited[sym] = true
		decl := c.getDeclarationOfAliasSymbol(sym)
		if decl == nil {
			return nil, neoscriptRouteUnknown
		}
		switch decl.Kind {
		case ast.KindNamespaceImport:
			importDecl := ast.FindAncestorKind(decl, ast.KindImportDeclaration)
			if importDecl == nil || importDecl.AsImportDeclaration().ModuleSpecifier == nil {
				return nil, neoscriptRouteUnknown
			}
			mod := c.resolveExternalModuleName(importDecl, importDecl.AsImportDeclaration().ModuleSpecifier, true, nil)
			if mod == nil {
				return nil, neoscriptRouteUnknown
			}
			return mod, neoscriptRouteClear
		case ast.KindImportSpecifier:
			importDecl := ast.FindAncestorKind(decl, ast.KindImportDeclaration)
			if importDecl == nil || importDecl.AsImportDeclaration().ModuleSpecifier == nil {
				return nil, neoscriptRouteUnknown
			}
			mod := c.resolveExternalModuleName(importDecl, importDecl.AsImportDeclaration().ModuleSpecifier, true, nil)
			if mod == nil {
				return nil, neoscriptRouteUnknown
			}
			exportName := decl.Name().Text()
			if propName := decl.AsImportSpecifier().PropertyName; propName != nil {
				exportName = propName.Text()
			}
			exports := c.getExportsOfModule(mod)
			if c.moduleSymbolLinks.Get(mod).typeOnlyExportStarMap[exportName] != nil {
				return nil, neoscriptRouteTypeOnlyExport
			}
			if exports == nil {
				return nil, neoscriptRouteUnknown
			}
			sym = exports.Get(exportName)
		case ast.KindExportSpecifier:
			exportDecl := ast.FindAncestorKind(decl, ast.KindExportDeclaration)
			if exportDecl == nil {
				return nil, neoscriptRouteUnknown
			}
			if exportDecl.AsExportDeclaration().IsTypeOnly || decl.AsExportSpecifier().IsTypeOnly {
				return nil, neoscriptRouteTypeOnlyExport
			}
			if modSpec := exportDecl.AsExportDeclaration().ModuleSpecifier; modSpec != nil {
				mod := c.resolveExternalModuleName(exportDecl, modSpec, true, nil)
				if mod == nil {
					return nil, neoscriptRouteUnknown
				}
				exportName := decl.Name().Text()
				if propName := decl.AsExportSpecifier().PropertyName; propName != nil {
					exportName = propName.Text()
				}
				exports := c.getExportsOfModule(mod)
				if c.moduleSymbolLinks.Get(mod).typeOnlyExportStarMap[exportName] != nil {
					return nil, neoscriptRouteTypeOnlyExport
				}
				if exports == nil {
					return nil, neoscriptRouteUnknown
				}
				sym = exports.Get(exportName)
			} else {
				sym = c.getImmediateAliasedSymbol(sym)
			}
		default:
			return nil, neoscriptRouteUnknown
		}
	}
	if sym == nil || sym == c.unknownSymbol {
		return nil, neoscriptRouteUnknown
	}
	return sym, neoscriptRouteClear
}

func (c *Checker) neoscriptTraceModuleExportRoute(moduleSym *ast.Symbol, exportName string, meaning ast.SymbolFlags, keySymbol *ast.Symbol, declFile *ast.SourceFile, visited map[*ast.Symbol]bool) neoscriptConsumerRoute {
	if moduleSym == nil {
		return neoscriptRouteUnknown
	}
	exports := c.getExportsOfModule(moduleSym)
	if exports == nil {
		return neoscriptRouteUnknown
	}
	if c.moduleSymbolLinks.Get(moduleSym).typeOnlyExportStarMap[exportName] != nil {
		return neoscriptRouteTypeOnlyExport
	}
	exported := exports.Get(exportName)
	if exported == nil {
		return neoscriptRouteUnknown
	}
	return c.neoscriptTraceSymbolRoute(exported, meaning, keySymbol, declFile, visited)
}

func (c *Checker) neoscriptTraceSymbolRoute(sym *ast.Symbol, meaning ast.SymbolFlags, keySymbol *ast.Symbol, declFile *ast.SourceFile, visited map[*ast.Symbol]bool) neoscriptConsumerRoute {
	if sym == nil || sym == c.unknownSymbol {
		return neoscriptRouteUnknown
	}
	if visited[sym] {
		return neoscriptRouteUnknown
	}
	visited[sym] = true

	if sym.Flags()&ast.SymbolFlagsAlias != 0 {
		decl := c.getDeclarationOfAliasSymbol(sym)
		if decl == nil {
			return neoscriptRouteUnknown
		}
		switch decl.Kind {
		case ast.KindImportSpecifier:
			importDecl := ast.FindAncestorKind(decl, ast.KindImportDeclaration)
			if importDecl == nil || importDecl.AsImportDeclaration().ModuleSpecifier == nil {
				return neoscriptRouteUnknown
			}
			moduleSym := c.resolveExternalModuleName(importDecl, importDecl.AsImportDeclaration().ModuleSpecifier, true, nil)
			exportName := decl.Name().Text()
			if propName := decl.AsImportSpecifier().PropertyName; propName != nil {
				exportName = propName.Text()
			}
			return c.neoscriptTraceModuleExportRoute(moduleSym, exportName, meaning, keySymbol, declFile, visited)
		case ast.KindImportClause:
			importDecl := decl.Parent
			if importDecl == nil || !ast.IsImportDeclaration(importDecl) || importDecl.AsImportDeclaration().ModuleSpecifier == nil {
				return neoscriptRouteUnknown
			}
			moduleSym := c.resolveExternalModuleName(importDecl, importDecl.AsImportDeclaration().ModuleSpecifier, true, nil)
			return c.neoscriptTraceModuleExportRoute(moduleSym, ast.InternalSymbolNameDefault, meaning, keySymbol, declFile, visited)
		case ast.KindExportSpecifier:
			exportDecl := ast.FindAncestorKind(decl, ast.KindExportDeclaration)
			if exportDecl == nil {
				return neoscriptRouteUnknown
			}
			if exportDecl.AsExportDeclaration().IsTypeOnly || decl.AsExportSpecifier().IsTypeOnly {
				return neoscriptRouteTypeOnlyExport
			}
			if modSpec := exportDecl.AsExportDeclaration().ModuleSpecifier; modSpec != nil {
				moduleSym := c.resolveExternalModuleName(exportDecl, modSpec, true, nil)
				exportName := decl.Name().Text()
				if propName := decl.AsExportSpecifier().PropertyName; propName != nil {
					exportName = propName.Text()
				}
				return c.neoscriptTraceModuleExportRoute(moduleSym, exportName, meaning, keySymbol, declFile, visited)
			}
			target := c.getImmediateAliasedSymbol(sym)
			return c.neoscriptTraceSymbolRoute(target, meaning, keySymbol, declFile, visited)
		default:
			return neoscriptRouteUnknown
		}
	}

	if meaning == ast.SymbolFlagsValue {
		if valDecl := sym.ValueDeclaration(); valDecl != nil && ast.GetSourceFileOfNode(valDecl) == declFile {
			return neoscriptRouteClear
		}
		return neoscriptRouteUnknown
	}

	for _, decl := range sym.Declarations() {
		switch decl.Kind {
		case ast.KindTypeAliasDeclaration:
			ta := decl.AsTypeAliasDeclaration()
			if ta.TypeParameters != nil && len(ta.TypeParameters.Nodes) > 0 {
				return neoscriptRouteUnknown
			}
			return c.neoscriptTraceTypeNodeRoute(ta.Type, keySymbol, declFile, visited)
		case ast.KindInterfaceDeclaration:
			iface := decl.AsInterfaceDeclaration()
			if iface.TypeParameters != nil && len(iface.TypeParameters.Nodes) > 0 {
				return neoscriptRouteUnknown
			}
			if iface.HeritageClauses != nil && len(iface.HeritageClauses.Nodes) > 0 {
				return neoscriptRouteUnknown
			}
			if ast.GetSourceFileOfNode(decl) == declFile {
				return neoscriptRouteClear
			}
			return c.neoscriptTraceMembersRoute(iface.Members, keySymbol, declFile, visited)
		}
	}

	return neoscriptRouteUnknown
}

func (d *neoscriptDeriver) resolveCrossFileSymbolPropertyKey(keySymbol *ast.Symbol, decl *ast.Node, callFile, declFile *ast.SourceFile, isRoot bool) *neoscript.DerivationPropertyKey {
	c := d.c
	steps, ok := d.resolveSymbolKeyChain(keySymbol, decl, declFile.IsDeclarationFile, true)
	if !ok || len(steps) == 0 {
		return nil
	}

	for _, specifier := range callFile.Imports() {
		if !c.neoscriptIsOrdinaryRuntimeImport(specifier) {
			continue
		}
		moduleSymbol := c.resolveExternalModuleName(specifier, specifier, true, nil)
		if key := d.matchModuleKeyExport(moduleSymbol, specifier.Text(), steps); key != nil {
			return key
		}
	}

	// Fallback routes require a proven non-barrel consumer route.
	route := d.proveConsumerRoute(isRoot, keySymbol, declFile)
	if route != neoscriptRouteClear {
		return nil
	}

	root := steps[len(steps)-1]
	if annotatedLocation := c.neoscriptAnnotatedLocation(root.decl); annotatedLocation != "" {
		moduleSymbol := c.resolveNeoscriptFallbackModule(callFile, annotatedLocation)
		return d.matchModuleKeyExport(moduleSymbol, annotatedLocation, steps)
	}

	if !c.compilerOptions.NeoscriptEnabled.IsFalse() && c.compilerOptions.NeoscriptConfig != "" {
		if host, ok := c.program.(neoscriptImportLocationProgram); ok {
			if mappedLocation, diag := host.NeoscriptImportLocation(declFile.FileName().AsString()); diag == nil && mappedLocation != "" {
				moduleSymbol := c.resolveNeoscriptFallbackModule(callFile, mappedLocation)
				return d.matchModuleKeyExport(moduleSymbol, mappedLocation, steps)
			}
		}
	}

	return nil
}

func (d *neoscriptDeriver) canReferenceLocalDecl(decl *ast.Node, symbol *ast.Symbol) bool {
	c := d.c
	if decl == nil || decl.Name() == nil || !ast.IsIdentifier(decl.Name()) {
		return false
	}
	resolved := c.resolveNeoscriptNameNoFallback(d.location, decl.Name().Text(), ast.SymbolFlagsValue)
	if resolved == nil || c.getSymbolIfSameReference(resolved, symbol) == nil {
		return false
	}
	return c.neoscriptKeyDeclaredBeforeUse(decl, d.location) && !neoscriptEagerlyInitializingDeclaration(decl, d.location)
}

func (d *neoscriptDeriver) resolveSameFileSymbolPropertyKey(keySymbol *ast.Symbol, decl *ast.Node) *neoscript.DerivationPropertyKey {
	c := d.c
	if c.isInAmbientOrTypeNode(decl) {
		return nil
	}

	// First try a direct value reference to a lexical or namespace-local variable.
	if ast.IsVariableDeclaration(decl) && decl.Initializer() != nil && d.canReferenceLocalDecl(decl, keySymbol) {
		return &neoscript.DerivationPropertyKey{
			Kind:       neoscript.PropertyKeyLocal,
			Expression: decl.Name(),
		}
	}

	steps, ok := d.resolveSymbolKeyChain(keySymbol, decl, false, false)
	if !ok || len(steps) == 0 {
		return nil
	}

	// Try the innermost reachable lexical root (skipping index 0 if it's a class property).
	start := 0
	if ast.IsPropertyDeclaration(steps[0].decl) {
		start = 1
	}
	for rootIdx := start; rootIdx < len(steps); rootIdx++ {
		root := steps[rootIdx]
		if !d.canReferenceLocalDecl(root.decl, root.symbol) {
			continue
		}
		// All required declarations from leaf to root must be declared before use and not eagerly initializing.
		valid := true
		for i := 0; i <= rootIdx; i++ {
			reqDecl := steps[i].decl
			if !c.neoscriptKeyDeclaredBeforeUse(reqDecl, d.location) || neoscriptEagerlyInitializingDeclaration(reqDecl, d.location) {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		var members []string
		for i := rootIdx; i >= 1; i-- {
			members = append(members, steps[i].member)
		}
		return &neoscript.DerivationPropertyKey{
			Kind:       neoscript.PropertyKeyLocal,
			Expression: root.decl.Name(),
			Members:    members,
		}
	}

	return nil
}
