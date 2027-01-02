package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// Companion identity belongs to an expression's symbol, not every value with
// the companion declaration's instance type.
func (c *Checker) tsPlusCompanionReference(node *ast.Node, t *Type) (*ast.Symbol, bool) {
	node = ast.SkipParentheses(node)
	if !ast.IsIdentifier(node) && !ast.IsPropertyAccessExpression(node) {
		return nil, false
	}
	symbol := c.getSymbolAtLocation(node, true)
	if symbol == nil {
		return nil, false
	}
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 && symbol.Flags()&ast.SymbolFlagsValue == 0 {
		symbol = c.resolveAlias(symbol)
	}
	if len(c.TsPlusCompanionTags(symbol)) == 0 {
		return nil, false
	}
	synthetic := symbol.Flags()&ast.SymbolFlagsValue == 0
	if !synthetic && (symbol.Flags()&ast.SymbolFlagsClass == 0 || t.symbol != symbol) {
		return nil, false
	}
	return symbol, synthetic
}

func (c *Checker) isTsPlusSyntheticCompanion(node *ast.Node, t *Type) bool {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return false
	}
	_, synthetic := c.tsPlusCompanionReference(node, t)
	return synthetic
}

func (c *Checker) tsPlusMemberRegistration(kind tsplus.AnnotationKind, t *Type, name string) (TsPlusRegistration, bool) {
	if registration, found := c.tsPlusTypeMemberRegistration(kind, t, name); found {
		return registration, true
	}
	if kind == tsplus.AnnotationGetter {
		entries := c.TsPlusRegistrations(kind, "global", name)
		if len(entries) != 0 {
			return entries[len(entries)-1], true
		}
	}
	return TsPlusRegistration{}, false
}

func (c *Checker) tsPlusTypeMemberRegistration(kind tsplus.AnnotationKind, t *Type, name string) (TsPlusRegistration, bool) {
	// A symbol's last matching tag wins; later symbols are not considered.
	for _, symbol := range c.collectTsPlusRelevantSymbols(t) {
		var selected TsPlusRegistration
		found := false
		for _, tag := range c.tsPlus.registry.tags[symbol] {
			entries := c.TsPlusRegistrations(kind, tag, name)
			if len(entries) != 0 {
				selected, found = entries[len(entries)-1], true
			}
		}
		if found {
			return selected, true
		}
	}
	return TsPlusRegistration{}, false
}

func (c *Checker) tsPlusCompanionStatic(node *ast.Node, t *Type, name string) (TsPlusRegistration, bool, bool) {
	symbol, synthetic := c.tsPlusCompanionReference(node, t)
	var selected TsPlusRegistration
	found := false
	for _, tag := range c.TsPlusCompanionTags(symbol) {
		entries := c.TsPlusRegistrations(tsplus.AnnotationStatic, tag, name)
		if len(entries) != 0 {
			selected, found = entries[len(entries)-1], true
		}
	}
	return selected, found, synthetic
}

func tsPlusUnsupportedMemberChain(node *ast.Node) bool {
	if ast.IsOptionalChain(node) {
		return true
	}
	callee := node
	for callee.Parent != nil && ast.IsParenthesizedExpression(callee.Parent) {
		callee = callee.Parent
	}
	if callee.Parent != nil && ast.IsCallExpression(callee.Parent) && callee.Parent.Expression() == callee && ast.IsOptionalChain(callee.Parent) {
		return true
	}
	// A parenthesized optional chain still has to suppress the extension itself.
	expression := ast.SkipParentheses(node.Expression())
	return expression != nil && ast.IsOptionalChain(expression)
}

func tsPlusMemberWrite(node *ast.Node) bool {
	if ast.IsAssignmentTarget(node) {
		return true
	}
	for node.Parent != nil && (ast.IsParenthesizedExpression(node.Parent) || ast.IsNonNullExpression(node.Parent)) {
		node = node.Parent
	}
	return node.Parent != nil && ast.IsDeleteExpression(node.Parent)
}

func (c *Checker) stageTsPlusMember(node *ast.Node, registration TsPlusRegistration, receiver *ast.Node, original, instantiated *Signature, traces []tsplus.Trace) {
	operation := registration.Operation
	operation.Receiver = receiver
	candidate := c.beginTsPlusCandidate(c.ctx, CheckModeNormal)
	result := c.currentTsPlusResult(node)
	result.Selections = []TsPlusSelection{{Operation: operation, Original: original, Instantiated: instantiated, Editor: instantiated, Symbol: registration.Symbol}}
	result.Plan.Operations = []tsplus.Operation{operation}
	result.Plan.Traces = traces
	candidate.set(node, result)
	candidate.finish(!c.isInferencePartiallyBlocked)
}

func (c *Checker) checkTsPlusStaticMember(node *ast.Node, registration TsPlusRegistration, synthetic bool) *Type {
	if tsPlusMemberWrite(node) {
		c.error(node, diagnostics.Cannot_assign_to_0_because_it_is_a_read_only_property, node.Name().Text())
		return c.errorType
	}
	receiver := node.Expression()
	if synthetic {
		receiver = nil
	}
	c.stageTsPlusMember(node, registration, receiver, nil, nil, nil)
	return c.getTypeOfSymbol(registration.Symbol)
}

// Called only after native property lookup; an invalid fluent family must not
// fall through to getters or statics with the same exposed name.
func (c *Checker) getTsPlusMemberType(node *ast.Node, t *Type, name string, mode CheckMode) *Type {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() || !ast.IsPropertyAccessExpression(node) || tsPlusUnsupportedMemberChain(node) {
		return nil
	}
	candidate := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
	defer candidate.finish(true)
	registration, found, synthetic := c.tsPlusCompanionStatic(node.Expression(), t, name)
	if found {
		return c.checkTsPlusStaticMember(node, registration, synthetic)
	}
	if synthetic {
		return nil
	}
	relevantTags := c.TsPlusRelevantTags(t)
	hasTypeFluent := false
	for _, tag := range relevantTags {
		if len(c.TsPlusRegistrations(tsplus.AnnotationFluent, tag, name)) != 0 {
			hasTypeFluent = true
			break
		}
	}
	if hasTypeFluent {
		if fluent := c.getTsPlusFluentTypeForTags(node, t, name, append(relevantTags, "global")); fluent != nil {
			return fluent
		}
	}
	if registration, found := c.tsPlusTypeMemberRegistration(tsplus.AnnotationGetter, t, name); found {
		if tsPlusMemberWrite(node) {
			c.error(node, diagnostics.Cannot_assign_to_0_because_it_is_a_read_only_property, name)
			return c.errorType
		}
		if result := c.checkTsPlusGetter(node, t, registration); result != nil {
			return result
		}
	}
	if registration, found := c.tsPlusTypeMemberRegistration(tsplus.AnnotationStatic, t, name); found {
		return c.checkTsPlusStaticMember(node, registration, false)
	}
	if fluent := c.getTsPlusFluentTypeForTags(node, t, name, []string{"global"}); fluent != nil {
		return fluent
	}
	if entries := c.TsPlusRegistrations(tsplus.AnnotationGetter, "global", name); len(entries) != 0 {
		if tsPlusMemberWrite(node) {
			c.error(node, diagnostics.Cannot_assign_to_0_because_it_is_a_read_only_property, name)
			return c.errorType
		}
		if result := c.checkTsPlusGetter(node, t, entries[len(entries)-1]); result != nil {
			return result
		}
	}
	return nil
}

// Getter checking uses the first signature, as source lookup does. Inference
// and constraints are the ordinary checker's; only the supplied receiver is
// special. Required arguments must be auto parameters or a final trace.
func (c *Checker) tsPlusGetterArity(signature *Signature) bool {
	if len(signature.parameters) == 0 {
		return false
	}
	if declaration := signature.parameters[0].ValueDeclaration(); declaration != nil && ast.IsParameterDeclaration(declaration) && declaration.AsParameterDeclaration().DotDotDotToken != nil {
		return false
	}
	count := c.getMinArgumentCount(signature)
	return count <= 1 || count == 2 && len(signature.parameters) == 2 && signature.parameters[1].Name() == "__tsplusTrace"
}

func (c *Checker) instantiateTsPlusReceiver(signature *Signature, receiverType *Type, parameterType *Type) *Signature {
	if len(signature.TypeParameters()) == 0 {
		return signature
	}
	context := c.newInferenceContext(signature.TypeParameters(), signature, InferenceFlagsNone, nil)
	c.inferTypes(context.inferences, receiverType, c.tsPlusLazyContext(parameterType), InferencePriorityNone, false)
	return c.getSignatureInstantiation(signature, c.getInferredTypes(context), false, context.inferredTypeParameters)
}

func (c *Checker) checkTsPlusGetter(node *ast.Node, receiverType *Type, registration TsPlusRegistration) *Type {
	signatures := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
	if len(signatures) == 0 {
		return nil
	}
	original := signatures[0]
	if !c.tsPlusGetterArity(original) {
		return nil
	}
	instantiated := c.instantiateTsPlusReceiver(original, receiverType, c.getTypeOfSymbol(original.parameters[0]))
	if !c.isTypeAssignableTo(receiverType, c.tsPlusLazyContext(c.getTypeOfSymbol(instantiated.parameters[0]))) {
		return nil
	}
	candidate := c.beginTsPlusCandidate(c.ctx, CheckModeNormal)
	success := false
	defer func() { candidate.finish(success) }()
	args := []*ast.Node{node.Expression()}
	if !c.isSignatureApplicable(node, args, instantiated, c.assignableRelation, CheckModeNormal, true, nil) {
		return c.errorType
	}
	c.deriveTsPlusAuto(node, args, instantiated)
	traces := c.currentTsPlusResult(node).Plan.Traces
	c.stageTsPlusMember(node, registration, node.Expression(), original, instantiated, traces)
	c.selectTsPlusMacro(node, instantiated, CheckModeNormal)
	success = true
	return c.getReturnTypeOfSignature(instantiated)
}

func (c *Checker) checkTsPlusGetterDeclarations(file *ast.SourceFile) {
	for _, registration := range c.tsPlus.registry.gettersBySource[file] {
		signatures := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
		if len(signatures) == 0 {
			c.error(registration.Annotation.Declaration, diagnostics.This_expression_is_not_callable)
		} else if !c.tsPlusGetterArity(signatures[0]) {
			c.error(registration.Annotation.Declaration, diagnostics.Expected_0_arguments_but_got_1, c.getMinArgumentCount(signatures[0]), 1)
		}
	}
}

// Native call signatures win. __call candidates are adapted only after native
// lookup fails, and successful overload selection publishes on the call node.
func (c *Checker) getTsPlusCallSignatures(node *ast.Node, t *Type) []*Signature {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() || !ast.IsCallExpression(node) || tsPlusUnsupportedMemberChain(node) {
		return nil
	}
	registration, found, synthetic := c.tsPlusCompanionStatic(node.Expression(), t, "__call")
	if !found && synthetic {
		return nil
	}
	if !found {
		registration, found = c.tsPlusMemberRegistration(tsplus.AnnotationStatic, t, "__call")
	}
	if found {
		var signatures []*Signature
		for _, original := range c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall) {
			signature := c.cloneSignature(original)
			c.rememberTsPlusSignature(signature, original, registration)
			signatures = append(signatures, signature)
		}
		if c.tsPlus.callReceivers == nil {
			c.tsPlus.callReceivers = make(map[*ast.Node]*ast.Node)
		}
		receiver := node.Expression()
		if synthetic {
			receiver = nil
		}
		c.tsPlus.callReceivers[node] = receiver
		if c.tsPlus.callFluent != nil {
			delete(c.tsPlus.callFluent, node)
		}
		return signatures
	}
	var signatures []*Signature
	for _, tag := range append(c.TsPlusRelevantTags(t), "global") {
		for _, registration := range c.TsPlusRegistrations(tsplus.AnnotationFluent, tag, "__call") {
			originals := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
			if registration.Annotation.Kind == tsplus.AnnotationPipeable {
				originals = c.getTsPlusPipeableSignatures(registration)
			}
			for _, original := range originals {
				if signature := c.thisifyTsPlusSignature(original, registration); signature != nil {
					signatures = appendTsPlusUnique(signatures, signature)
				}
			}
		}
	}
	if len(signatures) != 0 {
		if c.tsPlus.callReceivers == nil {
			c.tsPlus.callReceivers = make(map[*ast.Node]*ast.Node)
		}
		c.tsPlus.callReceivers[node] = node.Expression()
		if c.tsPlus.callFluent == nil {
			c.tsPlus.callFluent = make(map[*ast.Node]bool)
		}
		c.tsPlus.callFluent[node] = true
	}
	return signatures
}

func (c *Checker) rememberTsPlusSignature(signature, original *Signature, registration TsPlusRegistration) {
	if c.tsPlus.fluentSignatures == nil {
		c.tsPlus.fluentSignatures = make(map[*Signature]tsPlusFluentSignature)
	}
	c.tsPlus.fluentSignatures[signature] = tsPlusFluentSignature{registration: registration, original: original}
}

func (c *Checker) tsPlusCallableReceiver(node *ast.Node) *ast.Node {
	if c.tsPlus.callFluent[node] {
		return node.Expression()
	}
	return nil
}
