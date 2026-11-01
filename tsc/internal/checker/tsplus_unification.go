package checker

import "github.com/microsoft/TypeScript/tsc/internal/tsplus"

// Union unification is deliberately limited to newly constructed, reduced,
// unaliased unions. It is not a general normalization pass over all types.
func (c *Checker) unifyTsPlusUnion(union *Type) *Type {
	if !c.tsPlus.registryReady || c.tsPlus.unifying || c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return union
	}
	first := union.Types()[0]
	for first.flags&TypeFlagsUnion != 0 {
		first = first.Types()[0]
	}
	symbol := first.symbol
	if symbol == nil {
		symbol = tsPlusAliasSymbol(first)
	}
	if symbol == nil {
		return union
	}
	// Use declaration tags, not inherited/relevant tags or tags attached to a
	// constituent by a composite alias. Only the first registered unifier wins.
	for _, entry := range c.tsPlus.declarations {
		if entry.annotation.Kind != tsplus.AnnotationType || entry.symbol != symbol {
			continue
		}
		registrations := c.TsPlusRegistrations(tsplus.AnnotationUnifier, entry.annotation.Target, "")
		if len(registrations) == 0 {
			continue
		}
		c.tsPlus.unifying = true
		defer func() { c.tsPlus.unifying = false }()
		for _, signature := range c.getSignaturesOfType(c.getTypeOfSymbol(registrations[0].Symbol), SignatureKindCall) {
			if len(signature.TypeParameters()) == 0 || signature.minArgumentCount != 1 || len(signature.parameters) == 0 {
				continue
			}
			context := c.newInferenceContext(signature.TypeParameters(), signature, InferenceFlagsNone, nil)
			c.inferTypes(context.inferences, union, c.getTypeOfSymbol(signature.parameters[0]), InferencePriorityNone, false)
			instantiated := c.getSignatureInstantiation(signature, c.getInferredTypes(context), false, nil)
			if c.isTypeAssignableTo(union, c.getTypeOfSymbol(instantiated.parameters[0])) {
				result := c.getReturnTypeOfSignature(instantiated)
				if result.flags&TypeFlagsUnion != 0 && len(result.Types()) > len(union.Types()) {
					return union
				}
				return result
			}
		}
		return c.errorType
	}
	return union
}
