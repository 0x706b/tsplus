package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// Companion identity belongs to an expression's symbol, not every value with
// the companion declaration's instance type.
func (c *Checker) neoscriptCompanionReference(node *ast.Node, t *Type) (*ast.Symbol, bool) {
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
	if len(c.NeoscriptCompanionTags(symbol)) == 0 {
		return nil, false
	}
	synthetic := symbol.Flags()&ast.SymbolFlagsValue == 0
	if !synthetic && (symbol.Flags()&ast.SymbolFlagsClass == 0 || t.symbol != symbol) {
		return nil, false
	}
	return symbol, synthetic
}

func (c *Checker) isNeoscriptSyntheticCompanion(node *ast.Node, t *Type) bool {
	if c.neoscript.index == nil || c.neoscript.index.Empty() {
		return false
	}
	_, synthetic := c.neoscriptCompanionReference(node, t)
	return synthetic
}

func (c *Checker) neoscriptMemberRegistration(kind neoscript.AnnotationKind, t *Type, name string) (NeoscriptRegistration, bool) {
	if registration, found := c.neoscriptTypeMemberRegistration(kind, t, name); found {
		return registration, true
	}
	if kind == neoscript.AnnotationGetter {
		entries := c.NeoscriptRegistrations(kind, "global", name)
		if len(entries) != 0 {
			return entries[len(entries)-1], true
		}
	}
	return NeoscriptRegistration{}, false
}

func (c *Checker) neoscriptTypeMemberRegistration(kind neoscript.AnnotationKind, t *Type, name string) (NeoscriptRegistration, bool) {
	// A symbol's last matching tag wins; later symbols are not considered.
	for _, symbol := range c.collectNeoscriptRelevantSymbols(t) {
		var selected NeoscriptRegistration
		found := false
		for _, tag := range c.neoscript.registry.tags[symbol] {
			entries := c.NeoscriptRegistrations(kind, tag, name)
			if len(entries) != 0 {
				selected, found = entries[len(entries)-1], true
			}
		}
		if found {
			return selected, true
		}
	}
	return NeoscriptRegistration{}, false
}

func (c *Checker) neoscriptCompanionStatic(node *ast.Node, t *Type, name string) (NeoscriptRegistration, bool, bool) {
	symbol, synthetic := c.neoscriptCompanionReference(node, t)
	var selected NeoscriptRegistration
	found := false
	for _, tag := range c.NeoscriptCompanionTags(symbol) {
		entries := c.NeoscriptRegistrations(neoscript.AnnotationStatic, tag, name)
		if len(entries) != 0 {
			selected, found = entries[len(entries)-1], true
		}
	}
	return selected, found, synthetic
}

func neoscriptUnsupportedMemberChain(node *ast.Node) bool {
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

func neoscriptMemberWrite(node *ast.Node) bool {
	if ast.IsAssignmentTarget(node) {
		return true
	}
	for node.Parent != nil && (ast.IsParenthesizedExpression(node.Parent) || ast.IsNonNullExpression(node.Parent)) {
		node = node.Parent
	}
	return node.Parent != nil && ast.IsDeleteExpression(node.Parent)
}

func (c *Checker) stageNeoscriptMember(node *ast.Node, registration NeoscriptRegistration, receiver *ast.Node, original, instantiated *Signature, traces []neoscript.Trace) {
	operation := registration.Operation
	operation.Receiver = receiver
	candidate := c.beginNeoscriptCandidate(c.ctx, CheckModeNormal)
	result := c.currentNeoscriptResult(node)
	result.Selections = []NeoscriptSelection{{Operation: operation, Original: original, Instantiated: instantiated, Editor: instantiated, Symbol: registration.Symbol}}
	result.Plan.Operations = []neoscript.Operation{operation}
	result.Plan.Traces = traces
	candidate.set(node, result)
	candidate.finish(!c.isInferencePartiallyBlocked)
}

func (c *Checker) checkNeoscriptStaticMember(node *ast.Node, registration NeoscriptRegistration, synthetic bool) *Type {
	if neoscriptMemberWrite(node) {
		c.error(node, diagnostics.Cannot_assign_to_0_because_it_is_a_read_only_property, node.Name().Text())
		return c.errorType
	}
	receiver := node.Expression()
	if synthetic {
		receiver = nil
	}
	c.stageNeoscriptMember(node, registration, receiver, nil, nil, nil)
	return c.getTypeOfSymbol(registration.Symbol)
}

// Called only after native property lookup; an invalid fluent family must not
// fall through to getters or statics with the same exposed name.
func (c *Checker) getNeoscriptMemberType(node *ast.Node, t *Type, name string, mode CheckMode) *Type {
	if c.neoscript.index == nil || c.neoscript.index.Empty() || !ast.IsPropertyAccessExpression(node) || neoscriptUnsupportedMemberChain(node) {
		return nil
	}
	candidate := c.beginNeoscriptCandidate(c.ctx, c.neoscriptResolutionMode(mode))
	defer candidate.finish(true)
	registration, found, synthetic := c.neoscriptCompanionStatic(node.Expression(), t, name)
	if found {
		return c.checkNeoscriptStaticMember(node, registration, synthetic)
	}
	if synthetic {
		return nil
	}
	relevantTags := c.NeoscriptRelevantTags(t)
	hasTypeFluent := false
	for _, tag := range relevantTags {
		if len(c.NeoscriptRegistrations(neoscript.AnnotationFluent, tag, name)) != 0 {
			hasTypeFluent = true
			break
		}
	}
	if hasTypeFluent {
		if fluent := c.getNeoscriptFluentTypeForTags(node, t, name, append(relevantTags, "global")); fluent != nil {
			return fluent
		}
	}
	if registration, found := c.neoscriptTypeMemberRegistration(neoscript.AnnotationGetter, t, name); found {
		if neoscriptMemberWrite(node) {
			c.error(node, diagnostics.Cannot_assign_to_0_because_it_is_a_read_only_property, name)
			return c.errorType
		}
		if result := c.checkNeoscriptGetter(node, t, registration); result != nil {
			return result
		}
	}
	if registration, found := c.neoscriptTypeMemberRegistration(neoscript.AnnotationStatic, t, name); found {
		return c.checkNeoscriptStaticMember(node, registration, false)
	}
	if fluent := c.getNeoscriptFluentTypeForTags(node, t, name, []string{"global"}); fluent != nil {
		return fluent
	}
	if entries := c.NeoscriptRegistrations(neoscript.AnnotationGetter, "global", name); len(entries) != 0 {
		if neoscriptMemberWrite(node) {
			c.error(node, diagnostics.Cannot_assign_to_0_because_it_is_a_read_only_property, name)
			return c.errorType
		}
		if result := c.checkNeoscriptGetter(node, t, entries[len(entries)-1]); result != nil {
			return result
		}
	}
	return nil
}

// Getter checking uses the first signature, as source lookup does. Inference
// and constraints are the ordinary checker's; only the supplied receiver is
// special. Required arguments must be auto parameters or a final trace.
func (c *Checker) neoscriptGetterArity(signature *Signature) bool {
	if len(signature.parameters) == 0 {
		return false
	}
	if declaration := signature.parameters[0].ValueDeclaration(); declaration != nil && ast.IsParameterDeclaration(declaration) && declaration.AsParameterDeclaration().DotDotDotToken != nil {
		return false
	}
	count := c.getMinArgumentCount(signature)
	return count <= 1 || count == 2 && len(signature.parameters) == 2 && signature.parameters[1].Name() == "__neoscriptTrace"
}

func (c *Checker) instantiateNeoscriptReceiver(signature *Signature, receiverType *Type, parameterType *Type) *Signature {
	if len(signature.TypeParameters()) == 0 {
		return signature
	}
	context := c.newInferenceContext(signature.TypeParameters(), signature, InferenceFlagsNone, nil)
	c.inferTypes(context.inferences, receiverType, c.neoscriptLazyContext(parameterType), InferencePriorityNone, false)
	return c.getSignatureInstantiation(signature, c.getInferredTypes(context), false, context.inferredTypeParameters)
}

func (c *Checker) checkNeoscriptGetter(node *ast.Node, receiverType *Type, registration NeoscriptRegistration) *Type {
	signatures := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
	if len(signatures) == 0 {
		return nil
	}
	original := signatures[0]
	if !c.neoscriptGetterArity(original) {
		return nil
	}
	instantiated := c.instantiateNeoscriptReceiver(original, receiverType, c.getTypeOfSymbol(original.parameters[0]))
	if !c.isTypeAssignableTo(receiverType, c.neoscriptLazyContext(c.getTypeOfSymbol(instantiated.parameters[0]))) {
		return nil
	}
	candidate := c.beginNeoscriptCandidate(c.ctx, CheckModeNormal)
	success := false
	defer func() { candidate.finish(success) }()
	args := []*ast.Node{node.Expression()}
	if !c.isSignatureApplicable(node, args, instantiated, c.assignableRelation, CheckModeNormal, true, nil) {
		return c.errorType
	}
	c.deriveNeoscriptAuto(node, args, instantiated)
	traces := c.currentNeoscriptResult(node).Plan.Traces
	c.stageNeoscriptMember(node, registration, node.Expression(), original, instantiated, traces)
	c.selectNeoscriptMacro(node, instantiated, CheckModeNormal)
	success = true
	return c.getReturnTypeOfSignature(instantiated)
}

func (c *Checker) checkNeoscriptGetterDeclarations(file *ast.SourceFile) {
	for _, registration := range c.neoscript.registry.gettersBySource[file] {
		signatures := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
		if len(signatures) == 0 {
			c.error(registration.Annotation.Declaration, diagnostics.This_expression_is_not_callable)
		} else if !c.neoscriptGetterArity(signatures[0]) {
			c.error(registration.Annotation.Declaration, diagnostics.Expected_0_arguments_but_got_1, c.getMinArgumentCount(signatures[0]), 1)
		}
	}
}

// Native call signatures win. __call candidates are adapted only after native
// lookup fails, and successful overload selection publishes on the call node.
func (c *Checker) getNeoscriptCallSignatures(node *ast.Node, t *Type) []*Signature {
	if c.neoscript.index == nil || c.neoscript.index.Empty() || !ast.IsCallExpression(node) || neoscriptUnsupportedMemberChain(node) {
		return nil
	}
	registration, found, synthetic := c.neoscriptCompanionStatic(node.Expression(), t, "__call")
	if !found && synthetic {
		return nil
	}
	if !found {
		registration, found = c.neoscriptMemberRegistration(neoscript.AnnotationStatic, t, "__call")
	}
	if found {
		var signatures []*Signature
		for _, original := range c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall) {
			signature := c.cloneSignature(original)
			c.rememberNeoscriptSignature(signature, original, registration)
			signatures = append(signatures, signature)
		}
		if c.neoscript.callReceivers == nil {
			c.neoscript.callReceivers = make(map[*ast.Node]*ast.Node)
		}
		receiver := node.Expression()
		if synthetic {
			receiver = nil
		}
		c.neoscript.callReceivers[node] = receiver
		if c.neoscript.callFluent != nil {
			delete(c.neoscript.callFluent, node)
		}
		return signatures
	}
	var signatures []*Signature
	for _, tag := range append(c.NeoscriptRelevantTags(t), "global") {
		for _, registration := range c.NeoscriptRegistrations(neoscript.AnnotationFluent, tag, "__call") {
			originals := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
			if registration.Annotation.Kind == neoscript.AnnotationPipeable {
				originals = c.getNeoscriptPipeableSignatures(registration)
			}
			for _, original := range originals {
				if signature := c.thisifyNeoscriptSignature(original, registration); signature != nil {
					signatures = appendNeoscriptUnique(signatures, signature)
				}
			}
		}
	}
	if len(signatures) != 0 {
		if c.neoscript.callReceivers == nil {
			c.neoscript.callReceivers = make(map[*ast.Node]*ast.Node)
		}
		c.neoscript.callReceivers[node] = node.Expression()
		if c.neoscript.callFluent == nil {
			c.neoscript.callFluent = make(map[*ast.Node]bool)
		}
		c.neoscript.callFluent[node] = true
	}
	return signatures
}

func (c *Checker) rememberNeoscriptSignature(signature, original *Signature, registration NeoscriptRegistration) {
	if c.neoscript.fluentSignatures == nil {
		c.neoscript.fluentSignatures = make(map[*Signature]neoscriptFluentSignature)
	}
	c.neoscript.fluentSignatures[signature] = neoscriptFluentSignature{registration: registration, original: original}
}

func (c *Checker) neoscriptCallableReceiver(node *ast.Node) *ast.Node {
	if c.neoscript.callFluent[node] {
		return node.Expression()
	}
	return nil
}
