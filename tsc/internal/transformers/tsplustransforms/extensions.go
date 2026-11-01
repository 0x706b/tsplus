package tsplustransforms

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func isRuntimeExtension(kind tsplus.AnnotationKind) bool {
	switch kind {
	case tsplus.AnnotationFluent, tsplus.AnnotationPipeable, tsplus.AnnotationGetter, tsplus.AnnotationStatic, tsplus.AnnotationIndexer, tsplus.AnnotationPipeableIndexer, tsplus.AnnotationOperator, tsplus.AnnotationPipeableOperator:
		return true
	}
	return false
}

func (tx *FluentTransformer) call(implementation *ast.Node, arguments []*ast.Node) *ast.Node {
	return tx.Factory().NewCallExpression(implementation, nil, nil, tx.Factory().NewNodeList(arguments), ast.NodeFlagsNone)
}

// Captures belong to each evaluation, including reentrant instance field and
// default-parameter initialization. Original arguments remain outside the arrows
// so direct eval, await, and yield retain their original execution environment.
func (tx *FluentTransformer) curriedCall(implementation, receiver *ast.Node, args []*ast.Node) *ast.Node {
	self := tx.Factory().NewUniqueName("self")
	impl := tx.Factory().NewUniqueName("implementation")
	parameter := func(name *ast.Node) *ast.Node {
		return tx.Factory().NewParameterDeclaration(nil, nil, name, nil, nil, nil)
	}
	arrow := func(parameters []*ast.Node, body *ast.Node) *ast.Node {
		return tx.Factory().NewArrowFunction(nil, nil, tx.Factory().NewNodeList(parameters), nil, nil, tx.Factory().NewToken(ast.KindEqualsGreaterThanToken), body)
	}
	var parameters []*ast.Node
	var owner *ast.Node
	if ast.IsPropertyAccessExpression(implementation) {
		owner = tx.Factory().NewUniqueName("owner")
	}
	thisArg := tx.Factory().NewVoidZeroExpression()
	if owner != nil {
		thisArg = owner
	}
	var forwarded []*ast.Node
	spread := false
	for _, arg := range args {
		spread = spread || ast.IsSpreadElement(arg)
	}
	var outerCall *ast.Node
	if spread {
		extra := tx.Factory().NewUniqueName("args")
		parameters = append(parameters, tx.Factory().NewParameterDeclaration(nil, tx.Factory().NewToken(ast.KindDotDotDotToken), extra, nil, nil, nil))
		apply := tx.Factory().NewPropertyAccessExpression(impl, nil, tx.Factory().NewIdentifier("apply"), ast.NodeFlagsNone)
		outerCall = tx.call(apply, []*ast.Node{thisArg, extra})
	} else {
		for range args {
			arg := tx.Factory().NewUniqueName("arg")
			parameters = append(parameters, parameter(arg))
			forwarded = append(forwarded, arg)
		}
		if owner != nil {
			call := tx.Factory().NewPropertyAccessExpression(impl, nil, tx.Factory().NewIdentifier("call"), ast.NodeFlagsNone)
			outerCall = tx.call(call, append([]*ast.Node{owner}, forwarded...))
		} else {
			outerCall = tx.call(impl, forwarded)
		}
	}
	invoke := tx.call(outerCall, []*ast.Node{self})
	inner := arrow(parameters, invoke)
	if owner != nil {
		member := tx.Factory().NewPropertyAccessExpression(owner, nil, tx.Factory().NewIdentifier(implementation.Name().Text()), ast.NodeFlagsNone)
		captureImplementation := tx.call(arrow([]*ast.Node{parameter(impl)}, inner), []*ast.Node{member})
		wrapper := arrow([]*ast.Node{parameter(self), parameter(owner)}, captureImplementation)
		return tx.call(tx.call(wrapper, []*ast.Node{receiver, implementation.Expression()}), args)
	}
	wrapper := arrow([]*ast.Node{parameter(self), parameter(impl)}, inner)
	return tx.call(tx.call(wrapper, []*ast.Node{receiver, implementation}), args)
}

func (tx *FluentTransformer) sequence(first, second *ast.Node) *ast.Node {
	return tx.Factory().NewParenthesizedExpression(tx.Factory().NewBinaryExpression(nil, first, nil, tx.Factory().NewToken(ast.KindCommaToken), second))
}

func (tx *FluentTransformer) extensionCall(node *ast.Node, op tsplus.Operation, self *ast.Node, args []*ast.Node) *ast.Node {
	offset := 0
	if !ast.IsCallExpression(node) {
		offset = 1
	}
	return tx.extensionCallOffset(node, op, self, args, offset)
}

func (tx *FluentTransformer) extensionCallOffset(node *ast.Node, op tsplus.Operation, self *ast.Node, args []*ast.Node, offset int) *ast.Node {
	args = tx.autoArguments(node, args, offset)
	args = tx.traceArguments(node, args)
	if op.Pipeable == tsplus.PipeableCurried {
		return tx.curriedCall(tx.implementation(op), self, args)
	}
	if self != nil {
		args = append([]*ast.Node{self}, args...)
	}
	return tx.call(tx.implementation(op), args)
}

func (tx *FluentTransformer) lowerExtension(node *ast.Node, op tsplus.Operation) *ast.Node {
	switch node.Kind {
	case ast.KindCallExpression:
		var args []*ast.Node
		for _, argument := range node.Arguments() {
			args = append(args, tx.Visitor().VisitNode(argument))
		}
		var receiver *ast.Node
		if op.Receiver != nil {
			receiver = tx.Visitor().VisitNode(op.Receiver)
		}
		if op.Kind == tsplus.AnnotationStatic {
			result := tx.extensionCall(node, op, nil, args)
			if receiver != nil {
				result = tx.sequence(receiver, result)
			}
			return result
		}
		return tx.extensionCall(node, op, receiver, args)
	case ast.KindPropertyAccessExpression:
		if op.Kind == tsplus.AnnotationGetter {
			return tx.extensionCall(node, op, tx.Visitor().VisitNode(node.Expression()), nil)
		}
		if op.Kind == tsplus.AnnotationStatic {
			implementation := tx.implementation(op)
			if op.Receiver != nil {
				implementation = tx.sequence(tx.Visitor().VisitNode(op.Receiver), implementation)
			}
			return implementation
		}
	case ast.KindElementAccessExpression:
		return tx.extensionCall(node, op, tx.Visitor().VisitNode(node.Expression()), []*ast.Node{tx.Visitor().VisitNode(node.AsElementAccessExpression().ArgumentExpression)})
	case ast.KindBinaryExpression:
		binary := node.AsBinaryExpression()
		return tx.extensionCall(node, op, tx.Visitor().VisitNode(binary.Left), []*ast.Node{tx.Visitor().VisitNode(binary.Right)})
	}
	return nil
}
