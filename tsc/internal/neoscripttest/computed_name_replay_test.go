package neoscripttest

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func TestNeoscriptComputedNameDependencyFirstEmit(t *testing.T) {
	t.Parallel()
	fs := bundled.WrapFS(vfstest.FromMap(map[string]string{
		"/src/keys.ts": `/** @@ type Keys
 * @@ companion KeysOps */
export interface Keys {}
/** @@ static KeysOps token
 * @@ location "./keys.js" */
export const token: unique symbol = Symbol("token");`,
		"/src/model.ts": `import { Keys } from "./keys.js";
export class Model {
 [Keys.token](): number { return 1; }
}
export const ordinary = Keys.token;`,
		"/src/main.ts": `import { Model } from "./model.js";
function pick(value: {[key: symbol]: () => number}, flag: "a"): number;
function pick(value: Model, flag: "b"): number;
function pick(value: unknown, flag: string): number { return 1; }
export const result = pick(new Model(), "b");`,
	}, tspath.CaseSensitive))
	options := &core.CompilerOptions{Strict: core.TSTrue, Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, OutDir: "/out", Types: []string{}}
	p, err := compiler.NewProgram(t.Context(), compiler.ProgramOptions{
		Config:         tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{"/src/main.ts"}, nil, "/src", fs.CaseSensitivity()),
		SingleThreaded: core.TSTrue,
		Host:           compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	main := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), main)
	for _, call := range neoscriptNodes(main, ast.KindCallExpression) {
		checker.GetResolvedSignatureForSignatureHelp(call, 2, c)
	}
	release()
	requireNoDiagnostics(t, p.GetSemanticDiagnostics(t.Context(), main))
	model := p.GetSourceFile("/src/model.ts")
	requireNoDiagnostics(t, p.GetSemanticDiagnostics(t.Context(), model))
	var output string
	result := p.Emit(t.Context(), compiler.EmitOptions{
		TargetSourceFiles: []*ast.SourceFile{model},
		WriteFile: func(name tspath.RootedFilePath, text string, _ *compiler.WriteFileData) error {
			if name == "/out/model.js" {
				output = text
			}
			return nil
		},
	})
	requireNoDiagnostics(t, result.Diagnostics)
	if output == "" || strings.Contains(output, "Keys.token") {
		t.Fatalf("computed name was not lowered:\n%s", output)
	}
}
