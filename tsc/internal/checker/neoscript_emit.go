package checker

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

type tsPlusEmitKey struct {
	file *ast.SourceFile
	kind tsplus.EmitKind
}

type tsPlusEmitPlans map[tsPlusEmitKey]*tsplus.PreparedFile

func (r *EmitResolver) PrepareTsPlusEmit(ctx context.Context, file *ast.SourceFile, kind tsplus.EmitKind) error {
	r.checkerMu.Lock()
	defer r.checkerMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	key := tsPlusEmitKey{file: file, kind: kind}
	if r.tsPlusPrepared[key] != nil {
		return nil
	}
	plan, err := r.checker.PrepareTsPlusEmit(ctx, file, kind)
	if err != nil {
		return err
	}
	if r.tsPlusPrepared == nil {
		r.tsPlusPrepared = make(tsPlusEmitPlans)
	}
	r.tsPlusPrepared[key] = plan
	return nil
}

func (r *EmitResolver) TsPlusReturnsConstructorArgument(declaration *ast.Node) bool {
	r.checkerMu.Lock()
	defer r.checkerMu.Unlock()
	c := r.checker
	return c.hasConstructorArgument(c.getReturnTypeOfSignature(c.getSignatureFromDeclaration(declaration)))
}

func (r *EmitResolver) TsPlusEmitPlan(file *ast.SourceFile, kind tsplus.EmitKind) *tsplus.PreparedFile {
	return r.tsPlusPrepared[tsPlusEmitKey{file: file, kind: kind}]
}
