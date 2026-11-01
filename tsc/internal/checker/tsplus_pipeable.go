package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

type tsPlusPipeableState struct {
	signatures map[TsPlusRegistration][]*Signature
	originals  map[*Signature]*Signature
	backing    map[TsPlusRegistration]*TsPlusRegistration
	generated  map[*Signature]tsplus.Operation
}

// getTsPlusPipeableSignatures flattens extra => self => result to data-first
// signatures for fluent, operator, and index checking. Every returned call
// signature must have exactly one non-rest self; accepting only part of a
// malformed overload family could hide arguments that lowering cannot forward.
func (c *Checker) getTsPlusPipeableSignatures(registration TsPlusRegistration) []*Signature {
	state := &c.tsPlus.pipeable
	if state.signatures == nil {
		state.signatures = make(map[TsPlusRegistration][]*Signature)
		state.originals = make(map[*Signature]*Signature)
	}
	if signatures, done := state.signatures[registration]; done {
		return signatures
	}
	// Guard inferred returns that recursively request this same extension.
	state.signatures[registration] = nil
	var signatures []*Signature
	invalid, restSelf := false, false
	outers := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
	if len(outers) == 0 {
		invalid = true
	}
	for _, outer := range outers {
		inners := c.getSignaturesOfType(c.getReturnTypeOfSignature(outer), SignatureKindCall)
		if len(inners) == 0 {
			invalid = true
		}
		for _, inner := range inners {
			if len(inner.parameters) != 1 {
				invalid = true
				continue
			}
			if inner.HasRestParameter() {
				c.error(inner.parameters[0].ValueDeclaration(), diagnostics.The_first_parameter_of_a_pipeable_annotated_function_cannot_be_a_rest_parameter)
				restSelf = true
				continue
			}
			parameters := append([]*ast.Symbol{inner.parameters[0]}, outer.parameters...)
			typeParameters := append(append([]*Type{}, inner.TypeParameters()...), outer.TypeParameters()...)
			predicate := c.getTypePredicateOfSignature(inner)
			if predicate == nil {
				predicate = c.noTypePredicate
			}
			flags := outer.flags&SignatureFlagsPropagatingFlags | inner.flags&SignatureFlagsHasLiteralTypes
			signature := c.newSignature(flags, outer.declaration, typeParameters, outer.ThisParameter(), parameters, c.getReturnTypeOfSignature(inner), predicate, int(outer.minArgumentCount)+1)
			signatures = append(signatures, signature)
			state.originals[signature] = outer
		}
	}
	if invalid {
		c.error(registration.Annotation.Declaration, diagnostics.Invalid_declaration_annotated_as_pipeable)
		return nil
	}
	if restSelf {
		return nil
	}
	state.signatures[registration] = signatures
	return signatures
}

// Check declarations even when their data-first family suppresses pipeable
// lookup, or when there are no uses of the extension in the program.
func (c *Checker) checkTsPlusPipeables(file *ast.SourceFile) {
	for _, registration := range c.tsPlus.registry.defining {
		if registration.Operation.Source != file {
			continue
		}
		switch registration.Annotation.Kind {
		case tsplus.AnnotationPipeable, tsplus.AnnotationPipeableOperator, tsplus.AnnotationPipeableIndexer:
			signatures := c.getTsPlusPipeableSignatures(registration)
			if len(signatures) != 0 && registration.Annotation.Kind == tsplus.AnnotationPipeable {
				c.checkTsPlusPipeableAgreement(registration, signatures)
			}
		}
	}
}

func (c *Checker) checkTsPlusPipeableAgreement(registration TsPlusRegistration, signatures []*Signature) {
	a := registration.Annotation
	fluents := c.tsPlus.registry.entries[tsPlusRegistryKey{tsplus.AnnotationFluent, a.Target, a.Name}]
	if len(fluents) == 0 {
		return
	}
	pipeableType := c.newAnonymousType(nil, nil, signatures, nil, nil)
	for _, fluent := range fluents {
		if c.isTypeAssignableTo(c.getTypeOfSymbol(fluent.Symbol), pipeableType) {
			if c.tsPlus.pipeable.backing == nil {
				c.tsPlus.pipeable.backing = make(map[TsPlusRegistration]*TsPlusRegistration)
			}
			c.tsPlus.pipeable.backing[registration] = &fluent
			return
		}
	}
	c.error(a.Declaration, diagnostics.Declaration_annotated_as_pipeable_is_not_assignable_to_its_corresponding_fluent_declaration)
}
