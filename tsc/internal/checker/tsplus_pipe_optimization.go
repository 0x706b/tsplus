package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// Backing provenance alone does not request a runtime import. Only the forms
// actually consumed by the optimizer need an implementation reference at emit.
func (c *Checker) tsPlusOptimizedPipeStage(node *ast.Node, plan tsplus.NodePlan) bool {
	if !ast.IsCallExpression(node) || ast.IsOptionalChain(node) || plan.Macro != "" || len(plan.Evidence) != 0 {
		return false
	}
	for _, arg := range node.Arguments() {
		if ast.IsSpreadElement(arg) {
			return false
		}
	}
	for _, conversion := range plan.Lazy {
		if conversion.Expression == node {
			return false
		}
	}
	parent := node.Parent
	if parent == nil {
		return false
	}
	if ast.IsBinaryExpression(parent) {
		return parent.AsBinaryExpression().Right == node && c.currentTsPlusResult(parent).Plan.Macro == "pipe"
	}
	if !ast.IsCallExpression(parent) || ast.IsOptionalChain(parent) {
		return false
	}
	if parent.Expression() == node {
		return len(parent.Arguments()) == 1 && !ast.IsSpreadElement(parent.Arguments()[0])
	}
	parentPlan := c.currentTsPlusResult(parent).Plan
	if parentPlan.Macro != "pipe" {
		return false
	}
	for i, arg := range parent.Arguments() {
		if arg == node {
			if i > 0 {
				return true
			}
			for _, op := range parentPlan.Operations {
				if op.Receiver != nil && op.Kind != tsplus.AnnotationStatic {
					return true
				}
			}
		}
	}
	return false
}
