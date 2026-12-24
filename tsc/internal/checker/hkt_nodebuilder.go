package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func (b *NodeBuilderImpl) kindConstraintToTypeNode(typeParameter *Type) *ast.TypeNode {
	kps := b.ch.getKindParametersOfTypeParameter(typeParameter)
	if len(kps) == 0 {
		return nil
	}
	argNodes := make([]*ast.Node, len(kps))
	for i, kp := range kps {
		if constraint := b.ch.getConstraintOfTypeParameter(kp); constraint != nil {
			argNodes[i] = b.typeToTypeNodeHelperWithPossibleReusableTypeNode(constraint, nil)
		} else {
			argNodes[i] = b.f.NewTypeReferenceNode(b.f.NewIdentifier("_"), nil)
		}
		var wrapper string
		switch kp.AsTypeParameter().kindVariance {
		case VarianceFlagsCovariant:
			wrapper = "Out"
		case VarianceFlagsContravariant:
			wrapper = "In"
		}
		if wrapper != "" {
			argNodes[i] = b.f.NewTypeReferenceNode(b.f.NewIdentifier(wrapper), b.f.NewNodeList([]*ast.Node{argNodes[i]}))
		}
	}
	return b.f.NewTypeReferenceNode(b.f.NewIdentifier("Kind"), b.f.NewNodeList(argNodes))
}

func (b *NodeBuilderImpl) higherKindedTypeToTypeNode(t *Type) *ast.TypeNode {
	if t.kind == typeKindTypeConstructor {
		ct := t.AsTypeConstructorType()
		if ct.fixedArguments == nil {
			return b.symbolToTypeNode(ct.targetSymbol, ast.SymbolFlagsType, nil)
		}
		args := make([]*ast.Node, len(ct.fixedArguments))
		for i, arg := range ct.fixedArguments {
			if arg == nil {
				args[i] = b.f.NewTypeReferenceNode(b.f.NewIdentifier("_"), nil)
			} else if b.ch.isQuantifiedTypeParameter(arg) {
				args[i] = b.f.NewTypeReferenceNode(b.f.NewIdentifier("Forall"), nil)
			} else {
				args[i] = b.typeToTypeNode(arg)
			}
		}
		if ct.targetType != nil {
			return b.f.NewTypeReferenceNode(b.typeParameterToName(ct.targetType).AsNode(), b.f.NewNodeList(args))
		}
		return b.symbolToTypeNode(ct.targetSymbol, ast.SymbolFlagsType, b.f.NewNodeList(args))
	}
	if t.kind == typeKindTypeApplication {
		at := t.AsTypeApplicationType()
		argNodes := b.mapToTypeNodes(at.typeArguments, false /*isBareList*/)
		if at.target.flags&TypeFlagsTypeParameter != 0 {
			return b.f.NewTypeReferenceNode(b.typeParameterToName(at.target).AsNode(), argNodes)
		}
		return b.f.NewKeywordTypeNode(ast.KindAnyKeyword)
	}
	return nil
}

func (b *NodeBuilderImpl) walkHigherKindedNodeForExpandability(node *ast.Node) bool {
	if ast.IsTypeParameterDeclaration(node) {
		tp := node.AsTypeParameterDeclaration()
		if b.ch.isKindConstraintNode(tp.Constraint) {
			b.walkNodeForExpandability(tp.Constraint)
			b.walkNodeForExpandability(tp.Expression)
			b.walkConstructorArgForExpandability(tp.DefaultType)
			return true
		}
	}
	if b.ch.isKindConstraintNode(node) {
		for _, arg := range node.TypeArguments() {
			_, arg = b.ch.unwrapKindSlot(arg)
			if !isTypePlaceholderNode(arg) {
				b.walkNodeForExpandability(arg)
				if b.ctx.canIncreaseExpansionDepth {
					return true
				}
			}
		}
		return true
	}
	return false
}

func (b *NodeBuilderImpl) walkHigherKindedTypeArgumentsForExpandability(node *ast.Node) bool {
	if !b.ch.hktEnabled() || (!ast.IsTypeReferenceNode(node) && !ast.IsExpressionWithTypeArguments(node)) || len(node.TypeArguments()) == 0 {
		return false
	}
	typeParams := b.ch.getTypeReferenceTypeParametersForCheck(node)
	if !core.Some(typeParams, b.ch.isConstructorTypeParameter) {
		return false
	}
	for i, arg := range node.TypeArguments() {
		if i < len(typeParams) && b.ch.isConstructorTypeParameter(typeParams[i]) {
			b.walkConstructorArgForExpandability(arg)
		} else {
			b.walkNodeForExpandability(arg)
		}
		if b.ctx.canIncreaseExpansionDepth {
			return true
		}
	}
	return true
}

func (b *NodeBuilderImpl) walkConstructorArgForExpandability(node *ast.Node) {
	if b.ctx.canIncreaseExpansionDepth || node == nil || isTypePlaceholderNode(node) {
		return
	}
	if ast.IsTypeReferenceNode(node) || ast.IsImportTypeNode(node) {
		params := b.ch.getTypeReferenceTypeParametersForCheck(node)
		for i, arg := range node.TypeArguments() {
			if isTypePlaceholderNode(arg) || b.ch.isForallMarkerNode(arg) {
				continue
			}
			if i < len(params) && b.ch.isConstructorTypeParameter(params[i]) {
				b.walkConstructorArgForExpandability(arg)
			} else {
				b.walkNodeForExpandability(arg)
			}
			if b.ctx.canIncreaseExpansionDepth {
				return
			}
		}
	}
}

func (b *NodeBuilderImpl) visitConstructorTypeArgument(arg *ast.Node, visitor *ast.NodeVisitor, bound *recoveryBoundary, nonLocalNode bool, trackExistingEntityName func(*ast.Node, *ast.Node) (bool, *ast.Node, *ast.Symbol)) *ast.Node {
	if isTypePlaceholderNode(arg) {
		return arg
	}
	if !ast.IsTypeReferenceNode(arg) {
		bound.markError(nil)
		return arg
	}
	s := b.ch.getSymbolFromTypeReference(arg)
	if s == nil || s == b.ch.unknownSymbol {
		bound.markError(nil)
		return arg
	}
	if s.Flags()&ast.SymbolFlagsTypeParameter != 0 {
		declaredType := b.ch.getDeclaredTypeOfSymbol(s)
		if b.ctx.mapper != nil && getMappedType(declaredType, b.ctx.mapper) != declaredType {
			bound.markError(nil)
			return arg
		}
	}
	introducesError, newName, _ := trackExistingEntityName(arg.AsTypeReferenceNode().TypeName, nil)
	var visitedArgs *ast.NodeList
	if argList := arg.AsTypeReferenceNode().TypeArguments; argList != nil {
		subParams := b.ch.getTypeReferenceTypeParametersForCheck(arg)
		visited := make([]*ast.Node, len(argList.Nodes))
		for j, subArg := range argList.Nodes {
			if isTypePlaceholderNode(subArg) || b.ch.isForallMarkerNode(subArg) {
				visited[j] = subArg
			} else if j < len(subParams) && b.ch.isConstructorTypeParameter(subParams[j]) {
				visited[j] = b.visitConstructorTypeArgument(subArg, visitor, bound, nonLocalNode, trackExistingEntityName)
			} else {
				visited[j] = visitor.VisitNode(subArg)
			}
		}
		visitedArgs = b.f.NewNodeList(visited)
		if !nonLocalNode {
			visitedArgs.Loc = argList.Loc
		} else {
			visitedArgs.Loc = core.NewTextRange(-1, -1)
		}
	}
	if !introducesError {
		return b.setTextRange(b.f.UpdateTypeReferenceNode(
			arg.AsTypeReferenceNode(),
			newName,
			visitedArgs,
		), arg)
	}
	serializedName := b.serializeTypeName(arg.AsTypeReferenceNode().TypeName, false, visitedArgs)
	if serializedName != nil {
		return b.setTextRange(serializedName, arg.AsTypeReferenceNode().TypeName)
	}
	bound.markError(nil)
	return arg
}

func (b *NodeBuilderImpl) visitTypeReferenceArguments(node *ast.Node, visitor *ast.NodeVisitor, bound *recoveryBoundary, nonLocalNode bool, trackExistingEntityName func(*ast.Node, *ast.Node) (bool, *ast.Node, *ast.Symbol)) *ast.NodeList {
	argList := node.AsTypeReferenceNode().TypeArguments
	if argList == nil || !b.ch.hktEnabled() {
		return visitor.VisitNodes(argList)
	}
	typeParams := b.ch.getTypeReferenceTypeParametersForCheck(node)
	if !core.Some(typeParams, b.ch.isConstructorTypeParameter) {
		return visitor.VisitNodes(argList)
	}
	visited := make([]*ast.Node, len(argList.Nodes))
	for i, arg := range argList.Nodes {
		if i < len(typeParams) && b.ch.isConstructorTypeParameter(typeParams[i]) {
			visited[i] = b.visitConstructorTypeArgument(arg, visitor, bound, nonLocalNode, trackExistingEntityName)
		} else {
			visited[i] = visitor.VisitNode(arg)
		}
	}
	res := b.f.NewNodeList(visited)
	if !nonLocalNode {
		res.Loc = argList.Loc
	} else {
		res.Loc = core.NewTextRange(-1, -1)
	}
	return res
}

func (b *NodeBuilderImpl) visitHigherKindedTypeParameter(tp *ast.TypeParameterDeclaration, visitor *ast.NodeVisitor, bound *recoveryBoundary, nonLocalNode bool, trackExistingEntityName func(*ast.Node, *ast.Node) (bool, *ast.Node, *ast.Symbol)) (constraint *ast.Node, defaultType *ast.Node) {
	constraint = tp.Constraint
	isKindConstraint := b.ch.isKindConstraintNode(constraint)
	if isKindConstraint {
		// Only slot bounds are type names to resolve, not Kind or _.
		ref := constraint.AsTypeReferenceNode()
		args := core.Map(constraint.TypeArguments(), func(arg *ast.Node) *ast.Node {
			_, inner := b.ch.unwrapKindSlot(arg)
			if isTypePlaceholderNode(inner) {
				return arg
			}
			slotBound := visitor.VisitNode(inner)
			if inner == arg {
				return slotBound
			}
			wrapper := arg.AsTypeReferenceNode()
			return b.f.UpdateTypeReferenceNode(wrapper, wrapper.TypeName, b.f.NewNodeList([]*ast.Node{slotBound}))
		})
		constraint = b.f.UpdateTypeReferenceNode(ref, ref.TypeName, b.f.NewNodeList(args))
	} else {
		constraint = visitor.VisitNode(constraint)
	}
	defaultType = tp.DefaultType
	if isKindConstraint && defaultType != nil {
		defaultType = b.visitConstructorTypeArgument(defaultType, visitor, bound, nonLocalNode, trackExistingEntityName)
	} else {
		defaultType = visitor.VisitNode(defaultType)
	}
	return constraint, defaultType
}
