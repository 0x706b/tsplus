package neoscripttest

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/project"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/projecttestutil"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func TestProjectMatchesFreshProgram(t *testing.T) {
	t.Parallel()

	for _, enabled := range []string{"unset", "false", "true"} {
		t.Run(enabled, func(t *testing.T) {
			t.Parallel()
			testProjectMatchesFreshProgram(t, enabled)
		})
	}
}

func testProjectMatchesFreshProgram(t *testing.T, enabled string) {
	t.Helper()
	config := func(text string) string {
		if enabled == "unset" {
			return text
		}
		return strings.Replace(text, `"strict":true`, `"strict":true,"neoscriptEnabled":`+enabled, 1)
	}
	ctx := t.Context()
	files := map[string]any{
		"/src/tsconfig.json": config(`{"compilerOptions":{"strict":true,"target":"es2020","module":"commonjs","declaration":true,"outDir":"/out","types":[]}}`),
		"/src/lib.ts":        `export const value = 1;`,
		"/src/main.ts":       `import { value } from "./lib.js"; const unused = 1; export const result: number = value;`,
	}
	session, utils := projecttestutil.Setup(files)
	t.Cleanup(session.Close)
	session.DidOpenFile(ctx, "file:///src/main.ts", 1, files["/src/main.ts"].(string), lsproto.LanguageKindTypeScript)
	program := func(session *project.Session) *compiler.Program {
		t.Helper()
		ls, err := session.GetLanguageService(ctx, "file:///src/main.ts")
		if err != nil {
			t.Fatal(err)
		}
		return ls.GetProgram()
	}
	codes := func(p *compiler.Program) []int32 {
		var result []int32
		for _, d := range diagnostics(ctx, p) {
			result = append(result, d.Code())
		}
		slices.Sort(result)
		return result
	}
	requireNoDiagnostics(t, diagnostics(ctx, program(session)))
	for _, change := range []struct {
		name, path, text string
		want             []int32
	}{
		{"dependency type", "/src/lib.ts", `export const value = "wrong";`, []int32{2322}},
		{"restore dependency", "/src/lib.ts", `export const value = 2;`, nil},
		{"option only", "/src/tsconfig.json", `{"compilerOptions":{"strict":true,"noUnusedLocals":true,"target":"es2020","module":"commonjs","declaration":true,"outDir":"/out","types":[]}}`, []int32{6133}},
	} {
		// Changes are ordered stages against one session, not independent subtests.
		func(t *testing.T) {
			t.Helper()
			if change.path == "/src/tsconfig.json" {
				change.text = config(change.text)
			}
			files[change.path] = change.text
			if err := utils.FS().WriteFile(tspath.RootedFilePathFromNormalized(change.path), change.text); err != nil {
				t.Fatal(err)
			}
			session.DidChangeWatchedFiles(ctx, []*lsproto.FileEvent{{Uri: lsproto.DocumentUri("file://" + change.path), Type: lsproto.FileChangeTypeChanged}})
			reused := program(session)
			freshSession, _ := projecttestutil.Setup(maps.Clone(files))
			t.Cleanup(freshSession.Close)
			freshSession.DidOpenFile(ctx, "file:///src/main.ts", 1, files["/src/main.ts"].(string), lsproto.LanguageKindTypeScript)
			fresh := program(freshSession)
			if got := codes(reused); !slices.Equal(got, change.want) {
				t.Fatalf("diagnostics = %v, want %v", got, change.want)
			}
			if got, want := codes(reused), codes(fresh); !slices.Equal(got, want) {
				t.Fatalf("reused diagnostics = %v, fresh = %v", got, want)
			}
			if !maps.Equal(emit(t, reused), emit(t, fresh)) {
				t.Fatal("reused and fresh JavaScript/declarations differ")
			}
		}(t)
	}
}
