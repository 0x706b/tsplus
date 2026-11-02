package checker

import (
	"context"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/astnav"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// PrepareTsPlusLocation establishes contextual Do bindings and operator choices
// before an editor query. The caller holds the checker for the entire request.
func (c *Checker) PrepareTsPlusLocation(ctx context.Context, node *ast.Node) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if node == nil || c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return nil
	}
	priorContext := c.ctx
	c.ctx = ctx
	finish := c.beginTsPlusRequest(ctx, CheckModeNormal)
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
				isDo := c.tsPlusCallMacro(current, nil, "Do")
				if !isDo {
					if symbol := c.getSymbolAtLocation(expression, true); symbol != nil {
						for _, signature := range c.getSignaturesOfType(c.getTypeOfSymbol(symbol), SignatureKindCall) {
							if c.tsPlusCallMacro(current, signature, "Do") {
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
	if len(c.tsPlus.registry.entries) != 0 {
		if binary != nil {
			c.checkExpression(binary)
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

// TsPlusSelectionAtLocation maps only the operation's source token to its
// committed selection, not arbitrary descendants of an enclosing call.
func (c *Checker) TsPlusSelectionAtLocation(node *ast.Node) (TsPlusSelection, bool) {
	if node == nil {
		return TsPlusSelection{}, false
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
		if selection, ok := c.tsPlusExplicitSelection(parent); ok {
			return selection, true
		}
	}
	return c.tsPlusExplicitSelection(owner)
}

func (c *Checker) tsPlusExplicitSelection(node *ast.Node) (TsPlusSelection, bool) {
	result, _ := c.TsPlusResult(node)
	for _, selection := range result.Selections {
		for _, operation := range result.Plan.Operations {
			if selection.Operation.Annotation == operation.Annotation {
				return selection, true
			}
		}
	}
	return TsPlusSelection{}, false
}

// TsPlusSignatureOperation exposes provenance even for incomplete signature-help
// candidates, without publishing a speculative call as a selected operation.
func (c *Checker) TsPlusSignatureOperation(signature *Signature) (tsplus.Operation, bool) {
	if info, ok := c.tsPlusFluentSignature(signature); ok {
		return info.registration.Operation, true
	}
	return tsplus.Operation{}, false
}

// TsPlusDisplaySignature keeps display-only adaptation out of inference and
// emit signatures. A supplied trace argument remains visible in signature help.
func (c *Checker) TsPlusDisplaySignature(signature *Signature, hideReceiver bool, argumentCount int) *Signature {
	if signature == nil || c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return signature
	}
	parameters := signature.parameters
	hideTrace := !signatureHasRestParameter(signature) && len(parameters) != 0 && parameters[len(parameters)-1].Name() == "__tsplusTrace" && (argumentCount < 0 || argumentCount < len(parameters))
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

func tsPlusReferenceKind(kind tsplus.AnnotationKind) bool {
	switch kind {
	case tsplus.AnnotationFluent, tsplus.AnnotationPipeable, tsplus.AnnotationGetter, tsplus.AnnotationStatic, tsplus.AnnotationOperator, tsplus.AnnotationPipeableOperator, tsplus.AnnotationIndexer, tsplus.AnnotationPipeableIndexer:
		return true
	}
	return false
}

// TsPlusReferenceAnnotations uses annotation identity, including the source and
// overlay version, rather than the exposed spelling or implementation name.
func (c *Checker) TsPlusReferenceAnnotations(node *ast.Node) []tsplus.AnnotationID {
	if selection, ok := c.TsPlusSelectionAtLocation(node); ok && tsPlusReferenceKind(selection.Operation.Kind) {
		return []tsplus.AnnotationID{selection.Operation.Annotation}
	}
	symbol := c.GetSymbolAtLocation(node)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = c.resolveAlias(symbol)
	}
	var ids []tsplus.AnnotationID
	for _, registration := range c.tsPlus.registry.defining {
		if symbol != nil && registration.Symbol == symbol && tsPlusReferenceKind(registration.Annotation.Kind) {
			ids = append(ids, registration.Annotation.ID)
		}
	}
	return ids
}

// TsPlusReferenceNodes returns the declarations and selected uses in stable
// source order. All files are checked by this checker, never by reacquiring its
// pool while it is held. The result contains only immutable source nodes.
func (c *Checker) TsPlusReferenceNodes(ctx context.Context, node *ast.Node, files []*ast.SourceFile) ([]*ast.Node, error) {
	if err := c.PrepareTsPlusLocation(ctx, node); err != nil {
		return nil, err
	}
	ids := c.TsPlusReferenceAnnotations(node)
	globals := make(map[*ast.Node]bool)
	if registration, ok := c.TsPlusGlobalAtLocation(node); ok {
		globals[registration.Operation.Declaration] = true
	} else if symbol := c.GetSymbolAtLocation(node); symbol != nil {
		for _, registration := range c.tsPlus.registry.globals {
			if symbol == registration.Symbol || symbol == c.resolveAlias(registration.Symbol) {
				globals[registration.Operation.Declaration] = true
			}
		}
	}
	if len(ids) == 0 && len(globals) == 0 {
		return nil, nil
	}
	declarations := make(map[*ast.Node]bool)
	for declaration := range globals {
		declarations[declaration.Name()] = true
	}
	for _, registration := range c.tsPlus.registry.defining {
		if slices.Contains(ids, registration.Annotation.ID) && registration.Annotation.Declaration.Name() != nil {
			declarations[registration.Annotation.Declaration.Name()] = true
		}
	}
	var nodes []*ast.Node
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.checkSourceFile(ctx, file, false)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var visit func(*ast.Node) bool
		visit = func(current *ast.Node) bool {
			if ctx.Err() != nil {
				return true
			}
			if declarations[current] {
				nodes = append(nodes, current)
			} else if registration, ok := c.TsPlusGlobalAtLocation(current); ok && globals[registration.Operation.Declaration] {
				nodes = append(nodes, current)
			} else if selection, ok := c.TsPlusSelectionAtLocation(current); ok && slices.Contains(ids, selection.Operation.Annotation) {
				// Brackets are navigation tokens in the source file's token cache;
				// the index argument retains its ordinary identifier meaning.
				if ast.IsElementAccessExpression(current) {
					pos := scanner.SkipTrivia(file.Text(), current.Expression().End())
					nodes = append(nodes, astnav.GetTokenAtPosition(file, pos))
				} else if ast.IsIdentifier(current) || current.Parent != nil && ast.IsBinaryExpression(current.Parent) && current.Parent.AsBinaryExpression().OperatorToken == current {
					nodes = append(nodes, current)
				}
			}
			return current.ForEachChild(visit)
		}
		visit(file.AsNode())
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return nodes, nil
}

// TsPlusRenameUnsafe rejects edits that would require rewriting annotation or
// global-import payloads. Ordinary local bindings continue through normal rename.
func (c *Checker) TsPlusRenameUnsafe(node *ast.Node) bool {
	if len(c.TsPlusReferenceAnnotations(node)) != 0 {
		return true
	}
	if _, ok := c.TsPlusGlobalAtLocation(node); ok {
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
		for _, annotation := range c.tsPlus.annotations[declaration] {
			if annotation.ID.Origin == tsplus.OriginExternal {
				return true
			}
		}
	}
	for _, registration := range c.tsPlus.registry.globals {
		if symbol == c.resolveAlias(registration.Symbol) {
			return true
		}
	}
	return false
}

// TsPlusCompletionSymbols supplements ordinary properties. It does not add
// members to the receiver's type or make fluent extraction a valid expression.
func (c *Checker) TsPlusCompletionSymbols(receiver *ast.Node) []*ast.Symbol {
	if receiver == nil || c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return nil
	}
	t := c.GetTypeAtLocation(receiver)
	companion, synthetic := c.tsPlusCompanionReference(receiver, t)
	tags := append(c.TsPlusRelevantTags(t), "global")
	companionTags := c.TsPlusCompanionTags(companion)
	var names []string
	for _, registration := range c.tsPlus.registry.defining {
		a := registration.Annotation
		if a.Name != "" && a.Name != "__call" && (slices.Contains(tags, a.Target) || slices.Contains(companionTags, a.Target)) {
			names = appendTsPlusUnique(names, a.Name)
		}
	}
	var symbols []*ast.Symbol
	for _, name := range names {
		if c.getPropertyOfType(t, name) != nil {
			continue
		}
		var registration TsPlusRegistration
		var propertyType *Type
		if selected, found, _ := c.tsPlusCompanionStatic(receiver, t, name); found {
			registration, propertyType = selected, c.getTypeOfSymbol(selected.Symbol)
		} else if !synthetic {
			var signatures []*Signature
			familyFound := false
			for _, tag := range tags {
				for _, entry := range c.TsPlusRegistrations(tsplus.AnnotationFluent, tag, name) {
					familyFound = true
					originals := c.getSignaturesOfType(c.getTypeOfSymbol(entry.Symbol), SignatureKindCall)
					if entry.Annotation.Kind == tsplus.AnnotationPipeable {
						originals = c.getTsPlusPipeableSignatures(entry)
					}
					for _, original := range originals {
						if signature := c.thisifyTsPlusSignature(original, entry); signature != nil {
							instantiated := c.instantiateTsPlusReceiver(signature, t, c.getTypeOfSymbol(signature.ThisParameter()))
							if c.isTypeAssignableTo(t, c.tsPlusLazyContext(c.getTypeOfSymbol(instantiated.ThisParameter()))) {
								registration = entry
								signatures = append(signatures, c.TsPlusDisplaySignature(signature, true, -1))
							}
						}
					}
				}
			}
			if len(signatures) != 0 {
				propertyType = c.newAnonymousType(nil, nil, signatures, nil, nil)
			} else if familyFound {
				continue
			} else if selected, found := c.tsPlusMemberRegistration(tsplus.AnnotationGetter, t, name); found {
				originals := c.getSignaturesOfType(c.getTypeOfSymbol(selected.Symbol), SignatureKindCall)
				if len(originals) != 0 && c.tsPlusGetterArity(originals[0]) {
					signature := c.instantiateTsPlusReceiver(originals[0], t, c.getTypeOfSymbol(originals[0].parameters[0]))
					if c.isTypeAssignableTo(t, c.tsPlusLazyContext(c.getTypeOfSymbol(signature.parameters[0]))) {
						registration, propertyType = selected, c.getReturnTypeOfSignature(signature)
					}
				}
			}
			if propertyType == nil {
				if selected, found := c.tsPlusMemberRegistration(tsplus.AnnotationStatic, t, name); found {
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

func (c *Checker) TsPlusGlobalSymbols() []*ast.Symbol {
	var symbols []*ast.Symbol
	// Ordered declaration traversal preserves last-write-wins without exposing
	// map iteration order to completion ranking.
	for _, declaration := range c.tsPlus.declarations {
		if declaration.annotation.Kind == tsplus.AnnotationGlobalImport {
			for _, registration := range c.tsPlus.registry.globals {
				if registration.Annotation.ID == declaration.annotation.ID {
					symbols = appendTsPlusUnique(symbols, registration.Symbol)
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
