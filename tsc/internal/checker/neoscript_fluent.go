package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

type tsPlusFluentSignature struct {
	registration TsPlusRegistration
	original     *Signature
}

// Fluent members exist only as direct call callees, never as runtime properties.
func (c *Checker) getTsPlusFluentType(node *ast.Node, receiverType *Type, name string) *Type {
	return c.getTsPlusFluentTypeForTags(node, receiverType, name, append(c.TsPlusRelevantTags(receiverType), "global"))
}

func (c *Checker) getTsPlusFluentTypeForTags(node *ast.Node, receiverType *Type, name string, tags []string) *Type {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() || !ast.IsPropertyAccessExpression(node) || node.Parent == nil || !ast.IsCallExpression(node.Parent) || node.Parent.Expression() != node || ast.IsOptionalChain(node) || ast.IsOptionalChain(node.Parent) {
		return nil
	}
	var signatures []*Signature
	familyFound := false
	for _, tag := range tags {
		for _, registration := range c.TsPlusRegistrations(tsplus.AnnotationFluent, tag, name) {
			familyFound = true
			originals := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
			if registration.Annotation.Kind == tsplus.AnnotationPipeable {
				originals = c.getTsPlusPipeableSignatures(registration)
			}
			for _, original := range originals {
				signature := c.thisifyTsPlusSignature(original, registration)
				if signature != nil {
					signatures = appendTsPlusUnique(signatures, signature)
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

func (c *Checker) thisifyTsPlusSignature(original *Signature, registration TsPlusRegistration) *Signature {
	if c.tsPlus.fluentAdapted == nil {
		c.tsPlus.fluentAdapted = make(map[tsPlusFluentSignature]*Signature)
		if c.tsPlus.fluentSignatures == nil {
			c.tsPlus.fluentSignatures = make(map[*Signature]tsPlusFluentSignature)
		}
	}
	info := tsPlusFluentSignature{registration: registration, original: original}
	if adapted := c.tsPlus.fluentAdapted[info]; adapted != nil {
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
	c.tsPlus.fluentAdapted[info] = signature
	c.tsPlus.fluentSignatures[signature] = info
	return signature
}

func (c *Checker) tsPlusFluentSignature(signature *Signature) (tsPlusFluentSignature, bool) {
	for signature != nil {
		if info, ok := c.tsPlus.fluentSignatures[signature]; ok {
			return info, true
		}
		signature = signature.target
	}
	return tsPlusFluentSignature{}, false
}

// Only normal overload success reaches this hook; recovery signatures do not.
func (c *Checker) selectTsPlusFluent(node *ast.Node, signature *Signature, mode CheckMode) {
	info, ok := c.tsPlusFluentSignature(signature)
	if !ok || !ast.IsCallExpression(node) {
		return
	}
	if c.tsPlus.fluentWinners == nil {
		c.tsPlus.fluentWinners = make(map[*ast.Node]map[*Signature]struct{})
	}
	if c.tsPlus.fluentWinners[node] == nil {
		c.tsPlus.fluentWinners[node] = make(map[*Signature]struct{})
	}
	// Successful applicability is cache provenance, not an emit decision. A
	// blocked-inference probe may cache a signature for a descendant call; normal
	// checking must still recognize that success without publishing during probes.
	c.tsPlus.fluentWinners[node][signature] = struct{}{}
	if c.isInferencePartiallyBlocked {
		return
	}
	operation := info.registration.Operation
	if receiver, callable := c.tsPlus.callReceivers[node]; callable {
		operation.Receiver = receiver
	} else if ast.IsPropertyAccessExpression(node.Expression()) {
		operation.Receiver = node.Expression().Expression()
	} else {
		return
	}
	original := info.original
	if curried := c.tsPlus.pipeable.originals[original]; curried != nil {
		original = curried
	}
	candidate := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
	result := c.currentTsPlusResult(node)
	result.Selections = []TsPlusSelection{{Operation: operation, Original: original, Instantiated: signature, Editor: signature, Symbol: info.registration.Symbol, Backing: c.tsPlus.pipeable.backing[info.registration]}}
	result.Plan.Operations = []tsplus.Operation{operation}
	candidate.set(node, result)
	candidate.finish(true)
}

// Inference within a normal applicability attempt is staged with that attempt.
// Standalone probes and signature help still cannot publish emit decisions.
func (c *Checker) tsPlusResolutionMode(mode CheckMode) CheckMode {
	if c.tsPlus.candidate != nil && c.tsPlus.candidate.mode == CheckModeNormal && mode&(CheckModeIsForSignatureHelp|CheckModeTypeOnly) == 0 {
		return CheckModeNormal
	}
	return mode
}

// Fluent effects must follow normal call selection rather than the explicit,
// un-narrowed receiver used to guard assertion-flow circularities.
func (c *Checker) hasTsPlusFluentEffectsSignature(signatures []*Signature) bool {
	for _, signature := range signatures {
		if _, fluent := c.tsPlusFluentSignature(signature); fluent && c.hasTypePredicateOrNeverReturnType(signature) {
			return true
		}
	}
	return false
}

func (c *Checker) beginTsPlusOverload() func(bool) {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return func(bool) {}
	}
	candidate := c.beginTsPlusCandidate(c.ctx, CheckModeNormal)
	return func(success bool) { candidate.finish(success) }
}
