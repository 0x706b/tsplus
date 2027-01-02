package compiler

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func neoscriptInputProgram(t *testing.T, fs vfs.FS, options *core.CompilerOptions, roots ...tspath.RootedFilePath) *Program {
	t.Helper()
	return newNeoscriptTestProgram(t, ProgramOptions{Config: tsoptions.NewParsedCommandLine(options, roots, nil, "/", fs.CaseSensitivity()), SingleThreaded: core.TSFalse, Host: NewCompilerHost(fs, "/", nil, nil, nil)})
}

func neoscriptExternalRecords(p *Program) []neoscript.Annotation {
	var records []neoscript.Annotation
	for record := range p.NeoscriptAnnotations().Declarations() {
		if record.ID.Origin == neoscript.OriginExternal {
			records = append(records, record)
		}
	}
	return records
}

func TestNeoscriptNegativeInputRealpath(t *testing.T) {
	t.Parallel()
	for _, sensitivity := range []tspath.CaseSensitivity{tspath.CaseSensitive, tspath.CaseInsensitive} {
		for _, test := range []struct {
			name              string
			logical, physical tspath.RootedPath
		}{
			{"missing leaf", "/p/link/maps.data", "/shared/maps.data"},
			{"missing parents", "/p/link/one/two/maps.data", "/shared/one/two/maps.data"},
			{"no symlink", "/p/absent/maps.data", "/p/absent/maps.data"},
		} {
			for _, kind := range []string{"read", "file", "directory"} {
				t.Run(test.name+"/"+kind+"/"+strconv.Itoa(int(sensitivity)), func(t *testing.T) {
					t.Parallel()

					fs := vfstest.FromMap(map[string]any{
						"/p/link":      vfstest.Symlink("/shared"),
						"/shared/keep": "",
					}, sensitivity)
					loader := &neoscriptInputs{FS: fs, seen: make(map[string]bool)}
					switch kind {
					case "read":
						loader.ReadFile(tspath.RootedFilePathFromPath(test.logical))
					case "file":
						loader.FileExists(tspath.RootedFilePathFromPath(test.logical))
					case "directory":
						loader.DirectoryExists(tspath.RootedDirectoryPathFromPath(test.logical))
					}
					for _, path := range []tspath.RootedPath{test.logical, test.physical} {
						if !slices.ContainsFunc(loader.inputs, func(input NeoscriptInput) bool {
							return input.Kind == kind && input.Path == path && !input.Exists
						}) {
							t.Fatalf("missing negative %s dependency for %s: %+v", kind, path, loader.inputs)
						}
					}
					if test.logical != test.physical && !slices.ContainsFunc(loader.inputs, func(input NeoscriptInput) bool {
						return input.Kind == "realpath" && input.Path == test.logical && input.Version == test.physical.AsString()
					}) {
						t.Fatalf("missing logical alias: %+v", loader.inputs)
					}
					for _, path := range []tspath.RootedPath{test.physical, test.physical.Directory().AsPath()} {
						if !NeoscriptInputAffectsPath(loader.inputs, sensitivity.PathKey(path), sensitivity) {
							t.Fatalf("physical event %s must invalidate: %+v", path, loader.inputs)
						}
					}
					if NeoscriptInputAffectsPath(loader.inputs, sensitivity.PathKey("/shared/unrelated.data"), sensitivity) {
						t.Fatal("parent probe made an unrelated sibling relevant")
					}
				})
			}
		}
	}
}

func TestNeoscriptLibraries(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name            string
		lib             []string
		noLib, disabled bool
		normal          string
		neoscript       bool
	}{
		{name: "default", normal: "default", neoscript: true},
		{name: "explicit", lib: []string{"lib.es2020.d.ts"}, normal: "lib.es2020.d.ts", neoscript: true},
		{name: "empty", lib: []string{}, neoscript: true},
		{name: "duplicate", lib: []string{"lib.neoscript.d.ts", "lib.neoscript.d.ts"}, neoscript: true},
		{name: "noLib", noLib: true},
		{name: "disabled", disabled: true, normal: "default"},
		{name: "disabled empty", disabled: true, lib: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			options := &core.CompilerOptions{Lib: tc.lib}
			if tc.noLib {
				options.NoLib = core.TSTrue
			}
			if tc.disabled {
				options.NeoscriptEnabled = core.TSFalse
			}
			fs := bundled.WrapFS(vfstest.FromMap(map[string]string{"/a.ts": "const x=1"}, tspath.CaseSensitive))
			p := newNeoscriptTestProgram(t, ProgramOptions{Config: tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/a.ts"}, nil, "/", fs.CaseSensitivity()), Host: NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)})
			count := 0
			for _, file := range p.GetSourceFiles() {
				if strings.HasSuffix(file.FileName().AsString(), "/lib.neoscript.d.ts") {
					count++
				}
			}
			if (count == 1) != tc.neoscript || count > 1 {
				t.Fatalf("neoscript libraries=%d", count)
			}
			if tc.normal == "default" {
				tc.normal = tsoptions.GetDefaultLibFileName(options)
			}
			if tc.normal != "" && p.GetSourceFile(bundled.LibPath().ResolveFile(tc.normal)) == nil {
				t.Fatalf("missing normal library %s", tc.normal)
			}
			if tc.lib != nil && options.Lib == nil {
				t.Fatal("mutated empty lib")
			}
			if tc.name == "empty" && p.GetSourceFile(bundled.LibPath().ResolveFile(tsoptions.GetDefaultLibFileName(options))) != nil {
				t.Fatal("empty lib loaded default library")
			}
		})
	}
}

const neoscriptMetadata = `{"./model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"external/Box"}]},{"definitionName":"__map","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"external/Box","name":"map","priority":"2junk"}]}]}`

func TestNeoscriptPackageDiscoveryUnicode(t *testing.T) {
	t.Parallel()

	for _, parent := range []string{"/app/K", "/app/K"} {
		t.Run(parent, func(t *testing.T) {
			t.Parallel()

			main := tspath.RootedFilePathFromNormalized(parent + "/main.ts")
			pkg := parent + "/node_modules/@scope/pkg"
			metadata := pkg + "/annotations.json"
			fs := vfstest.FromMap(map[string]string{
				main.AsString():       `import { Box } from "@scope/pkg"; export const result: 42 = ({} as Box).map(2);`,
				pkg + "/package.json": `{"types":"model.d.ts","neoscriptTypes":"./annotations.json"}`,
				pkg + "/model.d.ts":   `export interface Box {} export declare function __map(self: Box, n: number): 42;`,
				metadata:              neoscriptMetadata,
			}, tspath.CaseSensitive)
			p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, Module: core.ModuleKindNodeNext}, main)
			if p.GetSourceFile(tspath.RootedFilePathFromNormalized(pkg+"/model.d.ts")) == nil {
				t.Error("package declaration not loaded")
			}
			if !slices.ContainsFunc(p.NeoscriptInputs(), func(input NeoscriptInput) bool {
				return input.Kind == "read" && input.Exists && input.Path.AsString() == metadata
			}) {
				t.Errorf("missing package metadata input %s", metadata)
			}
			if ds := p.GetSemanticDiagnostics(t.Context(), p.GetSourceFile(main)); len(ds) != 0 {
				t.Errorf("extension did not resolve: %v", ds)
			}
		})
	}
}

func TestNeoscriptExternalOverlay(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/model.ts": `export interface Box {} export function __map() {} export const unmatched=1;
/** @@ unknown */ export interface SourceWins {}
/** @\u0074splus unknown */ export interface LegacyTag {}
/** ordinary */ /** @@ type Source */ export interface SecondBlock {}`,
		"/annotations.json": neoscriptMetadata,
		"/later.json":       `{"./model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"later"}]}]}`,
	}, tspath.CaseSensitive)
	options := &core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"./annotations.json", "./later.json"}, ConfigFilePath: "/tsconfig.json"}
	p := neoscriptInputProgram(t, fs, options, "/model.ts")
	records := neoscriptExternalRecords(p)
	if len(p.GetProgramDiagnostics()) != 0 {
		t.Fatal(p.GetProgramDiagnostics())
	}
	var typ, fluent, locations int
	for _, record := range records {
		if record.Kind == neoscript.AnnotationType {
			typ++
			if record.Target != "external/Box" {
				t.Fatalf("first metadata lost: %+v", record)
			}
		}
		if record.Kind == neoscript.AnnotationFluent {
			fluent++
			if record.Declaration.Name().Text() != "__map" || record.Priority != 2 || !record.InProgramRegistry {
				t.Fatalf("fluent=%+v", record)
			}
		}
		if record.Kind == neoscript.AnnotationLocation {
			locations++
			if record.Declaration.Name().Text() == "SourceWins" {
				t.Fatal("source first block must suppress location")
			}
		}
		if record.ExternalFile != "/annotations.json" || record.Span.Len() == 0 || record.ID.File.External == "" || record.ID.File.Options == "" {
			t.Fatalf("provenance=%+v", record)
		}
	}
	if typ != 1 || fluent != 1 || locations != 5 {
		t.Fatalf("type=%d fluent=%d locations=%d records=%+v", typ, fluent, locations, records)
	}
	file := p.GetSourceFile("/model.ts")
	if len(file.Diagnostics()) != 0 {
		t.Fatal("source mutated")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if len(neoscriptExternalRecords(p)) != len(records) {
				t.Error("unstable overlay")
			}
			p.GetProgramDiagnostics()
			p.NeoscriptInputs()
		})
	}
	wg.Wait()
}

func TestNeoscriptExternalValidation(t *testing.T) {
	t.Parallel()

	for _, text := range []string{`{`, `{"./model":[]} trailing`, `{"./model":[],}`, `{"./model":/* comment */[]}`, `[]`, `{"./model":{}}`, `{"./model":[{}]}`, `{"./model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":3}]}]}`, `{"./model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":""}]}]}`} {
		fs := vfstest.FromMap(map[string]string{"/model.ts": "export interface Box {}", "/bad.json": text}, tspath.CaseSensitive)
		p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"./bad.json"}}, "/model.ts")
		ds := p.GetProgramDiagnostics()
		if len(ds) == 0 || ds[0].File() == nil || ds[0].File().FileName() != "/bad.json" || ds[0].Len() == 0 {
			t.Fatalf("text=%s diagnostics=%v", text, ds)
		}
	}
}

func TestNeoscriptExternalDefinitionListsAreReadOnce(t *testing.T) {
	t.Parallel()

	const metadata = `{
		"./missing":"invalid before either match",
		"./one":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"one/Box"}]}],
		"./two":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"two/Box"}]}],
		"./unreached":"invalid after both matches"
	}`
	fs := vfstest.FromMap(map[string]string{
		"/src/one.ts":       "export interface Box {}",
		"/src/two.ts":       "export interface Box {}",
		"/annotations.json": metadata,
	}, tspath.CaseSensitive)
	p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"./annotations.json"}}, "/src/one.ts", "/src/two.ts")
	records := neoscriptExternalRecords(p)
	// GetProgramDiagnostics deduplicates these errors; check the loader output instead.
	ds := p.neoscriptInputs.diagnostics
	if len(ds) != 1 || ds[0].File() == nil || ds[0].File().FileName() != "/annotations.json" || ds[0].Pos() != strings.Index(metadata, `"invalid before either match"`) {
		t.Fatalf("expected one error from the first list before deduplication, got %v", ds)
	}
	for file, target := range map[tspath.RootedFilePath]string{"/src/one.ts": "one/Box", "/src/two.ts": "two/Box"} {
		if !slices.ContainsFunc(records, func(record neoscript.Annotation) bool {
			return record.ID.File.Source.FileName() == file && record.Kind == neoscript.AnnotationType && record.Target == target
		}) {
			t.Errorf("missing %s for %s: %+v", target, file, records)
		}
	}
}

func TestNeoscriptExternalJSONUnicodeCompatibility(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, value string }{
		{name: "lone surrogate", value: `"\ud800"`},
		{name: "invalid UTF-8", value: "\"\xff\""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			metadata := strings.Replace(neoscriptMetadata, `"definitionName":"Box"`, `"extra":`+tc.value+`,"definitionName":"Box"`, 1)
			fs := vfstest.FromMap(map[string]string{"/model.ts": "export interface Box {} export function __map() {}", "/annotations.json": metadata}, tspath.CaseSensitive)
			p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"./annotations.json"}}, "/model.ts")
			if ds := p.GetProgramDiagnostics(); len(ds) != 0 {
				t.Fatal(ds)
			}
			if records := neoscriptExternalRecords(p); !slices.ContainsFunc(records, func(record neoscript.Annotation) bool {
				return record.Kind == neoscript.AnnotationType && record.Target == "external/Box"
			}) {
				t.Fatal("permissive Unicode validation dropped external metadata")
			}
		})
	}
}

func TestNeoscriptInputIsolationAndChanges(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{"/model.ts": "export interface Box {}", "/annotations.json": neoscriptMetadata}, tspath.CaseSensitive)
	host := &neoscriptSharedSourceHost{CompilerHost: NewCompilerHost(fs, "/", nil, nil, nil), files: make(map[ast.SourceFileParseOptions]*ast.SourceFile)}
	makeProgram := func(options *core.CompilerOptions) *Program {
		return newNeoscriptTestProgram(t, ProgramOptions{Config: tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/model.ts"}, nil, "/", tspath.CaseSensitive), SingleThreaded: core.TSFalse, Host: host})
	}
	first := makeProgram(&core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"./annotations.json"}})
	before := neoscriptExternalRecords(first)
	if err := fs.WriteFile("/annotations.json", strings.ReplaceAll(neoscriptMetadata, "external/Box", "changed/Box")); err != nil {
		t.Fatal(err)
	}
	second := makeProgram(&core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"./annotations.json"}})
	after := neoscriptExternalRecords(second)
	if first.GetSourceFile("/model.ts") != second.GetSourceFile("/model.ts") || before[0].ID.File.External == after[0].ID.File.External || after[0].Target != "changed/Box" {
		t.Fatal("metadata did not isolate reused source")
	}
	if neoscriptExternalRecords(first)[0].Target != "external/Box" {
		t.Fatal("first program changed")
	}
	disabled := makeProgram(&core.CompilerOptions{NoLib: core.TSTrue, NeoscriptEnabled: core.TSFalse, NeoscriptTypes: []string{"./missing.json"}, NeoscriptConfig: "missing.json"})
	if !disabled.NeoscriptAnnotations().Empty() || len(disabled.GetProgramDiagnostics()) != 0 || len(disabled.NeoscriptInputs()) != 0 {
		t.Fatal("disabled inputs were loaded")
	}
	missing := makeProgram(&core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"./missing.json"}})
	if len(missing.GetProgramDiagnostics()) == 0 || !slices.ContainsFunc(missing.NeoscriptInputs(), func(input NeoscriptInput) bool { return input.Path == "/missing.json" && !input.Exists }) {
		t.Fatal("missing input not reported")
	}
}

func TestNeoscriptProjectOptionsIsolation(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/model.ts":       "export interface Box {}",
		"/one/types.json": `{"../model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"one/Box"}]}]}`,
		"/two/types.json": `{"../model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"two/Box"}]}]}`,
	}, tspath.CaseSensitive)
	host := &neoscriptSharedSourceHost{CompilerHost: NewCompilerHost(fs, "/", nil, nil, nil), files: make(map[ast.SourceFileParseOptions]*ast.SourceFile)}
	var original *ast.SourceFile
	for _, project := range []string{"one", "two", "one"} {
		options := &core.CompilerOptions{NoLib: core.TSTrue, ConfigFilePath: tspath.RootedFilePathFromNormalized("/" + project + "/tsconfig.json"), NeoscriptTypes: []string{"./types.json"}}
		p := newNeoscriptTestProgram(t, ProgramOptions{Config: tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/model.ts"}, nil, "/", tspath.CaseSensitive), Host: host})
		source := p.GetSourceFile("/model.ts")
		if original != nil && source != original {
			t.Fatal("must share parsed source")
		}
		original = source
		records := neoscriptExternalRecords(p)
		if len(records) != 2 || records[0].Target != project+"/Box" {
			t.Fatalf("project=%s records=%+v", project, records)
		}
	}
}

func TestNeoscriptJSONOrderingAndLocalOverlays(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/model.ts":         `export function map() {} export function outer() { function map() {} }`,
		"/annotations.json": `{"./model":[],"./model":[{"definitionName":"ignored","definitionName":"map","definitionKind":"function","extensions":[{"kind":"fluent","typeName":"Box","name":"map"}]}]}`,
		"/maps.json":        `{"importMap":{"a":"old","a":"new"},"traceMap":{"2":"two","1":"one"}}`,
	}, tspath.CaseSensitive)
	p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"./annotations.json"}, NeoscriptConfig: "./maps.json"}, "/model.ts")
	if ds := p.GetProgramDiagnostics(); len(ds) != 0 {
		t.Fatal(ds)
	}
	fluents := 0
	registered := 0
	for _, record := range neoscriptExternalRecords(p) {
		if record.Kind == neoscript.AnnotationFluent {
			fluents++
			if record.InProgramRegistry {
				registered++
			}
		}
	}
	if fluents != 2 || registered != 1 {
		t.Fatalf("fluents=%d registered=%d", fluents, registered)
	}
	if result, diag := p.NeoscriptImportLocation("a"); result != "new" || diag != nil {
		t.Fatalf("result=%s diagnostic=%v", result, diag)
	}
	if result := p.NeoscriptTraceLocation("12"); result != "one2" {
		t.Fatal(result)
	}
}

func TestNeoscriptOptionsVersionStable(t *testing.T) {
	t.Parallel()
	fs := vfstest.FromMap(map[string]string{"/model.ts": "export interface Box {}"}, tspath.CaseSensitive)
	var want string
	for range 32 {
		paths := &collections.OrderedMap[string, []string]{}
		for _, name := range []string{"z", "a", "m"} {
			paths.Set(name, []string{"./" + name + ".ts"})
		}
		p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, Paths: paths}, "/model.ts")
		var version string
		for _, input := range p.NeoscriptInputs() {
			if input.Kind == "options" {
				version = input.Version
			}
		}
		if version == "" {
			t.Fatal("missing compiler options fingerprint")
		}
		if want == "" {
			want = version
		} else if version != want {
			t.Fatalf("identical map-valued options changed fingerprint: %s != %s", version, want)
		}
	}
}

func TestNeoscriptMappings(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/src/a.ts":              "export const a=1",
		"/maps.json":             `{"importMap":{"^/src/(.*)\\.ts$":"pkg/$1","src":"wrong"},"traceMap":{"src":"$$&/$&"}}`,
		"/neoscript.config.json": "not discovered",
	}, tspath.CaseSensitive)
	p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, NeoscriptConfig: "./maps.json", ConfigFilePath: "/tsconfig.json"}, "/src/a.ts")
	if ds := p.GetProgramDiagnostics(); len(ds) != 0 {
		t.Fatal(ds)
	}
	if location, diag := p.NeoscriptImportLocation("/src/a.ts"); location != "pkg/a" || diag != nil {
		t.Fatalf("location=%s diagnostic=%v", location, diag)
	}
	if _, diag := p.NeoscriptImportLocation("/unknown.ts"); diag == nil {
		t.Fatal("missing import match succeeded")
	}
	if location := p.NeoscriptTraceLocation("/src/a.ts"); location != "/$&/src/a.ts" {
		t.Fatalf("trace=%s", location)
	}
	if location := p.NeoscriptTraceLocation("/unknown.ts"); location != "/unknown.ts" {
		t.Fatal(location)
	}
	automatic := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue}, "/src/a.ts")
	if len(automatic.GetProgramDiagnostics()) != 0 || slices.ContainsFunc(automatic.NeoscriptInputs(), func(i NeoscriptInput) bool { return i.Path == "/neoscript.config.json" }) {
		t.Fatal("implicitly discovered mappings")
	}
}
