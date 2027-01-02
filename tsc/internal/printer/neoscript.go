package printer

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// SetTsPlusDeclarationGlobal records the registration selected for a synthesized identifier.
func (c *EmitContext) SetTsPlusDeclarationGlobal(identifier *ast.Node, operation tsplus.Operation) {
	if c.tsPlusDeclarationGlobals == nil {
		c.tsPlusDeclarationGlobals = make(map[*ast.Node]tsplus.Operation)
	}
	c.tsPlusDeclarationGlobals[identifier] = operation
}

func (c *EmitContext) TsPlusDeclarationGlobal(identifier *ast.Node) (tsplus.Operation, bool) {
	operation, ok := c.tsPlusDeclarationGlobals[identifier]
	return operation, ok
}

func (c *EmitContext) HasTsPlusDeclarationGlobals() bool {
	return len(c.tsPlusDeclarationGlobals) != 0
}

// TsPlusEmitResolver is used only while transforming. Deferred printing must
// consume transformed nodes and emit-local state, not call this interface.
type TsPlusEmitResolver interface {
	PrepareTsPlusEmit(ctx context.Context, file *ast.SourceFile, kind tsplus.EmitKind) error
	TsPlusEmitPlan(file *ast.SourceFile, kind tsplus.EmitKind) *tsplus.PreparedFile
	TsPlusReturnsConstructorArgument(declaration *ast.Node) bool
}
