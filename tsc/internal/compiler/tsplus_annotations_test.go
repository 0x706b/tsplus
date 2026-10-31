package compiler

import (
	"slices"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func newTsPlusTestProgram(t *testing.T, options ProgramOptions) *Program {
	t.Helper()
	program, err := NewProgram(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func tsPlusAnnotationProgram(t *testing.T, host CompilerHost, enabled core.Tristate) *Program {
	t.Helper()
	return newTsPlusTestProgram(t, ProgramOptions{
		ProgramConfig: ProgramConfig{
			Config:         tsoptions.NewParsedCommandLine(&core.CompilerOptions{TsPlusEnabled: enabled, NoLib: core.TSTrue}, []tspath.RootedFilePath{"/a.ts", "/b.ts"}, nil, "/", tspath.CaseSensitive),
			SingleThreaded: core.TSFalse,
		},
		ProgramHosts: ProgramHosts{Host: host},
	})
}

func TestTsPlusSourceAnnotationIndexAndDiagnostics(t *testing.T) {
	fs := vfstest.FromMap(map[string]string{
		"/a.ts": `/** @tsplus type Box */ export interface Box { value: number }
/** @tsplus fluent Box map */ export function map() {}
/** @tsplus getter */ export const bad = 1;`,
		"/b.ts": `/** @tsplus fluent Box hidden */ function hidden() {}`,
	}, tspath.CaseSensitive)
	p := tsPlusAnnotationProgram(t, NewCompilerHost(fs, "/", nil, nil, nil), core.TSUnknown)
	a, b := p.GetSourceFile("/a.ts"), p.GetSourceFile("/b.ts")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			index := p.TsPlusAnnotations()
			records := slices.Collect(index.Declarations())
			if len(records) != 3 || records[0].Kind != tsplus.AnnotationType || records[1].Name != "map" || records[2].InProgramRegistry {
				t.Errorf("records=%+v", records)
			}
			for i, r := range records {
				if r.Order != i || r.ID.Origin != tsplus.OriginSource || r.ID.File.Source != ast.GetSourceFileOfNode(r.Declaration) {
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

type tsPlusSharedSourceHost struct {
	CompilerHost
	mu    sync.Mutex
	files map[ast.SourceFileParseOptions]*ast.SourceFile
}

func (h *tsPlusSharedSourceHost) GetSourceFile(options ast.SourceFileParseOptions) *ast.SourceFile {
	h.mu.Lock()
	defer h.mu.Unlock()
	if file := h.files[options]; file != nil {
		return file
	}
	file := h.CompilerHost.GetSourceFile(options)
	h.files[options] = file
	return file
}

func TestTsPlusDisabledSourceReuse(t *testing.T) {
	fs := vfstest.FromMap(map[string]string{
		"/a.ts": `/** @tsplus fluent */ function bad() {}`,
		"/b.ts": `/** @tsplus type Box */ export interface Box {}`,
	}, tspath.CaseSensitive)
	host := &tsPlusSharedSourceHost{CompilerHost: NewCompilerHost(fs, "/", nil, nil, nil), files: make(map[ast.SourceFileParseOptions]*ast.SourceFile)}
	enabled := tsPlusAnnotationProgram(t, host, core.TSUnknown)
	disabled := tsPlusAnnotationProgram(t, host, core.TSFalse)
	explicit := tsPlusAnnotationProgram(t, host, core.TSTrue)
	if enabled.GetSourceFile("/a.ts") != disabled.GetSourceFile("/a.ts") || enabled.GetSourceFile("/a.ts") != explicit.GetSourceFile("/a.ts") {
		t.Fatal("test must reuse parsed sources across options")
	}
	if len(enabled.GetSyntacticDiagnostics(t.Context(), nil)) != 2 || len(explicit.GetSyntacticDiagnostics(t.Context(), nil)) != 2 {
		t.Fatal("omitted and true must enable validation")
	}
	if !disabled.TsPlusAnnotations().Empty() || len(disabled.GetSyntacticDiagnostics(t.Context(), nil)) != 0 {
		t.Fatal("disabled ts-plus retained metadata/diagnostics")
	}
	if len(enabled.GetSyntacticDiagnostics(t.Context(), nil)) != 2 {
		t.Fatal("disabled program mutated enabled diagnostics")
	}
}

func TestTsPlusEnabledCommandLine(t *testing.T) {
	fs := vfstest.FromMap(map[string]string{}, tspath.CaseSensitive)
	for _, tc := range []struct {
		args []string
		want core.Tristate
	}{
		{nil, core.TSUnknown},
		{[]string{"--tsPlusEnabled"}, core.TSTrue},
		{[]string{"--tsPlusEnabled", "false"}, core.TSFalse},
	} {
		parsed := tsoptions.ParseCommandLine(tc.args, fs, "/")
		if len(parsed.Errors) != 0 || parsed.CompilerOptions().TsPlusEnabled != tc.want {
			t.Fatalf("args=%v options=%+v errors=%v", tc.args, parsed.CompilerOptions(), parsed.Errors)
		}
	}
}
