package neoscripttest

import (
	"fmt"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func TestNeoscriptSkippedJavaScriptStillEmitsDeclarations(t *testing.T) {
	t.Parallel()
	for _, enabled := range []core.Tristate{core.TSFalse, core.TSTrue} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{
				"/src/main.js":  `export const value = 1;`,
				"/src/other.js": `export const value = 2;`,
			}, []string{"/src/main.js", "/src/other.js"}, &core.CompilerOptions{NeoscriptEnabled: enabled, AllowJs: core.TSTrue, Declaration: core.TSTrue, Types: []string{}})
			var mu sync.Mutex
			outputs := map[string]string{}
			result := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(path tspath.RootedFilePath, text string, _ *compiler.WriteFileData) error {
				mu.Lock()
				defer mu.Unlock()
				outputs[path.AsString()] = text
				return nil
			}})
			if !result.EmitSkipped {
				t.Fatal("JavaScript output should be blocked from overwriting input")
			}
			for _, path := range []string{"/src/main.d.ts", "/src/other.d.ts"} {
				if outputs[path] == "" {
					t.Fatalf("skipped JavaScript suppressed valid declaration %s: %v", path, outputs)
				}
			}
			if len(outputs) != 2 {
				t.Fatalf("unexpected outputs: %v", outputs)
			}
		})
	}
}
