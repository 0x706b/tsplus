package transpile

import (
	"context"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptDeferredTransformers(t *testing.T) {
	t.Parallel()

	for _, transpile := range []func(context.Context, string, Options) *Output{TranspileModule, TranspileDeclaration} {
		for _, report := range []bool{false, true} {
			result := transpile(t.Context(), "export const x=1", Options{
				CompilerOptions:   &core.CompilerOptions{NeoscriptEnabled: core.TSFalse, Transformers: []core.PluginImport{{Name: "missing-plugin"}}},
				ReportDiagnostics: report,
			})
			if result == nil || result.OutputText != "" || result.SourceMapText != "" || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code() != 50104 {
				t.Fatalf("result=%+v", result)
			}
		}
	}
}

func TestNeoscriptRequiresFullProgramEmit(t *testing.T) {
	t.Parallel()

	for _, transpile := range []func(ctx context.Context, input string, options Options) *Output{TranspileModule, TranspileDeclaration} {
		for _, report := range []bool{false, true} {
			for _, options := range []*core.CompilerOptions{nil, {}, {NeoscriptEnabled: core.TSTrue}} {
				result := transpile(t.Context(), "export const x=1", Options{CompilerOptions: options, ReportDiagnostics: report})
				if result == nil || result.OutputText != "" || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code() != 50253 {
					t.Fatalf("result=%+v", result)
				}
			}
		}
		result := transpile(t.Context(), "export const x=1", Options{CompilerOptions: &core.CompilerOptions{NeoscriptEnabled: core.TSFalse}})
		if result == nil || result.OutputText == "" || len(result.Diagnostics) != 0 {
			t.Fatalf("explicit opt-out=%+v", result)
		}
	}
}
