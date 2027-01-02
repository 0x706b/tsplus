package neoscriptbaseline

import (
	"fmt"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/fsbaselineutil"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestDiagnosticAndSourceTextIsNotLibraryHelp(t *testing.T) {
	t.Parallel()
	p := New()
	for _, text := range []string{
		`error TS2322: Type '"one or more: a, neoscript"' is not assignable to type 'never'.`,
		`3 const x: never = "one or more: a, neoscript";`,
		`3 const x: never = "Argument for '--lib' option must be: 'es5', 'neoscript'.";`,
		`error TS2322: Type '"rators, decorators.legacy, neoscript"' is not assignable to type 'never'.`,
		"--- nonIncremental /project/main.js\n+++ incremental /project/main.js\n@@ -1 +1 @@\n-one or more: es5, neoscript\n+one or more: a, neoscript\n",
	} {
		assert.Equal(t, p.Output(text), text)
		assert.Equal(t, p.OutputDiff(text), text)
	}
	// Even an emitted template containing a complete help document is source, not output.
	source := "--- nonIncremental /main.js\n+++ incremental /main.js\n@@ -1 +1 @@\n-tsc: The TypeScript Compiler - Version FakeTSVersion\n-Specify a set of bundled library declaration files that describe the target runtime environment.\n-one or more: es5, neoscript\n"
	assert.Equal(t, p.OutputDiff(source), source)
}

func TestArtifactCaseSensitivity(t *testing.T) {
	t.Parallel()
	for _, sensitivity := range []tspath.CaseSensitivity{tspath.CaseSensitive, tspath.CaseInsensitive} {
		t.Run(sensitivity.String(), func(t *testing.T) {
			t.Parallel()

			p := New()
			c := tsoptions.NewParsedCommandLine(&core.CompilerOptions{
				NeoscriptEnabled: core.TSFalse, Incremental: core.TSTrue,
				ConfigFilePath: "/project/tsconfig.json", TsBuildInfoFile: "/project/Cache.tsbuildinfo",
			}, nil, nil, "/project", sensitivity)
			p.Observe(c, true)
			raw := `{"version":"FakeTSVersion","options":{"neoscriptEnabled":false}}`
			want := `{"version":"FakeTSVersion"}`
			readable := fmt.Sprintf(`{"options":{"neoscriptEnabled":false},"size":%d}`, len(raw))
			snapshot := &fsbaselineutil.Snapshot{Snap: map[string]*fsbaselineutil.DiffEntry{
				"/project/cache.tsbuildinfo": {Content: raw},
			}}
			if sensitivity == tspath.CaseSensitive {
				assert.Equal(t, p.FormatContent("/project/cache.tsbuildinfo", raw, snapshot), raw)
				assert.Equal(t, p.FormatContent("/project/cache.tsbuildinfo.readable.baseline.txt", readable, snapshot), readable)
			} else {
				assert.Equal(t, p.FormatContent("/project/cache.tsbuildinfo", raw, snapshot), want)
				assert.Equal(t, p.FormatContent("/project/CACHE.tsbuildinfo.readable.baseline.txt", readable, snapshot), fmt.Sprintf(`{"size":%d}`, len(want)))
				incorrect := `{"options":{"neoscriptEnabled":false},"size":999}`
				assert.Equal(t, p.FormatContent("/project/cache.tsbuildinfo.readable.baseline.txt", incorrect, snapshot), incorrect)
			}
		})
	}
}
