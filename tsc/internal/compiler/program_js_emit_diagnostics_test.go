package compiler

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/tracing"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
	"gotest.tools/v3/assert"
)

func diagnosticCodes(diags []*ast.Diagnostic) []int32 {
	codes := make([]int32, len(diags))
	for i, d := range diags {
		codes[i] = d.Code()
	}
	slices.Sort(codes)
	return codes
}

func TestGetJavaScriptEmitDiagnostics(t *testing.T) {
	t.Parallel()

	t.Run("reports TS18027 under noEmit while GetSemanticDiagnostics suppresses it", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/src/collision.ts": `function test() {
    let WeakMap;
    let WeakSet;
    class C {
        #x;
    }
}
`,
		}
		fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
		options := &core.CompilerOptions{
			Strict: core.TSFalse,
			Target: core.ScriptTargetES2015,
			NoEmit: core.TSTrue,
		}
		config := tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/src/collision.ts"}, nil, "/src", tspath.CaseSensitive)
		host := NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)
		program, err := NewProgram(t.Context(), ProgramOptions{
			Config:         config,
			SingleThreaded: core.TSTrue,
			Host:           host,
		})
		assert.NilError(t, err)
		file := program.GetSourceFile("/src/collision.ts")
		assert.Assert(t, file != nil)

		semCodes := diagnosticCodes(program.GetSemanticDiagnostics(t.Context(), file))
		assert.Assert(t, !slices.Contains(semCodes, 18027), "GetSemanticDiagnostics must keep filtering TS18027 under noEmit, got %v", semCodes)

		emitCodes := diagnosticCodes(program.GetJavaScriptEmitDiagnostics(t.Context(), file))
		assert.Assert(t, slices.Contains(emitCodes, 18027), "GetJavaScriptEmitDiagnostics must report TS18027 under noEmit, got %v", emitCodes)
	})

	t.Run("honors ts-ignore and ts-expect-error directives", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/src/directives.ts": `// @ts-ignore
const ignored: number = "ok";
// @ts-expect-error
const expected: number = "ok";
// @ts-expect-error
const unused: number = 1;
export { ignored, expected, unused };
`,
		}
		fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
		options := &core.CompilerOptions{Strict: core.TSTrue, NoEmit: core.TSTrue}
		config := tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/src/directives.ts"}, nil, "/src", tspath.CaseSensitive)
		host := NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)
		program, err := NewProgram(t.Context(), ProgramOptions{
			Config:         config,
			SingleThreaded: core.TSTrue,
			Host:           host,
		})
		assert.NilError(t, err)
		file := program.GetSourceFile("/src/directives.ts")
		codes := diagnosticCodes(program.GetJavaScriptEmitDiagnostics(t.Context(), file))
		// TS2578: Unused '@ts-expect-error' directive. The two suppressed TS2322 errors must not appear.
		assert.DeepEqual(t, codes, []int32{2578})
	})

	t.Run("reports binding and global diagnostics", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/src/a.ts": `export function f(x: number, x: number) { return x; }`,
		}
		fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
		// noLib triggers global diagnostic TS2318 (Cannot find global type 'Array', etc.).
		options := &core.CompilerOptions{NoLib: core.TSTrue, NoEmit: core.TSTrue}
		config := tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/src/a.ts"}, nil, "/src", tspath.CaseSensitive)
		host := NewCompilerHost(fs, "", nil, nil, nil)
		program, err := NewProgram(t.Context(), ProgramOptions{
			Config:         config,
			SingleThreaded: core.TSTrue,
			Host:           host,
		})
		assert.NilError(t, err)
		file := program.GetSourceFile("/src/a.ts")
		diags := program.GetJavaScriptEmitDiagnostics(t.Context(), file)
		codes := diagnosticCodes(diags)
		assert.Assert(t, slices.Contains(codes, 2300), "expected binding error TS2300 (Duplicate identifier), got %v", codes)
		assert.Assert(t, slices.Contains(codes, 2318), "expected global error TS2318 (Cannot find global type), got %v", codes)
	})

	t.Run("does not run a whole-project semantic pass", func(t *testing.T) {
		t.Parallel()
		files := map[string]any{
			"/src/good.ts":       `export const ok: number = 1;`,
			"/src/unused-bad.ts": `export const bad: number = "not-a-number";`,
		}
		fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
		tr, err := tracing.StartTracing(fs, "/trace", "", true)
		assert.NilError(t, err)

		options := &core.CompilerOptions{Strict: core.TSTrue, NoEmit: core.TSTrue}
		config := tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/src/good.ts", "/src/unused-bad.ts"}, nil, "/src", tspath.CaseSensitive)
		host := NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)
		program, err := NewProgram(t.Context(), ProgramOptions{
			Config:         config,
			SingleThreaded: core.TSTrue,
			Host:           host,
			Tracing:        tr,
		})
		assert.NilError(t, err)
		good := program.GetSourceFile("/src/good.ts")
		diags := program.GetJavaScriptEmitDiagnostics(t.Context(), good)
		assert.Equal(t, len(diags), 0, "unrelated error in unused-bad.ts must not block good.ts: %v", diags)
		assert.NilError(t, tr.StopTracing())

		raw, ok := fs.ReadFile("/trace/trace.json")
		assert.Assert(t, ok, "expected trace.json to be written")
		var events []struct {
			Name string         `json:"name"`
			Ph   string         `json:"ph"`
			Args map[string]any `json:"args"`
		}
		assert.NilError(t, json.Unmarshal([]byte(raw), &events))
		var checked []string
		for _, ev := range events {
			if ev.Name == "checkSourceFile" && ev.Ph != "E" {
				if p, ok := ev.Args["path"].(string); ok {
					checked = append(checked, p)
				}
			}
		}
		assert.DeepEqual(t, checked, []string{"/src/good.ts"})
	})
}
