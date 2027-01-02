package checker

import "github.com/microsoft/TypeScript/tsc/internal/neoscript"

// Union unification is deliberately limited to newly constructed, reduced,
// unaliased unions. It is not a general normalization pass over all types.
func (c *Checker) unifyNeoscriptUnion(union *Type) *Type {
	if c.hktEnabled() {
		union = c.unifyHigherKindedUnion(union)
		if union.flags&TypeFlagsUnion == 0 {
			return union
		}
	}
	if !c.neoscript.registryReady || c.neoscript.unifying || !c.neoscript.registry.hasUnifier {
		return union
	}
	first := union.Types()[0]
	for first.flags&TypeFlagsUnion != 0 {
		first = first.Types()[0]
	}
	symbol := first.symbol
	if symbol == nil {
		symbol = neoscriptAliasSymbol(first)
	}
	if symbol == nil {
		return union
	}
	// Use declaration tags, not inherited/relevant tags or tags attached to a
	// constituent by a composite alias. Only the first registered unifier wins.
	for _, entry := range c.neoscript.declarations {
		if entry.annotation.Kind != neoscript.AnnotationType || entry.symbol != symbol {
			continue
		}
		registrations := c.NeoscriptRegistrations(neoscript.AnnotationUnifier, entry.annotation.Target, "")
		if len(registrations) == 0 {
			continue
		}
		c.neoscript.unifying = true
		defer func() { c.neoscript.unifying = false }()
		for _, signature := range c.getSignaturesOfType(c.getTypeOfSymbol(registrations[0].Symbol), SignatureKindCall) {
			if len(signature.TypeParameters()) == 0 || signature.minArgumentCount != 1 || len(signature.parameters) == 0 {
				continue
			}
			context := c.newInferenceContext(signature.TypeParameters(), signature, InferenceFlagsNone, nil)
			parameter := c.getTypeOfSymbol(signature.parameters[0])
			if parameter.kind == typeKindTypeApplication {
				// Match each constructor and combine the inferred arguments into a union.
				for _, member := range union.Types() {
					c.inferTypes(context.inferences, member, parameter, InferencePriorityReturnType, false)
				}
			} else {
				c.inferTypes(context.inferences, union, parameter, InferencePriorityNone, false)
			}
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
