package api

import (
	"context"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/project"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/projecttestutil"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func hasAPIWatchInput(inputs []*NeoscriptWatchInputResponse, kind string, path tspath.RootedPath, exists *bool, recursive *bool) bool {
	for _, input := range inputs {
		if input.Kind != kind || input.Path != path {
			continue
		}
		if (input.Exists == nil) != (exists == nil) || (input.Exists != nil && *input.Exists != *exists) {
			continue
		}
		if (input.Recursive == nil) != (recursive == nil) || (input.Recursive != nil && *input.Recursive != *recursive) {
			continue
		}
		return true
	}
	return false
}

func TestGetNeoscriptWatchInputs(t *testing.T) {
	t.Parallel()

	t.Run("automatic type root membership and manifest probes", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"noLib":true,"types":["*"],"typeRoots":["../ext-types"]},"files":["main.ts"]}`,
			"/p/main.ts":       `export const x = 1;`,
			"/ext-types/.keep": "",
		}
		projectSession, utils := projecttestutil.SetupWithOptions(files, &project.SessionOptions{
			CurrentDirectory: "/p",
		})
		defer projectSession.Close()
		session := NewLSPSession(projectSession, nil)
		defer session.Close()

		created, err := session.handleCreateSnapshot(context.Background(), &CreateSnapshotParams{
			OpenProjects:   []DocumentIdentifier{{FileName: "/p/tsconfig.json"}},
			EnsurePrograms: &EnsurePrograms{All: true},
		})
		assert.NilError(t, err)
		assert.Assert(t, len(created.Projects) == 1)

		inputs, err := session.handleGetNeoscriptWatchInputs(context.Background(), &GetProjectDiagnosticsParams{
			Snapshot: created.Snapshot,
			Project:  created.Projects[0].Handle,
		})
		assert.NilError(t, err)
		assert.Assert(t, hasAPIWatchInput(inputs, "membership", "/ext-types", nil, new(false)), "expected nonrecursive membership for empty external typeRoot: %+v", inputs)

		// Add an ambient declaration package with package.json under the initially empty type root.
		assert.NilError(t, utils.FS().WriteFile("/ext-types/ambient/package.json", `{"name":"ambient","types":"index.d.ts"}`))
		assert.NilError(t, utils.FS().WriteFile("/ext-types/ambient/index.d.ts", `declare const AMBIENT_VALUE: number;`))
		updated, err := session.handleUpdateSnapshot(context.Background(), &UpdateSnapshotParams{
			Snapshot: created.Snapshot,
			Changes: &CreateSnapshotParams{
				EnsurePrograms: &EnsurePrograms{All: true},
				FileNotifications: &FileNotifications{
					Created: []DocumentIdentifier{
						{FileName: "/ext-types/ambient/package.json"},
						{FileName: "/ext-types/ambient/index.d.ts"},
					},
				},
			},
		})
		assert.NilError(t, err)
		after, err := session.handleGetNeoscriptWatchInputs(context.Background(), &GetProjectDiagnosticsParams{
			Snapshot: updated.Snapshot,
			Project:  updated.Projects[0].Handle,
		})
		assert.NilError(t, err)
		assert.Assert(t, hasAPIWatchInput(after, "membership", "/ext-types", nil, new(false)))
		assert.Assert(t, hasAPIWatchInput(after, "file", "/ext-types/ambient/package.json", new(true), nil), "expected package.json manifest probe: %+v", after)
		assert.Assert(t, hasAPIWatchInput(after, "file", "/ext-types/ambient/index.d.ts", new(true), nil), "expected ambient declaration file: %+v", after)
	})

	t.Run("stable detached records without content hashes or context", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"noLib":true,"neoscriptEnabled":true,"neoscriptConfig":"./missing-maps.data"},"files":["main.ts","missing.ts"]}`,
			"/p/main.ts":       `export const secretContent = "do-not-leak";`,
		}
		projectSession, _ := projecttestutil.SetupWithOptions(files, &project.SessionOptions{
			CurrentDirectory: "/p",
		})
		defer projectSession.Close()
		session := NewLSPSession(projectSession, nil)
		defer session.Close()

		created, err := session.handleCreateSnapshot(context.Background(), &CreateSnapshotParams{
			OpenProjects:   []DocumentIdentifier{{FileName: "/p/tsconfig.json"}},
			EnsurePrograms: &EnsurePrograms{All: true},
		})
		assert.NilError(t, err)

		first, err := session.handleGetNeoscriptWatchInputs(context.Background(), &GetProjectDiagnosticsParams{
			Snapshot: created.Snapshot,
			Project:  created.Projects[0].Handle,
		})
		assert.NilError(t, err)
		second, err := session.handleGetNeoscriptWatchInputs(context.Background(), &GetProjectDiagnosticsParams{
			Snapshot: created.Snapshot,
			Project:  created.Projects[0].Handle,
		})
		assert.NilError(t, err)
		assert.DeepEqual(t, first, second)
		assert.Assert(t, hasAPIWatchInput(first, "file", "/p/missing.ts", new(false), nil))
		assert.Assert(t, hasAPIWatchInput(first, "file", "/p/missing-maps.data", new(false), nil))

		// Mutate returned slice and verify next call is unaffected.
		if first[0].Exists != nil {
			*first[0].Exists = !*first[0].Exists
		}
		third, err := session.handleGetNeoscriptWatchInputs(context.Background(), &GetProjectDiagnosticsParams{
			Snapshot: created.Snapshot,
			Project:  created.Projects[0].Handle,
		})
		assert.NilError(t, err)
		assert.DeepEqual(t, second, third)

		// Verify serialized JSON contains only allowed keys (no content, version, hash, context).
		raw, err := json.Marshal(second)
		assert.NilError(t, err)
		var decoded []map[string]any
		assert.NilError(t, json.Unmarshal(raw, &decoded))
		allowed := map[string]bool{"kind": true, "path": true, "exists": true, "target": true, "recursive": true}
		for _, item := range decoded {
			for k := range item {
				assert.Assert(t, allowed[k], "unexpected field %q in watch input JSON: %v", k, item)
			}
		}
	})

	t.Run("invalid and released handles return errors", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"noLib":true},"files":["main.ts"]}`,
			"/p/main.ts":       `export const x = 1;`,
		}
		projectSession, _ := projecttestutil.SetupWithOptions(files, &project.SessionOptions{
			CurrentDirectory: "/p",
		})
		defer projectSession.Close()
		projectSession.DidOpenFile(context.Background(), "file:///p/main.ts", 1, files["/p/main.ts"].(string), lsproto.LanguageKindTypeScript)
		session := NewLSPSession(projectSession, nil)
		defer session.Close()

		created, err := session.handleCreateSnapshot(context.Background(), &CreateSnapshotParams{
			OpenProjects:   []DocumentIdentifier{{FileName: "/p/tsconfig.json"}},
			EnsurePrograms: &EnsurePrograms{All: true},
		})
		assert.NilError(t, err)

		// Invalid snapshot handle.
		_, err = session.handleGetNeoscriptWatchInputs(context.Background(), &GetProjectDiagnosticsParams{
			Snapshot: SnapshotID(999999),
			Project:  created.Projects[0].Handle,
		})
		assert.Assert(t, err != nil)

		// Invalid project handle.
		_, err = session.handleGetNeoscriptWatchInputs(context.Background(), &GetProjectDiagnosticsParams{
			Snapshot: created.Snapshot,
			Project:  project.Handle(999999),
		})
		assert.Assert(t, err != nil)

		// Release snapshot and verify subsequent request fails.
		_, err = session.handleRelease(context.Background(), &ReleaseParams{
			Snapshot: created.Snapshot,
		})
		assert.NilError(t, err)
		_, err = session.handleGetNeoscriptWatchInputs(context.Background(), &GetProjectDiagnosticsParams{
			Snapshot: created.Snapshot,
			Project:  created.Projects[0].Handle,
		})
		assert.Assert(t, err != nil)
	})
}

func TestGetJavaScriptEmitDiagnosticsAPI(t *testing.T) {
	t.Parallel()

	files := map[string]any{
		"/p/tsconfig.json": `{"compilerOptions":{"target":"es2015","noEmit":true,"strict":false},"files":["collision.ts","good.ts","bad.ts"]}`,
		"/p/collision.ts": `function test() {
    let WeakMap;
    let WeakSet;
    class C {
        #x;
    }
}`,
		"/p/good.ts": `export const ok: number = 1;`,
		"/p/bad.ts":  `export const bad: number = "nope";`,
	}
	projectSession, _ := projecttestutil.SetupWithOptions(files, &project.SessionOptions{
		CurrentDirectory:   "/p",
		DefaultLibraryPath: bundled.LibPath(),
	})
	defer projectSession.Close()
	session := NewLSPSession(projectSession, nil)
	defer session.Close()

	created, err := session.handleCreateSnapshot(context.Background(), &CreateSnapshotParams{
		OpenProjects:   []DocumentIdentifier{{FileName: "/p/tsconfig.json"}},
		EnsurePrograms: &EnsurePrograms{All: true},
	})
	assert.NilError(t, err)
	proj := created.Projects[0].Handle

	// TS18027 is reported even with noEmit: true.
	collisionDiags, err := session.handleGetJavaScriptEmitDiagnostics(context.Background(), &GetJavaScriptEmitDiagnosticsParams{
		Snapshot: created.Snapshot,
		Project:  proj,
		File:     DocumentIdentifier{FileName: "/p/collision.ts"},
	})
	assert.NilError(t, err)
	var found18027 bool
	for _, d := range collisionDiags {
		if d.Code == 18027 {
			found18027 = true
		}
	}
	assert.Assert(t, found18027, "expected TS18027 in API response, got %+v", collisionDiags)

	// Unrelated bad.ts does not produce errors for good.ts.
	goodDiags, err := session.handleGetJavaScriptEmitDiagnostics(context.Background(), &GetJavaScriptEmitDiagnosticsParams{
		Snapshot: created.Snapshot,
		Project:  proj,
		File:     DocumentIdentifier{FileName: "/p/good.ts"},
	})
	assert.NilError(t, err)
	assert.Equal(t, len(goodDiags), 0, "expected no diagnostics for good.ts, got %+v", goodDiags)

	// Unknown file returns an error.
	_, err = session.handleGetJavaScriptEmitDiagnostics(context.Background(), &GetJavaScriptEmitDiagnosticsParams{
		Snapshot: created.Snapshot,
		Project:  proj,
		File:     DocumentIdentifier{FileName: "/p/missing.ts"},
	})
	assert.Assert(t, err != nil)

	// Invalid snapshot and project handles return errors.
	_, err = session.handleGetJavaScriptEmitDiagnostics(context.Background(), &GetJavaScriptEmitDiagnosticsParams{
		Snapshot: SnapshotID(999999),
		Project:  proj,
		File:     DocumentIdentifier{FileName: "/p/good.ts"},
	})
	assert.Assert(t, err != nil)
	_, err = session.handleGetJavaScriptEmitDiagnostics(context.Background(), &GetJavaScriptEmitDiagnosticsParams{
		Snapshot: created.Snapshot,
		Project:  project.Handle(999999),
		File:     DocumentIdentifier{FileName: "/p/good.ts"},
	})
	assert.Assert(t, err != nil)

	// Released snapshot returns an error.
	_, err = session.handleRelease(context.Background(), &ReleaseParams{Snapshot: created.Snapshot})
	assert.NilError(t, err)
	_, err = session.handleGetJavaScriptEmitDiagnostics(context.Background(), &GetJavaScriptEmitDiagnosticsParams{
		Snapshot: created.Snapshot,
		Project:  proj,
		File:     DocumentIdentifier{FileName: "/p/good.ts"},
	})
	assert.Assert(t, err != nil)
}
