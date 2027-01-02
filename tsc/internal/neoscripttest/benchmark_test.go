package neoscripttest

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func benchmarkSource(kind string, size int) string {
	var source strings.Builder
	switch kind {
	case "ordinary":
		source.WriteString(`export interface Box<A> { readonly value: A }
export function map<A, B>(self: Box<A>, f: (a: A) => B): Box<B> { return {value: f(self.value)} }
`)
	case "operator-fallback":
		source.WriteString(unrelatedOperator)
		fmt.Fprintf(&source, "export const result=0%s;\n", strings.Repeat("+1", size))
		return source.String()
	case "operator-chain":
		source.WriteString(operatorChainLibrary)
		source.WriteString("export const result = ")
		source.WriteString(operatorChainExpression(size))
		source.WriteString(";\n")
		return source.String()
	case "fluent":
		source.WriteString(fluentLibrary)
	case "fluent-chain":
		source.WriteString(fluentLibrary)
		source.WriteString("export const result = ({value: 1} as Box<number>)")
		source.WriteString(strings.Repeat(".map(n => n)", size))
		source.WriteString(";\n")
		return source.String()
	case "derivation":
		source.WriteString("export {};\n")
	case "recursive":
		source.WriteString(evidenceLibrary + `
/** @@ derive Show lazy */
export function lazy<A>(...args:[f:(self:Show<A>)=>Show<A>]):Show<A> {
 const result=args[0]({show:a=>result.show(a)});return result;
}
/** @@ derive Show<_> 0 */
export function array<A extends readonly unknown[]>(...args:[element:Show<A[number]>]):Show<A> {
 return {show:values=>"["+values.map(args[0].show).join(";")+"]"};
}
`)
	case "union":
		source.WriteString(unificationTypes)
	}
	for i := range size {
		switch kind {
		case "ordinary":
			fmt.Fprintf(&source, "export const v%d = map({value:%d}, n => n.toFixed());\n", i, i)
		case "fluent":
			fmt.Fprintf(&source, "export const v%d = ({value:%d} as Box<number>).map(n => n.toFixed());\n", i, i)
		case "derivation":
			fmt.Fprintf(&source, "export const v%d = Derive<{label: \"%d\", nested: {tuple: [\"a\", 1]}}>();\n", i, i)
		case "recursive":
			fmt.Fprintf(&source, "interface Tree%d {value%d:number;children:Tree%d[]}\nexport const v%d=Derive<Show<Tree%d>>();\n", i, i, i, i, i)
		case "union":
			fmt.Fprintf(&source, "export const v%d = Math.random() ? a : b;\n", i)
		}
	}
	return source.String()
}

func BenchmarkNeoscriptCheck(b *testing.B) {
	for _, kind := range []string{"ordinary", "operator-fallback", "operator-chain", "fluent", "fluent-chain", "derivation", "recursive", "union"} {
		for _, size := range []int{10, 100} {
			for _, enabled := range []core.Tristate{core.TSFalse, core.TSTrue} {
				if kind != "ordinary" && kind != "operator-fallback" && enabled == core.TSFalse {
					continue
				}
				b.Run(fmt.Sprintf("%s/%d/%v", kind, size, enabled), func(b *testing.B) {
					files := map[string]string{"/src/main.ts": benchmarkSource(kind, size)}
					options := &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, NeoscriptEnabled: enabled}
					b.ReportAllocs()
					b.ResetTimer()
					for range b.N {
						p := newProgram(b, files, []string{"/src/main.ts"}, options)
						if ds := diagnostics(b.Context(), p); len(ds) != 0 {
							b.Fatalf("unexpected diagnostics: %v", ds)
						}
					}
				})
			}
		}
	}
}

// BenchmarkNeoscriptCheckerMemory measures retained semantic heaps after binding a
// shared program. It excludes program construction but includes pool bookkeeping.
func BenchmarkNeoscriptCheckerMemory(b *testing.B) {
	for _, count := range []int{1, 2, 4} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			var retained int64
			for range b.N {
				p := newProgram(b, map[string]string{
					"/src/main.ts":  benchmarkSource("fluent", 100),
					"/src/other.ts": "export {};",
				}, []string{"/src/main.ts", "/src/other.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Checkers: &count})
				p.BindSourceFiles()
				runtime.GC()
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				p.ForEachCheckerParallel(func(_ int, c *checker.Checker) {
					if ds := c.GetDiagnostics(b.Context(), p.GetSourceFile("/src/main.ts")); len(ds) != 0 {
						b.Errorf("unexpected diagnostics: %v", ds)
					}
				})
				runtime.GC()
				runtime.ReadMemStats(&after)
				retained += int64(after.HeapAlloc) - int64(before.HeapAlloc)
				runtime.KeepAlive(p)
			}
			b.ReportMetric(float64(retained)/float64(b.N*count), "retained-B/checker")
		})
	}
}
