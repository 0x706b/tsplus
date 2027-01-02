package compiler

import (
	"context"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/outputpaths"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

type neoscriptRecordingEmitHost struct {
	EmitHost
	t        *testing.T
	ctx      context.Context
	kinds    []neoscript.EmitKind
	printing bool
}

func (h *neoscriptRecordingEmitHost) NewEmitResolver(emitContext *printer.EmitContext) printer.EmitResolver {
	return &neoscriptRecordingResolver{EmitResolver: h.EmitHost.NewEmitResolver(emitContext), host: h}
}

type neoscriptRecordingResolver struct {
	printer.EmitResolver
	host *neoscriptRecordingEmitHost
}

func (r *neoscriptRecordingResolver) PrepareNeoscriptEmit(ctx context.Context, file *ast.SourceFile, kind neoscript.EmitKind) error {
	if r.host.printing || ctx != r.host.ctx {
		r.host.t.Fatal("preparation escaped transform/request context")
	}
	r.host.kinds = append(r.host.kinds, kind)
	return r.EmitResolver.PrepareNeoscriptEmit(ctx, file, kind)
}

func (r *neoscriptRecordingResolver) NeoscriptEmitPlan(file *ast.SourceFile, kind neoscript.EmitKind) *neoscript.PreparedFile {
	if r.host.printing {
		r.host.t.Fatal("deferred print queried checker plans")
	}
	return r.EmitResolver.NeoscriptEmitPlan(file, kind)
}

func TestNeoscriptEmitPreparationBoundaries(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		only EmitOnly
		want []neoscript.EmitKind
	}{
		{"both", EmitAll, []neoscript.EmitKind{neoscript.EmitJavaScript, neoscript.EmitDeclaration}},
		{"javascript", EmitOnlyJs, []neoscript.EmitKind{neoscript.EmitJavaScript}},
		{"declaration", EmitOnlyDts, []neoscript.EmitKind{neoscript.EmitDeclaration}},
		{"builder-signature", EmitOnlyBuilderSignature, []neoscript.EmitKind{neoscript.EmitDeclaration}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fs := vfstest.FromMap(map[string]string{"/src/index.ts": `export const value = 1;`}, tspath.CaseSensitive)
			options := &core.CompilerOptions{NoLib: core.TSTrue, NoCheck: core.TSTrue, Declaration: core.TSTrue}
			p := newNeoscriptTestProgram(t, ProgramOptions{
				Config: tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/src/index.ts"}, nil, "/src", tspath.CaseSensitive),
				Host:   NewCompilerHost(fs, "/", nil, nil, nil),
			})
			file := p.GetSourceFile("/src/index.ts")
			host, release := newEmitHost(t.Context(), p, file)
			defer release()
			recording := &neoscriptRecordingEmitHost{EmitHost: host, t: t, ctx: t.Context()}
			e := emitter{
				ctx: t.Context(), host: recording, sourceFile: file, emitOnly: tc.only,
				writer:    printer.NewTextWriter("\n", 0),
				paths:     outputpaths.GetOutputPathsFor(file, options, host, outputpaths.ForceEmitPaths{Dts: tc.only == EmitOnlyBuilderSignature}),
				writeFile: func(tspath.RootedFilePath, string, *WriteFileData) error { return nil },
			}
			e.transform()
			if !slices.Equal(recording.kinds, tc.want) {
				t.Fatalf("preparation kinds: got %v, want %v", recording.kinds, tc.want)
			}
			recording.printing = true
			e.print()
			if e.emitResult.EmitSkipped || len(e.emitResult.Diagnostics) != 0 {
				t.Fatalf("emit failed: %+v", e.emitResult)
			}
		})
	}
}
