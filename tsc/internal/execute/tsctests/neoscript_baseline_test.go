package tsctests

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/execute"
	"github.com/microsoft/TypeScript/tsc/internal/execute/tsc"
	"gotest.tools/v3/assert"
)

func TestTsPlusBaselineProvenance(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, config, base string
		args               []string
		wantVisible        bool
	}{
		{name: "host fallback"},
		{name: "explicit false", config: `"tsPlusEnabled":false`, wantVisible: true},
		{name: "explicit true", config: `"tsPlusEnabled":true`, wantVisible: true},
		{name: "CLI false", args: []string{"--tsPlusEnabled", "false"}, wantVisible: true},
		{name: "inherited false", config: `"extends":"./base.json"`, base: `"tsPlusEnabled":false`, wantVisible: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			files := tsPlusDefaultsFiles(test.config, test.base)
			sys, result := runTsPlusDefaults(t, files, append([]string{"-p", "."}, test.args...), core.TSFalse)
			assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
			path := "/home/src/workspaces/project/tsconfig.tsbuildinfo"
			raw := sys.readFileNoError(path)
			assert.Assert(t, strings.Contains(raw, `"tsPlusEnabled":`), raw)
			var display strings.Builder
			sys.baselineFSwithDiff(&display)
			assert.Equal(t, strings.Contains(display.String(), raw), test.wantVisible, display.String())
			assert.Equal(t, sys.readFileNoError(path), raw)
			assert.Equal(t, sys.fsDiffer.SerializedDiff().Snap[path].Content, raw)
			assert.Equal(t, len(sys.fsDiffer.ChangedPaths()), 0)
		})
	}
}

func TestTsPlusShowConfigPresentation(t *testing.T) {
	t.Parallel()
	sys := newTestSys(&tscInput{files: tsPlusDefaultsFiles("", "")}, false)
	result := execute.CommandLine(t.Context(), sys, []string{"--showConfig"}, sys)
	assert.Equal(t, result.Status, tsc.ExitStatusSuccess)
	raw := sys.currentWrite.String()
	assert.Assert(t, strings.Contains(raw, `"tsPlusEnabled": false`), raw)
	var display strings.Builder
	sys.baselineOutput(&display)
	assert.Assert(t, !strings.Contains(display.String(), "tsPlusEnabled"), display.String())
	assert.Equal(t, sys.currentWrite.String(), raw)
}

func TestTsPlusPublicCliPresentation(t *testing.T) {
	t.Parallel()
	for _, explicit := range []bool{false, true} {
		t.Run(core.IfElse(explicit, "tsplus fixture", "inherited fixture"), func(t *testing.T) {
			t.Parallel()

			input := &tscInput{files: FileMap{}}
			sys := newTestSys(input, false)
			args := []string{"--help", "--all"}
			if explicit {
				args = append(args, "--tsPlusEnabled", "true")
			}
			var command strings.Builder
			input.executeCommand(t.Context(), sys, &command, args)
			raw := sys.currentWrite.String()
			for _, name := range []string{"--tsPlusEnabled", "--tsPlusConfig", "--tsPlusTypes", ", tsplus"} {
				assert.Assert(t, strings.Contains(raw, name), "missing public option/library %s", name)
			}
			assert.Assert(t, strings.Contains(raw, "default: true"), raw)
			var display strings.Builder
			sys.baselineOutput(&display)
			for _, name := range []string{"--tsPlusEnabled", "--tsPlusConfig", "--tsPlusTypes", ", tsplus"} {
				assert.Equal(t, strings.Contains(display.String(), name), explicit, name)
			}
			assert.Equal(t, sys.currentWrite.String(), raw)
		})
	}
	// The real public --lib validation list must include tsplus even in an inherited host.
	sys := newTestSys(&tscInput{files: FileMap{}}, false)
	result := execute.CommandLine(t.Context(), sys, []string{"--lib", "invalid"}, sys)
	assert.Equal(t, result.Status, tsc.ExitStatusDiagnosticsPresent_OutputsSkipped)
	assert.Assert(t, strings.Contains(sys.currentWrite.String(), "'tsplus'"))
}
