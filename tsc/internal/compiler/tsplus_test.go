package compiler

import (
	"context"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/outputpaths"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

type tsPlusRecordingEmitHost struct {
	EmitHost
	t        *testing.T
	ctx      context.Context
	kinds    []tsplus.EmitKind
	printing bool
}

func (h *tsPlusRecordingEmitHost) NewEmitResolver(emitContext *printer.EmitContext) printer.EmitResolver {
	return &tsPlusRecordingResolver{EmitResolver: h.EmitHost.NewEmitResolver(emitContext), host: h}
}

type tsPlusRecordingResolver struct {
	printer.EmitResolver
	host *tsPlusRecordingEmitHost
}

func (r *tsPlusRecordingResolver) PrepareTsPlusEmit(ctx context.Context, file *ast.SourceFile, kind tsplus.EmitKind) error {
	if r.host.printing || ctx != r.host.ctx {
		r.host.t.Fatal("preparation escaped transform/request context")
	}
	r.host.kinds = append(r.host.kinds, kind)
	return r.EmitResolver.PrepareTsPlusEmit(ctx, file, kind)
}

func (r *tsPlusRecordingResolver) TsPlusEmitPlan(file *ast.SourceFile, kind tsplus.EmitKind) *tsplus.PreparedFile {
	if r.host.printing {
		r.host.t.Fatal("deferred print queried checker plans")
	}
	return r.EmitResolver.TsPlusEmitPlan(file, kind)
}

func TestTsPlusEmitPreparationBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name string
		only EmitOnly
		want []tsplus.EmitKind
	}{
		{"both", EmitAll, []tsplus.EmitKind{tsplus.EmitJavaScript, tsplus.EmitDeclaration}},
		{"javascript", EmitOnlyJs, []tsplus.EmitKind{tsplus.EmitJavaScript}},
		{"declaration", EmitOnlyDts, []tsplus.EmitKind{tsplus.EmitDeclaration}},
		{"builder-signature", EmitOnlyBuilderSignature, []tsplus.EmitKind{tsplus.EmitDeclaration}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := vfstest.FromMap(map[string]string{"/src/index.ts": `export const value = 1;`}, tspath.CaseSensitive)
			options := &core.CompilerOptions{NoLib: core.TSTrue, NoCheck: core.TSTrue, Declaration: core.TSTrue}
			p, err := NewProgram(t.Context(), ProgramOptions{
				ProgramConfig: ProgramConfig{
					Config: tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/src/index.ts"}, nil, "/src", tspath.CaseSensitive),
				},
				ProgramHosts: ProgramHosts{Host: NewCompilerHost(fs, "/", nil, nil, nil)},
			})
			if err != nil {
				t.Fatal(err)
			}
			file := p.GetSourceFile("/src/index.ts")
			host, release := newEmitHost(t.Context(), p, file)
			defer release()
			recording := &tsPlusRecordingEmitHost{EmitHost: host, t: t, ctx: t.Context()}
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
