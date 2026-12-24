package checker

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

type partialInferenceSite struct {
	ctor, original           *Type
	args                     []*Type
	target                   *TypeApplicationType
	priority                 InferencePriority
	contravariant, bivariant bool
	sourceStack, targetStack []*Type
	expandingFlags           ExpandingFlags
}

func (c *Checker) matchesConstructorParameterArity(candidate, target *Type) bool {
	if !c.isConstructorTypeParameter(target) {
		return true
	}
	arity := c.getKindParameterArity(candidate)
	if candidate.kind == typeKindTypeConstructor {
		arity = candidate.AsTypeConstructorType().arity
	}
	return arity == c.getKindParameterArity(target)
}

func (c *Checker) matchingConstructorLayout(s, t *TypeConstructorType) bool {
	prefix := len(s.fixedArguments) - len(t.fixedArguments)
	if s.arity != t.arity || prefix < 0 || t.targetType == nil && (prefix != 0 || !c.sameConstructorTarget(s, t)) {
		return false
	}
	for i, a := range t.fixedArguments {
		if (a == nil) != (s.fixedArguments[prefix+i] == nil) {
			return false
		}
	}
	return true
}

func (c *Checker) sameConstructorTarget(s, t *TypeConstructorType) bool {
	if s.targetType != nil || t.targetType != nil {
		return s.targetType == t.targetType
	}
	return s.targetSymbol != nil && t.targetSymbol != nil && c.SkipAlias(s.targetSymbol) == c.SkipAlias(t.targetSymbol)
}

func (c *Checker) constructorVariances(t *TypeConstructorType) []VarianceFlags {
	if t.targetSymbol == nil {
		if t.targetType != nil {
			return c.getKindParameterVariances(t.targetType)
		}
		return nil
	}
	symbol := c.SkipAlias(t.targetSymbol)
	if symbol.Flags()&ast.SymbolFlagsTypeAlias != 0 {
		return c.getAliasVariances(symbol)
	}
	declared := c.getDeclaredTypeOfClassOrInterface(c.getMergedSymbol(symbol))
	variances := c.getVariances(declared)
	if len(variances) > 0 {
		variances = variances[len(declared.AsInterfaceType().OuterTypeParameters()):]
	}
	return variances
}

func (c *Checker) inferFromTypeConstructors(n *InferenceState, source, target *Type) {
	s, t := source.AsTypeConstructorType(), target.AsTypeConstructorType()
	if !c.matchingConstructorLayout(s, t) {
		return
	}
	prefix := len(s.fixedArguments) - len(t.fixedArguments)
	if t.targetType != nil {
		ctor := s.targetType
		if prefix > 0 {
			fixed := make([]*Type, len(s.fixedArguments))
			copy(fixed, s.fixedArguments[:prefix])
			ctor = c.getTypeConstructorType(s.targetSymbol, s.targetType, fixed, len(t.fixedArguments))
		} else if ctor == nil {
			ctor = c.getTypeConstructorType(s.targetSymbol, nil, nil, len(s.fixedArguments))
		}
		c.inferFromTypes(n, ctor, t.targetType)
	}
	variances := c.constructorVariances(t)
	trailing := s.fixedArguments[prefix:]
	for i, a := range t.fixedArguments {
		if a != nil && !c.isQuantifiedTypeParameter(trailing[i]) {
			c.inferFromTypeArguments(n, trailing[i:i+1], t.fixedArguments[i:i+1], variances[min(i, len(variances)):])
		}
	}
}

func (c *Checker) inferFromTypeApplication(n *InferenceState, source *Type, target *TypeApplicationType) {
	arity := len(target.typeArguments)
	var symbol *ast.Symbol
	var ctor *Type
	var args []*Type
	// A known F in F.map needs the underlying F argument, not the last argument of its alias.
	knownTarget := source.kind == typeKindTypeApplication && source.AsTypeApplicationType().target == target.target && getInferenceInfoForType(n, target.target) == nil
	switch {
	case !knownTarget && source.alias != nil && len(source.alias.typeArguments) >= arity && len(source.alias.typeArguments) != 0:
		symbol = source.alias.symbol
		params := c.getConstructorParameters(symbol)
		args = c.fillMissingTypeArguments(source.alias.typeArguments, params, c.getMinTypeArgumentCount(params), ast.IsInJSFile(symbol.ValueDeclaration()))
	case source.kind == typeKindTypeApplication:
		app := source.AsTypeApplicationType()
		ctor, args = app.target, app.typeArguments
	case source.objectFlags&ObjectFlagsReference != 0 && !isTupleType(source):
		symbol = source.Target().symbol
		args = c.getTypeArguments(source)[len(source.TargetInterfaceType().OuterTypeParameters()):]
	default:
		return
	}
	if len(args) < arity || ctor == nil && (symbol == nil || len(c.getConstructorParameters(symbol)) != len(args)) {
		return
	}
	if count := len(args) - arity; count > 0 {
		// Start with trailing open slots (Either<E, _>). Direct evidence can choose another layout.
		fixed := make([]*Type, len(args))
		copy(fixed, args[:count])
		ctor = c.getTypeConstructorType(symbol, ctor, fixed, arity)
		if info := getInferenceInfoForType(n, target.target); info != nil {
			info.partialSites = append(info.partialSites, partialInferenceSite{
				ctor: ctor, original: source, args: args, target: target, priority: n.priority,
				contravariant: n.contravariant, bivariant: n.bivariant,
				sourceStack: slices.Clone(n.sourceStack), targetStack: slices.Clone(n.targetStack),
				expandingFlags: n.expandingFlags,
			})
			c.inferWithPriority(n, ctor, target.target, InferencePriorityPartialConstructor)
			return
		}
		args = args[count:]
		priority := n.priority
		n.priority |= InferencePriorityPartialConstructor
		defer func() { n.priority = priority }()
	} else if ctor == nil {
		ctor = c.getTypeConstructorType(symbol, nil, nil, arity)
	}
	c.inferFromTypes(n, ctor, target.target)
	c.inferFromTypeArguments(n, args, target.typeArguments, c.getKindParameterVariances(target.target))
}

// Delay open arguments until direct evidence has had a chance to choose the layout.
func (c *Checker) resolvePartialSites(context *InferenceContext) {
	type siteKey struct {
		original, layout         *Type
		target                   *TypeApplicationType
		contravariant, bivariant bool
	}
	var seen collections.Set[siteKey]

	// Resolving an outer application can enqueue a site on an earlier parameter.
	for more := true; more; {
		more = false
		for _, info := range context.inferences {
			if len(info.partialSites) == 0 {
				continue
			}
			more = true
			sites := info.partialSites
			info.partialSites = nil
			for _, site := range sites {
				layout := site.ctor
				priority := site.priority | InferencePriorityPartialConstructor
				if info.isFixed || info.priority < priority {
					priority = site.priority
					switch {
					case info.isFixed:
						layout = info.inferredType
					case len(info.candidates) != 0:
						layout = info.candidates[0]
					case len(info.contraCandidates) != 0:
						layout = info.contraCandidates[0]
					}
				}
				if layout == nil || layout.kind != typeKindTypeConstructor {
					continue
				}
				s, t := site.ctor.AsTypeConstructorType(), layout.AsTypeConstructorType()
				if s.arity != t.arity || len(site.args) != len(t.fixedArguments) || !c.sameConstructorTarget(s, t) {
					continue
				}
				if !seen.AddIfAbsent(siteKey{site.original, layout, site.target, site.contravariant, site.bivariant}) {
					continue
				}
				// Replay under the site's variance and recursion context, not the caller's current context.
				n := c.getInferenceState()
				n.sourceStack = slices.Clone(site.sourceStack)
				n.targetStack = slices.Clone(site.targetStack)
				n.expandingFlags = site.expandingFlags
				n.inferences, n.priority, n.inferencePriority = context.inferences, priority, InferencePriorityMaxValue
				n.contravariant, n.bivariant = site.contravariant, site.bivariant
				n.originalSource, n.originalTarget = site.original, &site.target.Type
				var variances []VarianceFlags
				if layout != site.ctor {
					variances = c.constructorVariances(t)
				}
				var open []*Type
				for i, fixed := range t.fixedArguments {
					if fixed == nil {
						open = append(open, site.args[i])
					} else if layout != site.ctor {
						c.inferFromTypeArguments(n, site.args[i:i+1], t.fixedArguments[i:i+1], variances[min(i, len(variances)):])
					}
				}
				c.inferFromTypeArguments(n, open, site.target.typeArguments, c.getKindParameterVariances(site.target.target))
				c.putInferenceState(n)
			}
		}
	}
}

func (c *Checker) hasConstructorArgument(t *Type) bool {
	return t.objectFlags&ObjectFlagsReference != 0 && core.Some(c.getTypeArguments(t), func(arg *Type) bool {
		return arg.kind == typeKindTypeConstructor || c.isConstructorTypeParameter(arg)
	})
}

func (c *Checker) instantiatedBaseFor(source, target *Type) *Type {
	if target.objectFlags&(ObjectFlagsClassOrInterface|ObjectFlagsReference) == 0 {
		return nil
	}
	var visited collections.Set[*Type]
	var visit func(*Type) *Type
	visit = func(current *Type) *Type {
		if current.objectFlags&(ObjectFlagsClassOrInterface|ObjectFlagsReference) == 0 || !visited.AddIfAbsent(current) {
			return nil
		}
		head := c.getTargetType(current)
		if head == c.getTargetType(target) {
			return current
		}
		if head.objectFlags&ObjectFlagsClassOrInterface == 0 {
			return nil
		}
		var mapper *TypeMapper
		if current != head {
			mapper = newTypeMapper(head.AsInterfaceType().TypeParameters(), c.getTypeArguments(current))
		}
		for _, base := range c.getBaseTypes(head) {
			if match := visit(c.instantiateType(base, mapper)); match != nil {
				return match
			}
		}
		return nil
	}
	return visit(source)
}

func (c *Checker) matchingConcreteConstructorArguments(source, target []*Type) bool {
	return core.Some(source, func(t *Type) bool { return t != nil && t.kind == typeKindTypeConstructor }) && c.compatibleConstructorSlots(source, target)
}

func (c *Checker) compatibleConstructorSlots(source, target []*Type) bool {
	if len(source) != len(target) {
		return false
	}
	for i, a := range source {
		b := target[i]
		if a == nil || b == nil {
			if a != b {
				return false
			}
			continue
		}
		if c.isConstructorTypeParameter(a) || c.isConstructorTypeParameter(b) {
			return false
		}
		if a.kind != typeKindTypeConstructor && b.kind != typeKindTypeConstructor {
			continue
		}
		if a.kind != typeKindTypeConstructor || b.kind != typeKindTypeConstructor {
			return false
		}
		s, t := a.AsTypeConstructorType(), b.AsTypeConstructorType()
		if s.targetType != nil || t.targetType != nil || !c.matchingConstructorLayout(s, t) {
			return false
		}
		if !c.compatibleConstructorSlots(s.fixedArguments, t.fixedArguments) {
			return false
		}
	}
	return true
}

// When the abstract wrapper hides variance, check both possible merges with its concrete constructors.
func (c *Checker) mergeAppliedConstructorCandidates(candidates []*Type, slot int, args []*Type, contravariant bool) *Type {
	first := candidates[0].AsTypeConstructorType()
	for _, candidate := range candidates[1:] {
		other := candidate.AsTypeConstructorType()
		if !c.matchingConcreteConstructorArguments(first.fixedArguments, other.fixedArguments) {
			return nil
		}
		for i, arg := range first.fixedArguments {
			if i != slot && arg != other.fixedArguments[i] {
				return nil
			}
		}
	}
	open := make([]*Type, first.arity)
	for i := range open {
		open[i] = c.newTypeParameter(nil)
	}
	var result *Type
	for _, reverse := range []bool{false, true} {
		fixed := slices.Clone(first.fixedArguments)
		if args[0].kind == typeKindTypeConstructor {
			fixed[slot] = c.mergeConstructorCandidates(args, reverse)
			if fixed[slot] == nil {
				continue
			}
		} else if reverse {
			fixed[slot] = c.getIntersectionType(args)
		} else {
			fixed[slot] = c.getUnionType(args)
		}
		proposal := c.getTypeConstructorType(first.targetSymbol, first.targetType, fixed, first.arity)
		applied := c.applyTypeConstructor(proposal, open)
		if core.Every(candidates, func(candidate *Type) bool {
			original := c.applyTypeConstructor(candidate, open)
			if contravariant {
				return c.isTypeAssignableTo(applied, original)
			}
			return c.isTypeAssignableTo(original, applied)
		}) {
			if result != nil && result != proposal {
				// Distinct valid merges leave the direction ambiguous, so neither is a safe inference choice.
				return nil
			}
			result = proposal
		}
	}
	return result
}

func (c *Checker) mergeConstructorCandidates(candidates []*Type, contravariant bool) *Type {
	if len(candidates) < 2 || candidates[0].kind != typeKindTypeConstructor {
		return nil
	}
	first := candidates[0].AsTypeConstructorType()
	for _, candidate := range candidates[1:] {
		if candidate.kind != typeKindTypeConstructor {
			return nil
		}
		other := candidate.AsTypeConstructorType()
		if len(first.fixedArguments) != len(other.fixedArguments) || first.targetType != other.targetType || !c.matchingConstructorLayout(first, other) {
			return nil
		}
	}
	variances := c.constructorVariances(first)
	fixed := slices.Clone(first.fixedArguments)
	for i, arg := range fixed {
		if arg == nil {
			continue
		}
		args := core.Map(candidates, func(t *Type) *Type { return t.AsTypeConstructorType().fixedArguments[i] })
		if core.Every(args, func(t *Type) bool { return t == arg }) {
			continue
		}
		if i >= len(variances) {
			return nil
		}
		variance := variances[i] & VarianceFlagsVarianceMask
		if variance == VarianceFlagsInvariant {
			return c.mergeAppliedConstructorCandidates(candidates, i, args, contravariant)
		}
		if variance != VarianceFlagsCovariant && variance != VarianceFlagsContravariant {
			return nil
		}
		// A consumer reverses the variance of each constructor slot.
		slotContravariant := (variance == VarianceFlagsContravariant) != contravariant
		if core.Some(args, func(t *Type) bool { return t.kind == typeKindTypeConstructor || c.isConstructorTypeParameter(t) }) {
			fixed[i] = c.mergeConstructorCandidates(args, slotContravariant)
			if fixed[i] == nil {
				return nil
			}
			continue
		}
		if slotContravariant {
			fixed[i] = c.getIntersectionType(args)
		} else {
			fixed[i] = c.getUnionType(args)
		}
	}
	return c.getTypeConstructorType(first.targetSymbol, first.targetType, fixed, first.arity)
}

func (c *Checker) mapPartialHigherKindedInference(n *InferenceContext, index int, fixing bool) (*Type, bool) {
	inference := n.inferences[index]
	if inference.isFixed || !c.hktEnabled() {
		return nil, false
	}
	for _, info := range n.inferences {
		if len(info.partialSites) != 0 {
			// A contextual read must not commit a layout for other parameters.
			context := c.cloneInferenceContext(n, 0)
			c.resolvePartialSites(context)
			result := c.getInferredType(context, index)
			if fixing {
				inference.isFixed, inference.inferredType = true, result
			}
			return result, true
		}
	}
	return nil, false
}
