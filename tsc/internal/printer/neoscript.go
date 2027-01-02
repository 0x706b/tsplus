package printer

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// SetNeoscriptDeclarationGlobal records the registration selected for a synthesized identifier.
func (c *EmitContext) SetNeoscriptDeclarationGlobal(identifier *ast.Node, operation neoscript.Operation) {
	if c.neoscriptDeclarationGlobals == nil {
		c.neoscriptDeclarationGlobals = make(map[*ast.Node]neoscript.Operation)
	}
	c.neoscriptDeclarationGlobals[identifier] = operation
}

func (c *EmitContext) NeoscriptDeclarationGlobal(identifier *ast.Node) (neoscript.Operation, bool) {
	operation, ok := c.neoscriptDeclarationGlobals[identifier]
	return operation, ok
}

func (c *EmitContext) HasNeoscriptDeclarationGlobals() bool {
	return len(c.neoscriptDeclarationGlobals) != 0
}

// NeoscriptEmitResolver is used only while transforming. Deferred printing must
// consume transformed nodes and emit-local state, not call this interface.
type NeoscriptEmitResolver interface {
	PrepareNeoscriptEmit(ctx context.Context, file *ast.SourceFile, kind neoscript.EmitKind) error
	NeoscriptEmitPlan(file *ast.SourceFile, kind neoscript.EmitKind) *neoscript.PreparedFile
	NeoscriptReturnsConstructorArgument(declaration *ast.Node) bool
}
