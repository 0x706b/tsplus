package tsc

import (
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
)

// ApplyTsPlusDefaultForTesting lets a command-line test host choose an unset
// ts-plus option without overriding explicit configuration or CLI arguments.
func ApplyTsPlusDefaultForTesting(testing CommandLineTesting, config *tsoptions.ParsedCommandLine) {
	if defaults, ok := testing.(interface{ DefaultTsPlusEnabled() core.Tristate }); ok {
		value := defaults.DefaultTsPlusEnabled()
		injected := config != nil && config.CompilerOptions().TsPlusEnabled == core.TSUnknown && value != core.TSUnknown
		config.ApplyTsPlusDefault(value)
		if observer, ok := testing.(interface {
			OnTsPlusConfig(config *tsoptions.ParsedCommandLine, injected bool)
		}); ok && config != nil {
			observer.OnTsPlusConfig(config, injected)
		}
	}
}
