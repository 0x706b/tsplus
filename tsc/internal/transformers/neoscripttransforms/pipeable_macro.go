package neoscripttransforms

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func (tx *FluentTransformer) generatePipeable(generation *neoscript.PipeableGeneration) *ast.Node {
	implementation := tx.Factory().NewUniqueName("dataFirst")
	parameter := func(name *ast.Node) *ast.Node {
		return tx.Factory().NewParameterDeclaration(nil, nil, name, nil, nil, nil)
	}
	var names, parameters []*ast.Node
	for range generation.Parameters {
		name := tx.Factory().NewUniqueName("arg")
		names = append(names, name)
		parameters = append(parameters, parameter(name))
	}
	build := func(owner *ast.Node) *ast.Node {
		callee := implementation
		args := names
		if owner != nil {
			callee = tx.Factory().NewPropertyAccessExpression(implementation, nil, tx.Factory().NewIdentifier("call"), ast.NodeFlagsNone)
			args = append([]*ast.Node{owner}, names...)
		}
		body := tx.call(callee, args)
		tx.EmitContext().AssignSourceMapRange(body, generation.DataFirst)
		return tx.arrow(parameters[1:], tx.arrow(parameters[:1], body))
	}
	// Positional forwarding leaves defaults/destructuring in their original scope,
	// including defaults referencing self. Capture the data-first expression once.
	argument := ast.SkipParentheses(generation.DataFirst)
	if (ast.IsPropertyAccessExpression(argument) || ast.IsElementAccessExpression(argument)) && len(tx.plans[argument].Operations) == 0 {
		owner := tx.Factory().NewUniqueName("owner")
		if ast.IsSuperProperty(argument) {
			captureParameters := []*ast.Node{parameter(implementation), parameter(owner)}
			values := []*ast.Node{tx.Visitor().VisitNode(generation.DataFirst), tx.Factory().NewThisExpression()}
			return tx.call(tx.arrow(captureParameters, build(owner)), values)
		}
		captureParameters := []*ast.Node{parameter(owner)}
		values := []*ast.Node{tx.Visitor().VisitNode(argument.Expression())}
		var member *ast.Node
		if ast.IsPropertyAccessExpression(argument) {
			member = tx.Factory().NewPropertyAccessExpression(owner, nil, argument.Name(), ast.NodeFlagsNone)
		} else {
			key := tx.Factory().NewUniqueName("key")
			captureParameters = append(captureParameters, parameter(key))
			values = append(values, tx.Visitor().VisitNode(argument.AsElementAccessExpression().ArgumentExpression))
			member = tx.Factory().NewElementAccessExpression(owner, nil, key, ast.NodeFlagsNone)
		}
		capture := tx.call(tx.arrow([]*ast.Node{parameter(implementation)}, build(owner)), []*ast.Node{member})
		return tx.call(tx.arrow(captureParameters, capture), values)
	}
	return tx.call(tx.arrow([]*ast.Node{parameter(implementation)}, build(nil)), []*ast.Node{tx.Visitor().VisitNode(generation.DataFirst)})
}

// pipeableImplementation captures a cross-file implementation's namespace call
// receiver along with the function, as ordinary extension lowering does.
func (tx *FluentTransformer) pipeableImplementation(op neoscript.Operation, arity int) *ast.Node {
	implementation := tx.implementation(op)
	if !ast.IsPropertyAccessExpression(implementation) {
		return implementation
	}
	parameter := func(name *ast.Node) *ast.Node {
		return tx.Factory().NewParameterDeclaration(nil, nil, name, nil, nil, nil)
	}
	owner := tx.Factory().NewUniqueName("owner")
	impl := tx.Factory().NewUniqueName("implementation")
	var parameters, arguments []*ast.Node
	for range arity {
		name := tx.Factory().NewUniqueName("arg")
		parameters = append(parameters, parameter(name))
		arguments = append(arguments, name)
	}
	invoke := tx.call(tx.Factory().NewPropertyAccessExpression(impl, nil, tx.Factory().NewIdentifier("call"), ast.NodeFlagsNone), append([]*ast.Node{owner}, arguments...))
	member := tx.Factory().NewPropertyAccessExpression(owner, nil, implementation.Name(), ast.NodeFlagsNone)
	capture := tx.call(tx.arrow([]*ast.Node{parameter(impl)}, tx.arrow(parameters, invoke)), []*ast.Node{member})
	return tx.call(tx.arrow([]*ast.Node{parameter(owner)}, capture), []*ast.Node{implementation.Expression()})
}

// prepareOptimizedPipeStage returns expressions to capture at the original stage
// position, followed by an apply continuation consuming those captured names.
// The pipe macro must capture all its inputs before invoking any continuation.
// nil apply means ordinary stage invocation is required (including spreads).
func (tx *FluentTransformer) prepareOptimizedPipeStage(stage *ast.Node) ([]*ast.Node, func([]*ast.Node, *ast.Node) *ast.Node) {
	if !ast.IsCallExpression(stage) || ast.IsOptionalChain(stage) {
		return nil, nil
	}
	plan := tx.plans[stage]
	if plan.DataFirst == nil || plan.Macro != "" || len(plan.Evidence) != 0 || tx.lazy[stage] {
		return nil, nil
	}
	if slices.ContainsFunc(stage.Arguments(), ast.IsSpreadElement) {
		return nil, nil
	}
	callee := tx.Visitor().VisitNode(stage.Expression())
	args := tx.Visitor().VisitNodes(stage.ArgumentList()).Nodes
	args = tx.traceArguments(stage, tx.autoArguments(stage, args, 0), 0)
	// Preserve the original callee read (including a side-effecting property
	// receiver), even though the wrapper invocation itself is optimized away.
	expressions := append([]*ast.Node{callee, tx.pipeableImplementation(*plan.DataFirst, len(args)+1)}, args...)
	return expressions, func(captured []*ast.Node, self *ast.Node) *ast.Node {
		call := tx.call(captured[1], append([]*ast.Node{self}, captured[2:]...))
		tx.EmitContext().AssignSourceMapRange(call, stage)
		return call
	}
}

func (tx *FluentTransformer) optimizePipeableCall(node *ast.Node) *ast.Node {
	if !ast.IsCallExpression(node) || ast.IsOptionalChain(node) || len(node.Arguments()) != 1 || ast.IsSpreadElement(node.Arguments()[0]) {
		return nil
	}
	values, apply := tx.prepareOptimizedPipeStage(node.Expression())
	if apply == nil {
		return nil
	}
	// f(extra)(self) evaluates extras before self. Keep every source expression
	// outside the generated arrow so await/yield/direct eval retain their scope.
	parameter := func(name *ast.Node) *ast.Node {
		return tx.Factory().NewParameterDeclaration(nil, nil, name, nil, nil, nil)
	}
	var parameters, captured []*ast.Node
	for range values {
		name := tx.Factory().NewUniqueName("arg")
		parameters = append(parameters, parameter(name))
		captured = append(captured, name)
	}
	self := tx.Factory().NewUniqueName("self")
	parameters = append(parameters, parameter(self))
	values = append(values, tx.Visitor().VisitNode(node.Arguments()[0]))
	result := tx.call(tx.arrow(parameters, apply(captured, self)), values)
	tx.EmitContext().AssignSourceMapRange(result, node)
	return result
}
