package compiler

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
)

func (p *Program) verifyNeoscriptPluginOptions(report func(string, *diagnostics.Message, ...any)) {
	if len(p.Options().Transformers) != 0 {
		report("transformers", diagnostics.Configured_Node_js_transformers_are_not_supported_by_this_compiler_Remove_transformers_from_compilerOptions_TypeScript_Program_and_AST_plugins_cannot_run_in_the_Go_compiler)
	}
}

// neoscriptPluginEmitDiagnostic also guards direct and forced emit: reporting an
// option error alone would allow untransformed output without noEmitOnError.
func (p *Program) neoscriptPluginEmitDiagnostic() *ast.Diagnostic {
	if len(p.Options().Transformers) == 0 {
		return nil
	}
	message := diagnostics.Configured_Node_js_transformers_are_not_supported_by_this_compiler_Remove_transformers_from_compilerOptions_TypeScript_Program_and_AST_plugins_cannot_run_in_the_Go_compiler
	for _, diagnostic := range p.programDiagnostics {
		if diagnostic.Code() == message.Code() {
			return diagnostic
		}
	}
	return ast.NewCompilerDiagnostic(message)
}
