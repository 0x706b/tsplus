package project

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/ls/lsconv"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
	"gotest.tools/v3/assert"
)

func TestGetPathComponentsForWatching(t *testing.T) {
	t.Parallel()

	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("/project", "")), []string{"/", "project"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("C:\\project", "")), []string{"C:/", "project"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("//server/share/project/tsconfig.json", "")), []string{"//server/share", "project", "tsconfig.json"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath(`\\server\share\project\tsconfig.json`, "")), []string{"//server/share", "project", "tsconfig.json"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("C:\\Users", "")), []string{"C:/Users"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("C:\\Users\\andrew\\project", "")), []string{"C:/Users/andrew", "project"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("/home", "")), []string{"/home"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("/home/andrew/project", "")), []string{"/home/andrew", "project"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("/Users", "")), []string{"/Users"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("/Users/andrew", "")), []string{"/Users/andrew"})
	assert.DeepEqual(t, getPathComponentsForWatching(tspath.ToRootedDirectoryPath("/Users/andrew/project", "")), []string{"/Users/andrew", "project"})
}

func TestResolutionLookupWatcherOmitsMacOSHomeDirectories(t *testing.T) {
	t.Parallel()

	for _, caseSensitivity := range []tspath.CaseSensitivity{tspath.CaseSensitive, tspath.CaseInsensitive} {
		usersDirectory := "/Users"
		if caseSensitivity == tspath.CaseInsensitive {
			usersDirectory = "/users"
		}

		var files collections.SyncMap[tspath.PathKey, tspath.RootedFilePath]
		for _, fileName := range []tspath.RootedFilePath{
			tspath.ToRootedFilePath(usersDirectory+"/package.json", ""),
			tspath.ToRootedFilePath(usersDirectory+"/andrew/package.json", ""),
			tspath.ToRootedFilePath(usersDirectory+"/andrew/project/package.json", ""),
			tspath.ToRootedFilePath(usersDirectory+"/andrew/other/package.json", ""),
		} {
			files.Store(caseSensitivity.PathKey(tspath.RootedPath(fileName)), fileName)
		}

		result := createResolutionLookupGlobMapper(
			tspath.ToRootedDirectoryPath(usersDirectory+"/andrew/project", ""),
			"/lib",
			"/dev/null",
			caseSensitivity,
		)(&files)

		assert.DeepEqual(t, result.patternsInsideWorkspace, []string{usersDirectory + "/andrew/project/**/*"})
		assert.DeepEqual(t, result.directoriesOutsideWorkspace, []tspath.RootedDirectoryPath{tspath.ToRootedDirectoryPath(usersDirectory+"/andrew/other", "")})
		assert.DeepEqual(t, result.ignored, map[tspath.RootedDirectoryPath]struct{}{
			tspath.ToRootedDirectoryPath(usersDirectory, ""):           {},
			tspath.ToRootedDirectoryPath(usersDirectory+"/andrew", ""): {},
		})
		watcher := newRecursiveDirectoryWatcher(result.directoriesOutsideWorkspace[0], lsproto.WatchKindCreate, true)
		assert.Equal(t, string(*watcher.GlobPattern.RelativePattern.BaseUri.URI), "file://"+usersDirectory+"/andrew/other")
	}
}

func TestNilWatchedFilesClone(t *testing.T) {
	t.Parallel()

	var w *WatchedFiles[int]
	result := w.Clone(42)
	assert.Assert(t, result == nil, "clone on a nil `WatchedFiles` should return nil")
}

func TestWatchedFilesOmitsNetworkPaths(t *testing.T) {
	t.Parallel()

	files := []tspath.RootedFilePath{
		"/workspace/a.ts",
		"/external/b.ts",
		"//server/share/c.ts",
		"/??/UNC/server/share/d.ts",
	}
	for _, test := range []struct {
		workspace tspath.RootedDirectoryPath
		expected  []string
	}{
		{"/workspace", []string{"/workspace/a.ts", "file:///external/**/*"}},
		{"//server/share", []string{"file:///external/**/*", "file:///workspace/**/*"}},
	} {
		w := NewWatchedFilesForPaths("test", lsproto.WatchKindCreate, true, test.workspace, tspath.CaseSensitive).Clone(files)
		watchers := w.Watchers()
		globs := core.Map(append(watchers.WorkspaceWatchers, watchers.OutsideWorkspaceWatchers...), fileSystemWatcherGlobString)
		assert.DeepEqual(t, globs, test.expected)
	}
}

type neoscriptWatchClient struct {
	noopClient
	watchers []*lsproto.FileSystemWatcher
}

func (c *neoscriptWatchClient) WatchFiles(_ context.Context, _ WatcherID, watchers []*lsproto.FileSystemWatcher) error {
	c.watchers = append(c.watchers, watchers...)
	return nil
}

func TestNeoscriptExternalInputWatch(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, file, pattern string
		relative            bool
	}{
		{"relative", "maps.data", "maps.data", true},
		{"relative literal", "maps[dev].data", "maps[[]dev[]].data", true},
		{"absolute fallback", "maps.data", "/maps.data", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := tspath.RootedFilePathFromNormalized("/" + test.file)
			files := map[string]any{
				"/p/tsconfig.json": strings.Replace(neoscriptProjectConfig, `"strict":true`, `"strict":true,"neoscriptConfig":"../`+test.file+`"`, 1),
				"/p/main.ts":       neoscriptProjectMain,
				"/p/model.ts":      neoscriptProjectModel,
				"/p/extensions.ts": neoscriptProjectExtension,
				path.AsString():    `{"importMap":{"^/p/extensions.ts$":"before-module"}}`,
			}
			fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
			client := &neoscriptWatchClient{}
			caps := &lsproto.ResolvedClientCapabilities{}
			caps.Workspace.DidChangeWatchedFiles.RelativePatternSupport = test.relative
			ctx := lsproto.WithClientCapabilities(t.Context(), caps)
			s := NewSession(&SessionInit{BackgroundCtx: ctx, FS: fs, Client: client, Options: &SessionOptions{
				CurrentDirectory: "/p", DefaultLibraryPath: bundled.LibPath(), PositionEncoding: lsproto.PositionEncodingKindUTF8,
				CheckerPoolOptions: CheckerPoolOptions{MaxCheckers: 4}, DebounceDelay: time.Hour, WatchEnabled: true,
			}})
			t.Cleanup(s.Close)
			s.DidOpenFile(ctx, "file:///p/main.ts", 1, neoscriptProjectMain, lsproto.LanguageKindTypeScript)
			service := neoscriptProjectService(t, s)
			s.WaitForBackgroundTasks()
			base := lsproto.URI("file:///")
			want := lsproto.PatternOrRelativePattern{Pattern: &test.pattern}
			if test.relative {
				want = lsproto.PatternOrRelativePattern{RelativePattern: &lsproto.RelativePattern{
					BaseUri: lsproto.WorkspaceFolderOrURI{URI: &base}, Pattern: test.pattern,
				}}
			}
			kind := lsproto.WatchKindCreate | lsproto.WatchKindChange | lsproto.WatchKindDelete
			var matches int
			for _, watcher := range client.watchers {
				glob := watcher.GlobPattern
				if relative := glob.RelativePattern; relative != nil && relative.BaseUri.URI != nil && *relative.BaseUri.URI == base {
					assert.Assert(t, relative.Pattern != "**/*", "unexpected recursive root watch")
				} else if glob.Pattern != nil {
					assert.Assert(t, *glob.Pattern != "/**/*", "unexpected recursive root watch")
				}
				if fileSystemWatcherGlobString(watcher) == fileSystemWatcherGlobString(&lsproto.FileSystemWatcher{GlobPattern: want}) {
					assert.DeepEqual(t, glob, want)
					assert.DeepEqual(t, watcher.Kind, &kind)
					matches++
				}
			}
			assert.Equal(t, matches, 1, "expected one exact watch for "+test.file)

			before := observeNeoscriptProject(t, service)
			assert.Assert(t, strings.Contains(before.Output["/p/main.js"], `"before-module"`))
			const afterMap = `{"importMap":{"^/p/extensions.ts$":"after-module"}}`
			files[path.AsString()] = afterMap
			assert.NilError(t, fs.WriteFile(path, afterMap))
			s.DidChangeWatchedFiles(ctx, []*lsproto.FileEvent{{Uri: lsconv.FileNameToDocumentURI(path), Type: lsproto.FileChangeTypeChanged}})
			after := observeNeoscriptProject(t, neoscriptProjectService(t, s))
			assert.Assert(t, strings.Contains(after.Output["/p/main.js"], `"after-module"`))
			fresh, _ := newNeoscriptProjectSession(t, files)
			assert.DeepEqual(t, after, observeNeoscriptProject(t, neoscriptProjectService(t, fresh)))
		})
	}
}

func TestResolutionLookupWatcherPreservesDirectorySpelling(t *testing.T) {
	t.Parallel()

	caseSensitivity := tspath.CaseInsensitive
	fileName := tspath.RootedFilePath("/External/Dir/file.ts")
	var files collections.SyncMap[tspath.PathKey, tspath.RootedFilePath]
	files.Store(caseSensitivity.PathKey(tspath.RootedPath(fileName)), fileName)

	result := createResolutionLookupGlobMapper(
		tspath.RootedDirectoryPath("/workspace"),
		tspath.RootedDirectoryPath("/lib"),
		tspath.RootedDirectoryPath("/current"),
		caseSensitivity,
	)(&files)

	assert.DeepEqual(t, result.directoriesOutsideWorkspace, []tspath.RootedDirectoryPath{
		tspath.RootedDirectoryPath("/External/Dir"),
	})
	watcher := newRecursiveDirectoryWatcher(result.directoriesOutsideWorkspace[0], lsproto.WatchKindCreate, true)
	assert.Equal(t, string(*watcher.GlobPattern.RelativePattern.BaseUri.URI), "file:///External/Dir")
}

func TestResolutionLookupWatcherPreservesNodeModulesSpelling(t *testing.T) {
	t.Parallel()

	caseSensitivity := tspath.CaseInsensitive
	fileName := tspath.RootedFilePath("/External/Node_Modules/pkg/index.d.ts")
	var files collections.SyncMap[tspath.PathKey, tspath.RootedFilePath]
	files.Store(caseSensitivity.PathKey(tspath.RootedPath(fileName)), fileName)

	result := createResolutionLookupGlobMapper(
		tspath.RootedDirectoryPath("/workspace"),
		tspath.RootedDirectoryPath("/lib"),
		tspath.RootedDirectoryPath("/current"),
		caseSensitivity,
	)(&files)

	assert.DeepEqual(t, result.patternsInsideWorkspace, []string{"/External/Node_Modules/**/*"})
}

func TestResolutionLookupWatcherPreservesIncludedDirectorySpelling(t *testing.T) {
	t.Parallel()

	caseSensitivity := tspath.CaseInsensitive
	var files collections.SyncMap[tspath.PathKey, tspath.RootedFilePath]
	for _, fileName := range []tspath.RootedFilePath{
		tspath.RootedFilePath("/Workspace/src/index.ts"),
		tspath.RootedFilePath("/Project/src/index.ts"),
		tspath.RootedFilePath("/Lib/lib.d.ts"),
	} {
		files.Store(caseSensitivity.PathKey(tspath.RootedPath(fileName)), fileName)
	}

	result := createResolutionLookupGlobMapper(
		tspath.RootedDirectoryPath("/Workspace"),
		tspath.RootedDirectoryPath("/Lib"),
		tspath.RootedDirectoryPath("/Project"),
		caseSensitivity,
	)(&files)

	assert.DeepEqual(t, result.patternsInsideWorkspace, []string{
		"/Workspace/**/*",
		"/Project/**/*",
		"/Lib/**/*",
	})
}

func TestResolutionLookupWatcherAggregatesUsingHostCaseSensitivity(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name            string
		caseSensitivity tspath.CaseSensitivity
	}{
		{"case sensitive", tspath.CaseSensitive},
		{"case insensitive", tspath.CaseInsensitive},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var files collections.SyncMap[tspath.PathKey, tspath.RootedFilePath]
			for _, fileName := range []tspath.RootedFilePath{
				"/External/Lib/src/a.ts",
				"/external/LIB/test/b.ts",
			} {
				files.Store(test.caseSensitivity.PathKey(tspath.RootedPath(fileName)), fileName)
			}

			result := createResolutionLookupGlobMapper(
				"/Workspace",
				"/Lib",
				"/Project",
				test.caseSensitivity,
			)(&files)

			if test.caseSensitivity == tspath.CaseSensitive {
				assert.DeepEqual(t, result.directoriesOutsideWorkspace, []tspath.RootedDirectoryPath{
					"/External/Lib/src",
					"/external/LIB/test",
				})
			} else {
				assert.Equal(t, len(result.directoriesOutsideWorkspace), 1)
				directory := result.directoriesOutsideWorkspace[0]
				assert.Assert(t, directory == "/External/Lib" || directory == "/external/LIB")
			}
		})
	}
}
