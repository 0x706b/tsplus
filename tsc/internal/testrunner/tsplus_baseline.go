package testrunner

import (
	"maps"

	"github.com/0x706b/tsplus/tsc/internal/testutil/harnessutil"
	"github.com/0x706b/tsplus/tsc/internal/tsoptions"
)

// Inherited compiler baselines describe the upstream library environment.
// Explicit ts-plus options keep their product meaning in feature fixtures.
func tsPlusCompilerBaselineConfig(config harnessutil.TestConfiguration, parsed *tsoptions.ParsedCommandLine) harnessutil.TestConfiguration {
	for _, name := range []string{"tsplusenabled", "tsplusconfig", "tsplustypes"} {
		if _, explicit := config[name]; explicit {
			return config
		}
	}
	if parsed != nil {
		options := parsed.CompilerOptions()
		if !options.TsPlusEnabled.IsUnknown() || options.TsPlusConfig != "" || len(options.TsPlusTypes) != 0 {
			return config
		}
	}
	result := maps.Clone(config)
	if result == nil {
		result = harnessutil.TestConfiguration{}
	}
	result["tsplusenabled"] = "false"
	return result
}
