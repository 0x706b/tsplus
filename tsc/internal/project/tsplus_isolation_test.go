package project

import (
	"maps"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestTsPlusProjectOverlayIsolation(t *testing.T) {
	t.Parallel()
	files := map[string]any{
		"/p/tsconfig.json": strings.Replace(tsPlusProjectConfig, `"strict":true`, `"strict":true,"tsPlusTypes":["./types.data"]`, 1),
		"/p/main.ts":       tsPlusProjectMain,
		"/p/model.ts":      `export interface Box { readonly value: number }`,
		"/p/extensions.ts": `export function read(self: import("./model").Box): "external" { return "external"; }`,
		"/p/types.data":    `{"./model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"Box"}]}],"./extensions":[{"definitionName":"read","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"Box","name":"read"}]}]}`,
	}
	cache := NewParseCache(RefCountCacheOptions{})
	first, fs := newTsPlusProjectSession(t, files, cache)
	otherFiles := maps.Clone(files)
	otherFiles["/p/types.data"] = "{}"
	second, _ := newTsPlusProjectSession(t, otherFiles, cache)
	firstService := tsPlusProjectService(t, first)
	secondService := tsPlusProjectService(t, second)
	assert.Equal(t, firstService.GetProgram().GetSourceFile("/p/main.ts"), secondService.GetProgram().GetSourceFile("/p/main.ts"))
	firstState := observeTsPlusProject(t, firstService)
	secondState := observeTsPlusProject(t, secondService)
	assert.Assert(t, strings.Contains(firstState.Hover, "external"), firstState.Hover)
	assert.Assert(t, len(firstState.Diagnostics) == 0, firstState.Diagnostics)
	assert.Assert(t, len(secondState.Diagnostics) != 0)
	assert.NilError(t, fs.WriteFile("/p/types.data", "{}"))
	first.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{{Uri: "file:///p/types.data", Type: lsproto.FileChangeTypeChanged}})
	changed := observeTsPlusProject(t, tsPlusProjectService(t, first))
	assert.DeepEqual(t, changed, secondState)
	assert.Equal(t, tsPlusProjectService(t, second).GetProgram(), secondService.GetProgram())
	assert.DeepEqual(t, observeTsPlusProject(t, secondService), secondState)
	assert.Equal(t, secondService.GetProgram().GetSourceFile("/p/main.ts").PathKey(), tspath.PathKey("/p/main.ts"))
}
