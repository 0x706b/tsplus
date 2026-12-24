package checker

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
)

type hktState struct {
	typeConstructorTypes       map[CacheHashKey]*Type
	hasQuantifiedConstructors  bool
	quantifiedParameters       map[[2]TypeId]*Type
	quantifiedInvocations      map[*ast.Node]string
	typeApplicationTypes       map[CacheHashKey]*Type
	unifyingHigherKindedUnions collections.Set[*Type]
	typeConstructorNodeTypes   map[*ast.Node]*Type
	typeConstructorTypeArena   core.Arena[TypeConstructorType]
	typeApplicationTypeArena   core.Arena[TypeApplicationType]
}

func (c *Checker) hktEnabled() bool {
	return c.compilerOptions != nil && c.compilerOptions.ExperimentalHigherKindedTypes.IsTrue()
}

type HKTMarkerKind int

const (
	HKTMarkerNone HKTMarkerKind = iota
	HKTMarkerKindConstraint
	HKTMarkerOut
	HKTMarkerIn
	HKTMarkerInOut
	HKTMarkerForall
	HKTMarkerPlaceholder
)

func (c *Checker) GetHKTMarkerAtNode(node *ast.Node) HKTMarkerKind {
	if !c.hktEnabled() || node == nil || !ast.IsIdentifier(node) {
		return HKTMarkerNone
	}
	var marker HKTMarkerKind
	switch node.Text() {
	case "Kind":
		marker = HKTMarkerKindConstraint
	case "Out":
		marker = HKTMarkerOut
	case "In":
		marker = HKTMarkerIn
	case "InOut":
		marker = HKTMarkerInOut
	case "Forall":
		marker = HKTMarkerForall
	case "_":
		marker = HKTMarkerPlaceholder
	default:
		return HKTMarkerNone
	}
	ref := node.Parent
	if ref == nil || !ast.IsTypeReferenceNode(ref) || ref.AsTypeReferenceNode().TypeName != node {
		return HKTMarkerNone
	}
	switch marker {
	case HKTMarkerKindConstraint:
		if c.isHKTKindConstraint(ref, false) {
			return marker
		}
	case HKTMarkerOut, HKTMarkerIn, HKTMarkerInOut:
		if c.isHKTKindConstraint(ref.Parent, false) {
			if _, inner := c.unwrapKindSlot(ref); inner != ref {
				return marker
			}
		}
	case HKTMarkerForall:
		if c.isForallMarkerNode(ref) && c.isInsidePartialConstructorSlot(ref) {
			return marker
		}
	case HKTMarkerPlaceholder:
		if isTypePlaceholderNode(ref) {
			if c.isHKTKindConstraint(ref.Parent, false) || c.isInsidePartialConstructorSlot(ref) {
				return marker
			}
			wrapper := ref.Parent
			if wrapper != nil && c.isHKTKindConstraint(wrapper.Parent, false) {
				if _, inner := c.unwrapKindSlot(wrapper); inner != wrapper && inner == ref {
					return marker
				}
			}
		}
	}
	return HKTMarkerNone
}

func (c *Checker) GetHKTCompletionMarkers(node *ast.Node) []HKTMarkerKind {
	if !c.hktEnabled() || node == nil {
		return nil
	}
	owner, index := hktTypeArgumentSlot(node)
	if c.isHKTKindConstraint(owner, true) {
		markers := make([]HKTMarkerKind, 0, 4)
		for i, name := range []string{"Out", "In", "InOut"} {
			if c.resolveName(node, name, ast.SymbolFlagsType, nil, false, false) == nil {
				markers = append(markers, HKTMarkerOut+HKTMarkerKind(i))
			}
		}
		return append(markers, HKTMarkerPlaceholder)
	}
	root := node
	if ast.IsIdentifier(root) && root.Parent != nil && ast.IsTypeReferenceNode(root.Parent) && root.Parent.AsTypeReferenceNode().TypeName == root {
		root = root.Parent
	}
	if root.Parent != nil && ast.IsTypeParameterDeclaration(root.Parent) &&
		(root.Parent.AsTypeParameterDeclaration().Constraint == root || node.Kind == ast.KindExtendsKeyword) {
		if c.resolveName(node, "Kind", ast.SymbolFlagsType, nil, false, false) == nil {
			return []HKTMarkerKind{HKTMarkerKindConstraint}
		}
	}
	if c.isPartialConstructorSlot(owner, index) {
		markers := []HKTMarkerKind{HKTMarkerPlaceholder}
		if c.resolveName(node, "Forall", ast.SymbolFlagsType, nil, false, false) == nil {
			markers = append(markers, HKTMarkerForall)
		}
		return markers
	}
	return nil
}

func (c *Checker) isHKTKindConstraint(node *ast.Node, allowEmpty bool) bool {
	if node == nil || node.Parent == nil || !ast.IsTypeParameterDeclaration(node.Parent) || node.Parent.AsTypeParameterDeclaration().Constraint != node {
		return false
	}
	if c.isKindConstraintNode(node) {
		return true
	}
	// Completion can precede the first parsed argument in Kind<>.
	if allowEmpty && ast.IsTypeReferenceNode(node) && len(node.TypeArguments()) == 0 {
		name := node.AsTypeReferenceNode().TypeName
		return name != nil && ast.IsIdentifier(name) && name.Text() == "Kind" &&
			c.resolveName(node, "Kind", ast.SymbolFlagsType, nil, false, false) == nil
	}
	return false
}

// hktTypeArgumentSlot accepts both an argument node and the preceding completion token.
func hktTypeArgumentSlot(node *ast.Node) (*ast.Node, int) {
	if node == nil {
		return nil, -1
	}
	if ast.IsIdentifier(node) && node.Parent != nil && ast.IsTypeReferenceNode(node.Parent) && node.Parent.AsTypeReferenceNode().TypeName == node {
		node = node.Parent
	}
	owner := node.Parent
	if owner == nil {
		return nil, -1
	}
	switch owner.Kind {
	case ast.KindTypeReference, ast.KindExpressionWithTypeArguments, ast.KindImportType, ast.KindCallExpression, ast.KindNewExpression:
		for i, arg := range owner.TypeArguments() {
			if arg == node {
				return owner, i
			}
		}
		if node.Kind == ast.KindLessThanToken || node.Kind == ast.KindCommaToken {
			index := 0
			for _, arg := range owner.TypeArguments() {
				if arg.End() <= node.Pos() {
					index++
				}
			}
			return owner, index
		}
	}
	return nil, -1
}

func (c *Checker) hktArgumentParameters(owner *ast.Node) []*Type {
	params := c.getTypeReferenceTypeParametersForCheck(owner)
	if len(params) == 0 && ast.IsTypeReferenceNode(owner) {
		if symbol := c.getSymbolFromTypeReference(owner); symbol != nil && symbol.Flags()&ast.SymbolFlagsTypeParameter != 0 {
			return c.getKindParametersOfTypeParameter(c.getDeclaredTypeOfTypeParameter(symbol))
		}
	}
	return params
}

func (c *Checker) isDirectConstructorArgumentSlot(node *ast.Node) bool {
	if node == nil || node.Parent == nil {
		return false
	}
	if ast.IsTypeParameterDeclaration(node.Parent) && node.Parent.AsTypeParameterDeclaration().DefaultType == node {
		if symbol := c.getSymbolOfDeclaration(node.Parent); symbol != nil {
			return c.isConstructorTypeParameter(c.getDeclaredTypeOfTypeParameter(symbol))
		}
		return false
	}
	owner, index := hktTypeArgumentSlot(node)
	if owner == nil {
		return false
	}
	var params []*Type
	if ast.IsCallExpression(owner) || ast.IsNewExpression(owner) {
		expressionType := c.getTypeOfNode(owner.Expression())
		if ast.IsCallExpression(owner) && isCallChain(owner) {
			expressionType = c.getOptionalExpressionType(expressionType, owner.Expression())
		}
		expressionType = c.getApparentType(c.GetNonNullableType(expressionType))
		kind := SignatureKindCall
		if ast.IsNewExpression(owner) {
			kind = SignatureKindConstruct
		}
		candidates := c.getSignaturesOfType(expressionType, kind)
		if kind == SignatureKindConstruct && len(candidates) == 0 {
			candidates = c.getSignaturesOfType(expressionType, SignatureKindCall)
		}
		sig := c.getResolvedSignature(owner, nil, CheckModeNormal)
		if sig != nil {
			// An exposed derived constructor can deliberately erase its base's type parameters.
			for sig.target != nil && !slices.Contains(candidates, sig) {
				sig = sig.target
			}
			params = sig.TypeParameters()
		}
	} else {
		params = c.hktArgumentParameters(owner)
	}
	return index >= 0 && index < len(params) && c.isConstructorTypeParameter(params[index])
}

func (c *Checker) isInsidePartialConstructorSlot(node *ast.Node) bool {
	owner, index := hktTypeArgumentSlot(node)
	return c.isPartialConstructorSlot(owner, index)
}

func (c *Checker) isPartialConstructorSlot(owner *ast.Node, index int) bool {
	if owner == nil || index < 0 || !c.isDirectConstructorArgumentSlot(owner) {
		return false
	}
	if !ast.IsTypeReferenceNode(owner) && (!ast.IsImportTypeNode(owner) || owner.AsImportTypeNode().IsTypeOf) {
		return false
	}
	params := c.hktArgumentParameters(owner)
	return index < len(params) && !c.isConstructorTypeParameter(params[index])
}

func (c *Checker) GetKindSlotVariance(t *Type) VarianceFlags {
	if t == nil || t.flags&TypeFlagsTypeParameter == 0 {
		return VarianceFlagsInvariant
	}
	return t.AsTypeParameter().kindVariance
}

func (c *Checker) GetKindParametersOfTypeParameter(t *Type) []*Type {
	return c.getKindParametersOfTypeParameter(t)
}

func (c *Checker) isKindConstraintNode(node *ast.Node) bool {
	if !c.hktEnabled() || node == nil || !ast.IsTypeReferenceNode(node) {
		return false
	}
	name := node.AsTypeReferenceNode().TypeName
	return ast.IsIdentifier(name) && name.Text() == "Kind" && len(node.TypeArguments()) > 0 &&
		c.resolveName(node, "Kind", ast.SymbolFlagsType, nil, false, false) == nil
}

func (c *Checker) getKindConstraintNode(decl *ast.Node) *ast.Node {
	if decl != nil && ast.IsTypeParameterDeclaration(decl) {
		if constraint := decl.AsTypeParameterDeclaration().Constraint; c.isKindConstraintNode(constraint) {
			return constraint
		}
	}
	return nil
}

func (c *Checker) getKindConstraintOfSymbol(symbol *ast.Symbol) *ast.Node {
	if symbol != nil {
		for _, d := range symbol.Declarations() {
			if kind := c.getKindConstraintNode(d); kind != nil {
				return kind
			}
		}
	}
	return nil
}

func (c *Checker) isConstructorTypeParameter(t *Type) bool {
	if t == nil || t.flags&TypeFlagsTypeParameter == 0 {
		return false
	}
	tp := t.AsTypeParameter()
	if tp.kindParameters != nil {
		return len(tp.kindParameters) > 0
	}
	if tp.target != nil {
		return c.isConstructorTypeParameter(tp.target)
	}
	return c.getKindConstraintOfSymbol(t.symbol) != nil
}

func (c *Checker) getKindParameterArity(t *Type) int {
	if t == nil || t.flags&TypeFlagsTypeParameter == 0 {
		return 0
	}
	tp := t.AsTypeParameter()
	if tp.kindParameters != nil {
		return len(tp.kindParameters)
	}
	if tp.target != nil {
		return c.getKindParameterArity(tp.target)
	}
	if kind := c.getKindConstraintOfSymbol(t.symbol); kind != nil {
		return len(kind.TypeArguments())
	}
	return 0
}

func (c *Checker) unwrapKindSlot(node *ast.Node) (VarianceFlags, *ast.Node) {
	if !ast.IsTypeReferenceNode(node) || len(node.TypeArguments()) != 1 {
		return VarianceFlagsInvariant, node
	}
	name := node.AsTypeReferenceNode().TypeName
	if !ast.IsIdentifier(name) {
		return VarianceFlagsInvariant, node
	}
	var variance VarianceFlags
	switch name.Text() {
	case "Out":
		variance = VarianceFlagsCovariant
	case "In":
		variance = VarianceFlagsContravariant
	case "InOut":
		variance = VarianceFlagsInvariant
	default:
		return VarianceFlagsInvariant, node
	}
	if c.resolveName(node, name.Text(), ast.SymbolFlagsType, nil, false, false) != nil {
		return VarianceFlagsInvariant, node
	}
	return variance, node.TypeArguments()[0]
}

func (c *Checker) getKindParameterVariances(target *Type) []VarianceFlags {
	return core.Map(c.getKindParametersOfTypeParameter(target), func(kp *Type) VarianceFlags {
		return kp.AsTypeParameter().kindVariance
	})
}

func (c *Checker) getKindParametersOfTypeParameter(t *Type) []*Type {
	if t == nil || t.flags&TypeFlagsTypeParameter == 0 {
		return nil
	}
	tp := t.AsTypeParameter()
	if tp.kindParameters != nil {
		return tp.kindParameters
	}
	if tp.target != nil {
		tp.kindParameters = core.Map(c.getKindParametersOfTypeParameter(tp.target), func(kp *Type) *Type {
			clone := c.cloneTypeParameter(kp)
			clone.AsTypeParameter().mapper = tp.mapper
			clone.AsTypeParameter().kindVariance = kp.AsTypeParameter().kindVariance
			return clone
		})
		return tp.kindParameters
	}
	if kind := c.getKindConstraintOfSymbol(t.symbol); kind != nil {
		tp.kindParameters = core.Map(kind.TypeArguments(), func(arg *ast.Node) *Type {
			kp := c.newTypeParameter(nil)
			kp.AsTypeParameter().kindVariance, arg = c.unwrapKindSlot(arg)
			if isTypePlaceholderNode(arg) {
				kp.AsTypeParameter().constraint = c.noConstraintType
			} else {
				kp.AsTypeParameter().constraint = c.getTypeFromTypeNode(arg)
			}
			return kp
		})
		return tp.kindParameters
	}
	return nil
}

func getTypeConstructorKey(targetSymbol *ast.Symbol, targetType *Type, fixedArguments []*Type, arity int) CacheHashKey {
	var b keyBuilder
	if targetType != nil {
		b.writeByte(1)
		b.writeType(targetType)
	} else {
		b.writeByte(0)
		b.writeSymbol(targetSymbol)
	}
	b.writeInt(arity)
	if fixedArguments == nil {
		b.writeByte(0)
	} else {
		b.writeByte(1)
		b.writeInt(len(fixedArguments))
		for _, arg := range fixedArguments {
			if arg == nil {
				b.writeByte(0)
			} else {
				b.writeByte(1)
				b.writeType(arg)
			}
		}
	}
	return b.hash()
}

func getTypeApplicationKey(target *Type, typeArguments []*Type) CacheHashKey {
	var b keyBuilder
	b.writeType(target)
	b.writeTypes(typeArguments)
	return b.hash()
}

func (c *Checker) getTypeConstructorType(targetSymbol *ast.Symbol, targetType *Type, fixedArguments []*Type, arity int) *Type {
	if targetSymbol == nil && targetType == nil {
		return c.errorType
	}
	key := getTypeConstructorKey(targetSymbol, targetType, fixedArguments, arity)
	if c.hkt.typeConstructorTypes == nil {
		c.hkt.typeConstructorTypes = make(map[CacheHashKey]*Type)
	} else if cached := c.hkt.typeConstructorTypes[key]; cached != nil {
		return cached
	}
	data := c.hkt.typeConstructorTypeArena.New()
	data.targetSymbol = targetSymbol
	data.targetType = targetType
	data.fixedArguments = fixedArguments
	data.arity = arity
	t := c.newType(TypeFlagsHigherKinded, ObjectFlagsNone, &data.Type, typeKindTypeConstructor)
	c.hkt.typeConstructorTypes[key] = t
	return t
}

func (c *Checker) unifyHigherKindedUnion(union *Type) *Type {
	types := union.Types()
	if len(types) < 2 || types[0].kind != typeKindTypeApplication {
		return union
	}
	first := types[0].AsTypeApplicationType()
	arity := len(first.typeArguments)
	if arity == 0 {
		return union
	}
	for _, t := range types[1:] {
		if t.kind != typeKindTypeApplication {
			return union
		}
		app := t.AsTypeApplicationType()
		if app.target != first.target || len(app.typeArguments) != arity {
			return union
		}
	}
	variances := c.getKindParameterVariances(first.target)
	if len(variances) != arity {
		return union
	}
	for _, variance := range variances {
		if variance != VarianceFlagsCovariant {
			return union
		}
	}
	if !c.hkt.unifyingHigherKindedUnions.AddIfAbsent(union) {
		return union
	}
	defer c.hkt.unifyingHigherKindedUnions.Delete(union)

	args := make([]*Type, arity)
	for j := range arity {
		slot := core.Map(types, func(t *Type) *Type {
			return t.AsTypeApplicationType().typeArguments[j]
		})
		args[j] = c.getUnionType(slot)
	}
	return c.getTypeApplicationType(first.target, args)
}

func (c *Checker) getTypeApplicationType(target *Type, typeArguments []*Type) *Type {
	key := getTypeApplicationKey(target, typeArguments)
	if c.hkt.typeApplicationTypes == nil {
		c.hkt.typeApplicationTypes = make(map[CacheHashKey]*Type)
	} else if cached := c.hkt.typeApplicationTypes[key]; cached != nil {
		return cached
	}
	data := c.hkt.typeApplicationTypeArena.New()
	data.target = target
	data.typeArguments = typeArguments
	t := c.newType(TypeFlagsHigherKinded, ObjectFlagsNone, &data.Type, typeKindTypeApplication)
	c.hkt.typeApplicationTypes[key] = t
	return t
}

func (c *Checker) getTypeConstructorFromTypeNode(node *ast.Node) *Type {
	if c.hkt.typeConstructorNodeTypes != nil {
		if cached := c.hkt.typeConstructorNodeTypes[node]; cached != nil {
			return cached
		}
	} else {
		c.hkt.typeConstructorNodeTypes = make(map[*ast.Node]*Type)
	}
	result := c.getTypeConstructorFromTypeNodeWorker(node)
	c.hkt.typeConstructorNodeTypes[node] = result
	return result
}

func (c *Checker) isForallMarkerNode(node *ast.Node) bool {
	if node == nil || !ast.IsTypeReferenceNode(node) || len(node.TypeArguments()) != 0 || !c.hktEnabled() {
		return false
	}
	name := node.AsTypeReferenceNode().TypeName
	return ast.IsIdentifier(name) && name.Text() == "Forall" &&
		c.resolveName(node, "Forall", ast.SymbolFlagsType, nil, false, false) == nil
}

func (c *Checker) isQuantifiedTypeParameter(t *Type) bool {
	return t != nil && t.flags&TypeFlagsTypeParameter != 0 && t.AsTypeParameter().quantified
}

// A nil candidate searches for any unbound quantified parameter.
type quantifiedScope struct {
	c         *Checker
	candidate *Type
	bound     []*Type
	visited   map[*Type]bool
}

func (s quantifiedScope) uses(t *Type) bool {
	if t == nil {
		return false
	}
	if s.c.isQuantifiedTypeParameter(t) {
		return (s.candidate == nil || s.candidate == t) && !slices.Contains(s.bound, t)
	}
	// Sibling paths often share a subtree. Visit it once per binding scope.
	if s.visited[t] {
		return false
	}
	if s.visited == nil {
		s.visited = make(map[*Type]bool)
	}
	s.visited[t] = true
	switch t.kind {
	case typeKindTypeConstructor:
		// A constructor binds its Forall slots, so they are not free occurrences.
		for _, arg := range t.AsTypeConstructorType().fixedArguments {
			if !s.c.isQuantifiedTypeParameter(arg) && s.uses(arg) {
				return true
			}
		}
		return false
	case typeKindTypeApplication:
		app := t.AsTypeApplicationType()
		return s.uses(app.target) || core.Some(app.typeArguments, s.uses)
	}
	if t.flags&TypeFlagsUnionOrIntersection != 0 {
		return core.Some(t.Types(), s.uses)
	}
	if t.objectFlags&ObjectFlagsMapped != 0 {
		// keyof may already have reduced to literal keys, so inspect the mapped source too.
		return s.uses(s.c.getConstraintTypeFromMappedType(t)) || s.uses(s.c.getModifiersTypeFromMappedType(t)) ||
			s.uses(s.c.getNameTypeFromMappedType(t)) || s.uses(s.c.getTemplateTypeFromMappedType(t))
	}
	if t.objectFlags&(ObjectFlagsReference|ObjectFlagsAnonymous) == 0 {
		return false
	}
	args := s.c.effectiveConstructorArguments(t)
	if t.objectFlags&ObjectFlagsReference != 0 || core.Some(args, s.c.hasQuantifiedConstructor) {
		return core.Some(args, s.uses)
	}
	return core.Some(s.c.getSignaturesOfType(t, SignatureKindCall), s.signature) ||
		core.Some(s.c.getSignaturesOfType(t, SignatureKindConstruct), s.signature) ||
		core.Some(s.c.getPropertiesOfObjectType(t), func(prop *ast.Symbol) bool {
			return s.uses(s.c.getTypeOfSymbol(prop))
		}) || core.Some(s.c.getIndexInfosOfType(t), func(info *IndexInfo) bool {
		return s.uses(info.keyType) || s.uses(info.valueType)
	})
}

func (c *Checker) hasQuantifiedConstructor(t *Type) bool {
	if t == nil || t.kind != typeKindTypeConstructor {
		return false
	}
	for _, arg := range t.AsTypeConstructorType().fixedArguments {
		if c.isQuantifiedTypeParameter(arg) || c.hasQuantifiedConstructor(arg) {
			return true
		}
	}
	return false
}

func (s quantifiedScope) signature(sig *Signature) bool {
	for _, p := range sig.TypeParameters() {
		if p == s.candidate {
			return false
		}
		if s.c.isQuantifiedTypeParameter(p) && !slices.Contains(s.bound, p) {
			s.bound = append(s.bound, p)
			// A subtree visited outside this signature may contain parameters that are now bound.
			s.visited = nil
		}
	}
	if this := sig.ThisParameter(); this != nil && s.uses(s.c.getTypeOfSymbol(this)) {
		return true
	}
	for _, p := range sig.TypeParameters() {
		if s.uses(s.c.getConstraintOfTypeParameter(p)) || s.uses(s.c.getDefaultFromTypeParameter(p)) {
			return true
		}
	}
	for _, param := range sig.parameters {
		if s.uses(s.c.getTypeOfSymbol(param)) {
			return true
		}
	}
	if s.uses(s.c.getReturnTypeOfSignature(sig)) {
		return true
	}
	predicate := s.c.getTypePredicateOfSignature(sig)
	return predicate != nil && s.uses(predicate.t)
}

func (c *Checker) effectiveConstructorArguments(t *Type) []*Type {
	if t.objectFlags&ObjectFlagsReference != 0 {
		return c.getTypeArguments(t)
	}
	d := t.AsObjectType()
	args := t.alias.TypeArguments()
	if d.target == nil || d.mapper == nil || t.symbol == nil || len(t.symbol.Declarations()) == 0 {
		return args
	}
	// A wrapper's arguments can hide local slots or constructors captured from an outer function.
	decl := t.symbol.Declarations()[0]
	if decl.Kind != ast.KindTypeLiteral {
		return args
	}
	parent := decl.Parent
	for parent.Kind == ast.KindParenthesizedType {
		parent = parent.Parent
	}
	if parent.Kind != ast.KindUnionType && parent.Kind != ast.KindIntersectionType && parent.Kind != ast.KindTypeAliasDeclaration {
		return args
	}
	params := c.typeNodeLinks.Get(decl).getOuterTypeParameters()
	if len(args) == len(params) && t.alias != nil && d.target.alias != nil && t.alias.symbol == d.target.alias.symbol {
		return args
	}
	for _, p := range params {
		if getMappedType(p, d.mapper).kind == typeKindTypeConstructor {
			return core.Map(params, func(p *Type) *Type { return getMappedType(p, d.mapper) })
		}
	}
	return args
}

// Captured parameters participate in lifting, but have no local alias variance slot.
func (c *Checker) originalConstructorAlias(t *Type) *TypeAlias {
	symbol := t.Target().alias.symbol
	if t.Mapper() == nil || t.alias != nil && t.alias.symbol == symbol {
		return t.alias
	}
	params := c.typeAliasLinks.Get(symbol).typeParameters
	args := core.Map(params, func(p *Type) *Type { return getMappedType(p, t.Mapper()) })
	return &TypeAlias{symbol: symbol, typeArguments: args}
}

func (c *Checker) hasUnliftedQuantifiedMembers(t *Type) bool {
	extra := c.resolveStructuredTypeMembers(t).extra
	return extra != nil && extra.unliftedQuantified
}

func (c *Checker) hasQuantifiedData(t *Type) bool {
	if t.flags&TypeFlagsTypeParameter != 0 {
		t = c.getBaseConstraintOrType(t)
	}
	if t.flags&TypeFlagsUnionOrIntersection != 0 {
		return core.Some(t.Types(), c.hasQuantifiedData)
	}
	if t.flags&TypeFlagsObject == 0 {
		return false
	}
	extra := t.AsStructuredType().extra
	return extra != nil && extra.unliftedQuantified
}

func (c *Checker) copiesQuantifiedData(source *Type, omitted []*ast.Node) bool {
	if source.flags&TypeFlagsTypeParameter != 0 {
		source = c.getBaseConstraintOrType(source)
	}
	if source.flags&TypeFlagsUnion != 0 {
		return core.Some(source.Types(), func(t *Type) bool { return c.copiesQuantifiedData(t, omitted) })
	}
	if source.flags&TypeFlagsObject == 0 && source.flags&TypeFlagsIntersection == 0 {
		return false
	}
	props := c.getPropertiesOfType(source)
	if !c.hasQuantifiedData(source) {
		return false
	}
	scope := quantifiedScope{c: c}
	for _, info := range c.getIndexInfosOfType(source) {
		if scope.uses(info.keyType) || scope.uses(info.valueType) {
			return true
		}
	}
	var omitKeys *Type
	if len(omitted) != 0 {
		omitKeys = c.getUnionType(core.Map(omitted, c.getLiteralTypeFromPropertyName))
	}
	for _, prop := range props {
		if getDeclarationModifierFlagsFromSymbol(prop)&(ast.ModifierFlagsPrivate|ast.ModifierFlagsProtected) != 0 || !c.isSpreadableProperty(prop) {
			continue
		}
		if omitKeys != nil && c.isTypeAssignableTo(c.getLiteralTypeFromProperty(prop, TypeFlagsStringOrNumberLiteralOrUnique, false), omitKeys) {
			continue
		}
		if scope.uses(c.getTypeOfSymbol(c.getSpreadSymbol(prop, false))) {
			return true
		}
	}
	return false
}

func (c *Checker) checkQuantifiedCopy(node *ast.Node, source *Type, omitted []*ast.Node) bool {
	if !c.hktEnabled() || c.hkt.typeConstructorTypes == nil || !c.copiesQuantifiedData(source, omitted) {
		return false
	}
	c.error(node, diagnostics.Cannot_copy_this_object_because_a_copied_member_contains_an_unbound_Forall_parameter)
	return true
}

func (c *Checker) checkQuantifiedLookup(node *ast.Node, result *Type) {
	if !c.hkt.hasQuantifiedConstructors || result.flags&TypeFlagsIndexedAccess != 0 {
		return
	}
	if (quantifiedScope{c: c}).uses(result) {
		c.error(node, diagnostics.Cannot_use_this_type_lookup_because_its_result_contains_an_unbound_Forall_parameter)
	}
}

func (c *Checker) checkQuantifiedAccess(node *ast.Node, receiver, member *Type, name string) bool {
	if !c.hkt.hasQuantifiedConstructors || !c.hasQuantifiedData(receiver) || !(quantifiedScope{c: c}).uses(member) {
		return false
	}
	if ast.IsPropertyAccessExpression(node) || ast.IsElementAccessExpression(node) {
		call := ast.WalkUpParenthesizedExpressions(node.Parent)
		if call != nil && (ast.IsCallExpression(call) || ast.IsNewExpression(call)) && ast.SkipParentheses(call.Expression()) == node {
			kind := core.IfElse(ast.IsNewExpression(call), SignatureKindConstruct, SignatureKindCall)
			if len(c.getSignaturesOfType(c.GetNonNullableType(member), kind)) != 0 {
				// Overload selection happens after the target expression has been checked.
				if c.hkt.quantifiedInvocations == nil {
					c.hkt.quantifiedInvocations = make(map[*ast.Node]string)
				}
				c.hkt.quantifiedInvocations[call] = name
				return false
			}
		}
	}
	c.reportQuantifiedAccess(node, name)
	return true
}

func (c *Checker) reportQuantifiedAccess(node *ast.Node, name string) {
	if name == ast.InternalSymbolNameMissing {
		c.error(node, diagnostics.Cannot_use_this_index_because_its_result_contains_an_unbound_Forall_parameter_Use_a_generic_accessor_instead)
	} else {
		c.error(node, diagnostics.Cannot_access_property_0_because_its_type_contains_an_unbound_Forall_parameter_Use_a_generic_accessor_instead, name)
	}
}

func (c *Checker) specializesQuantifiedConstructorArgs(sources, targets []*Type) bool {
	for i, source := range sources {
		if source == nil || i >= len(targets) {
			continue
		}
		target := targets[i]
		if c.isQuantifiedTypeParameter(source) && !c.isQuantifiedTypeParameter(target) {
			return true
		}
		if source.kind == typeKindTypeConstructor && target != nil && target.kind == typeKindTypeConstructor &&
			c.specializesQuantifiedConstructorArgs(source.AsTypeConstructorType().fixedArguments, target.AsTypeConstructorType().fixedArguments) {
			return true
		}
	}
	return false
}

func isTypePlaceholderNode(node *ast.Node) bool {
	if !ast.IsTypeReferenceNode(node) || len(node.TypeArguments()) != 0 {
		return false
	}
	name := node.AsTypeReferenceNode().TypeName
	return ast.IsIdentifier(name) && name.Text() == "_"
}

func (c *Checker) getTypeConstructorFromTypeNodeWorker(node *ast.Node) *Type {
	var symbol *ast.Symbol
	switch {
	case ast.IsTypeReferenceNode(node):
		symbol = c.getSymbolFromTypeReference(node)
	case ast.IsImportTypeNode(node) && !node.AsImportTypeNode().IsTypeOf:
		symbol = c.resolveSymbol(c.getSymbolFromImportTypeNode(node))
		c.symbolNodeLinks.Get(node).resolvedSymbol = symbol
	default:
		return c.errorType
	}
	if symbol == nil || symbol == c.unknownSymbol {
		return c.errorType
	}
	args := node.TypeArguments()
	var target *Type
	var params []*Type
	if symbol.Flags()&ast.SymbolFlagsTypeParameter != 0 {
		target = c.getDeclaredTypeOfTypeParameter(symbol)
		symbol = nil
		params = c.getKindParametersOfTypeParameter(target)
	} else {
		params = c.getConstructorParameters(symbol)
	}
	if len(params) == 0 {
		return c.errorType
	}
	if len(args) == 0 {
		if target != nil {
			return target
		}
		return c.getTypeConstructorType(symbol, nil, nil, len(params))
	}
	if len(args) != len(params) {
		return c.errorType
	}
	fixed := make([]*Type, len(args))
	open := 0
	for i, arg := range args {
		if isTypePlaceholderNode(arg) {
			if c.isConstructorTypeParameter(params[i]) {
				return c.errorType
			}
			open++
		} else if c.isForallMarkerNode(arg) {
			if c.isConstructorTypeParameter(params[i]) {
				return c.errorType
			}
			name := "Forall"
			if params[i].symbol != nil {
				name = params[i].symbol.Name()
			}
			p := c.newTypeParameter(c.newSymbol(ast.SymbolFlagsTypeParameter, name))
			p.AsTypeParameter().quantified = true
			fixed[i] = p
		} else {
			fixed[i] = c.getTypeArgumentNodeType(arg, params[i])
		}
	}
	if open == 0 {
		return c.errorType
	}
	if core.Some(fixed, c.isQuantifiedTypeParameter) {
		c.hkt.hasQuantifiedConstructors = true
		var concreteParams, concreteArgs []*Type
		probeArgs := make([]*Type, len(params))
		for i, arg := range fixed {
			probeArgs[i] = c.errorType
			if arg != nil && !c.isQuantifiedTypeParameter(arg) {
				concreteParams = append(concreteParams, params[i])
				concreteArgs = append(concreteArgs, arg)
			}
		}
		concreteMapper := newTypeMapper(concreteParams, concreteArgs)
		probe := newTypeMapper(params, probeArgs)
		for i, arg := range fixed {
			if !c.isQuantifiedTypeParameter(arg) {
				continue
			}
			constraint := c.getConstraintOfTypeParameter(params[i])
			if constraint != nil {
				constraint = c.instantiateType(constraint, concreteMapper)
				// Lifted bounds must stand alone after concrete substitution, without open or quantified dependencies.
				if c.instantiateType(constraint, probe) != constraint {
					return c.errorType
				}
			}
			arg.AsTypeParameter().constraint = core.OrElse(constraint, c.noConstraintType)
		}
	}
	return c.getTypeConstructorType(symbol, target, fixed, open)
}

func (c *Checker) getConstructorParameters(symbol *ast.Symbol) []*Type {
	switch {
	case symbol.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) != 0:
		merged := c.getMergedSymbol(symbol)
		t := c.getDeclaredTypeOfClassOrInterface(merged)
		return t.AsInterfaceType().LocalTypeParameters()
	case symbol.Flags()&ast.SymbolFlagsTypeAlias != 0:
		links := c.typeAliasLinks.Get(symbol)
		if links.typeParameters == nil {
			c.getDeclaredTypeOfTypeAlias(symbol)
		}
		return links.typeParameters
	}
	return nil
}

func (c *Checker) getTypeApplicationFromTypeReference(node *ast.Node, target *Type) *Type {
	argNodes := node.TypeArguments()
	expectedArity := c.getKindParameterArity(target)
	if len(argNodes) != expectedArity {
		c.error(node, diagnostics.Generic_type_0_requires_1_type_argument_s, c.TypeToString(target), expectedArity)
		return c.errorType
	}
	typeArgs := core.Map(argNodes, c.getTypeFromTypeNode)
	return c.getTypeApplicationType(target, typeArgs)
}

func (ct *TypeConstructorType) fillSlots(args []*Type) []*Type {
	if ct.fixedArguments == nil {
		return args
	}
	full := slices.Clone(ct.fixedArguments)
	for i, arg := range full {
		if arg == nil {
			full[i], args = args[0], args[1:]
		}
	}
	return full
}

func (c *Checker) composeTypeConstructor(ctor *Type, args []*Type, arity int) *Type {
	base := ctor.AsTypeConstructorType()
	if len(args) != base.arity {
		return c.errorType
	}
	return c.getTypeConstructorType(base.targetSymbol, base.targetType, base.fillSlots(args), arity)
}

func (c *Checker) applyTypeConstructor(ctor *Type, args []*Type) *Type {
	ct := ctor.AsTypeConstructorType()
	if len(args) != ct.arity {
		return c.errorType
	}
	fullArgs := ct.fillSlots(args)
	if ct.targetType != nil {
		return c.getTypeApplicationType(ct.targetType, fullArgs)
	}
	symbol := ct.targetSymbol
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = c.resolveAlias(symbol)
	}
	switch {
	case symbol.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) != 0:
		target := c.getDeclaredTypeOfClassOrInterface(c.getMergedSymbol(symbol))
		d := target.AsInterfaceType()
		var typeArgs []*Type
		if outer := d.OuterTypeParameters(); len(outer) > 0 {
			typeArgs = slices.Concat(outer, fullArgs)
		} else {
			typeArgs = fullArgs
		}
		return c.createTypeReferenceEx(target, typeArgs, ObjectFlagsNone)
	case symbol.Flags()&ast.SymbolFlagsTypeAlias != 0:
		alias := &TypeAlias{symbol: symbol, typeArguments: fullArgs}
		return c.getTypeAliasInstantiation(symbol, fullArgs, alias)
	default:
		return c.errorType
	}
}

func (c *Checker) instantiateQuantifiedParameter(p *Type, m *TypeMapper) *Type {
	constraint := c.getConstraintOfTypeParameter(p)
	bound := c.instantiateType(constraint, m)
	if bound == constraint {
		return p
	}

	key := [2]TypeId{p.id, bound.id}
	if cached := c.hkt.quantifiedParameters[key]; cached != nil {
		return cached
	}
	if c.hkt.quantifiedParameters == nil {
		c.hkt.quantifiedParameters = make(map[[2]TypeId]*Type)
	}
	replacement := c.newTypeParameter(c.newSymbol(ast.SymbolFlagsTypeParameter, p.symbol.Name()))
	replacement.AsTypeParameter().quantified = true
	replacement.AsTypeParameter().constraint = bound
	c.hkt.quantifiedParameters[key] = replacement
	return replacement
}

func (c *Checker) instantiateHigherKindedType(t *Type, m *TypeMapper) *Type {
	switch t.kind {
	case typeKindTypeConstructor:
		ct := t.AsTypeConstructorType()
		if ct.fixedArguments == nil {
			return t
		}
		newFixed := make([]*Type, len(ct.fixedArguments))
		changed := false
		for i, arg := range ct.fixedArguments {
			if arg != nil {
				inst := c.instantiateType(arg, m)
				// A lifted signature can supply the slot itself, not just its bound.
				if inst == arg && c.isQuantifiedTypeParameter(arg) {
					inst = c.instantiateQuantifiedParameter(arg, m)
				}
				newFixed[i] = inst
				if inst != arg {
					changed = true
				}
			}
		}
		target := ct.targetType
		if target != nil {
			target = c.instantiateType(target, m)
			if target.kind == typeKindTypeConstructor {
				// Substitution can reveal another partial constructor, so compose the two slot layouts.
				return c.composeTypeConstructor(target, newFixed, ct.arity)
			}
			if !c.isConstructorTypeParameter(target) {
				return c.errorType
			}
		}
		if !changed && target == ct.targetType {
			return t
		}
		return c.getTypeConstructorType(ct.targetSymbol, target, newFixed, ct.arity)
	case typeKindTypeApplication:
		at := t.AsTypeApplicationType()
		newTarget := c.instantiateType(at.target, m)
		newArgs := c.instantiateTypes(at.typeArguments, m)
		if newTarget == at.target && core.Same(newArgs, at.typeArguments) {
			return t
		}
		// Only a resolved constructor supplies a slot layout. An abstract parameter keeps the application deferred.
		if newTarget.flags&TypeFlagsHigherKinded != 0 && newTarget.kind == typeKindTypeConstructor {
			return c.applyTypeConstructor(newTarget, newArgs)
		}
		if c.isConstructorTypeParameter(newTarget) {
			return c.getTypeApplicationType(newTarget, newArgs)
		}
		return c.errorType
	default:
		return t
	}
}

func (c *Checker) getTypeArgumentNodeType(argNode *ast.Node, typeParameter *Type) *Type {
	if c.hktEnabled() && c.isConstructorTypeParameter(typeParameter) {
		return c.getTypeConstructorFromTypeNode(argNode)
	}
	return c.getTypeFromTypeNode(argNode)
}

func (c *Checker) getTypeArgumentsFromNodeForParameters(node *ast.Node, typeParameters []*Type) []*Type {
	return c.resolveTypeArgumentNodes(node.TypeArguments(), typeParameters)
}

func (c *Checker) resolveTypeArgumentNodes(argNodes []*ast.Node, typeParameters []*Type) []*Type {
	if !c.hktEnabled() {
		return core.Map(argNodes, c.getTypeFromTypeNode)
	}
	result := make([]*Type, len(argNodes))
	for i, argNode := range argNodes {
		var tp *Type
		if i < len(typeParameters) {
			tp = typeParameters[i]
		}
		result[i] = c.getTypeArgumentNodeType(argNode, tp)
	}
	return result
}

func (c *Checker) getTypeReferenceTypeParametersForCheck(node *ast.Node) []*Type {
	if ast.IsImportTypeNode(node) && !node.AsImportTypeNode().IsTypeOf {
		symbol := c.symbolNodeLinks.Get(node).resolvedSymbol
		if symbol == nil {
			symbol = c.resolveSymbol(c.getSymbolFromImportTypeNode(node))
		}
		if symbol == nil || symbol == c.unknownSymbol {
			return nil
		}
		return c.getConstructorParameters(symbol)
	}
	if node.Kind == ast.KindExpressionWithTypeArguments && node.Parent != nil && ast.IsHeritageClause(node.Parent) && node.Parent.AsHeritageClause().Token == ast.KindExtendsKeyword && node.Parent.Parent != nil && ast.IsClassLike(node.Parent.Parent) {
		// A class extends a value expression, not necessarily a type name.
		classType := c.getDeclaredTypeOfSymbol(c.getSymbolOfDeclaration(node.Parent.Parent))
		base := c.getBaseConstructorTypeOfClass(classType)
		if base.symbol != nil && base.symbol.Flags()&ast.SymbolFlagsClass != 0 {
			return c.getDeclaredTypeOfClassOrInterface(base.symbol).AsInterfaceType().LocalTypeParameters()
		}
		return nil
	}
	if node.Kind != ast.KindTypeReference && node.Kind != ast.KindExpressionWithTypeArguments {
		return nil
	}
	symbol := c.getSymbolFromTypeReference(node)
	if symbol == nil || symbol == c.unknownSymbol {
		return nil
	}
	switch {
	case symbol.Flags()&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) != 0:
		return c.getDeclaredTypeOfClassOrInterface(c.getMergedSymbol(symbol)).AsInterfaceType().LocalTypeParameters()
	case symbol.Flags()&ast.SymbolFlagsTypeAlias != 0:
		if typeParameters := c.typeAliasLinks.Get(symbol).typeParameters; typeParameters != nil {
			return typeParameters
		}
		if decl := core.Find(symbol.Declarations(), ast.IsTypeOrJSTypeAliasDeclaration); decl != nil {
			return c.getTypeParametersFromDeclaration(decl)
		}
	}
	return nil
}

func (c *Checker) checkConstructorTypeArgumentNode(node *ast.Node) {
	if ast.IsTypeReferenceNode(node) || ast.IsImportTypeNode(node) && !node.AsImportTypeNode().IsTypeOf {
		params := c.getTypeReferenceTypeParametersForCheck(node)
		for i, arg := range node.TypeArguments() {
			if isTypePlaceholderNode(arg) || c.isForallMarkerNode(arg) {
				continue
			}
			if i < len(params) && c.isConstructorTypeParameter(params[i]) {
				c.checkConstructorTypeArgumentNode(arg)
			} else {
				c.checkSourceElement(arg)
			}
		}
	} else {
		c.checkSourceElement(node)
	}
}

func (c *Checker) checkSignatureTypeArgumentNodes(args []*ast.Node, signatures ...*Signature) {
	for i, arg := range args {
		if core.Some(signatures, func(sig *Signature) bool {
			params := sig.TypeParameters()
			return i < len(params) && c.isConstructorTypeParameter(params[i])
		}) {
			c.checkConstructorTypeArgumentNode(arg)
		} else {
			c.checkSourceElement(arg)
		}
	}
}

func (c *Checker) checkUninferredConstructors(node *ast.Node, candidate, result *Signature) *Signature {
	var args []*Type
	for i, param := range candidate.TypeParameters() {
		if !c.isConstructorTypeParameter(param) || c.instantiateType(param, result.mapper) != param || isNodeDescendantOf(node, candidate.declaration) {
			continue
		}
		c.error(node, diagnostics.Cannot_infer_type_constructor_0_Specify_a_type_argument_explicitly, c.TypeToString(param))
		if args == nil {
			args = c.instantiateTypes(candidate.TypeParameters(), result.mapper)
			args = slices.Clone(args)
		}
		args[i] = c.errorType
	}
	if args != nil {
		return c.getSignatureInstantiation(candidate, args, ast.IsInJSFile(candidate.declaration), nil)
	}
	return result
}

func (c *Checker) compareKindParametersIdentical(first, second *Type, mapper *TypeMapper, compareTypes func(s, t *Type) Ternary) bool {
	if !c.isConstructorTypeParameter(first) {
		return !c.isConstructorTypeParameter(second)
	}
	if !c.isConstructorTypeParameter(second) {
		return false
	}
	a, b := c.getKindParametersOfTypeParameter(first), c.getKindParametersOfTypeParameter(second)
	if len(a) != len(b) {
		return false
	}
	for i, slot := range a {
		if slot.AsTypeParameter().kindVariance != b[i].AsTypeParameter().kindVariance ||
			compareTypes(c.instantiateType(c.getConstraintOrUnknownFromTypeParameter(slot), mapper), c.getConstraintOrUnknownFromTypeParameter(b[i])) == TernaryFalse {
			return false
		}
	}
	return true
}

func (c *Checker) checkInferredConstructors(s *CallState, candidate *Signature, args []*Type) bool {
	if !c.hktEnabled() {
		return true
	}
	params := candidate.TypeParameters()
	var mapper *TypeMapper
	for i, param := range params {
		if !c.isConstructorTypeParameter(param) || args[i] == param {
			continue
		}
		if mapper == nil {
			mapper = newTypeMapper(params, args)
		}
		if !c.isValidTypeConstructorArgument(args[i], param, mapper) {
			s.reportConstructorError = func() {
				c.validateTypeConstructorArgument(args[i], param, mapper, s.node)
			}
			return false
		}
	}
	return true
}

func (c *Checker) checkTypeConstructorArgument(argNode *ast.Node, typeParameter *Type, mapper *TypeMapper) bool {
	return c.checkTypeConstructorArgumentEx(argNode, typeParameter, mapper, true)
}

func (c *Checker) checkTypeConstructorArgumentEx(argNode *ast.Node, typeParameter *Type, mapper *TypeMapper, reportErrors bool) bool {
	ctor := c.getTypeConstructorFromTypeNode(argNode)
	if !reportErrors {
		return c.isValidTypeConstructorArgument(ctor, typeParameter, mapper)
	}
	return c.validateTypeConstructorArgument(ctor, typeParameter, mapper, argNode)
}

func (c *Checker) isValidTypeConstructorArgument(ctor, typeParameter *Type, mapper *TypeMapper) bool {
	return c.validateTypeConstructorArgument(ctor, typeParameter, mapper, nil)
}

func isSlotVarianceCompatible(required, actual VarianceFlags, isParam bool) bool {
	if required == VarianceFlagsInvariant {
		return true
	}
	if isParam {
		return actual == required
	}
	if actual&VarianceFlagsUnmeasurable != 0 {
		return false
	}
	actual &= VarianceFlagsVarianceMask
	return actual == required || actual == VarianceFlagsBivariant || actual == VarianceFlagsIndependent
}

func (c *Checker) validateTypeConstructorArgument(ctor, typeParameter *Type, mapper *TypeMapper, argNode *ast.Node) bool {
	reportErrors := argNode != nil
	if c.isErrorType(ctor) {
		if reportErrors {
			c.error(argNode, diagnostics.Type_0_is_not_a_valid_type_constructor_for_kind_parameter_1, scanner.GetTextOfNode(argNode), c.TypeToString(typeParameter))
		}
		return false
	}
	kinds := c.getKindParametersOfTypeParameter(typeParameter)
	var params, fixed []*Type
	var arity int
	if ctor.kind == typeKindTypeConstructor {
		ct := ctor.AsTypeConstructorType()
		fixed, arity = ct.fixedArguments, ct.arity
		if ct.targetType != nil {
			params = c.getKindParametersOfTypeParameter(ct.targetType)
		} else {
			params = c.getConstructorParameters(ct.targetSymbol)
		}
	} else {
		params = c.getKindParametersOfTypeParameter(ctor)
		arity = len(params)
	}
	if arity != len(kinds) {
		if reportErrors {
			c.error(argNode, diagnostics.Type_constructor_0_takes_1_type_argument_s_but_kind_parameter_2_expects_3, c.TypeToString(ctor), arity, c.TypeToString(typeParameter), len(kinds))
		}
		return false
	}

	// A kind bound limits an open slot but cannot stand in for its eventual argument.
	var fixedMapper *TypeMapper
	var openParams []*Type
	for i, param := range params {
		if fixed != nil && fixed[i] != nil {
			fixedMapper = appendTypeMapping(fixedMapper, param, fixed[i])
		} else {
			openParams = append(openParams, param)
		}
	}
	isParam := ctor.kind != typeKindTypeConstructor || ctor.AsTypeConstructorType().targetType != nil
	var variances []VarianceFlags
	open := 0
	for i, param := range params {
		arg := core.ElementOrNil(fixed, i)
		if c.isQuantifiedTypeParameter(arg) {
			continue
		}
		isFixed := arg != nil
		if c.isConstructorTypeParameter(param) {
			if !isFixed {
				if reportErrors {
					c.error(argNode, diagnostics.Type_0_is_not_a_valid_type_constructor_for_kind_parameter_1, c.TypeToString(ctor), c.TypeToString(typeParameter))
				}
				return false
			}
			fixedNode := argNode
			if reportErrors && i < len(argNode.TypeArguments()) {
				fixedNode = argNode.TypeArguments()[i]
			}
			if !c.validateTypeConstructorArgument(arg, param, fixedMapper, fixedNode) {
				return false
			}
			continue
		}
		if !isFixed {
			if required := kinds[open].AsTypeParameter().kindVariance; required != VarianceFlagsInvariant {
				actual := param.AsTypeParameter().kindVariance
				if !isParam {
					if variances == nil {
						variances = c.constructorVariances(ctor.AsTypeConstructorType())
					}
					actual = core.ElementOrNil(variances, i)
				}
				if !isSlotVarianceCompatible(required, actual, isParam) {
					if reportErrors {
						c.error(argNode, diagnostics.Type_constructor_0_has_incompatible_variance_for_kind_parameter_1, c.TypeToString(ctor), c.TypeToString(typeParameter))
					}
					return false
				}
			}
			bound := core.OrElse(c.getConstraintOfTypeParameter(kinds[open]), c.unknownType)
			arg = c.instantiateType(bound, mapper)
			open++
		}
		constraint := c.getConstraintOfTypeParameter(param)
		if constraint == nil {
			continue
		}
		constraint = c.instantiateType(constraint, fixedMapper)
		dependent := core.Some(openParams, func(p *Type) bool {
			return c.instantiateType(constraint, newSimpleTypeMapper(p, c.unknownType)) != constraint
		})
		if dependent || !c.isTypeAssignableTo(arg, constraint) {
			if reportErrors {
				if isFixed && !dependent && i < len(argNode.TypeArguments()) {
					c.error(argNode.TypeArguments()[i], diagnostics.Type_0_does_not_satisfy_the_constraint_1, c.TypeToString(arg), c.TypeToString(constraint))
				} else {
					c.error(argNode, diagnostics.Type_constructor_0_has_parameter_constraint_1_which_does_not_accept_kind_constraint_2, c.TypeToString(ctor), c.TypeToString(constraint), c.TypeToString(arg))
				}
			}
			return false
		}
	}
	return true
}

func (c *Checker) checkKindConstraintNode(constraint *ast.Node) bool {
	if !c.isKindConstraintNode(constraint) {
		return false
	}
	for _, arg := range constraint.TypeArguments() {
		_, arg = c.unwrapKindSlot(arg)
		if !isTypePlaceholderNode(arg) {
			c.checkSourceElement(arg)
		}
	}
	return true
}

func (c *Checker) checkHigherKindedTypeParameterDefault(defaultType *ast.Node, typeParameter *Type) bool {
	if defaultType == nil || !c.isConstructorTypeParameter(typeParameter) {
		return false
	}
	c.checkConstructorTypeArgumentNode(defaultType)
	c.checkTypeConstructorArgument(defaultType, typeParameter, nil)
	return true
}

func (c *Checker) checkReferenceArgumentNodes(node *ast.Node) {
	handledTypeArgs := false
	if c.hktEnabled() && len(node.TypeArguments()) > 0 {
		if typeParams := c.getTypeReferenceTypeParametersForCheck(node); len(typeParams) > 0 {
			handledTypeArgs = true
			for i, argNode := range node.TypeArguments() {
				if i < len(typeParams) && c.isConstructorTypeParameter(typeParams[i]) {
					c.checkConstructorTypeArgumentNode(argNode)
				} else {
					c.checkSourceElement(argNode)
				}
			}
		}
	}
	if !handledTypeArgs {
		c.checkSourceElements(node.TypeArguments())
	}
}

func (c *Checker) checkFailedTypeReferenceConstructors(node *ast.Node, t *Type) {
	if !c.isErrorType(t) || !c.hktEnabled() || len(node.TypeArguments()) == 0 {
		return
	}
	// A failed alias application can hide the constructor error that caused it.
	for i, param := range c.getTypeReferenceTypeParametersForCheck(node) {
		if i < len(node.TypeArguments()) && c.isConstructorTypeParameter(param) {
			c.checkTypeConstructorArgument(node.TypeArguments()[i], param, nil)
		}
	}
}

func (c *Checker) areKindConstraintsIdentical(source *ast.Node, target *Type) (identical bool, isKind bool) {
	if !c.hktEnabled() {
		return true, false
	}
	var kinds []*ast.Node
	if kind := c.getKindConstraintNode(source); kind != nil {
		kinds = kind.TypeArguments()
		isKind = true
	}
	targetKinds := c.getKindParametersOfTypeParameter(target)
	if len(kinds) != len(targetKinds) {
		return false, isKind
	}
	for j, arg := range kinds {
		variance, bound := c.unwrapKindSlot(arg)
		if variance != targetKinds[j].AsTypeParameter().kindVariance {
			return false, isKind
		}
		if isTypePlaceholderNode(bound) {
			bound = nil
		}
		targetBound := c.getConstraintOfTypeParameter(targetKinds[j])
		if (bound == nil) != (targetBound == nil) || bound != nil && !c.isTypeIdenticalTo(c.getTypeFromTypeNode(bound), targetBound) {
			return false, isKind
		}
	}
	return true, isKind
}

func (c *Checker) checkFailedCallConstructorTypeArguments(s *CallState) {
	candidate := s.candidateForTypeArgumentError
	if candidate == nil {
		candidate = s.candidateForArgumentArityError
		if len(s.candidatesForArgumentError) != 0 {
			candidate = s.candidatesForArgumentError[0]
		}
		if candidate != nil && candidate.target != nil {
			candidate = candidate.target
		}
	}
	if candidate != nil {
		c.checkSignatureTypeArgumentNodes(s.typeArguments, candidate)
	} else {
		c.checkSignatureTypeArgumentNodes(s.typeArguments, s.candidates...)
	}
}

func (c *Checker) attachHigherKindedAlias(result *Type, alias *TypeAlias) *Type {
	if alias == nil || result.alias != nil || !c.hktEnabled() ||
		(result.kind != typeKindTypeReference && result.kind != typeKindTypeApplication) ||
		!core.Some(c.typeAliasLinks.Get(alias.symbol).typeParameters, c.isConstructorTypeParameter) {
		return result
	}
	if result.kind == typeKindTypeReference {
		c.getTypeArguments(result)
		result = c.cloneTypeReference(result)
	} else {
		app := result.AsTypeApplicationType()
		data := c.hkt.typeApplicationTypeArena.New()
		data.target, data.typeArguments = app.target, app.typeArguments
		result = c.newType(TypeFlagsHigherKinded, ObjectFlagsNone, &data.Type, typeKindTypeApplication)
	}
	result.alias = alias
	return result
}

// Bind used Forall parameters on each member signature so each call can choose its own arguments.
func (c *Checker) liftQuantifiedMembers(t *Type, args, bases []*Type) {
	var quantified []*Type
	var collect func([]*Type)
	collect = func(args []*Type) {
		for _, arg := range args {
			if arg == nil {
				continue
			}
			if arg.kind == typeKindTypeConstructor {
				fixed := arg.AsTypeConstructorType().fixedArguments
				for _, slot := range fixed {
					if c.isQuantifiedTypeParameter(slot) && !slices.Contains(quantified, slot) {
						quantified = append(quantified, slot)
					}
				}
				collect(fixed)
			}
		}
	}
	collect(args)
	for _, base := range bases {
		if base.objectFlags&ObjectFlagsReference != 0 {
			collect(c.getTypeArguments(base))
		}
	}
	if len(quantified) == 0 {
		return
	}
	lift := func(calls []*Signature) []*Signature {
		var lifted []*Signature
		for j, sig := range calls {
			var params []*Type
			for _, p := range quantified {
				if c.signatureUsesQuantifiedParameter(sig, p) {
					params = append(params, p)
				}
			}
			if len(params) != 0 {
				if lifted == nil {
					lifted = slices.Clone(calls)
				}
				lifted[j] = c.cloneSignature(sig)
				lifted[j].setTypeParameters(c, append(params, sig.TypeParameters()...))
			}
		}
		return lifted
	}
	liftSignatures := func(member *Type) ([]*Signature, []*Signature, bool) {
		calls := c.getSignaturesOfType(member, SignatureKindCall)
		constructs := c.getSignaturesOfType(member, SignatureKindConstruct)
		changed := false
		if lifted := lift(calls); lifted != nil {
			calls = lifted
			changed = true
		}
		if lifted := lift(constructs); lifted != nil {
			constructs = lifted
			changed = true
		}
		return calls, constructs, changed
	}
	usesQuantified := quantifiedScope{c: c}.uses
	usesIndex := func(info *IndexInfo) bool {
		return usesQuantified(info.keyType) || usesQuantified(info.valueType)
	}
	data := t.AsStructuredType()
	unlifted := core.Some(data.getIndexInfos(), usesIndex)
	if calls, constructs, changed := liftSignatures(t); changed {
		c.setStructuredTypeSignatures(data, calls, constructs, data.getIndexInfos())
	}

	properties := c.getPropertiesOfObjectType(t)
	for i, prop := range properties {
		member := c.getTypeOfSymbol(prop)
		present := member
		if c.strictNullChecks && prop.Flags()&ast.SymbolFlagsOptional != 0 {
			present = c.getTypeWithFacts(c.getNonUndefinedType(member), TypeFactsNENull)
		}
		if calls, constructs, changed := liftSignatures(present); changed {
			clone := c.newSymbol(prop.Flags(), prop.Name())
			clone.SetDeclarations(slices.Clone(prop.Declarations()))
			clone.SetValueDeclaration(prop.ValueDeclaration())
			clone.SetParent(prop.Parent())
			resolved := c.resolveStructuredTypeMembers(present)
			lifted := c.newAnonymousType(clone, resolved.getMembers(), calls, constructs, resolved.getIndexInfos())
			if present != member {
				absent := c.filterType(member, func(t *Type) bool { return t.flags&TypeFlagsNullable != 0 })
				lifted = c.getUnionType([]*Type{lifted, absent})
			}
			c.valueSymbolLinks.Get(clone).resolvedType = lifted
			member = lifted
			properties[i] = clone
			if data.members != nil {
				data.members.Set(clone.Name(), clone)
			}
		}
		unlifted = unlifted || usesQuantified(member)
	}
	if unlifted {
		// Uses outside lifted signatures have no binder, so later relations must reject specialization.
		data.ensureExtra().unliftedQuantified = true
	}
}

func (c *Checker) signatureUsesQuantifiedParameter(sig *Signature, p *Type) bool {
	return quantifiedScope{c: c, candidate: p}.signature(sig)
}
