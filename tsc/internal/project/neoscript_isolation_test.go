package project

import (
	"maps"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestNeoscriptProjectOverlayIsolation(t *testing.T) {
	t.Parallel()
	files := map[string]any{
		"/p/tsconfig.json": strings.Replace(neoscriptProjectConfig, `"strict":true`, `"strict":true,"neoscriptTypes":["./types.data"]`, 1),
		"/p/main.ts":       neoscriptProjectMain,
		"/p/model.ts":      `export interface Box { readonly value: number }`,
		"/p/extensions.ts": `export function read(self: import("./model").Box): "external" { return "external"; }`,
		"/p/types.data":    `{"./model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"Box"}]}],"./extensions":[{"definitionName":"read","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"Box","name":"read"}]}]}`,
	}
	cache := NewParseCache(RefCountCacheOptions{})
	first, fs := newNeoscriptProjectSession(t, files, cache)
	otherFiles := maps.Clone(files)
	otherFiles["/p/types.data"] = "{}"
	second, _ := newNeoscriptProjectSession(t, otherFiles, cache)
	firstService := neoscriptProjectService(t, first)
	secondService := neoscriptProjectService(t, second)
	assert.Equal(t, firstService.GetProgram().GetSourceFile("/p/main.ts"), secondService.GetProgram().GetSourceFile("/p/main.ts"))
	firstState := observeNeoscriptProject(t, firstService)
	secondState := observeNeoscriptProject(t, secondService)
	assert.Assert(t, strings.Contains(firstState.Hover, "external"), firstState.Hover)
	assert.Assert(t, len(firstState.Diagnostics) == 0, firstState.Diagnostics)
	assert.Assert(t, len(secondState.Diagnostics) != 0)
	assert.NilError(t, fs.WriteFile("/p/types.data", "{}"))
	first.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{{Uri: "file:///p/types.data", Type: lsproto.FileChangeTypeChanged}})
	changed := observeNeoscriptProject(t, neoscriptProjectService(t, first))
	assert.DeepEqual(t, changed, secondState)
	assert.Equal(t, neoscriptProjectService(t, second).GetProgram(), secondService.GetProgram())
	assert.DeepEqual(t, observeNeoscriptProject(t, secondService), secondState)
	assert.Equal(t, secondService.GetProgram().GetSourceFile("/p/main.ts").PathKey(), tspath.PathKey("/p/main.ts"))
}
