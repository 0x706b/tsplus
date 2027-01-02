package checker

import (
	"maps"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

func (c *Checker) collectNeoscriptRelevantSymbols(target *Type) []*ast.Symbol {
	worker := func(t *Type) []*ast.Symbol {
		symbols := c.collectNeoscriptSymbols(t, nil, nil)
		r := &c.neoscript.registry
		for i, flag := range []TypeFlags{TypeFlagsStringLike, TypeFlagsNumberLike, TypeFlagsBooleanLike, TypeFlagsBigIntLike} {
			if t.flags&flag != 0 && r.primitives[i] != nil {
				symbols = appendNeoscriptUnique(symbols, r.primitives[i])
			}
		}
		if c.isFunctionType(t) && r.primitives[4] != nil {
			symbols = appendNeoscriptUnique(symbols, r.primitives[4])
		}
		if isTupleType(t) {
			index := 6
			if t.TargetTupleType().readonly {
				index = 7
			}
			if r.primitives[index] != nil {
				symbols = appendNeoscriptUnique(symbols, r.primitives[index])
			}
		}
		if t.flags&TypeFlagsObject != 0 && r.primitives[5] != nil {
			symbols = appendNeoscriptUnique(symbols, r.primitives[5])
		}
		return symbols
	}
	symbols := worker(c.getBaseConstraintOrType(target))
	if len(symbols) == 0 {
		symbols = worker(target)
	}
	return symbols
}

func (c *Checker) neoscriptConstructorTarget(t *Type) (*ast.Symbol, *Type) {
	if t.kind == typeKindTypeApplication {
		t = t.AsTypeApplicationType().target
	}
	if t.kind != typeKindTypeConstructor {
		return nil, nil
	}
	ctor := t.AsTypeConstructorType()
	symbol := ctor.targetSymbol
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = c.resolveAlias(symbol)
	}
	return symbol, ctor.targetType
}

func (c *Checker) collectNeoscriptSymbols(target *Type, priorExcluded map[string]bool, priorSeen map[*Type]bool) []*ast.Symbol {
	excluded := maps.Clone(priorExcluded)
	if excluded == nil {
		excluded = make(map[string]bool)
	}
	seen := maps.Clone(priorSeen)
	if seen == nil {
		seen = make(map[*Type]bool)
	}
	var relevant []*ast.Symbol
	queue := []*Type{target}
	r := &c.neoscript.registry
	shouldInherit := func(symbol *ast.Symbol) bool {
		for _, tag := range r.tags[symbol] {
			if excluded[tag] {
				return false
			}
		}
		return true
	}
	addInherited := func(symbol *ast.Symbol) {
		if !shouldInherit(symbol) {
			return
		}
		for _, declaration := range symbol.Declarations() {
			switch declaration.Kind {
			case ast.KindInterfaceDeclaration, ast.KindClassDeclaration, ast.KindTypeAliasDeclaration:
				t := c.getTypeOfNode(declaration)
				if !seen[t] && !c.isErrorType(t) {
					seen[t] = true
					queue = append(queue, t)
				}
			}
		}
	}
	for len(queue) != 0 {
		t := queue[0]
		queue = queue[1:]
		symbol, alias := t.symbol, neoscriptAliasSymbol(t)
		if t.flags&TypeFlagsHigherKinded != 0 {
			var underlying *Type
			symbol, underlying = c.neoscriptConstructorTarget(t)
			if underlying != nil && !seen[underlying] {
				seen[underlying] = true
				queue = append(queue, underlying)
			}
		}
		for _, s := range []*ast.Symbol{symbol, alias} {
			if s != nil {
				for _, declaration := range s.Declarations() {
					for _, tag := range r.exclusions[declaration] {
						excluded[tag] = true
					}
				}
			}
		}
		if symbol != nil && shouldInherit(symbol) {
			relevant = appendNeoscriptUnique(relevant, symbol)
			c.cacheNeoscriptHeritage(symbol)
			for _, inherited := range r.inheritance[symbol] {
				addInherited(inherited)
			}
		}
		includeMembers := symbol == nil && alias == nil
		if alias != nil && shouldInherit(alias) {
			relevant = appendNeoscriptUnique(relevant, alias)
			for _, inherited := range r.inheritance[alias] {
				addInherited(inherited)
			}
			includeMembers = true
		}
		if includeMembers && t.flags&TypeFlagsUnion != 0 {
			var branches [][]*ast.Symbol
			for _, member := range t.Types() {
				if !seen[member] {
					branches = append(branches, c.collectNeoscriptSymbols(member, excluded, seen))
				}
			}
			for _, member := range t.Types() {
				seen[member] = true
			}
			if len(branches) != 0 {
				shortest := branches[0]
				for _, branch := range branches[1:] {
					if len(branch) < len(shortest) {
						shortest = branch
					}
				}
				for _, common := range shortest {
					if !shouldInherit(common) {
						continue
					}
					shared := true
					for _, branch := range branches {
						if !slices.Contains(branch, common) {
							shared = false
							break
						}
					}
					if shared {
						relevant = appendNeoscriptUnique(relevant, common)
					}
				}
			}
		}
		if includeMembers && t.flags&TypeFlagsIntersection != 0 {
			for _, member := range t.Types() {
				if !seen[member] {
					seen[member] = true
					queue = append(queue, member)
				}
			}
		}
	}
	return relevant
}

func (c *Checker) cacheNeoscriptHeritage(symbol *ast.Symbol) {
	r := &c.neoscript.registry
	if r.heritageDone[symbol] {
		return
	}
	r.heritageDone[symbol] = true
	add := func(s *ast.Symbol) {
		if s != nil {
			r.inheritance[symbol] = appendNeoscriptUnique(r.inheritance[symbol], s)
		}
	}
	for _, declaration := range symbol.Declarations() {
		var clauses *ast.NodeList
		switch declaration.Kind {
		case ast.KindClassDeclaration:
			clauses = declaration.AsClassDeclaration().HeritageClauses
		case ast.KindInterfaceDeclaration:
			clauses = declaration.AsInterfaceDeclaration().HeritageClauses
		}
		if clauses == nil {
			continue
		}
		for _, clause := range clauses.Nodes {
			for _, node := range clause.AsHeritageClause().Types.Nodes {
				// Go represents type-only heritage (interfaces and implements) as a
				// TypeReference rather than an ExpressionWithTypeArguments.
				if node.Kind == ast.KindTypeReference {
					t := c.getTypeOfNode(node)
					add(t.symbol)
					add(neoscriptAliasSymbol(t))
					if t.flags&TypeFlagsIntersection != 0 {
						for _, member := range t.Types() {
							add(member.symbol)
							add(neoscriptAliasSymbol(member))
						}
					}
					continue
				}
				expression := node.Expression()
				if ast.IsIdentifier(expression) {
					t := c.getTypeOfNode(expression)
					if t.flags&TypeFlagsIntersection != 0 {
						for _, member := range t.Types() {
							add(member.symbol)
							add(neoscriptAliasSymbol(member))
						}
					}
					add(t.symbol)
					add(neoscriptAliasSymbol(t))
				} else if ast.IsCallExpression(expression) {
					signature := c.getResolvedSignature(expression, nil, CheckModeNormal)
					t := c.getReturnTypeOfSignature(signature)
					add(t.symbol)
					if t.flags&TypeFlagsIntersection != 0 {
						for _, member := range t.Types() {
							add(member.symbol)
							add(neoscriptAliasSymbol(member))
						}
					}
				}
				add(c.getTypeOfNode(node).symbol)
			}
		}
	}
}
