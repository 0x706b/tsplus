package tsplustest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestTsPlusDeclarationGlobalCommentsRoundTrip(t *testing.T) {
	t.Parallel()

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, remove := range []bool{false, true} {
			for _, newline := range []string{"\n", "\r\n"} {
				t.Run(fmt.Sprintf("%v/remove=%v/newline=%q", module, remove, newline), func(t *testing.T) {
					t.Parallel()

					globals := `/**
 * @tsplus global
 */
import type {} from "model";

/* Ordinary separator. */
/** Collection documentation. */
/**
 * @tsplus global
 */
import { Conc, ConcBuilder } from "model/conc";
/** Dictionary documentation.
 * @tsplus global
 */
import { Dictionary as GlobalDictionary } from "model/dictionary";
export interface Registered { conc: Conc<number>; dictionary: GlobalDictionary<string> }
`
					files := map[string]string{
						"/src/node_modules/model/index.d.ts": `export {};`,
						"/src/node_modules/model/conc.d.ts": `export interface Conc<A> { value: A }
export const ConcBuilder: { make<A>(value: A): Conc<A> };`,
						"/src/node_modules/model/dictionary.d.ts": `export interface Dictionary<A> { entry: A }`,
						"/src/globals.ts":                         strings.ReplaceAll(globals, "\n", newline),
					}
					producer := newProgram(t, files, []string{"/src/globals.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, OutDir: "/out", Types: []string{}, RemoveComments: core.IfElse(remove, core.TSTrue, core.TSFalse)})
					requireNoDiagnostics(t, diagnostics(t.Context(), producer))
					declaration := emit(t, producer)["/out/globals.d.ts"]
					if strings.Contains(declaration, "/*/**") || strings.Contains(declaration, "/***") || strings.Count(declaration, "@tsplus global") != 3 {
						t.Fatalf("malformed or duplicated global annotations:\n%s", declaration)
					}
					for _, documentation := range []string{"Collection documentation.", "Dictionary documentation."} {
						if strings.Contains(declaration, documentation) == remove {
							t.Fatalf("incorrect documentation preservation (remove=%v):\n%s", remove, declaration)
						}
					}
					if again := emit(t, producer)["/out/globals.d.ts"]; again != declaration {
						t.Fatalf("repeated declaration emit changed:\n%s\nAGAIN:\n%s", declaration, again)
					}

					delete(files, "/src/globals.ts")
					files["/src/globals.d.ts"] = declaration
					files["/src/main.ts"] = `import type { Registered } from "./globals.js";
const conc: Conc<number> = ConcBuilder.make(1);
const dictionary: GlobalDictionary<string> = { entry: "value" };
const registered: Registered = { conc, dictionary };
const value: number = registered.conc.value;
const entry: string = registered.dictionary.entry;
// @ts-expect-error global collection retains its element type
const badConc: Conc<string> = conc;
// @ts-expect-error global builder retains its generic return type
const badValue: string = ConcBuilder.make(1).value;
// @ts-expect-error aliased global dictionary retains its element type
const badDictionary: GlobalDictionary<number> = dictionary;
`
					consumer := newProgram(t, files, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: module, Strict: core.TSTrue, Types: []string{}})
					requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
				})
			}
		}
	}
}
