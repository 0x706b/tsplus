package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
)

// Only function declarations establish trace propagation scope. Nested arrows
// and function expressions retain their containing declaration's trace.
func (c *Checker) neoscriptTrace(node *ast.Node, position int) neoscript.Trace {
	for scope := node.Parent; scope != nil; scope = scope.Parent {
		if !ast.IsFunctionDeclaration(scope) {
			continue
		}
		parameters := scope.Parameters()
		if len(parameters) == 0 {
			continue
		}
		parameter := parameters[len(parameters)-1]
		if !ast.IsIdentifier(parameter.Name()) || parameter.Name().Text() != "__neoscriptTrace" {
			continue
		}
		if neoscriptScopeHasDirectEval(scope) {
			c.stageNeoscriptDiagnostic(node, NewDiagnosticForNode(node, diagnostics.Trace_propagation_cannot_be_hygienically_renamed_in_a_scope_containing_direct_eval))
			break
		}
		return neoscript.Trace{Position: position, Expression: parameter.Name()}
	}
	file := ast.GetSourceFileOfNode(node)
	line, column := scanner.GetECMALineAndUTF16CharacterOfPosition(file, node.End())
	return neoscript.Trace{Position: position, File: file.FileName().AsString(), Line: line + 1, Column: int(column) + 1}
}

func (c *Checker) traceNeoscriptCall(node *ast.Node, args []*ast.Node, signature *Signature) {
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
	if signature.parameters[position].Name() != "__neoscriptTrace" || signatureHasRestParameter(signature) {
		return
	}
	supplied := len(args)
	for _, argument := range c.currentNeoscriptResult(node).Plan.Auto {
		supplied = max(supplied, argument.Position+1)
	}
	if supplied > position {
		return
	}
	for _, parameter := range signature.parameters[supplied:position] {
		decl := parameter.ValueDeclaration()
		if !c.isNeoscriptAutoParameter(decl) || !ast.HasQuestionToken(decl) {
			return
		}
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
			c.stageNeoscriptDiagnostic(node, NewDiagnosticForNode(node, diagnostics.Trace_insertion_after_a_spread_requires_a_fixed_length_tuple))
			return
		}
	}
	trace := c.neoscriptTrace(node, position)
	c.stageNeoscriptPlan(node, func(plan *neoscript.NodePlan) {
		plan.SuppliedArguments = len(args)
		plan.Traces = []neoscript.Trace{trace}
	})
}
