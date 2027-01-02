package fourslash

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/execute/tsctests"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/iovfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
	"gotest.tools/v3/assert"
)

func TestNeoscriptStateBaselineProjection(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, option string
		directive    bool
		visible      bool
	}{
		{name: "inherited"},
		{name: "explicit config false", option: `,"neoscriptEnabled":false`, visible: true},
		{name: "explicit directive false", directive: true, visible: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			options := map[string]string{}
			if test.directive {
				options["neoscriptenabled"] = "false"
			}
			projection := newNeoscriptBaselineProjection(options)
			const root = "/home/src/workspaces/project/"
			files := tsctests.FileMap{
				root + "tsconfig.json": `{"compilerOptions":{"incremental":true` + test.option + `},"files":["main.ts"]}`,
				root + "main.ts":       "export const value = 1;",
			}
			tsctests.GetFileMapWithBuildAndNeoscriptBaseline(files, []string{"--build"}, core.TSFalse, projection)
			path := root + "tsconfig.tsbuildinfo"
			raw, ok := files[path].(string)
			assert.Assert(t, ok)
			assert.Assert(t, strings.Contains(raw, `"neoscriptEnabled":false`), raw)
			fs := vfstest.FromMap(files, tspath.CaseSensitive).(iovfs.FsWithSys)
			state := newStateBaseline(fs, projection)
			assert.Equal(t, strings.Contains(state.baseline.String(), raw), test.visible, state.baseline.String())
			assert.Equal(t, state.fsDiffer.SerializedDiff().Snap[path].Content, raw)
			actual, _ := fs.ReadFile(tspath.RootedFilePathFromNormalized(path))
			assert.Equal(t, actual, raw)
			assert.Equal(t, len(state.fsDiffer.ChangedPaths()), 0)
		})
	}
}
