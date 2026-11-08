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
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
	"gotest.tools/v3/assert"
)

const (
	tsPlusProjectConfig = `{"compilerOptions":{"tsPlusEnabled":true,"singleThreaded":false,"strict":true,"target":"es2020","module":"esnext","moduleResolution":"bundler","declaration":true},"files":["main.ts","model.ts","extensions.ts"]}`
	tsPlusProjectModel  = `/** @tsplus type Box */
export interface Box { readonly value: number }
`
)

const tsPlusProjectExtension = `/** @tsplus fluent Box read 2 */
export function read(self: import("./model").Box): "first" { return "first"; }
`

const tsPlusProjectAllExtensions = `/** @tsplus getter Box read */
export function read(self: import("./model").Box): number { return self.value; }
/** @tsplus static Box answer */
export function answer(): "static" { return "static"; }
/** @tsplus fluent Box __call */
export function call(self: import("./model").Box, n: number): number { return self.value + n; }
/** @tsplus index Box */
export function index(self: import("./model").Box, n: number): number { return self.value + n; }
/** @tsplus operator Box + */
export function plus(self: import("./model").Box, other: import("./model").Box): number { return self.value + other.value; }
/** @tsplus pipeable Box add */
export function add(n: number): (self: import("./model").Box) => number { return self => self.value + n; }
/** @tsplus unify Left */
export function unify<T extends import("./model").Left | import("./model").Right>(self: T): {unified:T} { return {unified:self}; }
`

const tsPlusProjectMacros = `/** @tsplus type Effect */
export interface Effect<A> {run:()=>A}
export function box<A>(a:A):Effect<A> {return {run:()=>a}}
/** @tsplus fluent Effect map */
export function map<A,B>(self:Effect<A>,f:(a:A)=>B):Effect<B> {return {run:()=>f(self.run())}}
/** @tsplus fluent Effect flatMap */
export function flatMap<A,B>(self:Effect<A>,f:(a:A)=>Effect<B>):Effect<B> {return {run:()=>f(self.run()).run()}}
/** @tsplus macro identity */
export function identity<A>(a:A):A {return a}
/** @tsplus tailRec */
export function countdown(n:number):number {if(n===0)return n;return countdown(n-1)}
`

const tsPlusProjectMain = `import { Box } from "./model";
export const result = ({ value: 1 } as Box).read();
`

func newTsPlusProjectSession(t *testing.T, files map[string]any, caches ...*ParseCache) (*Session, vfs.FS) {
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

func tsPlusProjectService(t *testing.T, s *Session) *ls.LanguageService {
	t.Helper()
	service, err := s.GetLanguageService(t.Context(), "file:///p/main.ts")
	assert.NilError(t, err)
	return service
}

func TestTsPlusDirectoryProbesDoNotBecomeFileWatches(t *testing.T) {
	t.Parallel()

	files := map[string]any{
		"/p/tsconfig.json":                     `{"compilerOptions":{"noLib":true,"module":"nodenext","tsPlusEnabled":true},"files":["main.ts"]}`,
		"/p/main.ts":                           `import { foo } from "mylib";`,
		"/p/node_modules/mylib":                vfstest.Symlink("/home/projects/mylib"),
		"/home/projects/mylib/package.json":    `{"name":"mylib","main":"dist/index.js"}`,
		"/home/projects/mylib/dist/index.d.ts": `export declare function foo(): number;`,
	}
	session, _ := newTsPlusProjectSession(t, files)
	tsPlusProjectService(t, session)
	project := session.Snapshot().ProjectCollection.ConfiguredProject("/p/tsconfig.json")
	path := tspath.RootedPath("/home/projects/mylib/dist/node_modules")
	var probed bool
	for _, input := range project.tsPlusInputs {
		if input.Kind == "directory" && input.Path == path {
			probed = true
			break
		}
	}
	assert.Assert(t, probed, "expected a directory probe beside the resolved declaration")
	assert.Assert(t, !project.host.sourceFS.SeenFile(tspath.CaseSensitive.PathKey(path)), "directory probes must not enter the file-only resolution watch set")
	assert.Assert(t, project.host.sourceFS.SeenFile("/home/projects/mylib/dist/index.d.ts"), "resolved declarations must remain in the resolution watch set")
}

type tsPlusProjectObservation struct {
	Diagnostics []string
	Output      map[string]string
	Hover       string
}

func observeTsPlusProject(t *testing.T, service *ls.LanguageService) tsPlusProjectObservation {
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
	_, canceledError := first.PrepareTsPlusEmit(canceled, file, tsplus.EmitJavaScript)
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
	observation := tsPlusProjectObservation{Output: map[string]string{}, Hover: string(encoded)}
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

func TestTsPlusProjectMutationsMatchFresh(t *testing.T) {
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
			{"/p/extensions.ts", tsPlusProjectExtension, false},
			{"/p/extensions.ts", tsPlusProjectExtension + `/** @tsplus fluent Box read 0 */
export function preferred(self: import("./model").Box): "second" { return "second"; }`, false},
			{"/p/extensions.ts", "export {};", false},
		}},
		{name: "all extension families", files: map[string]any{
			"/p/model.ts": tsPlusProjectModel + `/** @tsplus type Left */
export interface Left { kind: "left" }
export interface Right { kind: "right" }`,
			"/p/main.ts": `import {Box,Left,Right} from "./model";
declare const box:Box,left:Left,right:Right;
export const result = [box.read,box.answer(),box(2),box[0],box+box,box.add(2),Math.random()?left:right];`,
		}, mutations: []mutation{
			{"/p/extensions.ts", tsPlusProjectAllExtensions, false},
			{"/p/extensions.ts", strings.ReplaceAll(tsPlusProjectAllExtensions, "@tsplus", "ordinary"), false},
			{"/p/extensions.ts", tsPlusProjectAllExtensions, false},
		}},
		{name: "macro Do and tail recursion annotations", files: map[string]any{
			"/p/main.ts": `import {box,identity,countdown} from "./extensions";
export const result = [identity(1), Do($=>{const a=$(box(1));return a+1}), countdown(3)];`,
		}, mutations: []mutation{
			{"/p/extensions.ts", tsPlusProjectMacros, false},
			{"/p/extensions.ts", strings.ReplaceAll(tsPlusProjectMacros, "@tsplus", "ordinary"), false},
			{"/p/extensions.ts", tsPlusProjectMacros, false},
		}},
		{name: "external metadata creation deletion", files: map[string]any{
			"/p/tsconfig.json": strings.Replace(tsPlusProjectConfig, `"strict":true`, `"strict":true,"tsPlusTypes":["../shared/types.data"]`, 1),
			"/p/model.ts":      "export interface Box { readonly value: number }",
			"/p/extensions.ts": `export function read(self: import("./model").Box): "external" { return "external"; }`,
		}, mutations: []mutation{
			{"/shared/types.data", `{"../p/model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"Box"}]}],"../p/extensions":[{"definitionName":"read","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"Box","name":"read"}]}]}`, false},
			{"/shared/types.data", "{}", false},
			{"/shared/types.data", "", true},
		}},
		{name: "maps and inherited options", files: map[string]any{
			"/p/tsconfig.json": strings.Replace(tsPlusProjectConfig, `"compilerOptions":`, `"extends":"../base.json","compilerOptions":`, 1),
			"/base.json":       `{"compilerOptions":{"tsPlusConfig":"../shared/maps.data"}}`,
			"/p/extensions.ts": `/** @tsplus fluent Box read */
export function read(self: import("./model").Box, __tsplusTrace?: string): string { return __tsplusTrace!; }`,
			"/shared/maps.data": `{"importMap":{"^/p/extensions.ts$":"./extensions"},"traceMap":{"^/p/main.ts$":"before"}}`,
		}, mutations: []mutation{
			{"/shared/maps.data", `{"importMap":{"^/p/extensions.ts$":"changed-module"},"traceMap":{"^/p/main.ts$":"after"}}`, false},
			{"/base.json", `{"compilerOptions":{"tsPlusConfig":"../shared/new-map.data"}}`, false},
			{"/shared/new-map.data", `{"importMap":{"^/p/extensions.ts$":"./extensions"}}`, false},
			{"/p/tsconfig.json", strings.Replace(tsPlusProjectConfig, `"tsPlusEnabled":true`, `"tsPlusEnabled":false`, 1), false},
			{"/p/tsconfig.json", tsPlusProjectConfig, false},
		}},
		{name: "symlinked map physical events", files: map[string]any{
			"/p/tsconfig.json":  strings.Replace(tsPlusProjectConfig, `"strict":true`, `"strict":true,"tsPlusConfig":"./maps.data"`, 1),
			"/p/maps.data":      vfstest.Symlink("/shared/maps.data"),
			"/shared/maps.data": `{"importMap":{"^/p/extensions.ts$":"before-module"}}`,
			"/p/extensions.ts":  tsPlusProjectExtension,
		}, mutations: []mutation{
			{"/shared/maps.data", `{"importMap":{"^/p/extensions.ts$":"after-module"}}`, false},
			{"/shared", "", true},
			{"/shared/maps.data", `{"importMap":{"^/p/extensions.ts$":"recreated-module"}}`, false},
		}},
		{name: "initially missing map under directory symlink", files: map[string]any{
			"/p/tsconfig.json": strings.Replace(tsPlusProjectConfig, `"strict":true`, `"strict":true,"tsPlusConfig":"./link/nested/maps.data"`, 1),
			"/p/link":          vfstest.Symlink("/shared"),
			"/shared/keep":     "",
			"/p/extensions.ts": tsPlusProjectExtension,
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
			{"/p/node_modules/pkg/package.json", `{"types":"index.d.ts","tsPlusTypes":"annotations.data"}`, false},
			{"/p/node_modules/pkg/annotations.data", "{}", false},
			{"/p/node_modules/pkg/package.json", `{"types":"index.d.ts"}`, false},
		}},
		{name: "failed scoped discovery creation", files: map[string]any{
			"/p/main.ts": `import { Box } from "pkg";
export const result = ({value: 1} as Box).read();`,
			"/p/node_modules/pkg/package.json": `{"types":"index.d.ts"}`,
			"/p/node_modules/pkg/index.d.ts":   `export interface Box { readonly value: number } export function read(self: Box): "scoped";`,
		}, mutations: []mutation{
			{"/p/node_modules/@tsplus-types/pkg/package.json", `{"main":"index.json"}`, false},
			{"/p/node_modules/@tsplus-types/pkg/index.json", `{"pkg":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"Pkg"}]},{"definitionName":"read","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"Pkg","name":"read"}]}]}`, false},
			{"/p/node_modules/@tsplus-types", "", true},
		}},
		{name: "derivation rules", files: map[string]any{
			"/p/main.ts": `import { need } from "./model"; export const result = need();`,
			"/p/model.ts": `/** @tsplus type Evidence
 * @tsplus derive nominal */
export interface Evidence<A> { value: A }
export function need(/** @tsplus auto */ e: Evidence<"rule">) { return e.value; }`,
		}, mutations: []mutation{
			{"/p/extensions.ts", `/** @tsplus derive Evidence<_> 2 */
export function rule<A>(...args: []): import("./model").Evidence<A> { return null as any; }`, false},
			{"/p/extensions.ts", `/** @tsplus derive Evidence<_> 0 */
export function preferred<A>(...args: []): import("./model").Evidence<A> { return null as any; }
/** @tsplus derive Evidence<_> 2 */
export function rule<A>(...args: []): import("./model").Evidence<A> { return null as any; }`, false},
			{"/p/extensions.ts", "export {};", false},
		}},
		{name: "project reference source registration", files: map[string]any{
			"/p/tsconfig.json":   strings.Replace(tsPlusProjectConfig, `"files":`, `"references":[{"path":"../lib"}],"files":`, 1),
			"/p/main.ts":         `import { Box } from "../lib/model"; export const result = ({value: 1} as Box).read();`,
			"/lib/tsconfig.json": `{"compilerOptions":{"composite":true,"declaration":true},"files":["model.ts"]}`,
			"/lib/model.ts":      tsPlusProjectModel,
		}, mutations: []mutation{
			{"/lib/model.ts", tsPlusProjectModel + `/** @tsplus fluent Box read
 * @tsplus location "../lib/model" */
export function read(self: Box): "referenced" { return "referenced"; }`, false},
			{"/lib/model.ts", tsPlusProjectModel, false},
		}},
		{name: "implicit and global registration", files: map[string]any{
			"/p/main.ts": `import { need } from "./model";
export const result = [need(), Magic];`,
			"/p/model.ts": `export interface Evidence { value: "one" | "two" }
export function need(/** @tsplus auto */ e: Evidence) { return e.value; }`,
			"/p/node_modules/pkg/index.d.ts": `export const value: "global";`,
		}, mutations: []mutation{
			{"/p/extensions.ts", `/** @tsplus implicit */
export const evidence: import("./model").Evidence = {value:"one"};
/** @tsplus global */
import { value as Magic } from "pkg";`, false},
			{"/p/extensions.ts", `/** @tsplus implicit */
export const earlier: import("./model").Evidence = {value:"two"};
/** @tsplus implicit */
export const evidence: import("./model").Evidence = {value:"one"};`, false},
			{"/p/extensions.ts", "export {};", false},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]any{
				"/p/tsconfig.json": strings.Replace(tsPlusProjectConfig, `"strict":true`, `"strict":true,"tsPlusConfig":"./maps.data"`, 1),
				"/p/maps.data":     `{"importMap":{"^/p/(.*)\\.ts$":"./$1"}}`,
				"/p/main.ts":       tsPlusProjectMain, "/p/model.ts": tsPlusProjectModel, "/p/extensions.ts": "export {};",
			}
			maps.Copy(files, test.files)
			session, fs := newTsPlusProjectSession(t, files)
			service := tsPlusProjectService(t, session)
			observeTsPlusProject(t, service)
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
					service = tsPlusProjectService(t, session)
					assert.Assert(t, service.GetProgram() != oldProgram, "input event must replace the program")
					assert.Equal(t, service.GetProgram().GetSourceFile("/p/main.ts"), oldMain, "unchanged source should reuse its parse")
					got := observeTsPlusProject(t, service)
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
					fresh, _ := newTsPlusProjectSession(t, maps.Clone(files))
					want := observeTsPlusProject(t, tsPlusProjectService(t, fresh))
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

func TestTsPlusDependencyPathMatching(t *testing.T) {
	t.Parallel()

	inputs := []compiler.TsPlusInput{
		{Kind: "read", Path: "/shared/metadata.data", Exists: true},
		{Kind: "directory", Path: "/p/node_modules/@tsplus-types/pkg", Exists: false},
		{Kind: "directory", Path: "/p", Exists: true},
	}
	for path, want := range map[tspath.PathKey]bool{
		"/shared/metadata.data": true, "/shared": true, "/shared/unrelated.data": false,
		"/p/node_modules/@tsplus-types/pkg/index.json": true, "/p/unrelated.data": false,
	} {
		assert.Equal(t, compiler.TsPlusInputAffectsPath(inputs, path, tspath.CaseSensitive), want, string(path))
	}
	assert.Assert(t, compiler.TsPlusInputAffectsPath(inputs, tspath.CaseInsensitive.PathKey("/SHARED/METADATA.DATA"), tspath.CaseInsensitive))
}
