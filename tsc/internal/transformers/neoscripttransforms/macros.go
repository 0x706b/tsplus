package neoscripttransforms

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func (tx *FluentTransformer) traceArguments(node *ast.Node, args []*ast.Node, offset int) []*ast.Node {
	for _, trace := range tx.traces[node] {
		plan := tx.plans[node]
		count := plan.SuppliedArguments - offset
		for _, arg := range plan.Auto {
			count = max(count, arg.Position+1-offset)
		}
		for ; count < trace.Position-offset; count++ {
			args = append(args, tx.Factory().NewVoidZeroExpression())
		}
		value := trace.Expression
		if value == nil {
			value = tx.Factory().NewStringLiteral(trace.File+":"+strconv.Itoa(trace.Line)+":"+strconv.Itoa(trace.Column), ast.TokenFlagsNone)
		} else {
			value = tx.Visitor().VisitNode(value)
		}
		args = append(args, value)
	}
	return args
}

func (tx *FluentTransformer) lowerMacro(node *ast.Node, name string) *ast.Node {
	if name == "remove" || name == "invalid" {
		tx.discardMacroImports(node)
	} else if ast.IsCallExpression(node) {
		tx.discardMacroImports(node.Expression())
	}
	switch name {
	case "invalid":
		result := tx.derivation(neoscript.Derivation{Kind: neoscript.DerivationInvalid})
		tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)
		return result
	case "remove":
		result := tx.Factory().NewVoidZeroExpression()
		tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)
		return result
	case "identity":
		if ast.IsPropertyAccessExpression(node) {
			return tx.Visitor().VisitNode(node.Expression())
		}
		if ast.IsCallExpression(node) {
			args := node.Arguments()
			var before *ast.Node
			if op, ok := tx.operations[node]; ok && op.Receiver != nil {
				if op.Kind == neoscript.AnnotationStatic {
					before = tx.Visitor().VisitNode(op.Receiver)
				} else {
					args = append([]*ast.Node{op.Receiver}, args...)
				}
			}
			if len(args) == 1 && !ast.IsSpreadElement(args[0]) {
				result := tx.Visitor().VisitNode(args[0])
				if before != nil {
					result = tx.sequence(before, result)
				}
				return result
			}
		}
	case "pipe":
		var args []*ast.Node
		var before *ast.Node
		if ast.IsBinaryExpression(node) {
			args = []*ast.Node{node.AsBinaryExpression().Left, node.AsBinaryExpression().Right}
		} else if ast.IsCallExpression(node) {
			args = node.Arguments()
			if op, ok := tx.operations[node]; ok && op.Receiver != nil {
				if op.Kind == neoscript.AnnotationStatic {
					before = tx.Visitor().VisitNode(op.Receiver)
				} else {
					args = append([]*ast.Node{op.Receiver}, args...)
				}
			}
		}
		if len(args) == 0 {
			return nil
		}
		// Capture all input expressions before applying any stage. Nested calls alone
		// would evaluate later stage factories before the starting value, or run an
		// earlier stage before a later argument had been evaluated.
		var parameters, values []*ast.Node
		capture := func(expressions []*ast.Node) []*ast.Node {
			var names []*ast.Node
			for _, expression := range expressions {
				name := tx.Factory().NewUniqueName("pipe")
				names = append(names, name)
				parameters = append(parameters, tx.Factory().NewParameterDeclaration(nil, nil, name, nil, nil, nil))
				values = append(values, expression)
			}
			return names
		}
		first := capture([]*ast.Node{tx.Visitor().VisitNode(args[0])})[0]
		var stages []func(*ast.Node) *ast.Node
		for _, arg := range args[1:] {
			if expressions, apply := tx.prepareOptimizedPipeStage(arg); apply != nil {
				names := capture(expressions)
				stages = append(stages, func(self *ast.Node) *ast.Node { return apply(names, self) })
			} else {
				argNode := arg
				stage := capture([]*ast.Node{tx.Visitor().VisitNode(arg)})[0]
				stages = append(stages, func(self *ast.Node) *ast.Node {
					call := tx.call(stage, []*ast.Node{self})
					tx.EmitContext().AssignSourceMapRange(call, argNode)
					return call
				})
			}
		}
		result := first
		for _, stage := range stages {
			result = stage(result)
		}
		result = tx.call(tx.arrow(parameters, result), values)
		if before != nil {
			result = tx.sequence(before, result)
			result.Loc = core.NewTextRange(-1, node.Loc.End())
			tx.EmitContext().AssignSourceMapRange(result, node)
		} else {
			tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)
		}
		return result
	}
	return nil
}
