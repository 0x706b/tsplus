package neoscriptbaseline

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/fsbaselineutil"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func config(flag core.Tristate) *tsoptions.ParsedCommandLine {
	return tsoptions.NewParsedCommandLine(&core.CompilerOptions{
		NeoscriptEnabled: flag, Incremental: core.TSTrue,
		ConfigFilePath: "/project/tsconfig.json", ShowConfig: core.TSTrue,
	}, nil, nil, "/project", tspath.CaseSensitive)
}

func TestBuildInfoProjection(t *testing.T) {
	t.Parallel()
	for _, options := range []string{`"neoscriptEnabled":false`, `"strict":true,"neoscriptEnabled":false`} {
		t.Run(options, func(t *testing.T) {
			t.Parallel()

			p := New()
			c := config(core.TSFalse)
			p.Observe(c, true)
			p.Observe(c, false) // Re-observing a cached resolved config must retain its origin.
			path := c.GetBuildInfoFileName().AsString()
			raw := `{"version":"FakeTSVersion","fileNames":["./é.ts"],"options":{` + options + `},"errors":true}`
			want := `{"version":"FakeTSVersion","fileNames":["./é.ts"],"errors":true}`
			readableOptions := ""
			if strings.Contains(options, "strict") {
				want = `{"version":"FakeTSVersion","fileNames":["./é.ts"],"options":{"strict":true},"errors":true}`
				readableOptions = "  \"options\": {\n    \"strict\": true\n  },\n"
			}
			snapshot := &fsbaselineutil.Snapshot{Snap: map[string]*fsbaselineutil.DiffEntry{path: {Content: raw}}}
			assert.Equal(t, p.FormatContent(path, raw, snapshot), want)
			assert.Equal(t, snapshot.Snap[path].Content, raw)
			assert.Equal(t, c.CompilerOptions().NeoscriptEnabled, core.TSFalse)
			readable := fmt.Sprintf(`{"version":"FakeTSVersion","options":{%s},"size":%d,"errors":true}`, options, len(raw))
			wantReadable := fmt.Sprintf(`{"version":"FakeTSVersion",%s"size":%d,"errors":true}`, core.IfElse(readableOptions == "", "", `"options":{"strict":true},`), len(want))
			assert.Equal(t, p.FormatContent(path+".readable.baseline.txt", readable, snapshot), wantReadable)
			pretty := fmt.Sprintf("{\n  \"version\": \"FakeTSVersion\",\n  \"options\": {\"neoscriptEnabled\": false},\n  \"size\": %d\n}", len(raw))
			assert.Equal(t, p.FormatContent(path+".readable.baseline.txt", pretty, snapshot), fmt.Sprintf("{\n  \"version\": \"FakeTSVersion\",\n  \"size\": %d\n}", len(want)))
			assert.Equal(t, p.FormatContent(path, "Some random string"+raw, snapshot), "Some random string"+want)
			assert.Equal(t, p.FormatContent(path, "broken {", snapshot), "broken {")
			assert.Equal(t, p.FormatContent("/project/source.ts", raw, snapshot), raw)
			assert.Equal(t, p.FormatContent("/other/cache.tsbuildinfo", raw, snapshot), raw)
		})
	}
}

func TestExplicitFixturesRemainUnfiltered(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		flag     core.Tristate
		injected bool
	}{
		{"explicit false", core.TSFalse, false},
		{"explicit true", core.TSTrue, false},
		{"enabled host fallback", core.TSTrue, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			p := New()
			inherited := config(core.TSFalse)
			p.Observe(inherited, true)
			p.Observe(config(test.flag), test.injected)
			raw := `{"options":{"neoscriptEnabled":false}}`
			assert.Equal(t, p.FormatContent(inherited.GetBuildInfoFileName().AsString(), raw, nil), raw)
			assert.Equal(t, p.Output(`{"compilerOptions":{"neoscriptEnabled":false}}`), `{"compilerOptions":{"neoscriptEnabled":false}}`)
		})
	}
}

func TestShowConfigProjection(t *testing.T) {
	t.Parallel()
	p := New()
	c := config(core.TSFalse)
	p.Observe(c, true)
	raw := "{\n    \"compilerOptions\": {\n        \"neoscriptEnabled\": false\n    },\n    \"files\": [\n        \"./main.ts\"\n    ]\n}\n"
	want := "{\n    \"compilerOptions\": {},\n    \"files\": [\n        \"./main.ts\"\n    ]\n}\n"
	assert.Equal(t, p.Output(raw), want)
	// A similarly named field outside compilerOptions must not disappear.
	assert.Equal(t, p.Output(`{"neoscriptEnabled":false}`), `{"neoscriptEnabled":false}`)
	assert.Equal(t, p.Output(`{"compilerOptions":{"neoscriptEnabled":true}}`), `{"compilerOptions":{"neoscriptEnabled":true}}`)
	assert.Equal(t, p.Output("error TS1234: neoscript\n"), "error TS1234: neoscript\n")
}

func TestPublicOptionProjection(t *testing.T) {
	t.Parallel()
	p := New()
	header := "tsc: The TypeScript Compiler - Version FakeTSVersion\n"
	description := "Specify a set of bundled library declaration files that describe the target runtime environment.\n"
	raw := header + "\x1b[94m--neoscriptEnabled\x1b[39m\nEnable neoscript annotations and language features.\ntype: boolean\ndefault: true\n\n" +
		"\x1b[94m--strict\x1b[39m\nEnable strict checking.\n\n" + description +
		"one or more: es5, neoscript\nerror TS6046: Argument for '--lib' option must be: 'es5', 'es6', 'es2015', 'neoscript'.\n" +
		"error TS9999: example, neoscript\n"
	want := header + "\x1b[94m--strict\x1b[39m\nEnable strict checking.\n\n" + description + "one or more: es5\nerror TS6046: Argument for '--lib' option must be: 'es5', 'es6', 'es2015'.\nerror TS9999: example, neoscript\n"
	assert.Equal(t, p.Output(raw), want)
	p.Disable()
	assert.Equal(t, p.Output(raw), raw)
}
