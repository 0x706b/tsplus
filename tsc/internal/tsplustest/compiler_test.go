package tsplustest

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

var runRegressions = flag.Bool("tsplus-regressions", false, "run ts-plus semantic regression contracts")

func newProgram(t *testing.T, files map[string]string, roots []string, options *core.CompilerOptions) *compiler.Program {
	t.Helper()
	if !bundled.Embedded {
		t.Fatal("ts-plus tests require embedded libraries; omit the noembed build tag")
	}
	fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
	p, err := compiler.NewProgram(t.Context(), compiler.ProgramOptions{
		ProgramConfig: compiler.ProgramConfig{
			Config:         tsoptions.NewParsedCommandLine(options, core.Map(roots, tspath.RootedFilePathFromNormalized), nil, "/src", fs.CaseSensitivity()),
			SingleThreaded: core.TSFalse,
		},
		ProgramHosts: compiler.ProgramHosts{Host: compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.SingleThreaded() {
		t.Fatal("expected a multi-threaded program")
	}
	return p
}

func diagnostics(ctx context.Context, p *compiler.Program) []*ast.Diagnostic {
	return compiler.GetDiagnosticsOfAnyProgram(ctx, p, nil, true, p.GetBindDiagnostics, p.GetSemanticDiagnostics)
}

func requireNoDiagnostics(t *testing.T, ds []*ast.Diagnostic) {
	t.Helper()
	for _, d := range ds {
		t.Errorf("%s", d.String())
	}
	if len(ds) != 0 {
		t.FailNow()
	}
}

func emit(t *testing.T, p *compiler.Program) map[string]string {
	t.Helper()
	var mu sync.Mutex
	outputs := map[string]string{}
	r := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name tspath.RootedFilePath, text string, _ *compiler.WriteFileData) error {
		mu.Lock()
		defer mu.Unlock()
		outputs[name.AsString()] = text
		return nil
	}})
	if r == nil || r.EmitSkipped {
		t.Fatal("emit was skipped")
	}
	requireNoDiagnostics(t, r.Diagnostics)
	return outputs
}

func execute(t *testing.T, outputs map[string]string, module core.ModuleKind, expression string) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("Node.js is required for runtime assertions: ", err)
	}
	dir := t.TempDir()
	for name, text := range outputs {
		rel, err := filepath.Rel("/out", name)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("output outside /out: %q", name)
		}
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script := `const m = require('./main.js'); console.log(JSON.stringify(` + expression + `));`
	if module == core.ModuleKindESNext {
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		script = `import * as m from './main.js'; console.log(JSON.stringify(` + expression + `));`
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--input-type=commonjs", "-e", script)
	if module == core.ModuleKindESNext {
		cmd = exec.CommandContext(ctx, node, "--input-type=module", "-e", script)
	}
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Node.js: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestOrdinaryRoundTrip(t *testing.T) {
	t.Parallel()
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "declarationOnly"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()
				files := map[string]string{
					"/src/lib.ts": `export interface Box<T> { value: T }
export function map<T, U>(self: Box<T>, f: (value: T) => U): Box<U> {
    return { value: f(self.value) };
}
`,
					"/src/main.ts": `import { map } from "./lib.js";
let calls = 0;
export const result = map({ value: 2 }, n => { calls++; return n + 1; });
export const count = calls;
`,
				}
				opts := &core.CompilerOptions{
					Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue,
					Declaration: core.TSTrue, OutDir: "/out", Types: []string{},
				}
				if mode == "noCheck" {
					opts.NoCheck = core.TSTrue
				}
				if mode == "declarationOnly" {
					opts.EmitDeclarationOnly = core.TSTrue
				}
				p := newProgram(t, files, []string{"/src/lib.ts", "/src/main.ts"}, opts)
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				outputs := emit(t, p)
				if mode != "declarationOnly" {
					if got := execute(t, outputs, module, "[m.result.value, m.count]"); got != "[3,1]" {
						t.Fatalf("runtime = %s, want [3,1]", got)
					}
				}
				consumer := map[string]string{
					"/src/consumer.ts": `import { map, Box } from "../out/lib.js";
import { result } from "../out/main.js";
const boxed: Box<string> = map({ value: 1 }, n => n.toFixed());
const n: number = result.value;
// @ts-expect-error result.value must not become any
const s: string = result.value;
`,
				}
				for _, name := range []string{"/out/lib.d.ts", "/out/main.d.ts"} {
					text, ok := outputs[name]
					if !ok {
						t.Fatalf("missing declaration %s", name)
					}
					consumer[name] = text
				}
				cp := newProgram(t, consumer, []string{"/src/consumer.ts"}, &core.CompilerOptions{
					Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue,
					NoEmit: core.TSTrue, Types: []string{},
				})
				requireNoDiagnostics(t, diagnostics(t.Context(), cp))
			})
		}
	}
}

func TestSemanticRegressions(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		code int32
		want string
	}{
		{name: "pipeable-multiple-self", code: 50016},
		{name: "lazy-rejected-overload", want: `"number"`},
		{name: "lazy-selected-overload", want: `"function"`},
		{name: "tailrec-bare-reference", want: "0"},
		{name: "tailrec-deep", want: "0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if !*runRegressions && strings.HasPrefix(c.name, "tailrec-") {
				t.Skip("use -tsplus-regressions to run tail-recursion contracts")
			}
			text, err := os.ReadFile(filepath.Join("testdata", c.name+".ts"))
			if err != nil {
				t.Fatal(err)
			}
			p := newProgram(t, map[string]string{"/src/main.ts": string(text)}, []string{"/src/main.ts"}, &core.CompilerOptions{
				Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS,
				Strict: core.TSTrue, OutDir: "/out", Types: []string{},
			})
			ds := diagnostics(t.Context(), p)
			if c.code != 0 {
				if !slices.ContainsFunc(ds, func(d *ast.Diagnostic) bool { return d.Code() == c.code }) {
					t.Fatalf("expected diagnostic TS%d, got %v", c.code, ds)
				}
				return
			}
			requireNoDiagnostics(t, ds)
			if got := execute(t, emit(t, p), core.ModuleKindCommonJS, "m.result"); got != c.want {
				t.Fatalf("runtime = %s, want %s", got, c.want)
			}
		})
	}
}
