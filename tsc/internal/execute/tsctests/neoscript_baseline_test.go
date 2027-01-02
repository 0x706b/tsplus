package tsctests

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/execute"
	"github.com/microsoft/TypeScript/tsc/internal/execute/tsc"
	"gotest.tools/v3/assert"
)

func TestNeoscriptBaselineProvenance(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, config, base string
		args               []string
		wantVisible        bool
	}{
		{name: "host fallback"},
		{name: "explicit false", config: `"neoscriptEnabled":false`, wantVisible: true},
		{name: "explicit true", config: `"neoscriptEnabled":true`, wantVisible: true},
		{name: "CLI false", args: []string{"--neoscriptEnabled", "false"}, wantVisible: true},
		{name: "inherited false", config: `"extends":"./base.json"`, base: `"neoscriptEnabled":false`, wantVisible: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			files := neoscriptDefaultsFiles(test.config, test.base)
			sys, result := runNeoscriptDefaults(t, files, append([]string{"-p", "."}, test.args...), core.TSFalse)
			assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
			path := "/home/src/workspaces/project/tsconfig.tsbuildinfo"
			raw := sys.readFileNoError(path)
			assert.Assert(t, strings.Contains(raw, `"neoscriptEnabled":`), raw)
			var display strings.Builder
			sys.baselineFSwithDiff(&display)
			assert.Equal(t, strings.Contains(display.String(), raw), test.wantVisible, display.String())
			assert.Equal(t, sys.readFileNoError(path), raw)
			assert.Equal(t, sys.fsDiffer.SerializedDiff().Snap[path].Content, raw)
			assert.Equal(t, len(sys.fsDiffer.ChangedPaths()), 0)
		})
	}
}

func TestNeoscriptShowConfigPresentation(t *testing.T) {
	t.Parallel()
	sys := newTestSys(&tscInput{files: neoscriptDefaultsFiles("", "")}, false)
	result := execute.CommandLine(t.Context(), sys, []string{"--showConfig"}, sys)
	assert.Equal(t, result.Status, tsc.ExitStatusSuccess)
	raw := sys.currentWrite.String()
	assert.Assert(t, strings.Contains(raw, `"neoscriptEnabled": false`), raw)
	var display strings.Builder
	sys.baselineOutput(&display)
	assert.Assert(t, !strings.Contains(display.String(), "neoscriptEnabled"), display.String())
	assert.Equal(t, sys.currentWrite.String(), raw)
}

func TestNeoscriptPublicCliPresentation(t *testing.T) {
	t.Parallel()
	for _, explicit := range []bool{false, true} {
		t.Run(core.IfElse(explicit, "neoscript fixture", "inherited fixture"), func(t *testing.T) {
			t.Parallel()

			input := &tscInput{files: FileMap{}}
			sys := newTestSys(input, false)
			args := []string{"--help", "--all"}
			if explicit {
				args = append(args, "--neoscriptEnabled", "true")
			}
			var command strings.Builder
			input.executeCommand(t.Context(), sys, &command, args)
			raw := sys.currentWrite.String()
			for _, name := range []string{"--neoscriptEnabled", "--neoscriptConfig", "--neoscriptTypes", ", neoscript"} {
				assert.Assert(t, strings.Contains(raw, name), "missing public option/library %s", name)
			}
			assert.Assert(t, strings.Contains(raw, "default: true"), raw)
			var display strings.Builder
			sys.baselineOutput(&display)
			for _, name := range []string{"--neoscriptEnabled", "--neoscriptConfig", "--neoscriptTypes", ", neoscript"} {
				assert.Equal(t, strings.Contains(display.String(), name), explicit, name)
			}
			assert.Equal(t, sys.currentWrite.String(), raw)
		})
	}
	// The real public --lib validation list must include neoscript even in an inherited host.
	sys := newTestSys(&tscInput{files: FileMap{}}, false)
	result := execute.CommandLine(t.Context(), sys, []string{"--lib", "invalid"}, sys)
	assert.Equal(t, result.Status, tsc.ExitStatusDiagnosticsPresent_OutputsSkipped)
	assert.Assert(t, strings.Contains(sys.currentWrite.String(), "'neoscript'"))
}
