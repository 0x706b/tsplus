package checker

import (
	"context"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// PrepareNeoscriptLocation establishes contextual Do bindings and operator choices
// before an editor query. The caller holds the checker for the entire request.
func (c *Checker) PrepareNeoscriptLocation(ctx context.Context, node *ast.Node) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if node == nil || c.neoscript.index == nil || c.neoscript.index.Empty() {
		return nil
	}
	priorContext := c.ctx
	c.ctx = ctx
	finish := c.beginNeoscriptRequest(ctx, CheckModeNormal)
	defer func() {
		finish()
		if ctx.Err() != nil {
			c.wasCanceled = true
		}
		c.ctx = priorContext
	}()
	var doCall, binary *ast.Node
	for current := node; current != nil; current = current.Parent {
		if ast.IsCallExpression(current) {
			expression := ast.SkipParentheses(current.Expression())
			if ast.IsIdentifier(expression) || ast.IsPropertyAccessExpression(expression) || ast.IsElementAccessExpression(expression) {
				isDo := c.neoscriptCallMacro(current, nil, "Do")
				if !isDo {
					if symbol := c.getSymbolAtLocation(expression, true); symbol != nil {
						for _, signature := range c.getSignaturesOfType(c.getTypeOfSymbol(symbol), SignatureKindCall) {
							if c.neoscriptCallMacro(current, signature, "Do") {
								isDo = true
								break
							}
						}
					}
				}
				if isDo {
					doCall = current
				}
			}
		}
		if ast.IsBinaryExpression(current) {
			binary = current
		}
	}
	if doCall != nil {
		c.checkExpression(doCall)
	}
	if len(c.neoscript.registry.entries) != 0 {
		if binary != nil {
			c.checkExpression(binary)
		}
		if call := neoscriptUnnamedCallAtOpeningParen(node); call != nil {
			c.checkExpression(call)
			return ctx.Err()
		}
		owner := node
		if parent := node.Parent; parent != nil && (ast.IsPropertyAccessExpression(parent) && parent.Name() == node || node.Kind == ast.KindOpenBracketToken && ast.IsElementAccessExpression(parent)) {
			owner = parent
		}
		for owner.Parent != nil && (ast.IsParenthesizedExpression(owner.Parent) || ast.IsNonNullExpression(owner.Parent) || ast.IsAsExpression(owner.Parent) || owner.Parent.Kind == ast.KindTypeAssertionExpression || ast.IsSatisfiesExpression(owner.Parent)) {
			owner = owner.Parent
		}
		if owner.Parent != nil && ast.IsCallExpression(owner.Parent) && owner.Parent.Expression() == owner {
			owner = owner.Parent
		}
		if ast.IsCallExpression(owner) || ast.IsPropertyAccessExpression(owner) || ast.IsElementAccessExpression(owner) {
			// Normal checking replays successful cached selections; a type-only
			// query cannot publish the provenance needed by navigation and hover.
			c.checkExpression(owner)
		}
	}
	return ctx.Err()
}

func neoscriptUnnamedCallAtOpeningParen(node *ast.Node) *ast.Node {
	if node.Kind == ast.KindOpenParenToken && ast.IsCallExpression(node.Parent) {
		callee := ast.SkipOuterExpressions(node.Parent.Expression(), ast.OEKParentheses|ast.OEKTypeAssertions|ast.OEKNonNullAssertions|ast.OEKSatisfies)
		if !ast.IsIdentifier(callee) && !ast.IsPropertyAccessExpression(callee) {
			return node.Parent
		}
	}
	return nil
}

// NeoscriptSelectionAtLocation maps only the operation's source token to its
// committed selection, not arbitrary descendants of an enclosing call.
func (c *Checker) NeoscriptSelectionAtLocation(node *ast.Node) (NeoscriptSelection, bool) {
	if node == nil {
		return NeoscriptSelection{}, false
	}
	if call := neoscriptUnnamedCallAtOpeningParen(node); call != nil {
		return c.neoscriptExplicitSelection(call)
	}
	owner := node
	if parent := node.Parent; parent != nil {
		switch {
		case ast.IsPropertyAccessExpression(parent) && parent.Name() == node:
			owner = parent
		case ast.IsBinaryExpression(parent) && parent.AsBinaryExpression().OperatorToken == node:
			owner = parent
		case node.Kind == ast.KindOpenBracketToken && ast.IsElementAccessExpression(parent):
			owner = parent
		}
	}
	callee := owner
	for callee.Parent != nil && (ast.IsParenthesizedExpression(callee.Parent) || ast.IsNonNullExpression(callee.Parent) || ast.IsAsExpression(callee.Parent) || callee.Parent.Kind == ast.KindTypeAssertionExpression || ast.IsSatisfiesExpression(callee.Parent)) && callee.Parent.Expression() == callee {
		callee = callee.Parent
	}
	if parent := callee.Parent; parent != nil && ast.IsCallExpression(parent) && parent.Expression() == callee {
		if selection, ok := c.neoscriptExplicitSelection(parent); ok {
			return selection, true
		}
	}
	return c.neoscriptExplicitSelection(owner)
}

func (c *Checker) neoscriptExplicitSelection(node *ast.Node) (NeoscriptSelection, bool) {
	result, _ := c.NeoscriptResult(node)
	for _, selection := range result.Selections {
		for _, operation := range result.Plan.Operations {
			if selection.Operation.Annotation == operation.Annotation {
				return selection, true
			}
		}
	}
	return NeoscriptSelection{}, false
}

// NeoscriptSignatureOperation exposes provenance even for incomplete signature-help
// candidates, without publishing a speculative call as a selected operation.
func (c *Checker) NeoscriptSignatureOperation(signature *Signature) (neoscript.Operation, bool) {
	if info, ok := c.neoscriptFluentSignature(signature); ok {
		return info.registration.Operation, true
	}
	return neoscript.Operation{}, false
}

// NeoscriptDisplaySignature keeps display-only adaptation out of inference and
// emit signatures. A supplied trace argument remains visible in signature help.
func (c *Checker) NeoscriptDisplaySignature(signature *Signature, hideReceiver bool, argumentCount int) *Signature {
	if signature == nil || c.neoscript.index == nil || c.neoscript.index.Empty() {
		return signature
	}
	parameters := signature.parameters
	hideTrace := !signatureHasRestParameter(signature) && len(parameters) != 0 && parameters[len(parameters)-1].Name() == "__neoscriptTrace" && (argumentCount < 0 || argumentCount < len(parameters))
	if !hideTrace && (!hideReceiver || signature.ThisParameter() == nil) {
		return signature
	}
	result := c.cloneSignature(signature)
	result.resolvedReturnType = c.getReturnTypeOfSignature(signature)
	result.setResolvedTypePredicate(c, c.getTypePredicateOfSignature(signature))
	if hideTrace {
		result.parameters = parameters[:len(parameters)-1]
		result.minArgumentCount = min(result.minArgumentCount, int32(len(result.parameters)))
	}
	if hideReceiver && result.extra != nil {
		extra := *result.extra
		extra.thisParameter = nil
		result.extra = &extra
	}
	return result
}

func neoscriptReferenceKind(kind neoscript.AnnotationKind) bool {
	switch kind {
	case neoscript.AnnotationFluent, neoscript.AnnotationPipeable, neoscript.AnnotationGetter, neoscript.AnnotationStatic, neoscript.AnnotationOperator, neoscript.AnnotationPipeableOperator, neoscript.AnnotationIndexer, neoscript.AnnotationPipeableIndexer:
		return true
	}
	return false
}

// NeoscriptReferenceAnnotations uses annotation identity, including the source and
// overlay version, rather than the exposed spelling or implementation name.
func (c *Checker) NeoscriptReferenceAnnotations(node *ast.Node) []neoscript.AnnotationID {
	if selection, ok := c.NeoscriptSelectionAtLocation(node); ok && neoscriptReferenceKind(selection.Operation.Kind) {
		return []neoscript.AnnotationID{selection.Operation.Annotation}
	}
	symbol := c.GetSymbolAtLocation(node)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = c.resolveAlias(symbol)
	}
	var ids []neoscript.AnnotationID
	for _, registration := range c.neoscript.registry.defining {
		if symbol != nil && registration.Symbol == symbol && neoscriptReferenceKind(registration.Annotation.Kind) {
			ids = append(ids, registration.Annotation.ID)
		}
	}
	return ids
}

// NeoscriptReferenceSearch describes syntactic candidates for a semantic reference
// family. It belongs to the checker that created it; only candidate discovery is
// delegated to the language service.
type NeoscriptReferenceSearch struct {
	Names        []string
	Operators    []string
	Indexers     bool
	Calls        bool
	Declarations []*ast.Node
	annotations  []neoscript.AnnotationID
	globals      map[*ast.Node]bool
}

// NeoscriptReferencesAtLocation identifies the family without checking other files.
// The caller prepares the query location before constructing the search.
func (c *Checker) NeoscriptReferencesAtLocation(node *ast.Node) *NeoscriptReferenceSearch {
	ids := c.NeoscriptReferenceAnnotations(node)
	globals := make(map[*ast.Node]bool)
	if registration, ok := c.NeoscriptGlobalAtLocation(node); ok {
		globals[registration.Operation.Declaration] = true
	} else if symbol := c.GetSymbolAtLocation(node); symbol != nil {
		for _, registration := range c.neoscript.registry.globals {
			if symbol == registration.Symbol || symbol == c.resolveAlias(registration.Symbol) {
				globals[registration.Operation.Declaration] = true
			}
		}
	}
	if len(ids) == 0 && len(globals) == 0 {
		return nil
	}
	search := &NeoscriptReferenceSearch{annotations: ids, globals: globals}
	for name, registration := range c.neoscript.registry.globals {
		if globals[registration.Operation.Declaration] {
			search.Names = appendNeoscriptUnique(search.Names, name)
			if name := registration.Operation.Declaration.Name(); name != nil {
				search.Declarations = appendNeoscriptUnique(search.Declarations, name)
			}
		}
	}
	for _, registration := range c.neoscript.registry.defining {
		a := registration.Annotation
		if !slices.Contains(ids, a.ID) {
			continue
		}
		if name := a.Declaration.Name(); name != nil {
			search.Declarations = appendNeoscriptUnique(search.Declarations, name)
		}
		switch a.Kind {
		case neoscript.AnnotationOperator, neoscript.AnnotationPipeableOperator:
			search.Operators = appendNeoscriptUnique(search.Operators, a.Name)
		case neoscript.AnnotationIndexer, neoscript.AnnotationPipeableIndexer:
			search.Indexers = true
		default:
			search.Names = appendNeoscriptUnique(search.Names, a.Name)
			if a.Name == "__call" {
				search.Calls = true
			}
		}
	}
	return search
}

// NeoscriptReferenceMatches verifies one source token using annotation identity,
// not its spelling. Preparation checks only the candidate's contextual owner.
func (c *Checker) NeoscriptReferenceMatches(ctx context.Context, search *NeoscriptReferenceSearch, node *ast.Node) (bool, error) {
	if err := c.PrepareNeoscriptLocation(ctx, node); err != nil {
		return false, err
	}
	if len(search.globals) != 0 && ast.IsIdentifier(node) {
		c.GetSymbolAtLocation(node)
		if registration, ok := c.NeoscriptGlobalAtLocation(node); ok && search.globals[registration.Operation.Declaration] {
			return true, ctx.Err()
		}
	}
	selection, ok := c.NeoscriptSelectionAtLocation(node)
	return ok && slices.Contains(search.annotations, selection.Operation.Annotation), ctx.Err()
}

// NeoscriptRenameUnsafe rejects edits that would require rewriting annotation or
// global-import payloads. Ordinary local bindings continue through normal rename.
func (c *Checker) NeoscriptRenameUnsafe(node *ast.Node) bool {
	if len(c.NeoscriptReferenceAnnotations(node)) != 0 {
		return true
	}
	if _, ok := c.NeoscriptGlobalAtLocation(node); ok {
		return true
	}
	symbol := c.GetSymbolAtLocation(node)
	if symbol == nil {
		return false
	}
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = c.resolveAlias(symbol)
	}
	for _, declaration := range symbol.Declarations() {
		for _, annotation := range c.neoscript.annotations[declaration] {
			if annotation.ID.Origin == neoscript.OriginExternal {
				return true
			}
		}
	}
	for _, registration := range c.neoscript.registry.globals {
		if symbol == c.resolveAlias(registration.Symbol) {
			return true
		}
	}
	return false
}

// NeoscriptCompletionSymbols supplements ordinary properties. It does not add
// members to the receiver's type or make fluent extraction a valid expression.
func (c *Checker) NeoscriptCompletionSymbols(receiver *ast.Node) []*ast.Symbol {
	if receiver == nil || c.neoscript.index == nil || c.neoscript.index.Empty() {
		return nil
	}
	t := c.GetTypeAtLocation(receiver)
	companion, synthetic := c.neoscriptCompanionReference(receiver, t)
	tags := append(c.NeoscriptRelevantTags(t), "global")
	companionTags := c.NeoscriptCompanionTags(companion)
	var names []string
	for _, registration := range c.neoscript.registry.defining {
		a := registration.Annotation
		if a.Name != "" && a.Name != "__call" && (slices.Contains(tags, a.Target) || slices.Contains(companionTags, a.Target)) {
			names = appendNeoscriptUnique(names, a.Name)
		}
	}
	var symbols []*ast.Symbol
	for _, name := range names {
		if c.getPropertyOfType(t, name) != nil {
			continue
		}
		var registration NeoscriptRegistration
		var propertyType *Type
		if selected, found, _ := c.neoscriptCompanionStatic(receiver, t, name); found {
			registration, propertyType = selected, c.getTypeOfSymbol(selected.Symbol)
		} else if !synthetic {
			var signatures []*Signature
			familyFound := false
			for _, tag := range tags {
				for _, entry := range c.NeoscriptRegistrations(neoscript.AnnotationFluent, tag, name) {
					familyFound = true
					originals := c.getSignaturesOfType(c.getTypeOfSymbol(entry.Symbol), SignatureKindCall)
					if entry.Annotation.Kind == neoscript.AnnotationPipeable {
						originals = c.getNeoscriptPipeableSignatures(entry)
					}
					for _, original := range originals {
						if signature := c.thisifyNeoscriptSignature(original, entry); signature != nil {
							instantiated := c.instantiateNeoscriptReceiver(signature, t, c.getTypeOfSymbol(signature.ThisParameter()))
							if c.isTypeAssignableTo(t, c.neoscriptLazyContext(c.getTypeOfSymbol(instantiated.ThisParameter()))) {
								registration = entry
								signatures = append(signatures, c.NeoscriptDisplaySignature(signature, true, -1))
							}
						}
					}
				}
			}
			if len(signatures) != 0 {
				propertyType = c.newAnonymousType(nil, nil, signatures, nil, nil)
			} else if familyFound {
				continue
			} else if selected, found := c.neoscriptMemberRegistration(neoscript.AnnotationGetter, t, name); found {
				originals := c.getSignaturesOfType(c.getTypeOfSymbol(selected.Symbol), SignatureKindCall)
				if len(originals) != 0 && c.neoscriptGetterArity(originals[0]) {
					signature := c.instantiateNeoscriptReceiver(originals[0], t, c.getTypeOfSymbol(originals[0].parameters[0]))
					if c.isTypeAssignableTo(t, c.neoscriptLazyContext(c.getTypeOfSymbol(signature.parameters[0]))) {
						registration, propertyType = selected, c.getReturnTypeOfSignature(signature)
					}
				}
			}
			if propertyType == nil {
				if selected, found := c.neoscriptMemberRegistration(neoscript.AnnotationStatic, t, name); found {
					registration, propertyType = selected, c.getTypeOfSymbol(selected.Symbol)
				}
			}
		}
		if propertyType != nil {
			symbol := c.newSymbol(ast.SymbolFlagsProperty|ast.SymbolFlagsTransient, name)
			symbol.SetDeclarations(registration.Symbol.Declarations())
			symbol.SetValueDeclaration(registration.Symbol.ValueDeclaration())
			c.valueSymbolLinks.Get(symbol).resolvedType = propertyType
			symbols = append(symbols, symbol)
		}
	}
	return symbols
}

func (c *Checker) NeoscriptGlobalSymbols() []*ast.Symbol {
	var symbols []*ast.Symbol
	// Ordered declaration traversal preserves last-write-wins without exposing
	// map iteration order to completion ranking.
	for _, declaration := range c.neoscript.declarations {
		if declaration.annotation.Kind == neoscript.AnnotationGlobalImport {
			for _, registration := range c.neoscript.registry.globals {
				if registration.Annotation.ID == declaration.annotation.ID {
					symbols = appendNeoscriptUnique(symbols, registration.Symbol)
				}
			}
		}
	}
	slices.SortFunc(symbols, func(a, b *ast.Symbol) int {
		if a.Name() < b.Name() {
			return -1
		}
		if a.Name() > b.Name() {
			return 1
		}
		return 0
	})
	return symbols
}
