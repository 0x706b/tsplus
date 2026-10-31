package printer

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// TsPlusEmitResolver is used only while transforming. Deferred printing must
// consume transformed nodes and emit-local state, not call this interface.
type TsPlusEmitResolver interface {
	PrepareTsPlusEmit(ctx context.Context, file *ast.SourceFile, kind tsplus.EmitKind) error
	TsPlusEmitPlan(file *ast.SourceFile, kind tsplus.EmitKind) *tsplus.PreparedFile
}
