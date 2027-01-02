package compiler

import (
	"slices"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/trackingvfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func newNeoscriptTestProgram(t *testing.T, options ProgramOptions) *Program {
	t.Helper()
	program, err := NewProgram(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func neoscriptAnnotationProgram(t *testing.T, host CompilerHost, enabled core.Tristate) *Program {
	t.Helper()
	return newNeoscriptTestProgram(t, ProgramOptions{
		Config:         tsoptions.NewParsedCommandLine(&core.CompilerOptions{NeoscriptEnabled: enabled, NoLib: core.TSTrue}, []tspath.RootedFilePath{"/a.ts", "/b.ts"}, nil, "/", tspath.CaseSensitive),
		SingleThreaded: core.TSFalse,
		Host:           host,
	})
}

func TestNeoscriptSourceAnnotationIndexAndDiagnostics(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/a.ts": `/** @@ type Box */ export interface Box { value: number }
/** @@ fluent Box map */ export function map() {}
/** @@ getter */ export const bad = 1;`,
		"/b.ts": `/** @@ fluent Box hidden */ function hidden() {}`,
	}, tspath.CaseSensitive)
	p := neoscriptAnnotationProgram(t, NewCompilerHost(fs, "/", nil, nil, nil), core.TSUnknown)
	a, b := p.GetSourceFile("/a.ts"), p.GetSourceFile("/b.ts")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			index := p.NeoscriptAnnotations()
			records := slices.Collect(index.Declarations())
			if len(records) != 3 || records[0].Kind != neoscript.AnnotationType || records[1].Name != "map" || records[2].InProgramRegistry {
				t.Errorf("records=%+v", records)
			}
			for i, r := range records {
				if r.Order != i || r.ID.Origin != neoscript.OriginSource || r.ID.File.Source != ast.GetSourceFileOfNode(r.Declaration) {
					t.Errorf("identity/order=%+v", r)
				}
			}
			ds := p.GetSyntacticDiagnostics(t.Context(), a)
			if len(ds) != 1 || ds[0].Code() != 50008 || ds[0].File() != a {
				t.Errorf("diagnostics=%v", ds)
			}
		})
	}
	wg.Wait()
	ds := p.GetSyntacticDiagnostics(t.Context(), b)
	if len(ds) != 1 || ds[0].Code() != 50021 || len(a.Diagnostics()) != 0 || len(b.Diagnostics()) != 0 {
		t.Fatalf("source diagnostics=%v", ds)
	}
	all := p.GetSyntacticDiagnostics(t.Context(), nil)
	if len(all) != 2 {
		t.Fatalf("all-file diagnostics=%v", all)
	}
}

func TestNeoscriptSingleFileSyntaxIsDemandDriven(t *testing.T) {
	t.Parallel()

	fs := &trackingvfs.FS{Inner: vfstest.FromMap(map[string]string{
		"/a.ts": `/** @@ type Box */ export interface Box {}
/** @@ getter */ export const bad = 1;
export interface External {}`,
		"/b.ts":             `/** @@ fluent Box hidden */ function hidden() {}`,
		"/maps.json":        `{"importMap":{"box":"./a"}}`,
		"/annotations.json": `{"./a":[{"definitionName":"External","definitionKind":"interface","extensions":[{"kind":"type","typeName":"ExternalBox"}]}]}`,
	}, tspath.CaseSensitive)}
	p := newNeoscriptTestProgram(t, ProgramOptions{
		Config: tsoptions.NewParsedCommandLine(&core.CompilerOptions{
			NoLib: core.TSTrue, NeoscriptConfig: "./maps.json", NeoscriptTypes: []string{"./annotations.json"},
		}, []tspath.RootedFilePath{"/a.ts", "/b.ts"}, nil, "/", tspath.CaseSensitive),
		SingleThreaded: core.TSFalse,
		Host:           NewCompilerHost(fs, "/", nil, nil, nil),
	})
	a, b := p.GetSourceFile("/a.ts"), p.GetSourceFile("/b.ts")
	for path := range fs.SeenFiles.Keys() {
		fs.SeenFiles.Delete(path)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			ds := p.GetSyntacticDiagnostics(t.Context(), a)
			if len(ds) != 1 || ds[0].Code() != 50008 || ds[0].File() != a {
				t.Errorf("single-file diagnostics=%v", ds)
			}
		})
	}
	wg.Wait()
	if paths := slices.Collect(fs.SeenFiles.Keys()); len(paths) != 0 {
		t.Fatalf("single-file syntax accessed filesystem: %v", paths)
	}
	if p.neoscriptAnnotations != nil || p.neoscriptInputs != nil {
		t.Fatal("single-file syntax initialized the program annotation world")
	}
	entry, ok := p.neoscriptSourceAnnotations.Load(a)
	if !ok || !entry.initialized.Load() || p.neoscriptSourceAnnotations.Size() != 1 {
		t.Fatal("single-file syntax must extract only the requested file")
	}
	if _, ok := p.neoscriptSourceAnnotations.Load(b); ok {
		t.Fatal("single-file syntax extracted an unrelated file")
	}
	source := p.getNeoscriptSourceAnnotations(a)
	if len(source.records) != 1 || source.records[0].Target != "Box" {
		t.Fatalf("source records=%+v", source.records)
	}

	// All-file syntax remains source-only and reuses the first file's extraction.
	if ds := p.GetSyntacticDiagnostics(t.Context(), nil); len(ds) != 2 {
		t.Fatalf("all-file diagnostics=%v", ds)
	}
	if paths := slices.Collect(fs.SeenFiles.Keys()); len(paths) != 0 || p.neoscriptAnnotations != nil || p.neoscriptInputs != nil {
		t.Fatalf("all-file syntax initialized external inputs: %v", paths)
	}
	index := p.NeoscriptAnnotations()
	if p.getNeoscriptSourceAnnotations(a) != source {
		t.Fatal("program index replaced the cached source extraction")
	}
	if !fs.SeenFiles.Has("/maps.json") || !fs.SeenFiles.Has("/annotations.json") {
		t.Fatal("program index did not load deferred external inputs")
	}
	if ds := p.GetProgramDiagnostics(); len(ds) != 0 {
		t.Fatalf("external-input diagnostics=%v", ds)
	}
	if records := slices.Collect(index.Declarations()); len(records) != 4 || records[1].Target != "ExternalBox" || records[1].ID.Origin != neoscript.OriginExternal {
		t.Fatalf("combined source and external records=%+v", records)
	}
	if ds := p.GetSyntacticDiagnostics(t.Context(), a); len(ds) != 1 || ds[0] != source.diagnostics[0] {
		t.Fatal("index initialization changed cached source diagnostics")
	}
}

func TestNeoscriptSyntaxDefersInputDiagnostics(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/a.ts": `/** @@ getter */ export const bad = 1;`,
	}, tspath.CaseSensitive)
	p := neoscriptInputProgram(t, fs, &core.CompilerOptions{
		NoLib: core.TSTrue, NeoscriptConfig: "./missing-maps.json", NeoscriptTypes: []string{"./missing-types.json"},
	}, "/a.ts")
	a := p.GetSourceFile("/a.ts")
	if ds := p.GetSyntacticDiagnostics(t.Context(), a); len(ds) != 1 || ds[0].Code() != 50008 {
		t.Fatalf("source syntax diagnostics=%v", ds)
	}
	if p.neoscriptInputs != nil {
		t.Fatal("syntax request loaded invalid external inputs")
	}
	if ds := p.GetProgramDiagnostics(); len(ds) != 2 || ds[0].Code() != 50100 || ds[1].Code() != 50100 {
		t.Fatalf("deferred input diagnostics=%v", ds)
	}
	if ds := p.GetSyntacticDiagnostics(t.Context(), a); len(ds) != 1 || ds[0].Code() != 50008 {
		t.Fatalf("external errors leaked into source syntax diagnostics=%v", ds)
	}
}

type neoscriptSharedSourceHost struct {
	CompilerHost
	mu    sync.Mutex
	files map[ast.SourceFileParseOptions]*ast.SourceFile
}

func (h *neoscriptSharedSourceHost) GetSourceFile(options ast.SourceFileParseOptions) *ast.SourceFile {
	h.mu.Lock()
	defer h.mu.Unlock()
	if file := h.files[options]; file != nil {
		return file
	}
	file := h.CompilerHost.GetSourceFile(options)
	h.files[options] = file
	return file
}

func TestNeoscriptDisabledSourceReuse(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/a.ts": `/** @@ fluent */ function bad() {}`,
		"/b.ts": `/** @@ type Box */ export interface Box {}`,
	}, tspath.CaseSensitive)
	host := &neoscriptSharedSourceHost{CompilerHost: NewCompilerHost(fs, "/", nil, nil, nil), files: make(map[ast.SourceFileParseOptions]*ast.SourceFile)}
	enabled := neoscriptAnnotationProgram(t, host, core.TSUnknown)
	disabled := neoscriptAnnotationProgram(t, host, core.TSFalse)
	explicit := neoscriptAnnotationProgram(t, host, core.TSTrue)
	if enabled.GetSourceFile("/a.ts") != disabled.GetSourceFile("/a.ts") || enabled.GetSourceFile("/a.ts") != explicit.GetSourceFile("/a.ts") {
		t.Fatal("test must reuse parsed sources across options")
	}
	if len(enabled.GetSyntacticDiagnostics(t.Context(), nil)) != 2 || len(explicit.GetSyntacticDiagnostics(t.Context(), nil)) != 2 {
		t.Fatal("omitted and true must enable validation")
	}
	if len(disabled.GetSyntacticDiagnostics(t.Context(), nil)) != 0 || disabled.neoscriptSourceAnnotations.Size() != 0 || disabled.neoscriptAnnotations != nil {
		t.Fatal("disabled syntax request extracted source annotations or initialized the index")
	}
	if !disabled.NeoscriptAnnotations().Empty() {
		t.Fatal("disabled neoscript retained metadata")
	}
	if len(enabled.GetSyntacticDiagnostics(t.Context(), nil)) != 2 {
		t.Fatal("disabled program mutated enabled diagnostics")
	}
}

func TestNeoscriptEnabledCommandLine(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{}, tspath.CaseSensitive)
	for _, tc := range []struct {
		args []string
		want core.Tristate
	}{
		{nil, core.TSUnknown},
		{[]string{"--neoscriptEnabled"}, core.TSTrue},
		{[]string{"--neoscriptEnabled", "false"}, core.TSFalse},
	} {
		parsed := tsoptions.ParseCommandLine(tc.args, fs, "/")
		if len(parsed.Errors) != 0 || parsed.CompilerOptions().NeoscriptEnabled != tc.want {
			t.Fatalf("args=%v options=%+v errors=%v", tc.args, parsed.CompilerOptions(), parsed.Errors)
		}
	}
}
