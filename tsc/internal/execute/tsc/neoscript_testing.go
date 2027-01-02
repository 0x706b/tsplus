package tsc

import (
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
)

// ApplyNeoscriptDefaultForTesting lets a command-line test host choose an unset
// neoscript option without overriding explicit configuration or CLI arguments.
func ApplyNeoscriptDefaultForTesting(testing CommandLineTesting, config *tsoptions.ParsedCommandLine) {
	if defaults, ok := testing.(interface{ DefaultNeoscriptEnabled() core.Tristate }); ok {
		value := defaults.DefaultNeoscriptEnabled()
		injected := config != nil && config.CompilerOptions().NeoscriptEnabled == core.TSUnknown && value != core.TSUnknown
		config.ApplyNeoscriptDefault(value)
		if observer, ok := testing.(interface {
			OnNeoscriptConfig(config *tsoptions.ParsedCommandLine, injected bool)
		}); ok && config != nil {
			observer.OnNeoscriptConfig(config, injected)
		}
	}
}
