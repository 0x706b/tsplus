package checker

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

type neoscriptEmitKey struct {
	file *ast.SourceFile
	kind neoscript.EmitKind
}

type neoscriptEmitPlans map[neoscriptEmitKey]*neoscript.PreparedFile

func (r *EmitResolver) PrepareNeoscriptEmit(ctx context.Context, file *ast.SourceFile, kind neoscript.EmitKind) error {
	r.checkerMu.Lock()
	defer r.checkerMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	key := neoscriptEmitKey{file: file, kind: kind}
	if r.neoscriptPrepared[key] != nil {
		return nil
	}
	plan, err := r.checker.PrepareNeoscriptEmit(ctx, file, kind)
	if err != nil {
		return err
	}
	if r.neoscriptPrepared == nil {
		r.neoscriptPrepared = make(neoscriptEmitPlans)
	}
	r.neoscriptPrepared[key] = plan
	return nil
}

func (r *EmitResolver) NeoscriptReturnsConstructorArgument(declaration *ast.Node) bool {
	r.checkerMu.Lock()
	defer r.checkerMu.Unlock()
	c := r.checker
	return c.hasConstructorArgument(c.getReturnTypeOfSignature(c.getSignatureFromDeclaration(declaration)))
}

func (r *EmitResolver) NeoscriptEmitPlan(file *ast.SourceFile, kind neoscript.EmitKind) *neoscript.PreparedFile {
	return r.neoscriptPrepared[neoscriptEmitKey{file: file, kind: kind}]
}
