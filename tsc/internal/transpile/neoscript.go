package transpile

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
)

func validateNeoscriptTranspileOptions(options *core.CompilerOptions) *ast.Diagnostic {
	if options != nil && len(options.Transformers) != 0 {
		return ast.NewCompilerDiagnostic(diagnostics.Configured_Node_js_transformers_are_not_supported_by_this_compiler_Remove_transformers_from_compilerOptions_TypeScript_Program_and_AST_plugins_cannot_run_in_the_Go_compiler)
	}
	if options != nil && options.NeoscriptEnabled == core.TSFalse {
		return nil
	}
	return ast.NewCompilerDiagnostic(diagnostics.Single_file_transpilation_requires_neoscriptEnabled_Colon_false_use_full_program_emit_for_neoscript_semantics)
}
