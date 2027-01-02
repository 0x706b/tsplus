package neoscripttest

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/sourcemap"
)

type decodedSourceMap struct {
	Sources        []string `json:"sources"`
	SourcesContent []string `json:"sourcesContent"`
	Mappings       string   `json:"mappings"`
	entries        []sourcemap.Mapping
}

func decodeSourceMapJSON(t *testing.T, raw string) decodedSourceMap {
	t.Helper()
	var sm decodedSourceMap
	if err := json.Unmarshal([]byte(raw), &sm); err != nil {
		t.Fatalf("failed to unmarshal source map: %v\n%s", err, raw)
	}
	decoder := sourcemap.DecodeMappings(sm.Mappings)
	for m := range decoder.Values() {
		if m.IsSourceMapping() {
			sm.entries = append(sm.entries, *m)
		}
	}
	if err := decoder.Error(); err != nil {
		t.Fatalf("failed to decode mappings: %v", err)
	}
	return sm
}

func decodeInlineSourceMap(t *testing.T, js string) decodedSourceMap {
	t.Helper()
	const prefix = "//# sourceMappingURL=data:application/json;base64,"
	_, encoded, ok := strings.CutLast(js, prefix)
	if !ok {
		t.Fatalf("missing inline source map comment:\n%s", js)
	}
	encoded = strings.TrimSpace(encoded)
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("failed to decode inline source map base64: %v", err)
	}
	return decodeSourceMapJSON(t, string(data))
}

func posOf(t *testing.T, text, needle string) (line, col int) {
	t.Helper()
	idx := strings.Index(text, needle)
	if idx < 0 {
		t.Fatalf("needle %q not found in:\n%s", needle, text)
	}
	return lineColOfOffset(text, idx)
}

func posOfAfter(t *testing.T, text, after, needle string) (line, col int) {
	t.Helper()
	start := strings.Index(text, after)
	if start < 0 {
		t.Fatalf("anchor %q not found in:\n%s", after, text)
	}
	idx := strings.Index(text[start+len(after):], needle)
	if idx < 0 {
		t.Fatalf("needle %q after %q not found in:\n%s", needle, after, text)
	}
	return lineColOfOffset(text, start+len(after)+idx)
}

func posOfNth(t *testing.T, text, needle string, n int) (line, col int) {
	t.Helper()
	offset := 0
	for i := range n {
		idx := strings.Index(text[offset:], needle)
		if idx < 0 {
			t.Fatalf("occurrence %d of %q not found in:\n%s", i+1, needle, text)
		}
		if i == n-1 {
			return lineColOfOffset(text, offset+idx)
		}
		offset += idx + len(needle)
	}
	t.Fatalf("invalid occurrence %d", n)
	return 0, 0
}

func lineColOfOffset(text string, offset int) (line, col int) {
	for i := range offset {
		if text[i] == '\n' {
			line++
			col = 0
		} else {
			col++
		}
	}
	return line, col
}

func (sm decodedSourceMap) mappingsAt(genLine, genCol int) []sourcemap.Mapping {
	var out []sourcemap.Mapping
	for _, m := range sm.entries {
		if m.GeneratedLine == genLine && int(m.GeneratedCharacter) == genCol {
			out = append(out, m)
		}
	}
	return out
}

func (sm decodedSourceMap) assertExactMapping(t *testing.T, label, js, genNeedle, src, srcNeedle string) {
	t.Helper()
	genLine, genCol := posOf(t, js, genNeedle)
	srcLine, srcCol := posOf(t, src, srcNeedle)
	sm.assertMappingPos(t, label, genLine, genCol, srcLine, srcCol, js, src)
}

func (sm decodedSourceMap) assertMappingPos(t *testing.T, label string, genLine, genCol, srcLine, srcCol int, js, src string) {
	t.Helper()
	hits := sm.mappingsAt(genLine, genCol)
	if len(hits) == 0 {
		t.Errorf("%s: no mapping at gen %d:%d (want src %d:%d)\nJS:\n%s\nSRC:\n%s\nALL:%s", label, genLine, genCol, srcLine, srcCol, js, src, sm.formatEntries())
		return
	}
	// sourcemap.Generator keeps the last entry at a shared generated position,
	// and decoded entries reflect that order. Match exact position on the effective entry.
	last := hits[len(hits)-1]
	if last.SourceLine != srcLine || int(last.SourceCharacter) != srcCol {
		t.Errorf("%s: at gen %d:%d got src %d:%d, want src %d:%d (all at pos: %+v)\nJS:\n%s\nSRC:\n%s", label, genLine, genCol, last.SourceLine, last.SourceCharacter, srcLine, srcCol, hits, js, src)
	}
}

func (sm decodedSourceMap) assertNoMappingAt(t *testing.T, label string, genLine, genCol int, js string) {
	t.Helper()
	if hits := sm.mappingsAt(genLine, genCol); len(hits) != 0 {
		t.Errorf("%s: unexpected mapping at gen %d:%d: %+v\nJS:\n%s", label, genLine, genCol, hits, js)
	}
}

func (sm decodedSourceMap) assertNoMappingsOnLine(t *testing.T, label string, genLine int, js string) {
	t.Helper()
	for _, m := range sm.entries {
		if m.GeneratedLine == genLine {
			t.Errorf("%s: unexpected mapping on generated line %d: %+v\nJS:\n%s", label, genLine, m, js)
		}
	}
}

func (sm decodedSourceMap) formatEntries() string {
	var b strings.Builder
	for _, m := range sm.entries {
		fmt.Fprintf(&b, "\n  gen %d:%d -> src[%d] %d:%d", m.GeneratedLine, m.GeneratedCharacter, m.SourceIndex, m.SourceLine, m.SourceCharacter)
	}
	return b.String()
}

func sourceMapOptions(module core.ModuleKind) *core.CompilerOptions {
	return &core.CompilerOptions{
		Target:         core.ScriptTargetES2020,
		Module:         module,
		Strict:         core.TSTrue,
		OutDir:         "/out",
		Types:          []string{},
		SourceMap:      core.TSTrue,
		RemoveComments: core.TSFalse,
	}
}

func TestNeoscriptSourceMapExtensionsAndCurried(t *testing.T) {
	t.Parallel()
	impl := `/** @@ type test/Box
 * @@ companion test/BoxOps
 */
export interface Box<A> { readonly value: A }

/** @@ fluent test/Box map
 * @@ location "./lib.js"
 */
export function transform<A, B>(self: Box<A>, f: (a: A) => B): Box<B> {
	return { value: f(self.value) };
}

/** @@ getter test/Box item
 * @@ location "./lib.js"
 */
export function getItem<A>(self: Box<A>): A {
	return self.value;
}

/** @@ static test/BoxOps crossProp
 * @@ location "./lib.js"
 */
export const crossProp = 10;

/** @@ static test/BoxOps crossMake
 * @@ location "./lib.js"
 */
export function crossMake<A>(value: A): Box<A> {
	return { value };
}

/** @@ index test/Box
 * @@ location "./lib.js"
 */
export function at<A>(self: Box<A>, index: number): A {
	return self.value;
}

/** @@ operator test/Box +
 * @@ location "./lib.js"
 */
export function addBox(left: Box<number>, right: Box<number>): Box<number> {
	return { value: left.value + right.value };
}

/** @@ pipeable test/Box curried
 * @@ location "./lib.js"
 */
export function curried(delta: number): (self: Box<number>) => Box<number> {
	return self => ({ value: self.value + delta });
}

/** @@ pipeable test/Box curriedWeird
 * @@ location "./lib.js"
 */
export function curriedWeirdImpl(delta: number): (self: Box<number>) => Box<number> {
	return self => ({ value: self.value + delta });
}

/** @@ fluent test/Box weird
 * @@ location "./lib.js"
 */
export function weirdImpl<A>(self: Box<A>): A {
	return self.value;
}
`
	lib := `export { Box, transform, getItem, crossProp, crossMake, at, addBox, curried, curriedWeirdImpl as "curried-op", weirdImpl as "weird-op" } from "./impl.js";
`
	main := `import { Box } from "./lib.js";
/** @@ companion LocalTypeOps */
export interface LocalType {}
/** @@ static LocalTypeOps answer */
export const localAnswer = 42;
/** @@ fluent test/Box localMap */
export function localMap<A, B>(self: Box<A>, f: (a: A) => B): Box<B> {
	return { value: f(self.value) };
}
/** @@ pipeable test/Box plus */
export function localPlus(delta: number): (self: Box<number>) => Box<number> {
	return self => ({ value: self.value + delta });
}
declare const box: Box<number>;
export const mapped = box.map(n => n + 1);
export const item = box.item;
export const crossStatic = Box.crossProp;
export const crossCreated = Box.crossMake(1);
export const indexed = box[0];
export const added = box + box;
export const curriedRes = box.curried(2);
export const curriedWeirdRes = box.curriedWeird(3);
export const weirdRes = box.weird();
export const sameStatic = LocalType.answer;
export const sameLocal = box.localMap(n => n + 2);
export const sameCurried = box.plus(2);
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String(), func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/impl.ts": impl, "/src/lib.ts": lib, "/src/main.ts": main}, []string{"/src/impl.ts", "/src/lib.ts", "/src/main.ts"}, sourceMapOptions(module))
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			js := out["/out/main.js"]
			sm := decodeSourceMapJSON(t, out["/out/main.js.map"])

			// Cross-file fluent call: outer at neoscript_module_*, member at transform.
			mapOuterLine, mapOuterCol := posOfAfter(t, js, "mapped = ", "neoscript_module_1.transform")
			mapSrcLine, mapSrcCol := posOf(t, main, "box.map(")
			sm.assertMappingPos(t, "fluent outer", mapOuterLine, mapOuterCol, mapSrcLine, mapSrcCol, js, main)
			mapMemLine, mapMemCol := posOfAfter(t, js, "mapped = ", ".transform")
			mapMemSrcLine, mapMemSrcCol := posOfAfter(t, main, "box.", "map(")
			sm.assertMappingPos(t, "fluent member", mapMemLine, mapMemCol+1, mapMemSrcLine, mapMemSrcCol, js, main)

			// Getter.
			itemMemLine, itemMemCol := posOfAfter(t, js, "item = ", ".getItem")
			itemSrcLine, itemSrcCol := posOfAfter(t, main, "item = box.", "item")
			sm.assertMappingPos(t, "getter member", itemMemLine, itemMemCol+1, itemSrcLine, itemSrcCol, js, main)

			// Cross-file static property read.
			cpLine, cpCol := posOfAfter(t, js, "crossStatic = ", ".crossProp")
			cpSrcLine, cpSrcCol := posOfAfter(t, main, "Box.", "crossProp")
			sm.assertMappingPos(t, "cross static property", cpLine, cpCol+1, cpSrcLine, cpSrcCol, js, main)

			// Cross-file static call.
			cmLine, cmCol := posOfAfter(t, js, "crossCreated = ", ".crossMake")
			cmSrcLine, cmSrcCol := posOfAfter(t, main, "Box.", "crossMake")
			sm.assertMappingPos(t, "cross static call", cmLine, cmCol+1, cmSrcLine, cmSrcCol, js, main)

			// Indexer.
			idxLine, idxCol := posOfAfter(t, js, "indexed = ", ".at")
			idxSrcLine, idxSrcCol := posOf(t, main, "box[0]")
			sm.assertMappingPos(t, "indexer member", idxLine, idxCol+1, idxSrcLine, idxSrcCol, js, main)

			// Binary operator.
			opLine, opCol := posOfAfter(t, js, "added = ", ".addBox")
			opSrcLine, opSrcCol := posOfAfter(t, main, "added = box ", "+")
			sm.assertMappingPos(t, "operator member", opLine, opCol+1, opSrcLine, opSrcCol, js, main)

			// Cross-file element access (non-identifier export name).
			wLine, wCol := posOfAfter(t, js, "weirdRes = ", `["weird-op"]`)
			wSrcLine, wSrcCol := posOfAfter(t, main, "box.", "weird(")
			sm.assertMappingPos(t, "element access member", wLine, wCol+1, wSrcLine, wSrcCol, js, main)

			// Cross-file curried call: rebuilt member.Name() and inner invoke.
			cMemLine, cMemCol := posOfAfter(t, js, "curriedRes = ", "owner_1.curried")
			cSrcLine, cSrcCol := posOfAfter(t, main, "box.", "curried(2)")
			sm.assertMappingPos(t, "cross curried rebuilt member", cMemLine, cMemCol+len("owner_1."), cSrcLine, cSrcCol, js, main)
			cInvLine, cInvCol := posOfAfter(t, js, "curriedRes = ", "implementation_1.call")
			sm.assertMappingPos(t, "cross curried invoke", cInvLine, cInvCol, cSrcLine, cSrcCol, js, main)

			// Cross-file string-named curried export: member lookup literal and inner invoke.
			cwMemLine, cwMemCol := posOfAfter(t, js, "curriedWeirdRes = ", `["curried-op"]`)
			cwSrcLine, cwSrcCol := posOfAfter(t, main, "box.", "curriedWeird(3)")
			sm.assertMappingPos(t, "cross curried string-named member", cwMemLine, cwMemCol+1, cwSrcLine, cwSrcCol, js, main)
			cwInvLine, cwInvCol := posOfAfter(t, js, "curriedWeirdRes = ", "implementation_2(")
			sm.assertMappingPos(t, "cross curried string-named invoke", cwInvLine, cwInvCol, cwSrcLine, cwSrcCol, js, main)

			// Same-file static companion property read: (neoscript_localAnswer_1())
			ssParenLine, ssParenCol := posOfAfter(t, js, "sameStatic = ", "(neoscript_localAnswer_")
			ssOuterLine, ssOuterCol := posOf(t, main, "LocalType.answer")
			ssInnerLine, ssInnerCol := posOfAfter(t, main, "LocalType.", "answer")
			sm.assertMappingPos(t, "same static outer paren", ssParenLine, ssParenCol, ssOuterLine, ssOuterCol, js, main)
			sm.assertMappingPos(t, "same static inner accessor", ssParenLine, ssParenCol+1, ssInnerLine, ssInnerCol, js, main)

			// Same-file local extension call: inner callee wins at shared generated column.
			slLine, slCol := posOfAfter(t, js, "sameLocal = ", "neoscript_localMap_1()(")
			slSrcLine, slSrcCol := posOfAfter(t, main, "box.", "localMap(")
			sm.assertMappingPos(t, "same-column local extension callee", slLine, slCol, slSrcLine, slSrcCol, js, main)

			// Same-file curried call: inner invoke maps to plus.
			scLine, scCol := posOfAfter(t, js, "sameCurried = ", "implementation_3(")
			scSrcLine, scSrcCol := posOfAfter(t, main, "box.", "plus(2)")
			sm.assertMappingPos(t, "same-file curried invoke", scLine, scCol, scSrcLine, scSrcCol, js, main)
			if strings.Contains(js, "implementation_1(") && !strings.Contains(js, "implementation_3(") {
				t.Fatalf("unexpected generated JS for sameCurried:\n%s", js)
			}

			// Synthetic boilerplate lines must emit no source mappings.
			jsLines := strings.Split(js, "\n")
			for i, line := range jsLines {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "function neoscript_") ||
					(strings.HasPrefix(trimmed, "import * as neoscript_module_") && strings.Contains(trimmed, "./lib.js")) ||
					(strings.HasPrefix(trimmed, "const neoscript_module_") && strings.Contains(trimmed, "require(")) ||
					(strings.HasPrefix(trimmed, "var neoscript_module_") && strings.Contains(trimmed, "require(")) {
					sm.assertNoMappingsOnLine(t, fmt.Sprintf("boilerplate line %d (%s)", i, trimmed), i, js)
				}
			}
		})
	}
}

func TestNeoscriptSourceMapGlobalsAliasesDeriveAutoLazy(t *testing.T) {
	t.Parallel()
	lib := `/** @@ type test/Lazy */
export interface Lazy<A> { (): A }
/** @@ type neoscript/LazyArgument */
export interface LazyArg<A> { (): A }
export function takeAuto(x: number, l: LazyArg<number>, /** @@ auto */ e: { tag: "ok" }): number {
	return x + (e.tag === "ok" ? 1 : 0) + l();
}
`
	globals := `/** @@ global */
import { Magic } from "pkg";
`
	magic := `export declare const Magic: number;`
	main := `import { takeAuto } from "./lib.js";
export function useGlobals() {
	const g1 = Magic;
	const g2 = { Magic };
	return [g1, g2];
}
export function useLocalAliases(/** @@ implicit */ e: { n: number }) {
	const d1 = Derive<{ n: number }>();
	const d2 = Derive<{ n: number }>();
	return { d1, d2 };
}
export function useAutoAndLazy(x: number) {
	return takeAuto(x, x + 1);
}
class WithProp {
	constructor(/** @@ implicit */ public e: { n: number }) {
		const x = Derive<{ n: number }>();
		void x;
	}
}
export { WithProp };
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String(), func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"/src/lib.ts":                      lib,
				"/src/node_modules/pkg/index.d.ts": magic,
				"/src/globals.ts":                  globals,
				"/src/main.ts":                     main,
			}
			p := newProgram(t, files, []string{"/src/lib.ts", "/src/globals.ts", "/src/main.ts"}, sourceMapOptions(module))
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			js := out["/out/main.js"]
			sm := decodeSourceMapJSON(t, out["/out/main.js.map"])

			// Global identifier.
			g1Line, g1Col := posOfAfter(t, js, "g1 = ", "neoscript_module_")
			g1SrcLine, g1SrcCol := posOfAfter(t, main, "g1 = ", "Magic")
			sm.assertMappingPos(t, "global identifier", g1Line, g1Col, g1SrcLine, g1SrcCol, js, main)

			// Global shorthand property.
			g2Line, g2Col := posOfAfter(t, js, "g2 = { Magic: ", "neoscript_module_")
			g2SrcLine, g2SrcCol := posOfAfter(t, main, "g2 = { ", "Magic")
			sm.assertMappingPos(t, "global shorthand value", g2Line, g2Col, g2SrcLine, g2SrcCol, js, main)

			// Two Derive<T>() calls resolving to the same function parameter: no panic, distinct mappings,
			// and consistent unique identifier name across both references.
			d1SrcLine, d1SrcCol := posOfAfter(t, main, "d1 = ", "Derive<")
			d2SrcLine, d2SrcCol := posOfAfter(t, main, "d2 = ", "Derive<")
			d1GenLine, d1GenCol := posOfAfter(t, js, "d1 = ", "implicit_")
			d2GenLine, d2GenCol := posOfAfter(t, js, "d2 = ", "implicit_")
			sm.assertMappingPos(t, "first local Derive", d1GenLine, d1GenCol, d1SrcLine, d1SrcCol, js, main)
			sm.assertMappingPos(t, "second local Derive", d2GenLine, d2GenCol, d2SrcLine, d2SrcCol, js, main)

			// Verify unique-name hygiene: both references use the exact same identifier.
			d1LineText := strings.Split(js, "\n")[d1GenLine]
			d2LineText := strings.Split(js, "\n")[d2GenLine]
			if !strings.Contains(d1LineText, "implicit_e_1") || !strings.Contains(d2LineText, "implicit_e_1") {
				t.Errorf("expected both local Derive clones to share name implicit_e_1:\n%s\n%s", d1LineText, d2LineText)
			}

			// Lazy thunk maps to the original argument expression.
			lazyGenLine, lazyGenCol := posOf(t, js, "() => x + 1")
			lazySrcLine, lazySrcCol := posOfAfter(t, main, "takeAuto(x, ", "x + 1")
			sm.assertMappingPos(t, "wrapLazy arrow", lazyGenLine, lazyGenCol, lazySrcLine, lazySrcCol, js, main)

			// Constructor evidence alias function must have no source mappings.
			for i, line := range strings.Split(js, "\n") {
				if strings.Contains(line, "function implicit_e_") {
					sm.assertNoMappingsOnLine(t, "constructor evidence alias", i, js)
				}
			}
		})
	}
}

func TestNeoscriptSourceMapMacrosAndPipeable(t *testing.T) {
	t.Parallel()
	lib := `/** @@ macro pipe */
export function pipe<A, B, C>(a: A, f: (a: A) => B, g: (b: B) => C): C { throw new Error(); }
/** @@ macro remove */
export function remove(...args: unknown[]): void { throw new Error(); }
/** @@ macro pipeable */
export declare function pipeable<A, B, C>(f: (a: A, b: B) => C): (b: B) => (a: A) => C;
/** @@ fluent Number addPipe
 * @@ location "./lib.js"
 */
export function addDataFirst(self: number, n: number): number { return self + n; }
export const addPipe = Pipeable(addDataFirst);
`
	main := `import { pipe, remove, pipeable, addDataFirst, addPipe } from "./lib.js";
function inc(n: number): number { return n + 1; }
function dbl(n: number): number { return n * 2; }
export const removed = remove(1);
export const piped = pipe(1, inc, dbl);
export const asPipeable = pipeable(addDataFirst);
export const optimized = addPipe(2)(3);
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String(), func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/lib.ts": lib, "/src/main.ts": main}, []string{"/src/lib.ts", "/src/main.ts"}, sourceMapOptions(module))
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			js := out["/out/main.js"]
			sm := decodeSourceMapJSON(t, out["/out/main.js.map"])

			// remove -> void 0
			remGenLine, remGenCol := posOfAfter(t, js, "function dbl", "void 0")
			remSrcLine, remSrcCol := posOf(t, main, "remove(1)")
			sm.assertMappingPos(t, "remove macro", remGenLine, remGenCol, remSrcLine, remSrcCol, js, main)

			// pipe: outer IIFE maps to pipe(...), each stage call maps to its stage arg.
			pipeOuterLine, pipeOuterCol := posOfAfter(t, js, "piped = ", "((")
			pipeSrcLine, pipeSrcCol := posOf(t, main, "pipe(1, inc, dbl)")
			sm.assertMappingPos(t, "pipe outer IIFE", pipeOuterLine, pipeOuterCol, pipeSrcLine, pipeSrcCol, js, main)
			stage1Line, stage1Col := posOfAfter(t, js, "piped = ", "pipe_2(pipe_1)")
			stage1SrcLine, stage1SrcCol := posOfAfter(t, main, "pipe(1, ", "inc")
			sm.assertMappingPos(t, "pipe stage 1", stage1Line, stage1Col, stage1SrcLine, stage1SrcCol, js, main)
			stage2Line, stage2Col := posOfAfter(t, js, "piped = ", "pipe_3(")
			stage2SrcLine, stage2SrcCol := posOfAfter(t, main, "pipe(1, inc, ", "dbl")
			sm.assertMappingPos(t, "pipe stage 2", stage2Line, stage2Col, stage2SrcLine, stage2SrcCol, js, main)

			// pipeable(f): independent outer and inner dataFirst call assertions.
			ppOuterLine, ppOuterCol := posOfAfter(t, js, "asPipeable = ", "(dataFirst_1")
			ppSrcLine, ppSrcCol := posOf(t, main, "pipeable(addDataFirst)")
			sm.assertMappingPos(t, "pipeable outer", ppOuterLine, ppOuterCol, ppSrcLine, ppSrcCol, js, main)
			ppInnerLine, ppInnerCol := posOfAfter(t, js, "asPipeable = ", "dataFirst_1(")
			ppInnerSrcLine, ppInnerSrcCol := posOfAfter(t, main, "pipeable(", "addDataFirst")
			sm.assertMappingPos(t, "pipeable inner dataFirst", ppInnerLine, ppInnerCol, ppInnerSrcLine, ppInnerSrcCol, js, main)

			// optimizePipeableCall: outer IIFE and inner stage call.
			optOuterLine, optOuterCol := posOf(t, js, "optimized = ((")
			optOuterCol += len("optimized = ")
			optSrcLine, optSrcCol := posOf(t, main, "addPipe(2)(3)")
			sm.assertMappingPos(t, "optimized outer IIFE", optOuterLine, optOuterCol, optSrcLine, optSrcCol, js, main)
			optInnerLine, optInnerCol := posOfAfter(t, js, "optimized = ((", "arg_4(self_1")
			sm.assertMappingPos(t, "optimized inner stage", optInnerLine, optInnerCol, optSrcLine, optSrcCol, js, main)
		})

		t.Run(module.String()+"/invalidMacro", func(t *testing.T) {
			t.Parallel()
			invalidMain := `import { pipe } from "./lib.js";
export const invalidExpr = () => (pipe as any)();
`
			_ = invalidMain
			// Trigger checker-assigned plan.Macro = "invalid" via spread argument to pipe.
			spreadMain := `import { pipe } from "./lib.js";
const items = [1, (x: number) => x + 1, (x: number) => x * 2] as const;
export const invalidExpr = () => pipe(...items);
`
			p := newProgram(t, map[string]string{"/src/lib.ts": lib, "/src/main.ts": spreadMain}, []string{"/src/lib.ts", "/src/main.ts"}, sourceMapOptions(module))
			if len(diagnostics(t.Context(), p)) == 0 {
				t.Fatal("expected diagnostic for invalid pipe(...items)")
			}
			out := emit(t, p)
			js := out["/out/main.js"]
			sm := decodeSourceMapJSON(t, out["/out/main.js.map"])
			invGenLine, invGenCol := posOfAfter(t, js, "invalidExpr = () => ", "(() =>")
			invSrcLine, invSrcCol := posOf(t, spreadMain, "pipe(...items)")
			sm.assertMappingPos(t, "invalid macro", invGenLine, invGenCol, invSrcLine, invSrcCol, js, spreadMain)
		})
	}
}

func TestNeoscriptSourceMapDoBind(t *testing.T) {
	t.Parallel()
	lib := doLibrary + `
/** @@ macro Do */
export declare function Do<A>(f: ($: {
	/** @@ macro Bind */
	<X>(a: X): X;
}) => A): A;
`
	main := `import { box, Do } from "./lib.js";
export const multi = Do($ => {
	const n = $(box(1));
	const side = n + 10;
	const m = $(box(side));
	return m;
});
export const direct = Do($ => {
	return $(box(1));
});
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String(), func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/lib.ts": lib, "/src/main.ts": main}, []string{"/src/lib.ts", "/src/main.ts"}, sourceMapOptions(module))
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			js := out["/out/main.js"]
			sm := decodeSourceMapJSON(t, out["/out/main.js.map"])

			// Multiline Do starting with Bind: outer ( maps to Do(, inner flatMap maps to $(box(1)).
			doParenLine, doParenCol := posOfAfter(t, js, "multi = ", "(neoscript_module_")
			doSrcLine, doSrcCol := posOfAfter(t, main, "multi = ", "Do(")
			sm.assertMappingPos(t, "multi Do outer paren", doParenLine, doParenCol, doSrcLine, doSrcCol, js, main)

			bind1SrcLine, bind1SrcCol := posOf(t, main, "$(box(1))")
			sm.assertMappingPos(t, "multi first Bind", doParenLine, doParenCol+1, bind1SrcLine, bind1SrcCol, js, main)

			// Continuation binding parameter n maps to step.Binding.
			paramNLine, paramNCol := posOfAfter(t, js, "multi = ", "n =>")
			paramNSrcLine, paramNSrcCol := posOfAfter(t, main, "const ", "n = $(box(1))")
			sm.assertMappingPos(t, "Do binding param n", paramNLine, paramNCol, paramNSrcLine, paramNSrcCol, js, main)

			// Ordinary statement inside Do retains original range.
			sm.assertExactMapping(t, "ordinary statement in Do", js, "const side = n + 10;", main, "const side = n + 10;")

			// Block continuation ReturnStatement maps to step.Statement, second Bind call maps to step.Call,
			// and second Bind parameter maps to step.Binding.
			retLine, retCol := posOfAfter(t, js, "const side = n + 10;", "return neoscript_module_1.map(")
			stmt2SrcLine, stmt2SrcCol := posOf(t, main, "const m = $(box(side));")
			sm.assertMappingPos(t, "Do block continuation return", retLine, retCol, stmt2SrcLine, stmt2SrcCol, js, main)
			bind2Line, bind2Col := posOfAfter(t, js, "const side = n + 10;", "neoscript_module_1.map(")
			bind2SrcLine, bind2SrcCol := posOf(t, main, "$(box(side))")
			sm.assertMappingPos(t, "multi second Bind", bind2Line, bind2Col, bind2SrcLine, bind2SrcCol, js, main)
			paramMLine, paramMCol := posOfAfter(t, js, "const side = n + 10;", "m =>")
			paramMSrcLine, paramMSrcCol := posOfAfter(t, main, "const ", "m = $(box(side))")
			sm.assertMappingPos(t, "Do binding param m", paramMLine, paramMCol, paramMSrcLine, paramMSrcCol, js, main)

			// Direct terminal return $(box(1)): outer ( maps to Do(, box(1) retains its own mapping.
			dirParenLine, dirParenCol := posOf(t, js, "direct = (")
			dirParenCol += len("direct = ")
			dirSrcLine, dirSrcCol := posOfAfter(t, main, "direct = ", "Do(")
			sm.assertMappingPos(t, "direct Do outer paren", dirParenLine, dirParenCol, dirSrcLine, dirSrcCol, js, main)
			dirInnerSrcLine, dirInnerSrcCol := posOfAfter(t, main, "return $(", "box(1)")
			sm.assertMappingPos(t, "direct Do inner effect", dirParenLine, dirParenCol+1, dirInnerSrcLine, dirInnerSrcCol, js, main)
		})
	}
}

func TestNeoscriptSourceMapTailRec(t *testing.T) {
	t.Parallel()
	main := `/** @@ tailRec */
export function countdown(n: number, acc: number): number
/* keep-body */
{
	if (n <= 0) {
		return acc;
	}
	const snap = { n };
	void snap;
	return countdown(n - 1, acc + n);
}
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String(), func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/main.ts": main}, []string{"/src/main.ts"}, sourceMapOptions(module))
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			js := out["/out/main.js"]
			sm := decodeSourceMapJSON(t, out["/out/main.js.map"])

			// Standalone /* keep-body */ comment appears exactly once.
			if got := strings.Count(js, "/* keep-body */"); got != 1 {
				t.Errorf("expected /* keep-body */ once, got %d:\n%s", got, js)
			}

			// Multiple parameter references map to distinct source locations.
			n1Line, n1Col := posOfAfter(t, js, "if (", "n_2")
			n1SrcLine, n1SrcCol := posOfAfter(t, main, "if (", "n <= 0")
			sm.assertMappingPos(t, "tailRec param ref 1", n1Line, n1Col, n1SrcLine, n1SrcCol, js, main)

			snapLine, snapCol := posOfAfter(t, js, "snap = { n: ", "n_2")
			snapSrcLine, snapSrcCol := posOfAfter(t, main, "snap = { ", "n")
			sm.assertMappingPos(t, "tailRec shorthand param ref", snapLine, snapCol, snapSrcLine, snapSrcCol, js, main)

			// Tail-call continue maps to original ReturnStatement.
			contLine, contCol := posOf(t, js, "continue tailRec_")
			retSrcLine, retSrcCol := posOf(t, main, "return countdown(n - 1, acc + n);")
			sm.assertMappingPos(t, "tailRec continue", contLine, contCol, retSrcLine, retSrcCol, js, main)

			// Synthetic const next_i = arg_i maps to arg_i.
			next1Line, next1Col := posOf(t, js, "const next_1 = ")
			arg1SrcLine, arg1SrcCol := posOfAfter(t, main, "countdown(", "n - 1")
			sm.assertMappingPos(t, "tailRec next_1 capture", next1Line, next1Col, arg1SrcLine, arg1SrcCol, js, main)

			// Synthetic while (true) loop braces emit no source mappings.
			whileBraceLine, whileBraceCol := posOfAfter(t, js, "while (true) ", "{")
			sm.assertNoMappingAt(t, "tailRec synthetic while opening brace", whileBraceLine, whileBraceCol, js)

			// Outer closing brace maps to original function closing brace.
			outerCloseIdx := strings.LastIndex(js, "}")
			outerCloseLine, outerCloseCol := lineColOfOffset(js, outerCloseIdx)
			srcCloseIdx := strings.LastIndex(main, "}")
			srcCloseLine, srcCloseCol := lineColOfOffset(main, srcCloseIdx)
			sm.assertMappingPos(t, "tailRec outer closing brace", outerCloseLine, outerCloseCol, srcCloseLine, srcCloseCol, js, main)
		})
	}
}

func TestNeoscriptSourceMapCommentsAndNonSourceMapEmit(t *testing.T) {
	t.Parallel()
	lib := `/** @@ type test/Box */
export interface Box<A> { readonly value: A }
/** @@ getter test/Box item
 * @@ location "./lib.js"
 */
export function getItem<A>(self: Box<A>): A { return self.value; }
/** @@ fluent test/Box map
 * @@ location "./lib.js"
 */
export function transform<A, B>(self: Box<A>, f: (a: A) => B): Box<B> { return { value: f(self.value) }; }
`
	main := `import { Box } from "./lib.js";
/** @@ companion TypeOps */
export interface Type {}
/** @@ static TypeOps answer */
export const answer = 42;
/** @@ static TypeOps make */
export function make(): number { return 1; }
declare const box: Box<number>;

export const cDerive = [
	/* keep-derive */ Derive<{ a: "ok" }>()
];
export const cStandalone = (
	// keep-standalone
	box.item
);
export const cTail = [box.item /* keep-tail */, 0];
export const cNextBox = [box.item
/* keep-next-box */
, 0];
export const cNextDerive = [Derive<{ a: "ok" }>()
/* keep-next-derive */
, 0];
export const cNextStaticProp = [Type.answer
/* keep-next-static-prop */
, 0];
export const cNextStaticCall = [Type.make()
/* keep-next-static-call */
, 0];
export const cReceiver = [
	/* keep-receiver */ box.map(n => n + 1)
];
export function localDerive(/** @@ implicit */ e: { n: number }) {
	return Derive<{ n: number }>();
}
`
	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String()+"/sourceMap", func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/lib.ts": lib, "/src/main.ts": main}, []string{"/src/lib.ts", "/src/main.ts"}, sourceMapOptions(module))
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			js := out["/out/main.js"]
			for _, comment := range []string{
				"/* keep-derive */",
				"// keep-standalone",
				"/* keep-tail */",
				"/* keep-next-box */",
				"/* keep-next-derive */",
				"/* keep-next-static-prop */",
				"/* keep-next-static-call */",
				"/* keep-receiver */",
			} {
				if got := strings.Count(js, comment); got != 1 {
					t.Errorf("expected %s exactly once, got %d:\n%s", comment, got, js)
				}
			}
		})

		t.Run(module.String()+"/noSourceMap", func(t *testing.T) {
			t.Parallel()
			opts := &core.CompilerOptions{
				Target:          core.ScriptTargetES2020,
				Module:          module,
				Strict:          core.TSTrue,
				OutDir:          "/out",
				Types:           []string{},
				SourceMap:       core.TSFalse,
				InlineSourceMap: core.TSFalse,
				RemoveComments:  core.TSFalse,
			}
			noMapMain := main + `
/** @@ type test/DoBox */
export interface DoBox<A> { run: () => A }
declare function doBox<A>(a: A): DoBox<A>;
/** @@ fluent test/DoBox map */
export function doMap<A, B>(self: DoBox<A>, f: (a: A) => B): DoBox<B> { return { run: () => f(self.run()) }; }
/** @@ fluent test/DoBox flatMap */
export function doFlatMap<A, B>(self: DoBox<A>, f: (a: A) => DoBox<B>): DoBox<B> { return { run: () => f(self.run()).run() }; }
/** @@ macro Do */
export declare function Do<A>(f: ($: {
	/** @@ macro Bind */
	<X>(a: X): X;
}) => A): A;
export const directNoMap = Do($ => { return $(doBox(1)); });
export const directCommentNoMap = Do($ => {
	return $(
		// keep-effect
		doBox(1) /* keep-effect-tail */
	);
});
export const nestedDirectCommentNoMap = Do($ => {
	return $(Do($ => {
		return $(doBox(1) /* inner-inline */
			/* inner-tail */
		);
	}));
});
export const staticNoMap = Type.answer;
`
			p := newProgram(t, map[string]string{"/src/lib.ts": lib, "/src/main.ts": noMapMain}, []string{"/src/lib.ts", "/src/main.ts"}, opts)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			js := out["/out/main.js"]
			if strings.Contains(js, "staticNoMap = (neoscript_") {
				t.Errorf("unexpected mapping-only parentheses on same-file static property without sourceMap:\n%s", js)
			}
			if strings.Contains(js, "directNoMap = (doBox(") {
				t.Errorf("unexpected mapping-only parentheses on direct Do result without sourceMap:\n%s", js)
			}
			if strings.Contains(js, "directCommentNoMap = (") {
				t.Errorf("unexpected mapping-only parentheses on direct Do result with comments without sourceMap:\n%s", js)
			}
			if strings.Contains(js, "nestedDirectCommentNoMap = (") {
				t.Errorf("unexpected mapping-only parentheses on nested direct Do result without sourceMap:\n%s", js)
			}
			for _, comment := range []string{"// keep-effect", "/* keep-effect-tail */", "/* inner-inline */"} {
				if got := strings.Count(js, comment); got != 1 {
					t.Errorf("expected %s exactly once without sourceMap, got %d:\n%s", comment, got, js)
				}
			}
			if got := strings.Count(js, "/* inner-tail */"); got > 1 {
				t.Errorf("expected /* inner-tail */ not to be duplicated without sourceMap, got %d:\n%s", got, js)
			}
			if !strings.Contains(js, "return implicit_e_1;") {
				t.Errorf("expected local Derive without sourceMap to emit 'return implicit_e_1;':\n%s", js)
			}
		})
	}
}

func TestNeoscriptInlineSourceMapAndDeclarationMaps(t *testing.T) {
	t.Parallel()
	t.Run("inlineSourceMapAndSources", func(t *testing.T) {
		t.Parallel()
		opts := &core.CompilerOptions{
			Target:          core.ScriptTargetES2020,
			Module:          core.ModuleKindESNext,
			Strict:          core.TSTrue,
			OutDir:          "/out",
			Types:           []string{},
			InlineSourceMap: core.TSTrue,
			InlineSources:   core.TSTrue,
		}
		main := `export const d = Derive<{ ok: true }>();`
		p := newProgram(t, map[string]string{"/src/main.ts": main}, []string{"/src/main.ts"}, opts)
		requireNoDiagnostics(t, diagnostics(t.Context(), p))
		out := emit(t, p)
		js := out["/out/main.js"]
		sm := decodeInlineSourceMap(t, js)
		if len(sm.SourcesContent) != 1 || sm.SourcesContent[0] != main {
			t.Fatalf("unexpected sourcesContent: %+v", sm.SourcesContent)
		}
		sm.assertExactMapping(t, "inline Derive", js, `{ "ok": true }`, main, "Derive<")
	})

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run("declarationMaps/"+module.String(), func(t *testing.T) {
			t.Parallel()
			opts := &core.CompilerOptions{
				Target:              core.ScriptTargetES2020,
				Module:              module,
				Strict:              core.TSTrue,
				Declaration:         core.TSTrue,
				DeclarationMap:      core.TSTrue,
				EmitDeclarationOnly: core.TSTrue,
				OutDir:              "/out",
				Types:               []string{},
			}
			files := map[string]string{
				"/src/node_modules/pkg/index.d.ts": `export interface Model { value: number }`,
				"/src/globals.ts": `/** @@ global */
import { Model as GlobalModel } from "pkg";`,
				"/src/mod.ts":    `export const m: GlobalModel = { value: 1 };`,
				"/src/script.ts": `const s: GlobalModel = { value: 2 };`,
			}
			p := newProgram(t, files, []string{"/src/globals.ts", "/src/mod.ts", "/src/script.ts"}, opts)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)

			modDts := out["/out/mod.d.ts"]
			modMap := decodeSourceMapJSON(t, out["/out/mod.d.ts.map"])
			if !strings.Contains(modDts, `import { Model as GlobalModel } from "pkg"`) {
				t.Fatalf("missing prepended global import in module .d.ts:\n%s", modDts)
			}
			modSrc := files["/src/mod.ts"]
			modNameLine, modNameCol := posOfAfter(t, modDts, "export declare const ", "m: GlobalModel")
			modNameSrcLine, modNameSrcCol := posOfAfter(t, modSrc, "export const ", "m: GlobalModel")
			modMap.assertMappingPos(t, "module .d.ts declaration name m", modNameLine, modNameCol, modNameSrcLine, modNameSrcCol, modDts, modSrc)
			modTypeLine, modTypeCol := posOfAfter(t, modDts, "m: ", "GlobalModel")
			modTypeSrcLine, modTypeSrcCol := posOfAfter(t, modSrc, "m: ", "GlobalModel")
			modMap.assertMappingPos(t, "module .d.ts declaration type GlobalModel", modTypeLine, modTypeCol, modTypeSrcLine, modTypeSrcCol, modDts, modSrc)

			scriptDts := out["/out/script.d.ts"]
			scriptMap := decodeSourceMapJSON(t, out["/out/script.d.ts.map"])
			if !strings.Contains(scriptDts, `import("pkg").Model`) {
				t.Fatalf("missing inlined global type in script .d.ts:\n%s", scriptDts)
			}
			scriptTypeLine, scriptTypeCol := posOf(t, scriptDts, `import("pkg").Model`)
			srcLine, srcCol := posOf(t, files["/src/script.ts"], "GlobalModel")
			scriptMap.assertMappingPos(t, "script .d.ts inlined GlobalModel", scriptTypeLine, scriptTypeCol, srcLine, srcCol, scriptDts, files["/src/script.ts"])
		})
	}
}
