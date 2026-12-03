package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// A variable's explicit callable type can own the selected signature elsewhere.
// In that case its own annotation still belongs to this value declaration, not
// to every other value with a structurally identical callable type.
func (c *Checker) tsPlusCallMacro(node *ast.Node, signature *Signature, name string) bool {
	if c.tsPlusMacro(signature, name) {
		return true
	}
	if !ast.IsCallExpression(node) {
		return false
	}
	// Call resolution has already checked the callee. Rechecking a property
	// expression here can re-enter the flow analysis that requested this call.
	expression := ast.SkipParentheses(node.Expression())
	symbol := c.getResolvedSymbolOrNil(expression)
	if symbol == nil && ast.IsIdentifier(expression) {
		symbol = c.tsPlusPreparedIdentifierSymbol(expression)
	}
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = c.resolveAlias(symbol)
	}
	if symbol == nil {
		return false
	}
	decl := symbol.ValueDeclaration()
	return decl != nil && (signature == nil || ast.IsVariableDeclaration(decl)) && c.hasTsPlusAnnotation(decl, tsplus.AnnotationMacro, "macro "+name)
}

// Macro dispatch follows resolved declarations, including adapted signatures,
// rather than the spelling of an identifier at the use site.
func (c *Checker) selectTsPlusMacro(node *ast.Node, signature *Signature, mode CheckMode) {
	if signature == nil || signature.flags&SignatureFlagsIsSignatureCandidateForOverloadFailure != 0 || c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return
	}
	name := ""
	for _, macro := range []string{"pipe", "identity", "remove"} {
		if c.tsPlusCallMacro(node, signature, macro) {
			name = macro
			break
		}
	}
	if name == "" {
		return
	}
	if !ast.IsCallExpression(node) && !(ast.IsBinaryExpression(node) && name == "pipe") && !(ast.IsPropertyAccessExpression(node) && name == "identity") {
		return
	}
	candidate := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
	defer candidate.finish(true)
	var staticOp *tsplus.Operation
	if name == "identity" && ast.IsCallExpression(node) {
		if ast.IsOptionalChain(node) {
			c.stageTsPlusDiagnostic(node, NewDiagnosticForNode(node, diagnostics.Optional_chain_identity_macros_are_not_supported))
			c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) { plan.Macro = "invalid" })
			return
		}
		args := node.Arguments()
		plan := c.currentTsPlusResult(node).Plan
		if len(plan.Operations) != 0 {
			op := plan.Operations[len(plan.Operations)-1]
			if op.Kind != tsplus.AnnotationStatic && op.Receiver != nil {
				args = append([]*ast.Node{op.Receiver}, args...)
			}
		} else {
			callee := ast.SkipOuterExpressions(node.Expression(), ast.OEKAll)
			if calleeOps := c.currentTsPlusResult(callee).Plan.Operations; len(calleeOps) != 0 {
				op := calleeOps[len(calleeOps)-1]
				if op.Kind == tsplus.AnnotationStatic {
					staticOp = &op
				}
			}
		}
		if len(args) != 1 {
			return
		}
		if ast.IsSpreadElement(args[0]) {
			c.stageTsPlusDiagnostic(node, NewDiagnosticForNode(args[0], diagnostics.The_argument_of_an_identity_macro_must_not_be_a_spread_element))
			return
		}
	}
	if name == "pipe" && ast.IsCallExpression(node) {
		args := node.Arguments()
		if info, ok := c.tsPlusFluentSignature(signature); ok && info.registration.Annotation.Kind != tsplus.AnnotationStatic && ast.IsPropertyAccessExpression(node.Expression()) {
			args = append([]*ast.Node{node.Expression().Expression()}, args...)
		}
		invalid := len(args) == 0 || ast.IsOptionalChain(node)
		for _, arg := range args {
			invalid = invalid || ast.IsSpreadElement(arg)
		}
		if invalid {
			c.stageTsPlusDiagnostic(node, NewDiagnosticForNode(node, diagnostics.Pipe_requires_a_starting_value_and_non_spread_stages_without_optional_chaining))
			// Invalid macros must not leave an ambient runtime reference behind.
			c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) { plan.Macro = "invalid" })
			return
		}
	}
	c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) {
		plan.Macro = name
		if staticOp != nil {
			plan.Operations = []tsplus.Operation{*staticOp}
		}
	})
}
