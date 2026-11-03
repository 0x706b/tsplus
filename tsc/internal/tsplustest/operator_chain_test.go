package tsplustest

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

const operatorChainLibrary = `
/** @tsplus type Verdict */
export interface Verdict<A> { readonly value: A }
export let calls = 0;
export const seen: number[] = [];
export function make(n: number): Verdict<number> { seen.push(n); return {value: n}; }
/** @tsplus fluent Verdict confirm
 * @tsplus location "./lib.js"
 */
export function confirm<A>(self: Verdict<A>): Verdict<A> { return self; }
/** @tsplus operator Verdict &&
 * @tsplus location "./lib.js"
 */
export function and<A>(left: Verdict<A>, right: Verdict<A>): Verdict<A> { calls++; return left; }
`

func operatorChainExpression(size int) string {
	var b strings.Builder
	for i := range size {
		if i != 0 {
			b.WriteString(" && ")
		}
		fmt.Fprintf(&b, "make(%d).confirm()", i)
	}
	return b.String()
}

func TestTsPlusOperatorChainPlans(t *testing.T) {
	t.Parallel()
	for _, size := range []int{32, 128} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			t.Parallel()
			source := `import {make} from "./lib.js";
import type {Verdict} from "./lib.js";
export const result: Verdict<number> = ` + operatorChainExpression(size) + ";"
			p := newProgram(t, map[string]string{"/src/lib.ts": operatorChainLibrary, "/src/main.ts": source}, []string{"/src/lib.ts", "/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			count := 0
			for _, node := range tsPlusNodes(file, ast.KindBinaryExpression) {
				result, ok := c.TsPlusResult(node)
				if !ok || len(result.Plan.Operations) != 1 || len(result.Selections) != 1 {
					t.Fatal("operator chain lost a selected operation")
				}
				count++
			}
			if count != size-1 {
				t.Fatalf("got %d operator plans, want %d", count, size-1)
			}
		})
	}
}

func TestTsPlusOperatorChainReplay(t *testing.T) {
	t.Parallel()
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, mode := range []string{"checked", "direct", "noCheck", "signatureHelp"} {
			t.Run(fmt.Sprintf("%v/%s", module, mode), func(t *testing.T) {
				t.Parallel()
				size := 24
				if mode == "signatureHelp" {
					size = 4
				}
				source := `import {make} from "./lib.js";
import type {Verdict} from "./lib.js";
export {calls, seen} from "./lib.js";
function wrap<T>(value: T): T { return value; }
function pick(value: Verdict<number>, flag: "a"): Verdict<number>;
function pick(value: Verdict<number>, flag: "b"): Verdict<number>;
function pick(value: Verdict<number>, flag: "a" | "b"): Verdict<number> { return value; }
export const result = pick(wrap(` + operatorChainExpression(size) + `), "b");`
				options := &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, Target: core.ScriptTargetES2020, Module: module, OutDir: "/out"}
				if mode == "noCheck" {
					options.NoCheck = core.TSTrue
				}
				p := newProgram(t, map[string]string{"/src/lib.ts": operatorChainLibrary, "/src/main.ts": source}, []string{"/src/lib.ts", "/src/main.ts"}, options)
				if mode == "signatureHelp" {
					file := p.GetSourceFile("/src/main.ts")
					c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
					for _, node := range tsPlusNodes(file, ast.KindCallExpression) {
						if ast.IsIdentifier(node.Expression()) && node.Expression().Text() == "pick" {
							checker.GetResolvedSignatureForSignatureHelp(node, 2, c)
						}
					}
					for _, node := range tsPlusNodes(file, ast.KindBinaryExpression) {
						if _, ok := c.TsPlusResult(node); ok {
							t.Fatal("signature help published a chain operation")
						}
					}
					release()
				}
				if mode == "checked" {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
				}
				var values []string
				for i := range size {
					values = append(values, strconv.Itoa(i))
				}
				want := "[0," + strconv.Itoa(size-1) + ",[" + strings.Join(values, ",") + "]]"
				for range 2 {
					out := emit(t, p)
					if got := execute(t, out, module, "[m.result.value,m.calls,m.seen]"); got != want {
						t.Fatalf("runtime=%s want=%s\n%s", got, want, out["/out/main.js"])
					}
				}
			})
		}
	}
}
