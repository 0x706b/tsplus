package tsplustransforms

import (
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func BenchmarkLowerDoStatementGroup(b *testing.B) {
	for _, size := range []int{32, 256, 2048} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			file := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/do.ts"}, "Do($ => {"+strings.Repeat("0;", size)+"return $(0);});", core.ScriptKindTS)
			call := file.Statements.Nodes[0].Expression()
			terminal := call.Arguments()[0].Body().Statements()[size]
			steps := []tsplus.DoStep{{Statement: terminal, Effect: terminal.Expression().Arguments()[0], ReturnBound: true}}
			// Isolate list assembly from the costs of visiting expressions and checking types.
			visit := func(node *ast.Node) *ast.Node { return node }
			b.ReportAllocs()
			for b.Loop() {
				var tx FluentTransformer
				tx.NewTransformer(visit, nil)
				tx.lowerDo(call, steps)
			}
		})
	}
}
