package testrunner

import (
	"maps"

	"github.com/microsoft/TypeScript/tsc/internal/testutil/harnessutil"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
)

// Inherited compiler baselines describe the upstream library environment.
// Explicit neoscript options keep their product meaning in feature fixtures.
func neoscriptCompilerBaselineConfig(config harnessutil.TestConfiguration, parsed *tsoptions.ParsedCommandLine) harnessutil.TestConfiguration {
	for _, name := range []string{"neoscriptenabled", "neoscriptconfig", "neoscripttypes"} {
		if _, explicit := config[name]; explicit {
			return config
		}
	}
	if parsed != nil {
		options := parsed.CompilerOptions()
		if !options.NeoscriptEnabled.IsUnknown() || options.NeoscriptConfig != "" || len(options.NeoscriptTypes) != 0 {
			return config
		}
	}
	result := maps.Clone(config)
	if result == nil {
		result = harnessutil.TestConfiguration{}
	}
	result["neoscriptenabled"] = "false"
	return result
}
