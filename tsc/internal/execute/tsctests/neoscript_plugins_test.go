package tsctests

import (
	"strings"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/execute"
	"github.com/microsoft/TypeScript/tsc/internal/execute/tsc"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestNeoscriptUnsupportedTransformerBuildRetry(t *testing.T) {
	t.Parallel()

	const options = `"composite":true,"neoscriptEnabled":false`
	args := []string{"--build", "--pretty", "false"}
	sys, result := runNeoscriptDefaults(t, neoscriptDefaultsFiles(options, ""), args, core.TSUnknown)
	assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())

	type output struct {
		text  string
		mtime time.Time
	}
	readOutput := func(name tspath.RootedFilePath) output {
		t.Helper()
		text, ok := sys.FS().ReadFile(name)
		assert.Assert(t, ok, "missing output %s", name)
		return output{text, sys.FS().Stat(name.AsPath()).ModTime()}
	}
	outputs := make(map[tspath.RootedFilePath]output)
	for _, file := range []string{"index.js", "index.d.ts", "tsconfig.tsbuildinfo"} {
		name := sys.GetCurrentDirectory().ResolveFile(file)
		outputs[name] = readOutput(name)
	}

	sys.Now()
	sys.writeFileNoError("/home/src/workspaces/project/tsconfig.json", `{"compilerOptions":{`+options+`,"transformers":[{"name":"missing-plugin"}]}}`)
	for _, attempt := range []string{"first build", "retry"} {
		sys.currentWrite.Reset()
		result = execute.CommandLine(t.Context(), sys, args, sys)
		assert.Check(t, result.Status != tsc.ExitStatusSuccess, "%s: %s", attempt, sys.currentWrite.String())
		assert.Check(t, strings.Contains(sys.currentWrite.String(), "TS50104:"), "%s: %s", attempt, sys.currentWrite.String())
		for name, want := range outputs {
			got := readOutput(name)
			assert.Check(t, got.text == want.text, "%s: %s contents changed", attempt, name)
			assert.Check(t, got.mtime.Equal(want.mtime), "%s: %s timestamp changed from %s to %s", attempt, name, want.mtime, got.mtime)
		}
	}
}

func TestNeoscriptDeferredTransformerIncrementalRecovery(t *testing.T) {
	t.Parallel()

	for _, noCheck := range []string{"false", "true"} {
		t.Run(noCheck, func(t *testing.T) {
			t.Parallel()

			const configPath = "/home/src/workspaces/project/tsconfig.json"
			files := neoscriptDefaultsFiles(`"neoscriptEnabled":false,"noCheck":`+noCheck+`,"transformers":[{"name":"missing-plugin"}]`, "")
			sys := newTestSys(&tscInput{files: files}, false)
			sys.defaultNeoscriptEnabled = core.TSUnknown
			args := []string{"-p", ".", "--pretty", "false"}
			result := execute.CommandLine(t.Context(), sys, args, sys)
			assert.Assert(t, result.Status != tsc.ExitStatusSuccess)
			assert.Assert(t, strings.Contains(sys.currentWrite.String(), "TS50104:"), sys.currentWrite.String())
			assert.Assert(t, !sys.fsFromFileMap().FileExists(tspath.RootedFilePathFromNormalized("/home/src/workspaces/project/index.js")))

			sys.writeFileNoError(configPath, `{"compilerOptions":{"incremental":true,"neoscriptEnabled":false,"noCheck":`+noCheck+`},"files":["index.ts"]}`)
			for range 2 {
				sys.currentWrite.Reset()
				result = execute.CommandLine(t.Context(), sys, args, sys)
				assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
				assert.Assert(t, !strings.Contains(sys.currentWrite.String(), "TS50104:"), sys.currentWrite.String())
				assert.Assert(t, sys.fsFromFileMap().FileExists(tspath.RootedFilePathFromNormalized("/home/src/workspaces/project/index.js")))
			}
		})
	}
}
