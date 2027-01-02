package neoscripttest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
)

func TestNeoscriptDerivationLiterals(t *testing.T) {
	t.Parallel()

	const source = `
export const t = Derive<true>();
export const f = Derive<false>();
export const n = Derive<null>();
export const posBig = Derive<1n>();
export const negBig = Derive<-1n>();
export const zeroBig = Derive<0n>();
export const posNum = Derive<42>();
export const negNum = Derive<-42>();
export const str = Derive<"hello">();
export const mixed = Derive<{ a: true; b: false; c: null; d: 1n; e: -2n; f: -3 }>();

export const runtimeChecks = {
	t: t === true,
	f: f === false,
	n: n === null,
	posBig: typeof posBig === "bigint" && posBig === 1n,
	negBig: typeof negBig === "bigint" && negBig === -1n,
	zeroBig: typeof zeroBig === "bigint" && zeroBig === 0n,
	posNum: posNum === 42,
	negNum: negNum === -42,
	str: str === "hello",
	mixedA: mixed.a === true,
	mixedB: mixed.b === false,
	mixedC: mixed.c === null,
	mixedD: typeof mixed.d === "bigint" && mixed.d === 1n,
	mixedE: typeof mixed.e === "bigint" && mixed.e === -2n,
	mixedF: mixed.f === -3,
};
`

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String(), func(t *testing.T) {
			t.Parallel()
			opts := &core.CompilerOptions{
				Target: core.ScriptTargetES2020,
				Module: module,
				Strict: core.TSTrue,
				OutDir: "/out",
				Types:  []string{},
			}
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, opts)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)

			got := execute(t, out, module, "Object.values(m.runtimeChecks).every(Boolean)")
			if got != "true" {
				t.Fatalf("runtimeChecks failed: %s\n%s", got, out["/out/main.js"])
			}

			// Verify emitted negative literals use unary minus around nonnegative literals.
			parsed := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/out/main.js"}, out["/out/main.js"], core.ScriptKindJS)
			var foundNegNum, foundNegBig, foundMixedNegBig, foundMixedNegNum bool
			var visit func(*ast.Node) bool
			visit = func(node *ast.Node) bool {
				if ast.IsPrefixUnaryExpression(node) && node.AsPrefixUnaryExpression().Operator == ast.KindMinusToken {
					operand := node.AsPrefixUnaryExpression().Operand
					if ast.IsNumericLiteral(operand) {
						switch operand.Text() {
						case "42":
							foundNegNum = true
						case "3":
							foundMixedNegNum = true
						}
					} else if ast.IsBigIntLiteral(operand) {
						switch operand.Text() {
						case "1n":
							foundNegBig = true
						case "2n":
							foundMixedNegBig = true
						}
					}
				}
				return node.ForEachChild(visit)
			}
			visit(parsed.AsNode())
			if !foundNegNum || !foundNegBig || !foundMixedNegBig || !foundMixedNegNum {
				t.Fatalf("expected unary minus around nonnegative literals (negNum=%v negBig=%v mixedNegBig=%v mixedNegNum=%v)\n%s",
					foundNegNum, foundNegBig, foundMixedNegBig, foundMixedNegNum, out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptDerivationImplicitNullPrecedence(t *testing.T) {
	t.Parallel()

	const source = `
let reads = 0;
const holder = {
	get value(): null {
		reads++;
		return null;
	},
};
/** @@ implicit */
export const customNull: null = holder.value;
const derived = Derive<null>();
export const result = [derived === null, reads];
`

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String(), func(t *testing.T) {
			t.Parallel()
			opts := &core.CompilerOptions{
				Target: core.ScriptTargetES2020,
				Module: module,
				Strict: core.TSTrue,
				OutDir: "/out",
				Types:  []string{},
			}
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, opts)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)

			if got := execute(t, out, module, "m.result"); got != "[true,1]" {
				t.Fatalf("runtime = %s, want [true,1]\n%s", got, out["/out/main.js"])
			}
			// Verify the emitted code references customNull rather than a literal null.
			parsed := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/out/main.js"}, out["/out/main.js"], core.ScriptKindJS)
			var foundDerivedCustomNull bool
			var visit func(*ast.Node) bool
			visit = func(node *ast.Node) bool {
				if ast.IsVariableDeclaration(node) && ast.IsIdentifier(node.Name()) && node.Name().Text() == "derived" {
					init := node.Initializer()
					if init != nil && init.Kind != ast.KindNullKeyword {
						foundDerivedCustomNull = true
					}
				}
				return node.ForEachChild(visit)
			}
			visit(parsed.AsNode())
			if !foundDerivedCustomNull {
				t.Fatalf("expected Derive<null>() to use implicit customNull instead of literal null\n%s", out["/out/main.js"])
			}
		})
	}
}
