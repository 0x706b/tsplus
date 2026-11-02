package tsctests

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/execute"
	"github.com/microsoft/TypeScript/tsc/internal/execute/tsc"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestTsPlusDeferredTransformerIncrementalRecovery(t *testing.T) {
	t.Parallel()

	for _, noCheck := range []string{"false", "true"} {
		t.Run(noCheck, func(t *testing.T) {
			t.Parallel()

			const configPath = "/home/src/workspaces/project/tsconfig.json"
			files := tsPlusDefaultsFiles(`"tsPlusEnabled":false,"noCheck":`+noCheck+`,"transformers":[{"name":"missing-plugin"}]`, "")
			sys := newTestSys(&tscInput{files: files}, false)
			sys.defaultTsPlusEnabled = core.TSUnknown
			args := []string{"-p", ".", "--pretty", "false"}
			result := execute.CommandLine(t.Context(), sys, args, sys)
			assert.Assert(t, result.Status != tsc.ExitStatusSuccess)
			assert.Assert(t, strings.Contains(sys.currentWrite.String(), "TS50104:"), sys.currentWrite.String())
			assert.Assert(t, !sys.fsFromFileMap().FileExists(tspath.RootedFilePathFromNormalized("/home/src/workspaces/project/index.js")))

			sys.writeFileNoError(configPath, `{"compilerOptions":{"incremental":true,"tsPlusEnabled":false,"noCheck":`+noCheck+`},"files":["index.ts"]}`)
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
