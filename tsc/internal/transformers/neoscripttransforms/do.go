package neoscripttransforms

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// Lower from the end so each continuation owns exactly the statements that
// follow its Bind. Visiting ordinary statements only at their original position
// retains their ordering and lets nested Do plans lower independently.
func (tx *FluentTransformer) lowerDo(node *ast.Node, steps []neoscript.DoStep) *ast.Node {
	if len(steps) == 0 {
		return nil
	}
	byStatement := map[*ast.Node]neoscript.DoStep{}
	for _, step := range steps {
		byStatement[step.Statement] = step
	}
	statements := node.Arguments()[0].Body().Statements()
	var continuation []*ast.Node
	body := func(statements []*ast.Node) *ast.Node {
		slices.Reverse(statements)
		if len(statements) == 0 {
			return tx.Factory().NewVoidZeroExpression()
		}
		if len(statements) == 1 && ast.IsReturnStatement(statements[0]) && statements[0].Expression() != nil {
			return statements[0].Expression()
		}
		return tx.Factory().NewBlock(tx.Factory().NewNodeList(statements), true)
	}
	arrow := func(parameters []*ast.Node, result *ast.Node) *ast.Node {
		return tx.Factory().NewArrowFunction(nil, nil, tx.Factory().NewNodeList(parameters), nil, nil, tx.Factory().NewToken(ast.KindEqualsGreaterThanToken), result)
	}
	for _, statement := range slices.Backward(statements) {
		if step, ok := byStatement[statement]; ok {
			effect := tx.Visitor().VisitNode(step.Effect)
			expression := effect
			if !step.ReturnBound {
				var parameters []*ast.Node
				if step.Binding != nil {
					param := tx.Factory().NewParameterDeclaration(nil, nil, tx.Visitor().VisitNode(step.Binding), nil, nil, nil)
					tx.EmitContext().AssignSourceMapRange(param, step.Binding)
					parameters = []*ast.Node{param}
				}
				callback := arrow(parameters, body(continuation))
				tx.traces[step.Call] = step.Traces
				expression = tx.extensionCallOffset(step.Call, step.Operation, effect, []*ast.Node{callback}, 1)
				tx.EmitContext().AssignSourceMapRange(expression, step.Call)
			}
			ret := tx.Factory().NewReturnStatement(expression)
			tx.EmitContext().AssignSourceMapRange(ret, step.Statement)
			continuation = []*ast.Node{ret}
		} else {
			continuation = append(continuation, tx.Visitor().VisitNode(statement))
		}
	}
	result := body(continuation)
	if ast.IsBlock(result) {
		result = tx.call(arrow(nil, result), nil)
		tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)
	} else if tx.sourceMap {
		result = tx.Factory().NewParenthesizedExpression(result)
		tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)
	}
	return tx.wrapLazy(node, result)
}
