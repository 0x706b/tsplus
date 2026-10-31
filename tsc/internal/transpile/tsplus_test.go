package transpile

import (
	"context"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusRequiresFullProgramEmit(t *testing.T) {
	for _, transpile := range []func(ctx context.Context, input string, options Options) *Output{TranspileModule, TranspileDeclaration} {
		for _, report := range []bool{false, true} {
			for _, options := range []*core.CompilerOptions{nil, {}, {TsPlusEnabled: core.TSTrue}} {
				result := transpile(t.Context(), "export const x=1", Options{CompilerOptions: options, ReportDiagnostics: report})
				if result == nil || result.OutputText != "" || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code() != 50100 {
					t.Fatalf("result=%+v", result)
				}
			}
		}
		result := transpile(t.Context(), "export const x=1", Options{CompilerOptions: &core.CompilerOptions{TsPlusEnabled: core.TSFalse}})
		if result == nil || result.OutputText == "" || len(result.Diagnostics) != 0 {
			t.Fatalf("explicit opt-out=%+v", result)
		}
	}
}
