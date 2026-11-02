package tsplustest

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func TestTsPlusDeclarationProjectReference(t *testing.T) {
	files := map[string]any{
		"/producer/tsconfig.json":    `{"compilerOptions":{"composite":true,"declarationMap":true,"removeComments":true,"strict":true,"target":"es2020","module":"esnext","outDir":"dist","types":[]},"files":["lib.ts"]}`,
		"/producer/package.json":     `{"name":"producer","types":"dist/lib.d.ts"}`,
		"/producer/lib.ts":           strings.ReplaceAll(fluentLibrary, `"./lib.js"`, `"producer"`),
		"/src/node_modules/producer": vfstest.Symlink("/producer"),
		"/src/tsconfig.json":         `{"compilerOptions":{"strict":true,"target":"es2020","module":"esnext","declaration":true,"outDir":"/out","types":[]},"files":["main.ts"],"references":[{"path":"../producer"}]}`,
		"/src/main.ts":               `import {Box} from "producer"; export const result=({value:1} as Box<number>).map(n=>n.toFixed()); const s:string=result.value;`,
	}
	fs := bundled.WrapFS(vfstest.FromMap(files, tspath.CaseSensitive))
	makeProgram := func(configPath tspath.RootedFilePath) *compiler.Program {
		config, ds := tsoptions.GetParsedCommandLineOfConfigFile(configPath, nil, nil, tsoptions.NewDefaultParseConfigHost(fs), nil)
		requireNoDiagnostics(t, ds)
		program, err := compiler.NewProgram(t.Context(), compiler.ProgramOptions{ProgramConfig: compiler.ProgramConfig{Config: config, SingleThreaded: core.TSFalse}, ProgramHosts: compiler.ProgramHosts{Host: compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)}})
		if err != nil {
			t.Fatal(err)
		}
		return program
	}
	producer := makeProgram("/producer/tsconfig.json")
	requireNoDiagnostics(t, diagnostics(t.Context(), producer))
	outputs := emit(t, producer)
	for name, text := range outputs {
		if err := fs.WriteFile(tspath.RootedFilePathFromNormalized(name), text); err != nil {
			t.Fatal(err)
		}
	}
	var sourceMap struct {
		Sources  []string `json:"sources"`
		Mappings string   `json:"mappings"`
	}
	if err := json.Unmarshal([]byte(outputs["/producer/dist/lib.d.ts.map"]), &sourceMap); err != nil {
		t.Fatal(err)
	}
	if len(sourceMap.Sources) != 1 || !strings.HasSuffix(sourceMap.Sources[0], "lib.ts") || sourceMap.Mappings == "" {
		t.Fatalf("invalid declaration map: %+v", sourceMap)
	}
	consumer := makeProgram("/src/tsconfig.json")
	requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
	if consumer.GetSourceFile("/producer/lib.ts") != nil || consumer.GetSourceFile("/producer/dist/lib.d.ts") == nil {
		t.Fatal("consumer must use referenced declarations, not producer source")
	}
	out := emit(t, consumer)
	if !strings.Contains(out["/out/main.d.ts"], "Box<string>") {
		t.Fatal(out["/out/main.d.ts"])
	}
}
