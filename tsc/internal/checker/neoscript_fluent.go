package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

type neoscriptFluentSignature struct {
	registration NeoscriptRegistration
	original     *Signature
}

// Fluent members exist only as direct call callees, never as runtime properties.
func (c *Checker) getNeoscriptFluentType(node *ast.Node, receiverType *Type, name string) *Type {
	return c.getNeoscriptFluentTypeForTags(node, receiverType, name, append(c.NeoscriptRelevantTags(receiverType), "global"))
}

func (c *Checker) getNeoscriptFluentTypeForTags(node *ast.Node, receiverType *Type, name string, tags []string) *Type {
	if c.neoscript.index == nil || c.neoscript.index.Empty() || !ast.IsPropertyAccessExpression(node) || node.Parent == nil || !ast.IsCallExpression(node.Parent) || node.Parent.Expression() != node || ast.IsOptionalChain(node) || ast.IsOptionalChain(node.Parent) {
		return nil
	}
	var signatures []*Signature
	familyFound := false
	for _, tag := range tags {
		for _, registration := range c.NeoscriptRegistrations(neoscript.AnnotationFluent, tag, name) {
			familyFound = true
			originals := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
			if registration.Annotation.Kind == neoscript.AnnotationPipeable {
				originals = c.getNeoscriptPipeableSignatures(registration)
			}
			for _, original := range originals {
				signature := c.thisifyNeoscriptSignature(original, registration)
				if signature != nil {
					signatures = appendNeoscriptUnique(signatures, signature)
				}
			}
		}
	}
	if len(signatures) == 0 && !familyFound {
		return nil
	}
	if len(signatures) == 0 {
		c.error(node.Name(), diagnostics.Property_0_does_not_exist_on_type_1, name, c.TypeToString(receiverType))
		return c.errorType
	}
	return c.newAnonymousType(nil, nil, signatures, nil, nil)
}

func (c *Checker) thisifyNeoscriptSignature(original *Signature, registration NeoscriptRegistration) *Signature {
	if c.neoscript.fluentAdapted == nil {
		c.neoscript.fluentAdapted = make(map[neoscriptFluentSignature]*Signature)
		if c.neoscript.fluentSignatures == nil {
			c.neoscript.fluentSignatures = make(map[*Signature]neoscriptFluentSignature)
		}
	}
	info := neoscriptFluentSignature{registration: registration, original: original}
	if adapted := c.neoscript.fluentAdapted[info]; adapted != nil {
		return adapted
	}
	if len(original.parameters) == 0 {
		return nil
	}
	first := original.parameters[0]
	if declaration := first.ValueDeclaration(); declaration != nil && declaration.Kind == ast.KindParameter && declaration.AsParameterDeclaration().DotDotDotToken != nil {
		c.error(declaration, diagnostics.The_first_parameter_of_a_fluent_function_cannot_be_a_rest_parameter)
		return nil
	}
	thisParameter := c.newSymbol(ast.SymbolFlagsFunctionScopedVariable|ast.SymbolFlagsTransient, "this")
	c.valueSymbolLinks.Get(thisParameter).resolvedType = c.getTypeOfSymbol(first)
	predicate := c.getTypePredicateOfSignature(original)
	if predicate != nil && (predicate.kind == TypePredicateKindIdentifier || predicate.kind == TypePredicateKindAssertsIdentifier) {
		adapted := *predicate
		if adapted.parameterIndex == 0 {
			if adapted.kind == TypePredicateKindIdentifier {
				adapted.kind = TypePredicateKindThis
			} else {
				adapted.kind = TypePredicateKindAssertsThis
			}
			adapted.parameterName = ""
			adapted.parameterIndex = -1
		} else {
			adapted.parameterIndex--
		}
		predicate = &adapted
	}
	if predicate == nil {
		predicate = c.noTypePredicate
	}
	signature := c.newSignature(original.flags&SignatureFlagsPropagatingFlags, original.declaration, original.TypeParameters(), thisParameter, original.parameters[1:], nil, predicate, max(0, int(original.minArgumentCount)-1))
	// Return types remain lazy, including inferred returns on implementation declarations.
	signature.target = original
	c.neoscript.fluentAdapted[info] = signature
	c.neoscript.fluentSignatures[signature] = info
	return signature
}

func (c *Checker) neoscriptFluentSignature(signature *Signature) (neoscriptFluentSignature, bool) {
	for signature != nil {
		if info, ok := c.neoscript.fluentSignatures[signature]; ok {
			return info, true
		}
		signature = signature.target
	}
	return neoscriptFluentSignature{}, false
}

// Only normal overload success reaches this hook; recovery signatures do not.
func (c *Checker) selectNeoscriptFluent(node *ast.Node, signature *Signature, mode CheckMode) {
	info, ok := c.neoscriptFluentSignature(signature)
	if !ok || !ast.IsCallExpression(node) {
		return
	}
	if c.neoscript.fluentWinners == nil {
		c.neoscript.fluentWinners = make(map[*ast.Node]map[*Signature]struct{})
	}
	if c.neoscript.fluentWinners[node] == nil {
		c.neoscript.fluentWinners[node] = make(map[*Signature]struct{})
	}
	// Successful applicability is cache provenance, not an emit decision. A
	// blocked-inference probe may cache a signature for a descendant call; normal
	// checking must still recognize that success without publishing during probes.
	c.neoscript.fluentWinners[node][signature] = struct{}{}
	if c.isInferencePartiallyBlocked {
		return
	}
	operation := info.registration.Operation
	if receiver, callable := c.neoscript.callReceivers[node]; callable {
		operation.Receiver = receiver
	} else if ast.IsPropertyAccessExpression(node.Expression()) {
		operation.Receiver = node.Expression().Expression()
	} else {
		return
	}
	original := info.original
	if curried := c.neoscript.pipeable.originals[original]; curried != nil {
		original = curried
	}
	candidate := c.beginNeoscriptCandidate(c.ctx, c.neoscriptResolutionMode(mode))
	result := c.currentNeoscriptResult(node)
	result.Selections = []NeoscriptSelection{{Operation: operation, Original: original, Instantiated: signature, Editor: signature, Symbol: info.registration.Symbol, Backing: c.neoscript.pipeable.backing[info.registration]}}
	result.Plan.Operations = []neoscript.Operation{operation}
	candidate.set(node, result)
	candidate.finish(true)
}

// Inference within a normal applicability attempt is staged with that attempt.
// Standalone probes and signature help still cannot publish emit decisions.
func (c *Checker) neoscriptResolutionMode(mode CheckMode) CheckMode {
	if c.neoscript.candidate != nil && c.neoscript.candidate.mode == CheckModeNormal && mode&(CheckModeIsForSignatureHelp|CheckModeTypeOnly) == 0 {
		return CheckModeNormal
	}
	return mode
}

// Fluent effects must follow normal call selection rather than the explicit,
// un-narrowed receiver used to guard assertion-flow circularities.
func (c *Checker) hasNeoscriptFluentEffectsSignature(signatures []*Signature) bool {
	for _, signature := range signatures {
		if _, fluent := c.neoscriptFluentSignature(signature); fluent && c.hasTypePredicateOrNeverReturnType(signature) {
			return true
		}
	}
	return false
}

func (c *Checker) beginNeoscriptOverload() func(bool) {
	if c.neoscript.index == nil || c.neoscript.index.Empty() {
		return func(bool) {}
	}
	candidate := c.beginNeoscriptCandidate(c.ctx, CheckModeNormal)
	return func(success bool) { candidate.finish(success) }
}
