package tsctests

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/execute"
	"github.com/microsoft/TypeScript/tsc/internal/fswatch"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

// BenchmarkNeoscriptWatch measures a complete mock watch cycle, including checking
// and emit, but excluding OS notification delivery and debounce delays.
func BenchmarkNeoscriptWatch(b *testing.B) {
	for _, mode := range []string{"ordinary-disabled", "ordinary-enabled", "annotation", "map"} {
		b.Run(mode, func(b *testing.B) {
			const root = "/home/src/workspaces/project/"
			files := FileMap{
				root + "tsconfig.json": fmt.Sprintf(`{"compilerOptions":{"neoscriptEnabled":%v,"incremental":true,"module":"esnext","outDir":"out"},"files":["main.ts"]}`, mode != "ordinary-disabled"),
				root + "main.ts":       "export const value = 0;",
				neoscriptDefaultLibPath: `/** @@ macro pipeable */ declare function Pipeable<F>(f:F):F;
/** @@ macro Derive */ declare function Derive<A>(explain?:"explain"):A;
/** @@ macro Do */ declare function Do<A>(f:(_: {
/** @@ macro Bind */ <X>(a:X):X
})=>A):A;`,
			}
			if mode == "annotation" || mode == "map" {
				files[root+"tsconfig.json"] = `{"compilerOptions":{"neoscriptEnabled":true,"incremental":true,"declaration":true,"module":"esnext","neoscriptConfig":"./maps.data","outDir":"out"},"files":["main.ts","model.ts","extensions.ts"]}`
				files[root+"model.ts"] = `/** @@ type Box */ export interface Box {value:number}`
				files[root+"main.ts"] = `import {Box} from "./model"; export const value = ({value:0} as Box).read();`
				files[root+"extensions.ts"] = `/** @@ fluent Box read */ export function read(self:import("./model").Box,__neoscriptTrace?:string):0{return 0}`
				files[root+"maps.data"] = `{"importMap":{".*extensions.ts$":"./extensions"},"traceMap":{".*main.ts$":"mapped0"}}`
			}
			sys := newTestSys(&tscInput{files: files}, false)
			ctx, cancel := context.WithCancel(b.Context())
			defer cancel()
			result := execute.CommandLine(ctx, sys, []string{"--watch", "--pretty", "false"}, sys)
			if result.Watcher == nil {
				b.Fatal("watcher was not created")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				sys.clearOutput()
				value := strconv.Itoa(i%2 + 1)
				path, text, output, expected := root+"main.ts", "export const value = "+value+";", root+"out/main.js", "= "+value+";"
				switch mode {
				case "annotation":
					path = root + "extensions.ts"
					text = `/** @@ fluent Box read */ export function read(self:import("./model").Box):` + value + `{return ` + value + `}`
					output, expected = root+"out/main.d.ts", "value: "+value
				case "map":
					path = root + "maps.data"
					text = `{"importMap":{".*extensions.ts$":"./extensions"},"traceMap":{".*main.ts$":"mapped` + value + `"}}`
					expected = "mapped" + value
				}
				if err := sys.fsFromFileMap().WriteFile(tspath.RootedFilePathFromAbsolute(path), text); err != nil {
					b.Fatal(err)
				}
				sys.mockWatchBackend.SendEvents([]fswatch.Event{{Kind: fswatch.EventUpdate, Path: path}})
				result.Watcher.DoCycle(ctx)
				js, ok := sys.fsFromFileMap().ReadFile(tspath.RootedFilePathFromAbsolute(output))
				if !ok || !strings.Contains(js, expected) {
					b.Fatalf("stale watch output: %s", js)
				}
			}
		})
	}
}
