package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// Only function declarations establish trace propagation scope. Nested arrows
// and function expressions retain their containing declaration's trace.
func (c *Checker) tsPlusTrace(node *ast.Node, position int) tsplus.Trace {
	for scope := node.Parent; scope != nil; scope = scope.Parent {
		if !ast.IsFunctionDeclaration(scope) {
			continue
		}
		parameters := scope.Parameters()
		if len(parameters) == 0 {
			continue
		}
		parameter := parameters[len(parameters)-1]
		if !ast.IsIdentifier(parameter.Name()) || parameter.Name().Text() != "__tsplusTrace" {
			continue
		}
		if tsPlusScopeHasDirectEval(scope) {
			c.stageTsPlusDiagnostic(node, NewDiagnosticForNode(node, diagnostics.Invalid_ts_plus_input_Colon_0, "trace propagation cannot be hygienically renamed in a scope containing direct eval"))
			break
		}
		return tsplus.Trace{Position: position, Expression: parameter.Name()}
	}
	file := ast.GetSourceFileOfNode(node)
	line, column := scanner.GetECMALineAndUTF16CharacterOfPosition(file, node.End())
	return tsplus.Trace{Position: position, File: file.FileName().AsString(), Line: line + 1, Column: int(column) + 1}
}

func (c *Checker) traceTsPlusCall(node *ast.Node, args []*ast.Node, signature *Signature) {
	if signature == nil || len(signature.parameters) == 0 {
		return
	}
	switch node.Kind {
	case ast.KindCallExpression, ast.KindNewExpression, ast.KindBinaryExpression, ast.KindElementAccessExpression, ast.KindPropertyAccessExpression:
		// These invocation forms support a trailing trace argument.
	default:
		return
	}
	position := len(signature.parameters) - 1
	if signature.parameters[position].Name() != "__tsplusTrace" || signatureHasRestParameter(signature) {
		return
	}
	supplied := len(args)
	for _, argument := range c.currentTsPlusResult(node).Plan.Auto {
		supplied = max(supplied, argument.Position+1)
	}
	if supplied != position {
		return
	}
	// Optional or variable spreads do not describe a fixed runtime argument count.
	var originalArgs []*ast.Node
	if ast.IsCallExpression(node) || ast.IsNewExpression(node) {
		originalArgs = node.Arguments()
	}
	for _, arg := range originalArgs {
		if !ast.IsSpreadElement(arg) {
			continue
		}
		typ := c.checkExpressionCached(arg.Expression())
		if !isTupleType(typ) || typ.TargetTupleType().combinedFlags&ElementFlagsNonRequired != 0 {
			c.stageTsPlusDiagnostic(node, NewDiagnosticForNode(node, diagnostics.Invalid_ts_plus_input_Colon_0, "trace insertion after a spread requires a fixed-length tuple"))
			return
		}
	}
	trace := c.tsPlusTrace(node, position)
	c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) { plan.Traces = []tsplus.Trace{trace} })
}
