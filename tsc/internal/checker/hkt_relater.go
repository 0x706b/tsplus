package checker

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
)

func (c *Checker) areInstantiatedConstructorsValid(sourceTypeParams []*Type, mapper *TypeMapper) bool {
	if !c.hktEnabled() {
		return true
	}
	for _, param := range sourceTypeParams {
		if c.isConstructorTypeParameter(param) {
			arg := c.instantiateType(param, mapper)
			if arg != param && !c.isValidTypeConstructorArgument(arg, param, mapper) {
				return false
			}
		}
	}
	return true
}

func (r *Relater) shouldFallbackForConcreteConstructors(sourceTypeArguments, targetTypeArguments []*Type, referenceTarget *Type) bool {
	return referenceTarget != nil && r.relation == r.c.assignableRelation && r.c.hktEnabled() && len(r.c.varianceStack) == 0 &&
		r.c.matchingConcreteConstructorArguments(sourceTypeArguments, targetTypeArguments) &&
		!core.Some(referenceTarget.AsInterfaceType().TypeParameters(), func(tp *Type) bool {
			return r.c.getTypeParameterModifiers(tp)&(ast.ModifierFlagsIn|ast.ModifierFlagsOut) != 0
		})
}

func (r *Relater) higherKindedTypeRelatedTo(source, target *Type, reportErrors bool, intersectionState IntersectionState) Ternary {
	if source.kind != target.kind {
		return TernaryFalse
	}
	if source.kind == typeKindTypeApplication {
		s, t := source.AsTypeApplicationType(), target.AsTypeApplicationType()
		if s.target != t.target || len(s.typeArguments) != len(t.typeArguments) {
			return TernaryFalse
		}
		return r.typeArgumentsRelatedTo(s.typeArguments, t.typeArguments, r.c.getKindParameterVariances(s.target), reportErrors, intersectionState)
	}
	s, t := source.AsTypeConstructorType(), target.AsTypeConstructorType()
	if !r.c.sameConstructorTarget(s, t) || s.arity != t.arity || len(s.fixedArguments) != len(t.fixedArguments) {
		return TernaryFalse
	}
	variances := r.c.constructorVariances(t)
	var srcFixed, dstFixed []*Type
	var fixedVariances []VarianceFlags
	for i, a := range s.fixedArguments {
		b := t.fixedArguments[i]
		if (a == nil) != (b == nil) {
			return TernaryFalse
		}
		if r.c.isQuantifiedTypeParameter(a) {
			if !r.acceptsQuantifiedSlot(a, b) {
				return TernaryFalse
			}
			continue
		}
		if r.c.isQuantifiedTypeParameter(b) {
			return TernaryFalse
		}
		if a != nil {
			srcFixed = append(srcFixed, a)
			dstFixed = append(dstFixed, b)
			if i < len(variances) {
				fixedVariances = append(fixedVariances, variances[i])
			}
		}
	}
	return r.typeArgumentsRelatedTo(srcFixed, dstFixed, fixedVariances, reportErrors, intersectionState)
}

func (r *Relater) checkQuantifiedAnonymousRelation(source, target *Type, reportErrors bool) (sourceAlias *TypeAlias, targetAlias *TypeAlias, rejected bool) {
	sourceAlias, targetAlias = source.alias, target.alias
	if !r.c.hktEnabled() || target.objectFlags&ObjectFlagsAnonymous == 0 || r.c.isMarkerType(target) {
		return sourceAlias, targetAlias, false
	}
	// Structural fallback compares the entire source intersection to one target constituent.
	unsafe := func(s *Type) bool {
		if s.objectFlags&ObjectFlagsAnonymous == 0 || r.c.isMarkerType(s) {
			return false
		}
		sameAlias := s.alias != nil && target.alias != nil && s.alias.symbol != nil && s.alias.symbol == target.alias.symbol
		sameTemplate := s.Target() != nil && s.Target() == target.Target()
		if !sameAlias && !sameTemplate {
			return false
		}
		srcArgs := r.c.effectiveConstructorArguments(s)
		if !core.Some(srcArgs, r.c.hasQuantifiedConstructor) {
			return false
		}
		dstArgs := r.c.effectiveConstructorArguments(target)
		if r.c.specializesQuantifiedConstructorArgs(srcArgs, dstArgs) && r.c.hasUnliftedQuantifiedMembers(s) {
			return true
		}
		// Compare renamed instances using the original alias's variance, not field parameter identities.
		if s == source && sameTemplate && s.Target().alias != nil && !sameAlias {
			sourceAlias = r.c.originalConstructorAlias(s)
			targetAlias = r.c.originalConstructorAlias(target)
		}
		return false
	}
	if unsafe(source) || source.flags&TypeFlagsIntersection != 0 && core.Some(source.Types(), unsafe) {
		if reportErrors {
			r.reportError(diagnostics.Cannot_specialize_a_Forall_parameter_because_a_data_member_exposes_it_outside_a_generic_signature)
		}
		return sourceAlias, targetAlias, true
	}
	return sourceAlias, targetAlias, false
}

func (r *Relater) relateHigherKindedBaseType(source, target *Type, reportErrors bool, intersectionState IntersectionState, saveErrorState errorState, varianceCheckFailed *bool, originalErrorChain **ErrorChain) (Ternary, bool) {
	// Object literals implement the members directly and have no declared constructor identity.
	plainAnonymous := source.objectFlags&ObjectFlagsAnonymous != 0 && (source.symbol == nil || source.symbol.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) == 0)
	if !r.c.hktEnabled() || plainAnonymous || source.objectFlags&ObjectFlagsObjectLiteral != 0 || !r.c.hasConstructorArgument(target) || r.c.getTargetType(source) == target.Target() {
		return TernaryFalse, false
	}
	base := r.c.instantiatedBaseFor(source, target)
	if base == nil {
		return TernaryFalse, true
	}
	srcArgs, dstArgs := r.c.getTypeArguments(base), r.c.getTypeArguments(target)
	// If inherited data exposes an unbound Forall parameter, reject specialization even if variance permits it.
	if r.c.specializesQuantifiedConstructorArgs(srcArgs, dstArgs) && r.c.hasUnliftedQuantifiedMembers(base) {
		return TernaryFalse, true
	}
	variances := r.c.getVariances(target.Target())
	if len(variances) == 0 {
		return TernaryUnknown, true
	}
	return r.relateVariances(srcArgs, dstArgs, target.Target(), variances, reportErrors, intersectionState, saveErrorState, varianceCheckFailed, originalErrorChain)
}

func (r *Relater) acceptsQuantifiedSlot(source, target *Type) bool {
	if r.c.isQuantifiedTypeParameter(target) {
		return true
	}
	if target == nil || r.relation == r.c.identityRelation {
		return false
	}
	constraint := r.c.getConstraintOfTypeParameter(source)
	return constraint == nil || r.c.isTypeAssignableTo(target, constraint)
}

// Specialize before checking outer variance so an invariant comparison uses the same instance both ways.
func (r *Relater) specializeQuantifiedConstructor(source, target *Type) *Type {
	s, t := source.AsTypeConstructorType(), target.AsTypeConstructorType()
	if len(s.fixedArguments) != len(t.fixedArguments) || !r.c.sameConstructorTarget(s, t) {
		return source
	}
	var fixed []*Type
	for i, a := range s.fixedArguments {
		b := t.fixedArguments[i]
		if r.c.isQuantifiedTypeParameter(a) {
			if !r.acceptsQuantifiedSlot(a, b) {
				return nil
			}
			if fixed == nil {
				fixed = slices.Clone(s.fixedArguments)
			}
			fixed[i] = b
		} else if r.c.isQuantifiedTypeParameter(b) {
			return nil
		}
	}
	if fixed == nil {
		return source
	}
	return r.c.getTypeConstructorType(s.targetSymbol, s.targetType, fixed, s.arity)
}
