package checker

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// Backing provenance alone does not request a runtime import. Only the forms
// actually consumed by the optimizer need an implementation reference at emit.
func (c *Checker) neoscriptOptimizedPipeStage(node *ast.Node, plan neoscript.NodePlan) bool {
	if !ast.IsCallExpression(node) || ast.IsOptionalChain(node) || plan.Macro != "" || len(plan.Evidence) != 0 {
		return false
	}
	if slices.ContainsFunc(node.Arguments(), ast.IsSpreadElement) {
		return false
	}
	parent := node.Parent
	if parent == nil || !ast.IsBinaryExpression(parent) && (!ast.IsCallExpression(parent) || ast.IsOptionalChain(parent)) {
		return false
	}
	parentPlan := c.currentNeoscriptResult(parent).Plan
	for _, conversion := range parentPlan.Lazy {
		if conversion.Expression == node {
			return false
		}
	}
	if ast.IsBinaryExpression(parent) {
		return parent.AsBinaryExpression().Right == node && parentPlan.Macro == "pipe"
	}
	if parent.Expression() == node {
		return len(parent.Arguments()) == 1 && !ast.IsSpreadElement(parent.Arguments()[0])
	}
	if parentPlan.Macro != "pipe" {
		return false
	}
	for i, arg := range parent.Arguments() {
		if arg == node {
			if i > 0 {
				return true
			}
			for _, op := range parentPlan.Operations {
				if op.Receiver != nil && op.Kind != neoscript.AnnotationStatic {
					return true
				}
			}
		}
	}
	return false
}
