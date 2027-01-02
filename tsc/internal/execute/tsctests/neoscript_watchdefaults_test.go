package tsctests

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/execute"
	"github.com/microsoft/TypeScript/tsc/internal/execute/tsc"
	"github.com/microsoft/TypeScript/tsc/internal/fswatch"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestNeoscriptDefaultWatchConfigReload(t *testing.T) {
	t.Parallel()

	const configPath = "/home/src/workspaces/project/tsconfig.json"
	files := FileMap{
		configPath:                              `{"compilerOptions":{"incremental":true}}`,
		"/home/src/workspaces/project/index.ts": `export const value = 1;`,
		neoscriptDefaultLibPath:                 `declare const neoscriptWatchDefaultMarker: unique symbol;`,
	}
	sys := newTestSys(&tscInput{files: files}, false)
	sys.defaultNeoscriptEnabled = core.TSFalse
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	result := execute.CommandLine(ctx, sys, []string{"--watch", "--pretty", "false"}, sys)
	assert.Assert(t, result.Watcher != nil)
	assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
	watcher := result.Watcher.(*execute.Watcher)
	defer closeNeoscriptWatchBackend(sys)

	assertNeoscriptWatchBuildInfo(t, sys, false, "initial config default")
	for _, step := range []struct {
		name        string
		config      string
		wantEnabled bool
	}{
		{name: "explicit true", config: `{"compilerOptions":{"incremental":true,"neoscriptEnabled":true}}`, wantEnabled: true},
		{name: "explicit false", config: `{"compilerOptions":{"incremental":true,"neoscriptEnabled":false}}`},
		{name: "option removed restores default false", config: `{"compilerOptions":{"incremental":true}}`},
	} {
		// Each stage depends on the previous watcher cycle; do not schedule these
		// as parallel subtests or let them outlive the deferred watcher teardown.
		func(t *testing.T) {
			t.Helper()
			sys.writeFileNoError(configPath, step.config)
			sys.mockWatchBackend.SendEvents([]fswatch.Event{{Kind: fswatch.EventUpdate, Path: configPath}})
			watcher.DoCycle(ctx)
			assertNeoscriptWatchBuildInfo(t, sys, step.wantEnabled, step.name)
		}(t)
	}
}

func assertNeoscriptWatchBuildInfo(t *testing.T, sys *TestSys, wantEnabled bool, stage string) {
	t.Helper()
	buildInfoPath := tspath.RootedFilePathFromNormalized("/home/src/workspaces/project/tsconfig.tsbuildinfo")
	buildInfo, ok := sys.fsFromFileMap().ReadFile(buildInfoPath)
	assert.Assert(t, ok, "%s: expected emitted tsbuildinfo", stage)
	assert.Equal(t, strings.Contains(buildInfo, `"lib.neoscript.d.ts"`), wantEnabled, "%s: neoscript lib inclusion", stage)
	assert.Assert(t, strings.Contains(buildInfo, fmt.Sprintf(`"neoscriptEnabled":%t`, wantEnabled)), "%s: expected neoscriptEnabled=%t in build info: %s", stage, wantEnabled, buildInfo)
	jsPath := tspath.RootedFilePathFromNormalized("/home/src/workspaces/project/index.js")
	assert.Assert(t, sys.fsFromFileMap().FileExists(jsPath), "%s: expected emitted JavaScript", stage)
}

func closeNeoscriptWatchBackend(sys *TestSys) {
	for _, watch := range sys.mockWatchBackend.Dirs {
		if watch != nil && !watch.Closed {
			_ = watch.Close()
		}
	}
}
