package testrunner

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/harnessutil"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func TestTsPlusCompilerBaselineConfig(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		config  harnessutil.TestConfiguration
		options *core.CompilerOptions
		want    string
	}{
		{"inherited", harnessutil.TestConfiguration{"strict": "true"}, nil, "false"},
		{"explicit true", harnessutil.TestConfiguration{"tsplusenabled": "true"}, nil, "true"},
		{"explicit false", harnessutil.TestConfiguration{"tsplusenabled": "false"}, nil, "false"},
		{"mapping", harnessutil.TestConfiguration{"tsplusconfig": "maps.json"}, nil, ""},
		{"metadata", harnessutil.TestConfiguration{"tsplustypes": "types.json"}, nil, ""},
		{"config true", harnessutil.TestConfiguration{}, &core.CompilerOptions{TsPlusEnabled: core.TSTrue}, ""},
		{"config false", harnessutil.TestConfiguration{}, &core.CompilerOptions{TsPlusEnabled: core.TSFalse}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var parsed *tsoptions.ParsedCommandLine
			if test.options != nil {
				parsed = tsoptions.NewParsedCommandLine(test.options, nil, nil, "/src", tspath.CaseSensitive)
			}
			before := test.config["tsplusenabled"]
			result := tsPlusCompilerBaselineConfig(test.config, parsed)
			if result["tsplusenabled"] != test.want || test.config["tsplusenabled"] != before {
				t.Fatalf("baseline defaults mutated input or overrode explicit options: %v", result)
			}
		})
	}
}
