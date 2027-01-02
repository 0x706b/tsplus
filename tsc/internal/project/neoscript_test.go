package project

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/ls"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
	"gotest.tools/v3/assert"
)

const (
	neoscriptProjectConfig = `{"compilerOptions":{"neoscriptEnabled":true,"singleThreaded":false,"strict":true,"target":"es2020","module":"esnext","moduleResolution":"bundler","declaration":true},"files":["main.ts","model.ts","extensions.ts"]}`
	neoscriptProjectModel  = `/** @@ type Box */
export interface Box { readonly value: number }
`
)

const neoscriptProjectExtension = `/** @@ fluent Box read 2 */
export function read(self: import("./model").Box): "first" { return "first"; }
`

const neoscriptProjectAllExtensions = `/** @@ getter Box read */
export function read(self: import("./model").Box): number { return self.value; }
/** @@ static Box answer */
export function answer(): "static" { return "static"; }
/** @@ fluent Box __call */
export function call(self: import("./model").Box, n: number): number { return self.value + n; }
/** @@ index Box */
export function index(self: import("./model").Box, n: number): number { return self.value + n; }
/** @@ operator Box + */
export function plus(self: import("./model").Box, other: import("./model").Box): number { return self.value + other.value; }
/** @@ pipeable Box add */
export function add(n: number): (self: import("./model").Box) => number { return self => self.value + n; }
/** @@ unify Left */
export function unify<T extends import("./model").Left | import("./model").Right>(self: T): {unified:T} { return {unified:self}; }
`

const neoscriptProjectMacros = `/** @@ type Effect */
export interface Effect<A> {run:()=>A}
export function box<A>(a:A):Effect<A> {return {run:()=>a}}
/** @@ fluent Effect map */
export function map<A,B>(self:Effect<A>,f:(a:A)=>B):Effect<B> {return {run:()=>f(self.run())}}
/** @@ fluent Effect flatMap */
export function flatMap<A,B>(self:Effect<A>,f:(a:A)=>Effect<B>):Effect<B> {return {run:()=>f(self.run()).run()}}
/** @@ macro identity */
export function identity<A>(a:A):A {return a}
/** @@ tailRec */
export function countdown(n:number):number {if(n===0)return n;return countdown(n-1)}
`

const neoscriptProjectMain = `import { Box } from "./model";
export const result = ({ value: 1 } as Box).read();
`

func newNeoscriptProjectSession(t *testing.T, files map[string]any, caches ...*ParseCache) (*Session, vfs.FS) {
	t.Helper()
	fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
	var cache *ParseCache
	if len(caches) != 0 {
		cache = caches[0]
	}
	s := NewSession(&SessionInit{BackgroundCtx: context.Background(), FS: fs, ParseCache: cache, Options: &SessionOptions{
		CurrentDirectory: "/p", DefaultLibraryPath: bundled.LibPath(), PositionEncoding: lsproto.PositionEncodingKindUTF8,
		CheckerPoolOptions: CheckerPoolOptions{MaxCheckers: 4}, DebounceDelay: time.Hour,
	}})
	t.Cleanup(s.Close)
	s.DidOpenFile(t.Context(), "file:///p/main.ts", 1, files["/p/main.ts"].(string), lsproto.LanguageKindTypeScript)
	return s, fs
}

func neoscriptProjectService(t *testing.T, s *Session) *ls.LanguageService {
	t.Helper()
	service, err := s.GetLanguageService(t.Context(), "file:///p/main.ts")
	assert.NilError(t, err)
	return service
}

func TestNeoscriptDirectoryProbesDoNotBecomeFileWatches(t *testing.T) {
	t.Parallel()

	files := map[string]any{
		"/p/tsconfig.json":                     `{"compilerOptions":{"noLib":true,"module":"nodenext","neoscriptEnabled":true},"files":["main.ts"]}`,
		"/p/main.ts":                           `import { foo } from "mylib";`,
		"/p/node_modules/mylib":                vfstest.Symlink("/home/projects/mylib"),
		"/home/projects/mylib/package.json":    `{"name":"mylib","main":"dist/index.js"}`,
		"/home/projects/mylib/dist/index.d.ts": `export declare function foo(): number;`,
	}
	session, _ := newNeoscriptProjectSession(t, files)
	neoscriptProjectService(t, session)
	project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
	path := tspath.RootedPath("/home/projects/mylib/dist/node_modules")
	var probed bool
	for _, input := range project.neoscriptInputs {
		if input.Kind == "directory" && input.Path == path {
			probed = true
			break
		}
	}
	assert.Assert(t, probed, "expected a directory probe beside the resolved declaration")
	assert.Assert(t, !project.host.sourceFS.SeenFile(tspath.CaseSensitive.PathKey(path)), "directory probes must not enter the file-only resolution watch set")
	assert.Assert(t, project.host.sourceFS.SeenFile("/home/projects/mylib/dist/index.d.ts"), "resolved declarations must remain in the resolution watch set")
}

type neoscriptProjectObservation struct {
	Diagnostics []string
	Output      map[string]string
	Hover       string
}

func observeNeoscriptProject(t *testing.T, service *ls.LanguageService) neoscriptProjectObservation {
	t.Helper()
	p := service.GetProgram()
	assert.Assert(t, !p.SingleThreaded(), "fixture must exercise the multi-checker lifecycle")
	assert.Assert(t, len(p.GetSourceFiles()) >= 2)
	file := p.GetSourceFile("/p/main.ts")
	first, releaseFirst := p.GetTypeCheckerForFile(t.Context(), file)
	second, releaseSecond := p.GetTypeCheckerForFile(t.Context(), p.GetSourceFile("/p/model.ts"))
	assert.Assert(t, first != second, "simultaneous requests must use distinct checkers")
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	_, canceledError := first.PrepareNeoscriptEmit(canceled, file, neoscript.EmitJavaScript)
	assert.Equal(t, canceledError, context.Canceled)
	releaseSecond()
	releaseFirst()
	// Query before diagnostics, so editor preparation cannot depend on a check.
	position := strings.Index(file.Text(), "result")
	line := strings.Count(file.Text()[:position], "\n")
	character := position - strings.LastIndex(file.Text()[:position], "\n") - 1
	hover, err := service.ProvideHover(t.Context(), &lsproto.HoverParams{
		TextDocument: lsproto.TextDocumentIdentifier{Uri: "file:///p/main.ts"}, Position: lsproto.Position{Line: uint32(line), Character: uint32(character)},
	})
	assert.NilError(t, err)
	encoded, err := json.Marshal(hover)
	assert.NilError(t, err)
	observation := neoscriptProjectObservation{Output: map[string]string{}, Hover: string(encoded)}
	var diagnostics []*ast.Diagnostic
	diagnostics = append(diagnostics, p.GetProgramDiagnostics()...)
	diagnostics = append(diagnostics, p.GetSyntacticDiagnostics(t.Context(), nil)...)
	diagnostics = append(diagnostics, p.GetSemanticDiagnostics(t.Context(), nil)...)
	var mu sync.Mutex
	emit := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(path tspath.RootedFilePath, text string, _ *compiler.WriteFileData) error {
		mu.Lock()
		defer mu.Unlock()
		observation.Output[path.AsString()] = text
		return nil
	}})
	diagnostics = append(diagnostics, emit.Diagnostics...)
	for _, diagnostic := range diagnostics {
		observation.Diagnostics = append(observation.Diagnostics, diagnostic.String())
	}
	slices.Sort(observation.Diagnostics)
	return observation
}

func TestNeoscriptProjectMutationsMatchFresh(t *testing.T) {
	t.Parallel()
	type mutation struct {
		path, text string
		remove     bool
	}
	for _, test := range []struct {
		name      string
		files     map[string]any
		mutations []mutation
	}{
		{name: "new family and priorities", mutations: []mutation{
			{"/p/extensions.ts", neoscriptProjectExtension, false},
			{"/p/extensions.ts", neoscriptProjectExtension + `/** @@ fluent Box read 0 */
export function preferred(self: import("./model").Box): "second" { return "second"; }`, false},
			{"/p/extensions.ts", "export {};", false},
		}},
		{name: "all extension families", files: map[string]any{
			"/p/model.ts": neoscriptProjectModel + `/** @@ type Left */
export interface Left { kind: "left" }
export interface Right { kind: "right" }`,
			"/p/main.ts": `import {Box,Left,Right} from "./model";
declare const box:Box,left:Left,right:Right;
export const result = [box.read,box.answer(),box(2),box[0],box+box,box.add(2),Math.random()?left:right];`,
		}, mutations: []mutation{
			{"/p/extensions.ts", neoscriptProjectAllExtensions, false},
			{"/p/extensions.ts", strings.ReplaceAll(neoscriptProjectAllExtensions, "@@", "ordinary"), false},
			{"/p/extensions.ts", neoscriptProjectAllExtensions, false},
		}},
		{name: "macro Do and tail recursion annotations", files: map[string]any{
			"/p/main.ts": `import {box,identity,countdown} from "./extensions";
export const result = [identity(1), Do($=>{const a=$(box(1));return a+1}), countdown(3)];`,
		}, mutations: []mutation{
			{"/p/extensions.ts", neoscriptProjectMacros, false},
			{"/p/extensions.ts", strings.ReplaceAll(neoscriptProjectMacros, "@@", "ordinary"), false},
			{"/p/extensions.ts", neoscriptProjectMacros, false},
		}},
		{name: "external metadata creation deletion", files: map[string]any{
			"/p/tsconfig.json": strings.Replace(neoscriptProjectConfig, `"strict":true`, `"strict":true,"neoscriptTypes":["../shared/types.data"]`, 1),
			"/p/model.ts":      "export interface Box { readonly value: number }",
			"/p/extensions.ts": `export function read(self: import("./model").Box): "external" { return "external"; }`,
		}, mutations: []mutation{
			{"/shared/types.data", `{"../p/model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"Box"}]}],"../p/extensions":[{"definitionName":"read","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"Box","name":"read"}]}]}`, false},
			{"/shared/types.data", "{}", false},
			{"/shared/types.data", "", true},
		}},
		{name: "maps and inherited options", files: map[string]any{
			"/p/tsconfig.json": strings.Replace(neoscriptProjectConfig, `"compilerOptions":`, `"extends":"../base.json","compilerOptions":`, 1),
			"/base.json":       `{"compilerOptions":{"neoscriptConfig":"../shared/maps.data"}}`,
			"/p/extensions.ts": `/** @@ fluent Box read */
export function read(self: import("./model").Box, __neoscriptTrace?: string): string { return __neoscriptTrace!; }`,
			"/shared/maps.data": `{"importMap":{"^/p/extensions.ts$":"./extensions"},"traceMap":{"^/p/main.ts$":"before"}}`,
		}, mutations: []mutation{
			{"/shared/maps.data", `{"importMap":{"^/p/extensions.ts$":"changed-module"},"traceMap":{"^/p/main.ts$":"after"}}`, false},
			{"/base.json", `{"compilerOptions":{"neoscriptConfig":"../shared/new-map.data"}}`, false},
			{"/shared/new-map.data", `{"importMap":{"^/p/extensions.ts$":"./extensions"}}`, false},
			{"/p/tsconfig.json", strings.Replace(neoscriptProjectConfig, `"neoscriptEnabled":true`, `"neoscriptEnabled":false`, 1), false},
			{"/p/tsconfig.json", neoscriptProjectConfig, false},
		}},
		{name: "symlinked map physical events", files: map[string]any{
			"/p/tsconfig.json":  strings.Replace(neoscriptProjectConfig, `"strict":true`, `"strict":true,"neoscriptConfig":"./maps.data"`, 1),
			"/p/maps.data":      vfstest.Symlink("/shared/maps.data"),
			"/shared/maps.data": `{"importMap":{"^/p/extensions.ts$":"before-module"}}`,
			"/p/extensions.ts":  neoscriptProjectExtension,
		}, mutations: []mutation{
			{"/shared/maps.data", `{"importMap":{"^/p/extensions.ts$":"after-module"}}`, false},
			{"/shared", "", true},
			{"/shared/maps.data", `{"importMap":{"^/p/extensions.ts$":"recreated-module"}}`, false},
		}},
		{name: "initially missing map under directory symlink", files: map[string]any{
			"/p/tsconfig.json": strings.Replace(neoscriptProjectConfig, `"strict":true`, `"strict":true,"neoscriptConfig":"./link/nested/maps.data"`, 1),
			"/p/link":          vfstest.Symlink("/shared"),
			"/shared/keep":     "",
			"/p/extensions.ts": neoscriptProjectExtension,
		}, mutations: []mutation{
			{"/shared/nested/maps.data", `{"importMap":{"^/p/extensions.ts$":"created-module"}}`, false},
			{"/shared/nested/maps.data", "", true},
			{"/shared/nested/maps.data", `{"importMap":{"^/p/extensions.ts$":"recreated-module"}}`, false},
		}},
		{name: "package metadata discovery", files: map[string]any{
			"/p/main.ts": `import { Box } from "pkg";
export const result = ({value: 1} as Box).read();`,
			"/p/node_modules/pkg/package.json":     `{"types":"index.d.ts"}`,
			"/p/node_modules/pkg/index.d.ts":       `export interface Box { readonly value: number } export function read(self: Box): "pkg";`,
			"/p/node_modules/pkg/annotations.data": `{"pkg":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"Pkg"}]},{"definitionName":"read","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"Pkg","name":"read"}]}]}`,
		}, mutations: []mutation{
			{"/p/node_modules/pkg/package.json", `{"types":"index.d.ts","neoscriptTypes":"annotations.data"}`, false},
			{"/p/node_modules/pkg/annotations.data", "{}", false},
			{"/p/node_modules/pkg/package.json", `{"types":"index.d.ts"}`, false},
		}},
		{name: "failed scoped discovery creation", files: map[string]any{
			"/p/main.ts": `import { Box } from "pkg";
export const result = ({value: 1} as Box).read();`,
			"/p/node_modules/pkg/package.json": `{"types":"index.d.ts"}`,
			"/p/node_modules/pkg/index.d.ts":   `export interface Box { readonly value: number } export function read(self: Box): "scoped";`,
		}, mutations: []mutation{
			{"/p/node_modules/@neoscript-types/pkg/package.json", `{"main":"index.json"}`, false},
			{"/p/node_modules/@neoscript-types/pkg/index.json", `{"pkg":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"Pkg"}]},{"definitionName":"read","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"Pkg","name":"read"}]}]}`, false},
			{"/p/node_modules/@neoscript-types", "", true},
		}},
		{name: "derivation rules", files: map[string]any{
			"/p/main.ts": `import { need } from "./model"; export const result = need();`,
			"/p/model.ts": `/** @@ type Evidence
 * @@ derive nominal */
export interface Evidence<A> { value: A }
export function need(/** @@ auto */ e: Evidence<"rule">) { return e.value; }`,
		}, mutations: []mutation{
			{"/p/extensions.ts", `/** @@ derive Evidence<_> 2 */
export function rule<A>(...args: []): import("./model").Evidence<A> { return null as any; }`, false},
			{"/p/extensions.ts", `/** @@ derive Evidence<_> 0 */
export function preferred<A>(...args: []): import("./model").Evidence<A> { return null as any; }
/** @@ derive Evidence<_> 2 */
export function rule<A>(...args: []): import("./model").Evidence<A> { return null as any; }`, false},
			{"/p/extensions.ts", "export {};", false},
		}},
		{name: "project reference source registration", files: map[string]any{
			"/p/tsconfig.json":   strings.Replace(neoscriptProjectConfig, `"files":`, `"references":[{"path":"../lib"}],"files":`, 1),
			"/p/main.ts":         `import { Box } from "../lib/model"; export const result = ({value: 1} as Box).read();`,
			"/lib/tsconfig.json": `{"compilerOptions":{"composite":true,"declaration":true},"files":["model.ts"]}`,
			"/lib/model.ts":      neoscriptProjectModel,
		}, mutations: []mutation{
			{"/lib/model.ts", neoscriptProjectModel + `/** @@ fluent Box read
 * @@ location "../lib/model" */
export function read(self: Box): "referenced" { return "referenced"; }`, false},
			{"/lib/model.ts", neoscriptProjectModel, false},
		}},
		{name: "implicit and global registration", files: map[string]any{
			"/p/main.ts": `import { need } from "./model";
export const result = [need(), Magic];`,
			"/p/model.ts": `export interface Evidence { value: "one" | "two" }
export function need(/** @@ auto */ e: Evidence) { return e.value; }`,
			"/p/node_modules/pkg/index.d.ts": `export const value: "global";`,
		}, mutations: []mutation{
			{"/p/extensions.ts", `/** @@ implicit */
export const evidence: import("./model").Evidence = {value:"one"};
/** @@ global */
import { value as Magic } from "pkg";`, false},
			{"/p/extensions.ts", `/** @@ implicit */
export const earlier: import("./model").Evidence = {value:"two"};
/** @@ implicit */
export const evidence: import("./model").Evidence = {value:"one"};`, false},
			{"/p/extensions.ts", "export {};", false},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]any{
				"/p/tsconfig.json": strings.Replace(neoscriptProjectConfig, `"strict":true`, `"strict":true,"neoscriptConfig":"./maps.data"`, 1),
				"/p/maps.data":     `{"importMap":{"^/p/(.*)\\.ts$":"./$1"}}`,
				"/p/main.ts":       neoscriptProjectMain, "/p/model.ts": neoscriptProjectModel, "/p/extensions.ts": "export {};",
			}
			maps.Copy(files, test.files)
			session, fs := newNeoscriptProjectSession(t, files)
			service := neoscriptProjectService(t, session)
			observeNeoscriptProject(t, service)
			for index, change := range test.mutations {
				t.Run(strconv.Itoa(index), func(t *testing.T) {
					oldSnapshot := session.Snapshot()
					oldSnapshot.ref()
					defer oldSnapshot.Deref()
					oldProgram := service.GetProgram()
					oldMain := oldProgram.GetSourceFile("/p/main.ts")
					// Keep an old checker leased through replacement and parallel emit.
					oldChecker, release := oldProgram.GetTypeCheckerForFile(t.Context(), oldMain)
					defer release()
					kind := lsproto.FileChangeTypeChanged
					if change.remove {
						delete(files, change.path)
						for path := range files {
							if strings.HasPrefix(path, change.path+"/") {
								delete(files, path)
							}
						}
						assert.NilError(t, fs.Remove(tspath.RootedPathFromNormalized(change.path)))
						kind = lsproto.FileChangeTypeDeleted
					} else {
						if !fs.FileExists(tspath.RootedFilePathFromNormalized(change.path)) {
							kind = lsproto.FileChangeTypeCreated
						}
						files[change.path] = change.text
						assert.NilError(t, fs.WriteFile(tspath.RootedFilePathFromNormalized(change.path), change.text))
					}
					session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{{Uri: lsproto.DocumentUri("file://" + change.path), Type: kind}})
					service = neoscriptProjectService(t, session)
					assert.Assert(t, service.GetProgram() != oldProgram, "input event must replace the program")
					assert.Equal(t, service.GetProgram().GetSourceFile("/p/main.ts"), oldMain, "unchanged source should reuse its parse")
					got := observeNeoscriptProject(t, service)
					if index == 0 {
						switch test.name {
						case "macro Do and tail recursion annotations":
							assert.Equal(t, len(got.Diagnostics), 0)
							assert.Assert(t, strings.Contains(got.Output["/p/extensions.js"], "while (true)"), got.Output["/p/extensions.js"])
						case "all extension families":
							assert.Equal(t, len(got.Diagnostics), 0)
							assert.Assert(t, strings.Contains(got.Output["/p/main.js"], ".plus("), got.Output["/p/main.js"])
						case "new family and priorities":
							assert.Assert(t, strings.Contains(got.Hover, "first"), got.Hover)
							assert.Equal(t, len(got.Diagnostics), 0)
						case "external metadata creation deletion":
							assert.Assert(t, strings.Contains(got.Hover, "external"), got.Hover)
							assert.Equal(t, len(got.Diagnostics), 0)
						case "maps and inherited options":
							assert.Assert(t, strings.Contains(got.Output["/p/main.js"], "changed-module") && strings.Contains(got.Output["/p/main.js"], "after"))
						case "symlinked map physical events":
							assert.Assert(t, strings.Contains(got.Output["/p/main.js"], "after-module"))
						case "initially missing map under directory symlink":
							assert.Assert(t, strings.Contains(got.Output["/p/main.js"], "created-module"), got.Output["/p/main.js"])
						case "derivation rules":
							assert.Assert(t, strings.Contains(got.Output["/p/main.js"], ".rule("), got.Output["/p/main.js"])
							assert.Equal(t, len(got.Diagnostics), 0)
						case "implicit and global registration":
							assert.Assert(t, strings.Contains(got.Output["/p/main.js"], ".value") && strings.Contains(got.Output["/p/main.js"], ".evidence"))
							assert.Equal(t, len(got.Diagnostics), 0)
						}
					}
					fresh, _ := newNeoscriptProjectSession(t, maps.Clone(files))
					want := observeNeoscriptProject(t, neoscriptProjectService(t, fresh))
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("reused state differs from fresh\ngot: %+v\nwant: %+v", got, want)
					}
					assert.Assert(t, oldChecker != nil)
					pool := oldProgram.GetCheckerPool().(*checkerPool)
					assert.Assert(t, pool.discarded, "replaced checker pool must be discarded")
				})
			}
		})
	}
}

func TestNeoscriptDependencyPathMatching(t *testing.T) {
	t.Parallel()

	inputs := []compiler.NeoscriptInput{
		{Kind: "read", Path: "/shared/metadata.data", Exists: true},
		{Kind: "directory", Path: "/p/node_modules/@neoscript-types/pkg", Exists: false},
		{Kind: "directory", Path: "/p", Exists: true},
	}
	for path, want := range map[tspath.PathKey]bool{
		"/shared/metadata.data": true, "/shared": true, "/shared/unrelated.data": false,
		"/p/node_modules/@neoscript-types/pkg/index.json": true, "/p/unrelated.data": false,
	} {
		assert.Equal(t, compiler.NeoscriptInputAffectsPath(inputs, path, tspath.CaseSensitive), want, string(path))
	}
	assert.Assert(t, compiler.NeoscriptInputAffectsPath(inputs, tspath.CaseInsensitive.PathKey("/SHARED/METADATA.DATA"), tspath.CaseInsensitive))
}

func hasWatchInput(inputs []NeoscriptWatchInput, want NeoscriptWatchInput) bool {
	for _, input := range inputs {
		if input.Kind != want.Kind || input.Path != want.Path || input.Target != want.Target {
			continue
		}
		if (input.Exists == nil) != (want.Exists == nil) || (input.Exists != nil && *input.Exists != *want.Exists) {
			continue
		}
		if (input.Recursive == nil) != (want.Recursive == nil) || (input.Recursive != nil && *input.Recursive != *want.Recursive) {
			continue
		}
		return true
	}
	return false
}

func TestNeoscriptWatchInputsProjection(t *testing.T) {
	t.Parallel()

	t.Run("probes, membership, missing literal, extends, and pathless options", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/base.json":       `{"compilerOptions":{"noLib":true,"module":"esnext","moduleResolution":"bundler"}}`,
			"/p/tsconfig.json": `{"extends":"../base.json","compilerOptions":{"neoscriptEnabled":true,"neoscriptConfig":"./missing-maps.data","neoscriptTypes":["./missing-types.data"]},"files":["main.ts","missing.ts"],"include":["src/**/*","flat/*"]}`,
			"/p/main.ts":       `export const x = 1;`,
			"/p/src/a.ts":      `export const a = 1;`,
			"/p/flat/b.ts":     `export const b = 2;`,
		}
		session, _ := newNeoscriptProjectSession(t, files)
		neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		got := project.NeoscriptWatchInputs()

		// Pathless options record must never be emitted.
		for _, item := range got {
			assert.Assert(t, item.Path != "", "watch input must have a path: %+v", item)
			assert.Assert(t, item.Kind == "file" || item.Kind == "directory" || item.Kind == "alias" || item.Kind == "membership", "unexpected kind: %+v", item)
		}

		// Config and extended config.
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/p/tsconfig.json", Exists: new(true)}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/base.json", Exists: new(true)}))

		// Failed neoscript probes.
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/p/missing-maps.data", Exists: new(false)}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/p/missing-types.data", Exists: new(false)}))

		// Existing and missing literal files.
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/p/main.ts", Exists: new(true)}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/p/missing.ts", Exists: new(false)}))

		// Recursive and non-recursive wildcard membership scopes.
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "membership", Path: "/p/src", Recursive: new(true)}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "membership", Path: "/p/flat", Recursive: new(false)}))

		// Verify stable ordering and detached slice/pointers.
		again := project.NeoscriptWatchInputs()
		assert.DeepEqual(t, got, again)
		*got[0].Exists = !*got[0].Exists
		assert.Assert(t, *again[0].Exists != *got[0].Exists, "returned pointers must be detached")
	})

	t.Run("disabled neoscript still projects config, membership, and sources", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"noLib":true,"neoscriptEnabled":false},"files":["main.ts","missing.ts"],"include":["src/**/*"]}`,
			"/p/main.ts":       `export const x = 1;`,
			"/p/src/a.ts":      `export const a = 1;`,
		}
		session, _ := newNeoscriptProjectSession(t, files)
		neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		got := project.NeoscriptWatchInputs()

		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/p/tsconfig.json", Exists: new(true)}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/p/main.ts", Exists: new(true)}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/p/missing.ts", Exists: new(false)}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "membership", Path: "/p/src", Recursive: new(true)}))
	})

	t.Run("symlink alias retained across target deletion and recreation", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json":  `{"compilerOptions":{"noLib":true,"neoscriptEnabled":true,"neoscriptConfig":"./maps.data"},"files":["main.ts"]}`,
			"/p/main.ts":        `export const x = 1;`,
			"/p/maps.data":      vfstest.Symlink("/shared/maps.data"),
			"/shared/maps.data": `{"importMap":{"^/p/(.*)\\.ts$":"./$1"}}`,
		}
		session, fs := newNeoscriptProjectSession(t, files)
		neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		before := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(before, NeoscriptWatchInput{Kind: "alias", Path: "/p/maps.data", Target: "/shared/maps.data"}))
		assert.Assert(t, hasWatchInput(before, NeoscriptWatchInput{Kind: "file", Path: "/p/maps.data", Exists: new(true)}))
		assert.Assert(t, hasWatchInput(before, NeoscriptWatchInput{Kind: "file", Path: "/shared/maps.data", Exists: new(true)}))

		// Delete target: alias and missing target must survive via RetainNeoscriptInputAliases.
		assert.NilError(t, fs.Remove("/shared/maps.data"))
		session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{{Uri: "file:///shared/maps.data", Type: lsproto.FileChangeTypeDeleted}})
		neoscriptProjectService(t, session)
		project = session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		absent := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(absent, NeoscriptWatchInput{Kind: "alias", Path: "/p/maps.data", Target: "/shared/maps.data"}), "dangling alias must survive target deletion: %+v", absent)
		assert.Assert(t, hasWatchInput(absent, NeoscriptWatchInput{Kind: "file", Path: "/p/maps.data", Exists: new(false)}), "logical symlink should be marked missing: %+v", absent)
		assert.Assert(t, hasWatchInput(absent, NeoscriptWatchInput{Kind: "file", Path: "/shared/maps.data", Exists: new(false)}), "deleted target should be marked missing: %+v", absent)

		// Recreate target: alias and both file records return with exists: true.
		assert.NilError(t, fs.WriteFile("/shared/maps.data", `{"importMap":{"^/p/(.*)\\.ts$":"./$1"}}`))
		session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{{Uri: "file:///shared/maps.data", Type: lsproto.FileChangeTypeCreated}})
		neoscriptProjectService(t, session)
		project = session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		after := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(after, NeoscriptWatchInput{Kind: "alias", Path: "/p/maps.data", Target: "/shared/maps.data"}))
		assert.Assert(t, hasWatchInput(after, NeoscriptWatchInput{Kind: "file", Path: "/p/maps.data", Exists: new(true)}))
		assert.Assert(t, hasWatchInput(after, NeoscriptWatchInput{Kind: "file", Path: "/shared/maps.data", Exists: new(true)}))
	})

	t.Run("symlinked config and source aliases", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json":      vfstest.Symlink("/shared/tsconfig.json"),
			"/shared/tsconfig.json": `{"compilerOptions":{"noLib":true,"neoscriptEnabled":true},"files":["/p/main.ts"]}`,
			"/p/main.ts":            vfstest.Symlink("/shared/main.ts"),
			"/shared/main.ts":       `export const x = 1;`,
		}
		fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
		session := NewSession(&SessionInit{BackgroundCtx: context.Background(), FS: fs, Options: &SessionOptions{
			CurrentDirectory: "/p", DefaultLibraryPath: bundled.LibPath(), PositionEncoding: lsproto.PositionEncodingKindUTF8,
			CheckerPoolOptions: CheckerPoolOptions{MaxCheckers: 4}, DebounceDelay: time.Hour,
		}})
		t.Cleanup(session.Close)
		session.DidOpenFile(t.Context(), "file:///p/main.ts", 1, `export const x = 1;`, lsproto.LanguageKindTypeScript)
		neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		got := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "alias", Path: "/p/tsconfig.json", Target: "/shared/tsconfig.json"}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/shared/tsconfig.json", Exists: new(true)}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "alias", Path: "/p/main.ts", Target: "/shared/main.ts"}))
		assert.Assert(t, hasWatchInput(got, NeoscriptWatchInput{Kind: "file", Path: "/shared/main.ts", Exists: new(true)}))
	})
}

func TestNeoscriptResolutionInputsAndRecovery(t *testing.T) {
	t.Parallel()

	t.Run("missing type-only package installed without source edit", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"noLib":true,"module":"esnext","moduleResolution":"bundler","strict":true,"neoscriptEnabled":true},"files":["main.ts"]}`,
			"/p/main.ts":       `import type { Foo } from "missing-pkg"; export const x: Foo = 1;`,
		}
		session, fs := newNeoscriptProjectSession(t, files)
		service := neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		inputs := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(inputs, NeoscriptWatchInput{Kind: "directory", Path: "/p/node_modules", Exists: new(false)}) ||
			hasWatchInput(inputs, NeoscriptWatchInput{Kind: "file", Path: "/p/node_modules/missing-pkg/package.json", Exists: new(false)}) ||
			hasWatchInput(inputs, NeoscriptWatchInput{Kind: "directory", Path: "/p/node_modules/missing-pkg", Exists: new(false)}),
			"expected failed resolution probe for missing-pkg: %+v", inputs)
		// Initial semantic diagnostics should report cannot find module.
		diags := service.GetProgram().GetSemanticDiagnostics(t.Context(), service.GetProgram().GetSourceFile("/p/main.ts"))
		assert.Assert(t, len(diags) > 0, "expected diagnostic for missing type-only package")

		// Install package without editing main.ts.
		assert.NilError(t, fs.WriteFile("/p/node_modules/missing-pkg/package.json", `{"name":"missing-pkg","types":"index.d.ts"}`))
		assert.NilError(t, fs.WriteFile("/p/node_modules/missing-pkg/index.d.ts", `export type Foo = number;`))
		session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{
			{Uri: "file:///p/node_modules/missing-pkg/package.json", Type: lsproto.FileChangeTypeCreated},
			{Uri: "file:///p/node_modules/missing-pkg/index.d.ts", Type: lsproto.FileChangeTypeCreated},
		})
		service = neoscriptProjectService(t, session)
		diags = service.GetProgram().GetSemanticDiagnostics(t.Context(), service.GetProgram().GetSourceFile("/p/main.ts"))
		assert.Equal(t, len(diags), 0, "expected missing-pkg to resolve after install: %+v", diags)
		project = session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		after := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(after, NeoscriptWatchInput{Kind: "file", Path: "/p/node_modules/missing-pkg/package.json", Exists: new(true)}))
	})

	t.Run("package manifest change invalidates resolution", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json":                 `{"compilerOptions":{"noLib":true,"module":"esnext","moduleResolution":"bundler","strict":true,"neoscriptEnabled":true},"files":["main.ts"]}`,
			"/p/main.ts":                       `import type { Val } from "pkg"; export const x: Val = 1;`,
			"/p/node_modules/pkg/package.json": `{"name":"pkg","types":"a.d.ts"}`,
			"/p/node_modules/pkg/a.d.ts":       `export type Val = number;`,
			"/p/node_modules/pkg/b.d.ts":       `export type Val = string;`,
		}
		session, fs := newNeoscriptProjectSession(t, files)
		service := neoscriptProjectService(t, session)
		assert.Equal(t, len(service.GetProgram().GetSemanticDiagnostics(t.Context(), service.GetProgram().GetSourceFile("/p/main.ts"))), 0)

		assert.NilError(t, fs.WriteFile("/p/node_modules/pkg/package.json", `{"name":"pkg","types":"b.d.ts"}`))
		session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{
			{Uri: "file:///p/node_modules/pkg/package.json", Type: lsproto.FileChangeTypeChanged},
		})
		service = neoscriptProjectService(t, session)
		diags := service.GetProgram().GetSemanticDiagnostics(t.Context(), service.GetProgram().GetSourceFile("/p/main.ts"))
		assert.Assert(t, len(diags) > 0, "expected type error after manifest switched types to string")
	})

	t.Run("missing extended config and nested chain recovery", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"extends":"./a.json","compilerOptions":{"noLib":true,"strict":true,"neoscriptEnabled":true},"files":["main.ts"]}`,
			"/p/a.json":        `{"extends":"./missing-base.json"}`,
			"/p/main.ts":       `export const x: any = 1;`,
		}
		session, fs := newNeoscriptProjectSession(t, files)
		service := neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		inputs := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(inputs, NeoscriptWatchInput{Kind: "file", Path: "/p/missing-base.json", Exists: new(false)}), "expected failed probe for missing-base.json: %+v", inputs)
		assert.Assert(t, len(service.GetProgram().GetConfigFileParsingDiagnostics()) > 0, "expected config error for missing-base.json")

		// Create missing-base.json with noImplicitAny: true; config should reload and recover.
		assert.NilError(t, fs.WriteFile("/p/missing-base.json", `{"compilerOptions":{"noImplicitAny":true}}`))
		session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{
			{Uri: "file:///p/missing-base.json", Type: lsproto.FileChangeTypeCreated},
		})
		service = neoscriptProjectService(t, session)
		assert.Equal(t, len(service.GetProgram().GetConfigFileParsingDiagnostics()), 0, "expected config error to clear after creating missing-base.json")
		assert.Assert(t, service.GetProgram().Options().NoImplicitAny.IsTrue(), "expected option from newly created extended config")
		project = session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		after := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(after, NeoscriptWatchInput{Kind: "file", Path: "/p/missing-base.json", Exists: new(true)}))
	})

	t.Run("cached resolution probes retained on cloned program update", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"noLib":true,"module":"esnext","moduleResolution":"bundler","strict":true,"neoscriptEnabled":false},"files":["main.ts"]}`,
			"/p/main.ts":       `import type { Foo } from "missing-pkg"; export const x: any = 1;`,
		}
		session, _ := newNeoscriptProjectSession(t, files)
		neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		before := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(before, NeoscriptWatchInput{Kind: "directory", Path: "/p/node_modules", Exists: new(false)}) ||
			hasWatchInput(before, NeoscriptWatchInput{Kind: "file", Path: "/p/node_modules/missing-pkg/package.json", Exists: new(false)}) ||
			hasWatchInput(before, NeoscriptWatchInput{Kind: "directory", Path: "/p/node_modules/missing-pkg", Exists: new(false)}))

		// Edit body without changing imports -> ReuseProgram / ProgramUpdateKindCloned.
		session.DidChangeFile(t.Context(), "file:///p/main.ts", 2, []lsproto.TextDocumentContentChangePartialOrWholeDocument{
			{WholeDocument: &lsproto.TextDocumentContentChangeWholeDocument{Text: `import type { Foo } from "missing-pkg"; export const x: any = 2;`}},
		})
		neoscriptProjectService(t, session)
		project = session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		assert.Equal(t, project.ProgramUpdateKind, ProgramUpdateKindCloned)
		after := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(after, NeoscriptWatchInput{Kind: "directory", Path: "/p/node_modules", Exists: new(false)}) ||
			hasWatchInput(after, NeoscriptWatchInput{Kind: "file", Path: "/p/node_modules/missing-pkg/package.json", Exists: new(false)}) ||
			hasWatchInput(after, NeoscriptWatchInput{Kind: "directory", Path: "/p/node_modules/missing-pkg", Exists: new(false)}),
			"cached resolution probes must survive cloned update: %+v", after)
	})

	t.Run("missing package under existing node_modules records package-level probes", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json":                   `{"compilerOptions":{"noLib":true,"module":"esnext","moduleResolution":"bundler","strict":true,"neoscriptEnabled":true},"files":["main.ts"]}`,
			"/p/main.ts":                         `import type { Foo } from "missing-pkg"; export const x: Foo = 1;`,
			"/p/node_modules/other/package.json": `{"name":"other"}`,
		}
		session, fs := newNeoscriptProjectSession(t, files)
		neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		inputs := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(inputs, NeoscriptWatchInput{Kind: "file", Path: "/p/node_modules/missing-pkg/package.json", Exists: new(false)}) ||
			hasWatchInput(inputs, NeoscriptWatchInput{Kind: "directory", Path: "/p/node_modules/missing-pkg", Exists: new(false)}),
			"expected package-level failed probe for missing-pkg: %+v", inputs)
		assert.NilError(t, fs.WriteFile("/p/node_modules/missing-pkg/package.json", `{"name":"missing-pkg","types":"index.d.ts"}`))
		assert.NilError(t, fs.WriteFile("/p/node_modules/missing-pkg/index.d.ts", `export type Foo = string;`))
		session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{
			{Uri: "file:///p/node_modules/missing-pkg/package.json", Type: lsproto.FileChangeTypeCreated},
			{Uri: "file:///p/node_modules/missing-pkg/index.d.ts", Type: lsproto.FileChangeTypeCreated},
		})
		service := neoscriptProjectService(t, session)
		diags := service.GetProgram().GetSemanticDiagnostics(t.Context(), service.GetProgram().GetSourceFile("/p/main.ts"))
		assert.Assert(t, len(diags) > 0, "expected type mismatch after resolving Foo as string")
	})

	t.Run("excludes bundled lib URIs when default libs are enabled", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"module":"esnext","moduleResolution":"bundler","neoscriptEnabled":true},"files":["main.ts"]}`,
			"/p/main.ts":       `export const x: number = 1;`,
		}
		session, _ := newNeoscriptProjectSession(t, files)
		neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		inputs := project.NeoscriptWatchInputs()
		for _, input := range inputs {
			assert.Assert(t, !strings.HasPrefix(input.Path.AsString(), "bundled:///"), "unexpected bundled URI in watch inputs: %+v", input)
			assert.Assert(t, !strings.HasPrefix(input.Target.AsString(), "bundled:///"), "unexpected bundled target URI in watch inputs: %+v", input)
		}
	})

	t.Run("import-less source file records nearest package.json probe", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"noLib":true,"module":"nodenext","moduleResolution":"nodenext","neoscriptEnabled":true},"files":["main.ts"]}`,
			"/p/package.json":  `{"type":"module"}`,
			"/p/main.ts":       `export const x = 1;`,
		}
		session, _ := newNeoscriptProjectSession(t, files)
		neoscriptProjectService(t, session)
		project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
		inputs := project.NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(inputs, NeoscriptWatchInput{Kind: "file", Path: "/p/package.json", Exists: new(true)}),
			"expected /p/package.json probe for import-less file: %+v", inputs)
	})

	t.Run("snapshot isolation preserves earlier missing literal existence after disk creation", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"noLib":true,"module":"esnext","moduleResolution":"bundler","neoscriptEnabled":true},"files":["main.ts","missing.ts"]}`,
			"/p/main.ts":       `export const x = 1;`,
		}
		session, fs := newNeoscriptProjectSession(t, files)
		neoscriptProjectService(t, session)
		snap1 := session.Snapshot()
		snap1.ref()
		defer snap1.Deref()

		assert.NilError(t, fs.WriteFile("/p/missing.ts", `export const m = 2;`))
		session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{
			{Uri: "file:///p/missing.ts", Type: lsproto.FileChangeTypeCreated},
		})
		neoscriptProjectService(t, session)
		snap2 := session.Snapshot()

		inSnap1 := snap1.ProjectCollection.ConfiguredProject("/p/tsconfig.json").NeoscriptWatchInputs()
		inSnap2 := snap2.ProjectCollection.ConfiguredProject("/p/tsconfig.json").NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(inSnap1, NeoscriptWatchInput{Kind: "file", Path: "/p/missing.ts", Exists: new(false)}),
			"older snapshot must keep Exists=false for /p/missing.ts: %+v", inSnap1)
		assert.Assert(t, hasWatchInput(inSnap2, NeoscriptWatchInput{Kind: "file", Path: "/p/missing.ts", Exists: new(true)}),
			"newer snapshot must report Exists=true for /p/missing.ts: %+v", inSnap2)
	})

	t.Run("program source additions and deletions appear on the same update", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/p/tsconfig.json": `{"compilerOptions":{"noLib":true,"module":"esnext","moduleResolution":"bundler","neoscriptEnabled":true},"files":["main.ts"]}`,
			"/p/main.ts":       `export const x = 1;`,
		}
		session, fs := newNeoscriptProjectSession(t, files)
		neoscriptProjectService(t, session)
		initial := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json").NeoscriptWatchInputs()
		assert.Assert(t, !hasWatchInput(initial, NeoscriptWatchInput{Kind: "file", Path: "/p/extra.ts", Exists: new(true)}))

		// Add an import to a newly created source file.
		assert.NilError(t, fs.WriteFile("/p/extra.ts", `export const e = 2;`))
		session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{
			{Uri: "file:///p/extra.ts", Type: lsproto.FileChangeTypeCreated},
		})
		session.DidChangeFile(t.Context(), "file:///p/main.ts", 2, []lsproto.TextDocumentContentChangePartialOrWholeDocument{
			{WholeDocument: &lsproto.TextDocumentContentChangeWholeDocument{Text: `import { e } from "./extra.js"; export const x = e;`}},
		})
		neoscriptProjectService(t, session)
		afterAdd := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json").NeoscriptWatchInputs()
		assert.Assert(t, hasWatchInput(afterAdd, NeoscriptWatchInput{Kind: "file", Path: "/p/extra.ts", Exists: new(true)}),
			"expected newly added /p/extra.ts immediately in NeoscriptWatchInputs: %+v", afterAdd)

		// Remove the import and delete the extra file.
		assert.NilError(t, fs.Remove("/p/extra.ts"))
		session.DidChangeWatchedFiles(t.Context(), []*lsproto.FileEvent{
			{Uri: "file:///p/extra.ts", Type: lsproto.FileChangeTypeDeleted},
		})
		session.DidChangeFile(t.Context(), "file:///p/main.ts", 3, []lsproto.TextDocumentContentChangePartialOrWholeDocument{
			{WholeDocument: &lsproto.TextDocumentContentChangeWholeDocument{Text: `export const x = 1;`}},
		})
		neoscriptProjectService(t, session)
		afterRemove := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json").NeoscriptWatchInputs()
		assert.Assert(t, !hasWatchInput(afterRemove, NeoscriptWatchInput{Kind: "file", Path: "/p/extra.ts", Exists: new(true)}),
			"removed /p/extra.ts must not remain Exists=true after update: %+v", afterRemove)
	})
}
