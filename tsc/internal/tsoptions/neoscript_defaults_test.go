package tsoptions_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions/tsoptionstest"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestNeoscriptHostDefault(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, config, base string
		fallback, want     core.Tristate
	}{
		{name: "product default", config: `{}`, want: core.TSUnknown},
		{name: "disabled default", config: `{}`, fallback: core.TSFalse, want: core.TSFalse},
		{name: "enabled default", config: `{}`, fallback: core.TSTrue, want: core.TSTrue},
		{name: "explicit true", config: `{"compilerOptions":{"neoscriptEnabled":true}}`, fallback: core.TSFalse, want: core.TSTrue},
		{name: "explicit false", config: `{"compilerOptions":{"neoscriptEnabled":false}}`, fallback: core.TSTrue, want: core.TSFalse},
		{name: "inherited true", config: `{"extends":"./base.json"}`, base: `{"compilerOptions":{"neoscriptEnabled":true}}`, fallback: core.TSFalse, want: core.TSTrue},
		{name: "inherited false", config: `{"extends":"./base.json"}`, base: `{"compilerOptions":{"neoscriptEnabled":false}}`, fallback: core.TSTrue, want: core.TSFalse},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"/main.ts": "const value = 1;"}
			if test.base != "" {
				files["/base.json"] = test.base
			}
			config := tsoptionstest.GetParsedCommandLine(t, test.config, files, tspath.RootedDirectoryPathFromNormalized("/"), tspath.CaseSensitive)
			assert.Equal(t, len(config.GetConfigFileParsingDiagnostics()), 0)
			before := config.CompilerOptions()
			originalEnabled := before.NeoscriptEnabled
			config.ApplyNeoscriptDefault(test.fallback)
			assert.Equal(t, config.CompilerOptions().NeoscriptEnabled, test.want)
			// Applying the host default must not mutate the original options.
			assert.Equal(t, before.NeoscriptEnabled, originalEnabled)
			config.ApplyNeoscriptDefault(core.TSUnknown)
			assert.Equal(t, config.CompilerOptions().NeoscriptEnabled, test.want)
		})
	}
	var missing *tsoptions.ParsedCommandLine
	missing.ApplyNeoscriptDefault(core.TSFalse)
}
