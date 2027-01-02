package neoscripttest

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

// cachedParseHost models a parse cache shared by project snapshots.
type cachedParseHost struct {
	compiler.CompilerHost
	mu    sync.Mutex
	files map[ast.SourceFileParseOptions]*ast.SourceFile
}

func (h *cachedParseHost) GetSourceFile(options ast.SourceFileParseOptions) *ast.SourceFile {
	h.mu.Lock()
	defer h.mu.Unlock()
	if file := h.files[options]; file != nil {
		return file
	}
	file := h.CompilerHost.GetSourceFile(options)
	h.files[options] = file
	return file
}

type annotationHost struct {
	compiler.CompilerHost
	loads    atomic.Int32
	options  string
	external string
}

func (h *annotationHost) LoadNeoscriptAnnotations(program *compiler.Program) *neoscript.Index {
	h.loads.Add(1)
	var records []neoscript.FileAnnotations
	for _, file := range program.SourceFiles() {
		if file.FileName() != "/src/a.ts" && file.FileName() != "/src/b.ts" {
			continue
		}
		key := neoscript.FileKey{Source: file, Options: h.options, External: h.external}
		source := []neoscript.Annotation{{Kind: neoscript.AnnotationType, Declaration: file.Statements.Nodes[0], Target: "Box"}}
		overlay := []neoscript.Annotation{{Kind: neoscript.AnnotationLocation, Location: h.external}}
		records = append(records, neoscript.NewFileAnnotations(key, source, overlay))
	}
	return neoscript.NewIndex(records)
}

func newCachedParseHost() *cachedParseHost {
	fs := bundled.WrapFS(vfstest.FromMap(map[string]string{
		"/src/a.ts": `export interface Box<T> { value: T }; export const value: number = "wrong";`,
		"/src/b.ts": `export interface Other<T> { other: T }; export const other = 2;`,
	}, tspath.CaseSensitive))
	return &cachedParseHost{CompilerHost: compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil), files: make(map[ast.SourceFileParseOptions]*ast.SourceFile)}
}

func newIndexedProgram(t *testing.T, host *annotationHost, options *core.CompilerOptions) *compiler.Program {
	t.Helper()
	program, err := compiler.NewProgram(t.Context(), compiler.ProgramOptions{
		Config:         tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/src/a.ts", "/src/b.ts"}, nil, "/src", tspath.CaseSensitive),
		SingleThreaded: core.TSFalse,
		Host:           host,
	})
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func TestNeoscriptProgramAndCheckerOwnership(t *testing.T) {
	t.Parallel()

	count := 2
	cache := newCachedParseHost()
	firstHost := &annotationHost{CompilerHost: cache, options: "enabled", external: "one"}
	secondHost := &annotationHost{CompilerHost: cache, options: "enabled-noCheck", external: "two"}
	first := newIndexedProgram(t, firstHost, &core.CompilerOptions{Checkers: &count})
	second := newIndexedProgram(t, secondHost, &core.CompilerOptions{Checkers: &count, NoCheck: core.TSTrue})
	a := first.GetSourceFile("/src/a.ts")
	if a != second.GetSourceFile("/src/a.ts") {
		t.Fatal("test must share the same parsed file across programs")
	}
	if first.SingleThreaded() || len(first.SourceFiles()) < 2 {
		t.Fatal("test must exercise a multi-file, multi-checker program")
	}
	var types [2]*checker.Type
	var checkers [2]*checker.Checker
	ready := make(chan struct{}, 2)
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		first.ForEachCheckerParallel(func(i int, c *checker.Checker) {
			checkers[i] = c
			ready <- struct{}{}
			<-release
			if _, found, err := c.GetNeoscriptResultAtLocation(t.Context(), a.AsNode()); err != nil || found {
				t.Errorf("service preparation: found=%v, err=%v", found, err)
			}
			types[i] = c.GetTypeAtLocation(a.AsNode())
			ds := c.GetDiagnostics(t.Context(), a)
			if len(ds) != 1 || ds[0].Code() != 2322 {
				t.Errorf("checker diagnostics: %v", ds)
			}
		})
		close(done)
	}()
	<-ready
	<-ready
	close(release)
	<-done
	if checkers[0] == checkers[1] || types[0] == types[1] {
		t.Fatal("distinct checker acquisitions shared semantic types")
	}
	if firstHost.loads.Load() != 1 {
		t.Fatalf("index built %d times", firstHost.loads.Load())
	}
	one := slices.Collect(first.NeoscriptAnnotations().Declarations())
	two := slices.Collect(second.NeoscriptAnnotations().Declarations())
	if first.NeoscriptAnnotations() == second.NeoscriptAnnotations() || one[0].ID == two[0].ID || one[1].Location != "one" || two[1].Location != "two" || secondHost.loads.Load() != 1 {
		t.Fatal("programs shared project-dependent annotation state")
	}
	if one[0].Declaration != two[0].Declaration {
		t.Fatal("overlays must not replace parsed declarations")
	}
}

func TestNeoscriptIndexProgramUpdate(t *testing.T) {
	t.Parallel()

	cache := newCachedParseHost()
	oldHost := &annotationHost{CompilerHost: cache, options: "same", external: "old"}
	oldProgram := newIndexedProgram(t, oldHost, &core.CompilerOptions{})
	oldIndex := oldProgram.NeoscriptAnnotations()
	file := oldProgram.GetSourceFile("/src/a.ts")
	newHost := &annotationHost{CompilerHost: cache, options: "same", external: "new"}
	updated, newFile, reused := oldProgram.ReuseProgram(file.PathKey(), newHost, nil, nil)
	if !reused || newFile != file {
		t.Fatal("test must reuse an identical parsed source with a changed metadata host")
	}
	newIndex := updated.NeoscriptAnnotations()
	if newIndex == oldIndex || slices.Collect(newIndex.Declarations())[1].Location != "new" || slices.Collect(oldIndex.Declarations())[1].Location != "old" || newHost.loads.Load() != 1 {
		t.Fatal("program update reused or mutated the previous annotation overlay")
	}
}

func TestNeoscriptCanceledEmitPreparation(t *testing.T) {
	t.Parallel()

	host := &annotationHost{CompilerHost: newCachedParseHost(), options: "same", external: "v1"}
	p := newIndexedProgram(t, host, &core.CompilerOptions{})
	a := p.GetSourceFile("/src/a.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), a)
	defer release()
	resolver := c.NewEmitResolver(printer.NewEmitContext())
	release()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, kind := range []neoscript.EmitKind{neoscript.EmitJavaScript, neoscript.EmitDeclaration} {
		if err := resolver.PrepareNeoscriptEmit(ctx, a, kind); !errors.Is(err, context.Canceled) || resolver.NeoscriptEmitPlan(a, kind) != nil {
			t.Fatalf("canceled preparation published a plan: %v", err)
		}
		if err := resolver.PrepareNeoscriptEmit(t.Context(), a, kind); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNeoscriptEmitPreparation(t *testing.T) {
	t.Parallel()

	for _, declarationOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct-noCheck", true: "declaration-only-noCheck"}[declarationOnly], func(t *testing.T) {
			t.Parallel()

			host := &annotationHost{CompilerHost: newCachedParseHost(), options: "noCheck", external: "v1"}
			p := newIndexedProgram(t, host, &core.CompilerOptions{NoCheck: core.TSTrue, Declaration: core.TSTrue, EmitDeclarationOnly: core.IfElse(declarationOnly, core.TSTrue, core.TSFalse)})
			a := p.GetSourceFile("/src/a.ts")
			outputs := emit(t, p)
			if len(outputs) == 0 {
				t.Fatal("direct emit produced no output")
			}
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), a)
			defer release()
			// noCheck suppresses Program diagnostics, but transform-time selection
			// must still have checked the annotated file before either emit path.
			before := c.TypeCount
			ds := c.GetDiagnostics(t.Context(), a)
			if len(ds) != 1 || ds[0].Code() != 2322 || c.TypeCount != before {
				t.Fatalf("emit did not prepare semantics: diagnostics=%v, types=%d -> %d", ds, before, c.TypeCount)
			}
			resolver := c.NewEmitResolver(printer.NewEmitContext())
			release()
			for _, kind := range []neoscript.EmitKind{neoscript.EmitDeclaration, neoscript.EmitJavaScript} {
				if err := resolver.PrepareNeoscriptEmit(t.Context(), a, kind); err != nil {
					t.Fatal(err)
				}
				plan := resolver.NeoscriptEmitPlan(a, kind)
				if plan == nil || plan.Source() != a || plan.Kind() != kind {
					t.Fatal("resolver lost independent preparation kind")
				}
			}
		})
	}
}
