package tsctests

import (
	"context"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/execute"
	"github.com/microsoft/TypeScript/tsc/internal/fswatch"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestNeoscriptWatcherInvalidatesUnimportedRegistrationsAndMaps(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name       string
		ignoreCase bool
	}{
		{name: "case sensitive"},
		{name: "case insensitive retains mixed-case dependency paths", ignoreCase: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			testNeoscriptWatcherInvalidation(t, test.ignoreCase)
		})
	}
}

func testNeoscriptWatcherInvalidation(t *testing.T, ignoreCase bool) {
	t.Helper()
	const root = "/home/src/workspaces/project/"
	input := &tscInput{files: FileMap{
		root + "tsconfig.json": `{"compilerOptions":{"neoscriptEnabled":true,"singleThreaded":false,"incremental":true,"declaration":true,"module":"esnext","moduleResolution":"bundler","neoscriptConfig":"../Shared/maps.data","outDir":"out"},"files":["main.ts","model.ts","extensions.ts"]}`,
		root + "model.ts": `/** @@ type Box */
export interface Box { value: number }`,
		neoscriptDefaultLibPath:                 `declare const neoscriptInvalidationMarker: unique symbol;`,
		root + "extensions.ts":                  "export {};",
		root + "main.ts":                        `import { Box } from "./model"; export const result = ({value:1} as Box).read();`,
		"/home/src/workspaces/Shared/maps.data": `{"importMap":{".*extensions.ts$":"./extensions"},"traceMap":{".*main.ts$":"before"}}`,
	}, ignoreCase: ignoreCase}
	sys := newTestSys(input, false)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	defer closeNeoscriptWatchBackend(sys)
	result := execute.CommandLine(ctx, sys, []string{"--watch", "--pretty", "false"}, sys)
	assert.Assert(t, result.Watcher != nil)
	w := result.Watcher.(*execute.Watcher)
	assert.Assert(t, strings.Contains(sys.currentWrite.String(), "Property 'read' does not exist"))

	edit := func(path, text string) string {
		sys.clearOutput()
		assert.NilError(t, sys.fsFromFileMap().WriteFile(tspath.RootedFilePathFromNormalized(path), text))
		sys.mockWatchBackend.SendEvents([]fswatch.Event{{Kind: fswatch.EventUpdate, Path: path}})
		w.DoCycle(ctx)
		out, ok := sys.fsFromFileMap().ReadFile(root + "out/main.js")
		assert.Assert(t, ok)
		return out
	}
	js := edit(root+"extensions.ts", `/** @@ fluent Box read 2 */
export function read(self: import("./model").Box, __neoscriptTrace?: string): "first" { return "first"; }`)
	assert.Assert(t, strings.Contains(js, ".read(") && strings.Contains(js, "before"), js)
	assert.Assert(t, !strings.Contains(sys.currentWrite.String(), "Property 'read' does not exist"))
	dts, _ := sys.fsFromFileMap().ReadFile(root + "out/main.d.ts")
	assert.Assert(t, strings.Contains(dts, `"first"`), dts)

	js = edit(root+"extensions.ts", `/** @@ fluent Box read 2 */
export function read(self: import("./model").Box): "first" { return "first"; }
/** @@ fluent Box read 0 */
export function preferred(self: import("./model").Box, __neoscriptTrace?: string): "second" { return "second"; }`)
	assert.Assert(t, strings.Contains(js, ".preferred("), js)
	dts, _ = sys.fsFromFileMap().ReadFile(root + "out/main.d.ts")
	assert.Assert(t, strings.Contains(dts, `"second"`), dts)

	full := w.FullBuilds()
	// Editing source above exercises fast-path watch reconciliation before this
	// mixed-case external dependency must still receive an update event.
	js = edit("/home/src/workspaces/Shared/maps.data", `{"importMap":{".*extensions.ts$":"mapped-module"},"traceMap":{".*main.ts$":"after"}}`)
	assert.Equal(t, w.FullBuilds(), full+1)
	assert.Assert(t, strings.Contains(js, "mapped-module") && strings.Contains(js, "after"), js)

	edit(root+"extensions.ts", "export {};")
	assert.Assert(t, strings.Contains(sys.currentWrite.String(), "Property 'read' does not exist"), sys.currentWrite.String())
}

func TestNeoscriptBuildDoesNotTrustUnversionedExternalInputs(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"build", "build-watch"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			const root = "/home/src/workspaces/project/"
			input := &tscInput{files: FileMap{
				neoscriptDefaultLibPath: `declare const neoscriptInvalidationMarker: unique symbol;`,
				root + "tsconfig.json":  `{"compilerOptions":{"neoscriptEnabled":true,"composite":true,"module":"esnext","moduleResolution":"bundler","neoscriptConfig":"../shared/maps.data","outDir":"out"},"files":["main.ts","model.ts"]}`,
				root + "model.ts": `/** @@ type Box */
export interface Box { value: number }
/** @@ fluent Box read */
export function read(self: Box, __neoscriptTrace?: string): string { return __neoscriptTrace!; }`,
				root + "main.ts":                        `import { Box } from "./model"; export const result = ({value:1} as Box).read();`,
				"/home/src/workspaces/shared/maps.data": `{"importMap":{".*model.ts$":"./model"},"traceMap":{".*main.ts$":"before"}}`,
			}}
			sys := newTestSys(input, false)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			args := []string{"--build"}
			if mode == "build-watch" {
				args = append(args, "--watch")
			}
			result := execute.CommandLine(ctx, sys, args, sys)
			before, ok := sys.fsFromFileMap().ReadFile(root + "out/main.js")
			assert.Assert(t, ok && strings.Contains(before, "before"), before)
			assert.NilError(t, sys.fsFromFileMap().WriteFile("/home/src/workspaces/shared/maps.data", `{"importMap":{".*model.ts$":"./model"},"traceMap":{".*main.ts$":"after"}}`))
			sys.clearOutput()
			if mode == "build-watch" {
				sys.mockWatchBackend.SendEvents([]fswatch.Event{{Kind: fswatch.EventUpdate, Path: "/home/src/workspaces/shared/maps.data"}})
				result.Watcher.DoCycle(ctx)
			} else {
				execute.CommandLine(ctx, sys, args, sys)
			}
			after, ok := sys.fsFromFileMap().ReadFile(root + "out/main.js")
			assert.Assert(t, ok && strings.Contains(after, "after"), after)
		})
	}
}
