package transpile

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
)

func validateTsPlusTranspileOptions(options *core.CompilerOptions) *ast.Diagnostic {
	if options != nil && len(options.Transformers) != 0 {
		return ast.NewCompilerDiagnostic(diagnostics.Configured_Node_js_transformers_are_not_supported_by_this_compiler_Remove_transformers_from_compilerOptions_TypeScript_Program_and_AST_plugins_cannot_run_in_the_Go_compiler)
	}
	if options != nil && options.TsPlusEnabled == core.TSFalse {
		return nil
	}
	return ast.NewCompilerDiagnostic(diagnostics.Invalid_ts_plus_input_Colon_0, "single-file transpilation requires tsPlusEnabled: false; use full-program emit for ts-plus semantics")
}
