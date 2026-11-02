package tsctests

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/execute"
	"github.com/microsoft/TypeScript/tsc/internal/execute/tsc"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

const tsPlusDefaultLibPath = "/home/src/tslibs/TS/Lib/lib.tsplus.d.ts"

func TestTsPlusDefaults(t *testing.T) {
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
		{name: "default false", defaultValue: core.TSFalse, wantOption: boolPointer(false)},
		{name: "default true", defaultValue: core.TSTrue, wantEnabled: true, wantOption: boolPointer(true)},
		{name: "unknown uses product default", defaultValue: core.TSUnknown, wantEnabled: true},
		{name: "config true overrides false default", defaultValue: core.TSFalse, config: `"tsPlusEnabled": true`, wantEnabled: true, wantOption: boolPointer(true)},
		{name: "config false overrides true default", defaultValue: core.TSTrue, config: `"tsPlusEnabled": false`, wantOption: boolPointer(false)},
		{name: "extends true", defaultValue: core.TSFalse, config: `"extends": "./base.json"`, baseConfig: `"tsPlusEnabled": true`, wantEnabled: true, wantOption: boolPointer(true)},
		{name: "extends false", defaultValue: core.TSTrue, config: `"extends": "./base.json"`, baseConfig: `"tsPlusEnabled": false`, wantOption: boolPointer(false)},
		{name: "CLI true overrides config false", defaultValue: core.TSFalse, config: `"tsPlusEnabled": false`, args: []string{"--tsPlusEnabled", "true"}, wantEnabled: true, wantOption: boolPointer(true)},
		{name: "CLI false overrides config true", defaultValue: core.TSTrue, config: `"tsPlusEnabled": true`, args: []string{"--tsPlusEnabled", "false"}, wantOption: boolPointer(false)},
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
					files := tsPlusDefaultsFiles(test.config, test.baseConfig)
					args := append(mode.args, test.args...)
					sys, result := runTsPlusDefaults(t, files, args, test.defaultValue)
					assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
					assert.Assert(t, sys.fsFromFileMap().FileExists(tspath.RootedFilePathFromNormalized("/home/src/workspaces/project/index.js")), "expected emitted JavaScript")
					assertTsPlusBuildInfo(t, sys, test.wantEnabled, test.wantOption)
				})
			}
		})
	}
}

func TestTsPlusDefaultsBuildWithProjectReference(t *testing.T) {
	t.Parallel()
	files := FileMap{
		"/home/src/workspaces/project/tsconfig.json":     `{"files":[],"references":[{"path":"./lib"}]}`,
		"/home/src/workspaces/project/lib/tsconfig.json": `{"compilerOptions":{"composite":true,"tsPlusEnabled":false},"files":["index.ts"]}`,
		"/home/src/workspaces/project/lib/index.ts":      `export const value = 1;`,
		tsPlusDefaultLibPath:                             `declare const tsPlusDefaultMarker: unique symbol;`,
	}
	sys, result := runTsPlusDefaults(t, files, []string{"--build", "--pretty", "false"}, core.TSTrue)
	assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
	assert.Assert(t, sys.fsFromFileMap().FileExists(tspath.RootedFilePathFromNormalized("/home/src/workspaces/project/lib/index.js")), "expected referenced project JavaScript")
	assertTsPlusBuildInfo(t, sys, false, boolPointer(false))
}

func tsPlusDefaultsFiles(configOptions string, baseOptions string) FileMap {
	options := `"incremental": true`
	if configOptions != "" {
		if strings.HasPrefix(configOptions, `"extends"`) {
			return FileMap{
				"/home/src/workspaces/project/tsconfig.json": fmt.Sprintf(`{%s,"compilerOptions":{"incremental":true}}`, configOptions),
				"/home/src/workspaces/project/base.json":     fmt.Sprintf(`{"compilerOptions":{"incremental":true,%s}}`, baseOptions),
				"/home/src/workspaces/project/index.ts":      `export const value = 1;`,
				tsPlusDefaultLibPath:                         `declare const tsPlusDefaultMarker: unique symbol;`,
			}
		}
		options += "," + configOptions
	}
	return FileMap{
		"/home/src/workspaces/project/tsconfig.json": fmt.Sprintf(`{"compilerOptions":{%s}}`, options),
		"/home/src/workspaces/project/index.ts":      `export const value = 1;`,
		tsPlusDefaultLibPath:                         `declare const tsPlusDefaultMarker: unique symbol;`,
	}
}

func runTsPlusDefaults(t *testing.T, files FileMap, args []string, defaultValue core.Tristate) (*TestSys, tsc.CommandLineResult) {
	t.Helper()
	sys := newTestSys(&tscInput{files: files}, false)
	sys.defaultTsPlusEnabled = defaultValue
	result := execute.CommandLine(context.Background(), sys, args, sys)
	return sys, result
}

func assertTsPlusBuildInfo(t *testing.T, sys *TestSys, wantEnabled bool, wantOption *bool) {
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
	containsTsPlusLib := strings.Contains(buildInfo, `"lib.tsplus.d.ts"`)
	assert.Equal(t, containsTsPlusLib, wantEnabled, "tsbuildinfo file list: %s", buildInfo)
	if wantOption == nil {
		assert.Assert(t, !strings.Contains(buildInfo, `"tsPlusEnabled"`), "unknown default should not persist a tsPlusEnabled option: %s", buildInfo)
	} else {
		want := fmt.Sprintf(`"tsPlusEnabled":%t`, *wantOption)
		assert.Assert(t, strings.Contains(buildInfo, want), "expected %s in tsbuildinfo: %s", want, buildInfo)
	}
}

func TestTsPlusBuildFileMapDefaults(t *testing.T) {
	t.Parallel()
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			t.Parallel()
			files := tsPlusDefaultsFiles("", "")
			configPath := "/home/src/workspaces/project/tsconfig.json"
			config := files[configPath]
			GetFileMapWithBuildAndTsPlusDefault(files, []string{"--build"}, core.BoolToTristate(enabled))
			assert.Equal(t, files[configPath], config)
			assert.Assert(t, files["/home/src/workspaces/project/index.js"] != nil, "expected emitted JavaScript")
			info, ok := files["/home/src/workspaces/project/tsconfig.tsbuildinfo"].(string)
			assert.Assert(t, ok, "expected copied build info")
			assert.Equal(t, strings.Contains(info, `"lib.tsplus.d.ts"`), enabled)
			assert.Assert(t, strings.Contains(info, fmt.Sprintf(`"tsPlusEnabled":%t`, enabled)))

			productFiles := tsPlusDefaultsFiles("", "")
			GetFileMapWithBuildAndTsPlusDefault(productFiles, []string{"--build"}, core.TSUnknown)
			productInfo, ok := productFiles["/home/src/workspaces/project/tsconfig.tsbuildinfo"].(string)
			assert.Assert(t, ok)
			assert.Assert(t, strings.Contains(productInfo, `"lib.tsplus.d.ts"`))
			assert.Assert(t, !strings.Contains(productInfo, `"tsPlusEnabled"`))
		})
	}
}

func TestCliFixtureTsPlusIsolation(t *testing.T) {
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
			files := tsPlusDefaultsFiles("", "")
			delete(files, tsPlusDefaultLibPath)
			sys := newTestSys(&tscInput{files: files}, false)
			assert.Equal(t, sys.DefaultTsPlusEnabled(), core.TSFalse)
			result := execute.CommandLine(t.Context(), sys, mode.args, sys)
			assert.Equal(t, result.Status, tsc.ExitStatusSuccess, sys.currentWrite.String())
			assertTsPlusBuildInfo(t, sys, false, boolPointer(false))
		})
	}

	t.Run("preliminary build", func(t *testing.T) {
		t.Parallel()
		files := tsPlusDefaultsFiles("", "")
		delete(files, tsPlusDefaultLibPath)
		GetFileMapWithBuild(files, []string{"--build"})
		info, ok := files["/home/src/workspaces/project/tsconfig.tsbuildinfo"].(string)
		assert.Assert(t, ok)
		assert.Assert(t, !strings.Contains(info, `"lib.tsplus.d.ts"`), info)
		assert.Assert(t, strings.Contains(info, `"tsPlusEnabled":false`), info)
		assert.Assert(t, !strings.Contains(info, `"errors":true`), info)
	})
}

func boolPointer(value bool) *bool { return &value }
