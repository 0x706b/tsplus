package transpile

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
)

func validateTsPlusTranspileOptions(options *core.CompilerOptions) *ast.Diagnostic {
	if options != nil && options.TsPlusEnabled == core.TSFalse {
		return nil
	}
	return ast.NewCompilerDiagnostic(diagnostics.Invalid_ts_plus_input_Colon_0, "single-file transpilation requires tsPlusEnabled: false; use full-program emit for ts-plus semantics")
}
