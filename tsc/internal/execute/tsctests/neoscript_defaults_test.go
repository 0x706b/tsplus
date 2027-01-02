package tsctests

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/execute"
	"github.com/microsoft/TypeScript/tsc/internal/execute/tsc"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

const neoscriptDefaultLibPath = "/home/src/tslibs/TS/Lib/lib.neoscript.d.ts"

func TestNeoscriptDefaults(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		defaultValue core.Tristate
		config       string
		baseConfig   string
		args         []string
		wantEnabled  bool
		wantOption   *bool
	}{
		{name: "default false", defaultValue: core.TSFalse, wantOption: new(false)},
		{name: "default true", defaultValue: core.TSTrue, wantEnabled: true, wantOption: new(true)},
		{name: "unknown uses product default", defaultValue: core.TSUnknown, wantEnabled: true},
		{name: "config true overrides false default", defaultValue: core.TSFalse, config: `"neoscriptEnabled": true`, wantEnabled: true, wantOption: new(true)},
		{name: "config false overrides true default", defaultValue: core.TSTrue, config: `"neoscriptEnabled": false`, wantOption: new(false)},
		{name: "extends true", defaultValue: core.TSFalse, config: `"extends": "./base.json"`, baseConfig: `"neoscriptEnabled": true`, wantEnabled: true, wantOption: new(true)},
		{name: "extends false", defaultValue: core.TSTrue, config: `"extends": "./base.json"`, baseConfig: `"neoscriptEnabled": false`, wantOption: new(false)},
		{name: "CLI true overrides config false", defaultValue: core.TSFalse, config: `"neoscriptEnabled": false`, args: []string{"--neoscriptEnabled", "true"}, wantEnabled: true, wantOption: new(true)},
		{name: "CLI false overrides config true", defaultValue: core.TSTrue, config: `"neoscriptEnabled": true`, args: []string{"--neoscriptEnabled", "false"}, wantOption: new(false)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			for _, mode := range []struct {
				name string
				args []string
			}{
				{"project", []string{"-p", ".", "--pretty", "false"}},
				{"build", []string{"--build", "--pretty", "false"}},
			} {
				t.Run(mode.name, func(t *testing.T) {
					t.Parallel()
					files := neoscriptDefaultsFiles(test.config, test.baseConfig)
					args := append(mode.args, test.args...)
					sys, result := runNeoscriptDefaults(t, files, args, test.defaultValue)
					assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
					assert.Assert(t, sys.fsFromFileMap().FileExists(tspath.RootedFilePathFromNormalized("/home/src/workspaces/project/index.js")), "expected emitted JavaScript")
					assertNeoscriptBuildInfo(t, sys, test.wantEnabled, test.wantOption)
				})
			}
		})
	}
}

func TestNeoscriptDefaultsBuildWithProjectReference(t *testing.T) {
	t.Parallel()
	files := FileMap{
		"/home/src/workspaces/project/tsconfig.json":     `{"files":[],"references":[{"path":"./lib"}]}`,
		"/home/src/workspaces/project/lib/tsconfig.json": `{"compilerOptions":{"composite":true,"neoscriptEnabled":false},"files":["index.ts"]}`,
		"/home/src/workspaces/project/lib/index.ts":      `export const value = 1;`,
		neoscriptDefaultLibPath:                          `declare const neoscriptDefaultMarker: unique symbol;`,
	}
	sys, result := runNeoscriptDefaults(t, files, []string{"--build", "--pretty", "false"}, core.TSTrue)
	assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
	assert.Assert(t, sys.fsFromFileMap().FileExists(tspath.RootedFilePathFromNormalized("/home/src/workspaces/project/lib/index.js")), "expected referenced project JavaScript")
	assertNeoscriptBuildInfo(t, sys, false, new(false))
}

func neoscriptDefaultsFiles(configOptions string, baseOptions string) FileMap {
	options := `"incremental": true`
	if configOptions != "" {
		if strings.HasPrefix(configOptions, `"extends"`) {
			return FileMap{
				"/home/src/workspaces/project/tsconfig.json": fmt.Sprintf(`{%s,"compilerOptions":{"incremental":true}}`, configOptions),
				"/home/src/workspaces/project/base.json":     fmt.Sprintf(`{"compilerOptions":{"incremental":true,%s}}`, baseOptions),
				"/home/src/workspaces/project/index.ts":      `export const value = 1;`,
				neoscriptDefaultLibPath:                      `declare const neoscriptDefaultMarker: unique symbol;`,
			}
		}
		options += "," + configOptions
	}
	return FileMap{
		"/home/src/workspaces/project/tsconfig.json": fmt.Sprintf(`{"compilerOptions":{%s}}`, options),
		"/home/src/workspaces/project/index.ts":      `export const value = 1;`,
		neoscriptDefaultLibPath:                      `declare const neoscriptDefaultMarker: unique symbol;`,
	}
}

func runNeoscriptDefaults(t *testing.T, files FileMap, args []string, defaultValue core.Tristate) (*TestSys, tsc.CommandLineResult) {
	t.Helper()
	sys := newTestSys(&tscInput{files: files}, false)
	sys.defaultNeoscriptEnabled = defaultValue
	result := execute.CommandLine(context.Background(), sys, args, sys)
	return sys, result
}

func assertNeoscriptBuildInfo(t *testing.T, sys *TestSys, wantEnabled bool, wantOption *bool) {
	t.Helper()
	var buildInfo string
	sys.fs.writtenFiles.Range(func(path tspath.RootedFilePath) bool {
		if path.ExtensionIs(tspath.ExtensionTsBuildInfo) {
			buildInfo, _ = sys.fsFromFileMap().ReadFile(path)
			return false
		}
		return true
	})
	assert.Assert(t, buildInfo != "", "expected emitted tsbuildinfo")
	containsNeoscriptLib := strings.Contains(buildInfo, `"lib.neoscript.d.ts"`)
	assert.Equal(t, containsNeoscriptLib, wantEnabled, "tsbuildinfo file list: %s", buildInfo)
	if wantOption == nil {
		assert.Assert(t, !strings.Contains(buildInfo, `"neoscriptEnabled"`), "unknown default should not persist a neoscriptEnabled option: %s", buildInfo)
	} else {
		want := fmt.Sprintf(`"neoscriptEnabled":%t`, *wantOption)
		assert.Assert(t, strings.Contains(buildInfo, want), "expected %s in tsbuildinfo: %s", want, buildInfo)
	}
}

func TestNeoscriptBuildFileMapDefaults(t *testing.T) {
	t.Parallel()
	for _, enabled := range []bool{false, true} {
		t.Run(strconv.FormatBool(enabled), func(t *testing.T) {
			t.Parallel()
			files := neoscriptDefaultsFiles("", "")
			configPath := "/home/src/workspaces/project/tsconfig.json"
			config := files[configPath]
			GetFileMapWithBuildAndNeoscriptDefault(files, []string{"--build"}, core.BoolToTristate(enabled))
			assert.Equal(t, files[configPath], config)
			assert.Assert(t, files["/home/src/workspaces/project/index.js"] != nil, "expected emitted JavaScript")
			info, ok := files["/home/src/workspaces/project/tsconfig.tsbuildinfo"].(string)
			assert.Assert(t, ok, "expected copied build info")
			assert.Equal(t, strings.Contains(info, `"lib.neoscript.d.ts"`), enabled)
			assert.Assert(t, strings.Contains(info, fmt.Sprintf(`"neoscriptEnabled":%t`, enabled)))

			productFiles := neoscriptDefaultsFiles("", "")
			GetFileMapWithBuildAndNeoscriptDefault(productFiles, []string{"--build"}, core.TSUnknown)
			productInfo, ok := productFiles["/home/src/workspaces/project/tsconfig.tsbuildinfo"].(string)
			assert.Assert(t, ok)
			assert.Assert(t, strings.Contains(productInfo, `"lib.neoscript.d.ts"`))
			assert.Assert(t, !strings.Contains(productInfo, `"neoscriptEnabled"`))
		})
	}
}

func TestCliFixtureNeoscriptIsolation(t *testing.T) {
	t.Parallel()
	for _, mode := range []struct {
		name string
		args []string
	}{
		{"files", []string{"index.ts", "--ignoreConfig", "--incremental", "--tsBuildInfoFile", "tsconfig.tsbuildinfo"}},
		{"project", []string{"-p", "."}},
		{"build", []string{"--build"}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			t.Parallel()
			files := neoscriptDefaultsFiles("", "")
			delete(files, neoscriptDefaultLibPath)
			sys := newTestSys(&tscInput{files: files}, false)
			assert.Equal(t, sys.DefaultNeoscriptEnabled(), core.TSFalse)
			result := execute.CommandLine(t.Context(), sys, mode.args, sys)
			assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
			assertNeoscriptBuildInfo(t, sys, false, new(false))
		})
	}

	t.Run("preliminary build", func(t *testing.T) {
		t.Parallel()
		files := neoscriptDefaultsFiles("", "")
		delete(files, neoscriptDefaultLibPath)
		GetFileMapWithBuild(files, []string{"--build"})
		info, ok := files["/home/src/workspaces/project/tsconfig.tsbuildinfo"].(string)
		assert.Assert(t, ok)
		assert.Assert(t, !strings.Contains(info, `"lib.neoscript.d.ts"`), info)
		assert.Assert(t, strings.Contains(info, `"neoscriptEnabled":false`), info)
		assert.Assert(t, !strings.Contains(info, `"errors":true`), info)
	})
}

//go:fix inline
func boolPointer(value bool) *bool { return new(value) }
