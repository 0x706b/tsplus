package neoscripttest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

const qualifiedCompanionLibrary = `/** @@ companion QualifiedBoxOps */
export interface Box<A> { value: A }
/** @@ static QualifiedBoxOps __call
 * @@ static QualifiedBoxOps make
 * @@ location "./lib.js"
 */
export function make<A>(value: { initial: A; combine: (left: A, right: A) => A }): Box<A> {
 return { value: value.combine(value.initial, value.initial) };
}
/** @@ static QualifiedBoxOps empty
 * @@ location "./lib.js"
 */
export const empty: Box<number> = { value: 0 };
`

func TestNeoscriptCompanionQualifiedLookup(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name       string
		importText string
		companion  string
	}{
		{"named", `import { Box } from "./lib.js";`, "Box"},
		{"direct", `import * as P from "./lib.js";`, "P.Box"},
		{"nested", `import * as P from "./barrel.js";`, "P.Nested.Box"},
		{"typeOnly", `import type * as P from "./lib.js";`, "P.Box"},
		{"barrel", `import * as P from "./barrel.js";`, "P.Box"},
		{"namedAlias", `import * as P from "./barrel.js";`, "P.Renamed"},
		{"namespaceAlias", `import * as P from "./barrel.js";`, "P.Alias.Box"},
		{"typeNamed", `import * as P from "./typeNamed.js";`, "P.Box"},
		{"typeStar", `import * as P from "./typeStar.js";`, "P.Box"},
		{"typeNamespace", `import * as P from "./typeNamespace.js";`, "P.Nested.Box"},
		{"localNamespace", `import * as P from "./localNamespace.js";`, "P.Nested.Box"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			main := test.importText + `
export const explicit = ` + test.companion + `<number>({ initial: 1, combine: (left, right) => left + right });
export const inferred = ` + test.companion + `({ initial: "a", combine: (left, right) => left + right });
export const empty = ` + test.companion + `.empty;
`
			p := newProgram(t, map[string]string{
				"/src/lib.ts": qualifiedCompanionLibrary,
				"/src/barrel.ts": `export * from "./lib.js";
export { Box as Renamed } from "./lib.js";
export * as Nested from "./lib.js";
import * as Alias from "./lib.js";
export { Alias };`,
				"/src/typeNamed.ts":     `export type { Box } from "./lib.js";`,
				"/src/typeStar.ts":      `export type * from "./lib.js";`,
				"/src/typeNamespace.ts": `export type * as Nested from "./lib.js";`,
				"/src/localNamespace.ts": `export namespace Nested {
/** @@ companion QualifiedBoxOps */ export type Box<A> = { value: A };
}
export { make, empty } from "./lib.js";`,
				"/src/main.ts": main,
			}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
		})
	}
}

func TestNeoscriptQualifiedCompanionRuntimePrecedence(t *testing.T) {
	t.Parallel()

	// Concrete container declarations cannot name the transient internal silentNeverType sentinel.

	for _, test := range []struct {
		name      string
		container string
		member    string
		wantType  string
		wantError bool
	}{
		{"object", `export declare const M: { Box: { empty: "runtime" } };
export declare namespace M {
/** @@ companion QualifiedBoxOps */ export interface Box<A> { value: A }
}`, "Box", `"runtime"`, false},
		{"stringIndex", `export declare const M: { [key: string]: { empty: "runtime" } };
export declare namespace M {
/** @@ companion QualifiedBoxOps */ export interface Box<A> { value: A }
}`, "Box", `"runtime"`, false},
		{"classIndex", `export class M { static [key: string]: { empty: "runtime" } }
export namespace M {
export const marker = { empty: "runtime" as const };
/** @@ companion QualifiedBoxOps */ export interface Box<A> { value: A }
}`, "Box", `"runtime"`, false},
		{"any", `export declare const M: any;
export declare namespace M {
/** @@ companion QualifiedBoxOps */ export interface Box<A> { value: A }
}`, "Box", "any", false},
		{"functionName", `export function M() {}
export namespace M {
export const marker = 1;
/** @@ companion QualifiedBoxOps */ export interface name<A> { value: A }
}`, "name", "any", true},
		{"classInherited", `class Base { static Box = { empty: "runtime" as const } }
export class M extends Base {}
export namespace M {
export const marker = 1;
/** @@ companion QualifiedBoxOps */ export interface Box<A> { value: A }
}`, "Box", `"runtime"`, false},
	} {
		for _, intermediate := range []bool{false, true} {
			for _, typeOnly := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/intermediate=%v/typeOnly=%v", test.name, intermediate, typeOnly), func(t *testing.T) {
					t.Parallel()

					prefix := "import "
					if typeOnly {
						prefix += "type "
					}
					receiver := "P"
					if intermediate {
						prefix += `* as P from "./lib.js";`
						receiver += ".M"
					} else {
						prefix += `{ M as P } from "./lib.js";`
					}
					p := newProgram(t, map[string]string{
						"/src/lib.ts":  qualifiedCompanionLibrary + test.container,
						"/src/main.ts": prefix + "\nexport const result = " + receiver + "." + test.member + ".empty;",
					}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Strict: core.TSTrue, Types: []string{}})
					ds := diagnostics(t.Context(), p)
					if strings.Contains(test.name, "Index") && !typeOnly {
						requireNoDiagnostics(t, ds)
					}
					var mainErrors []string
					for _, d := range ds {
						if d.File() != nil && d.File().FileName() == "/src/main.ts" {
							mainErrors = append(mainErrors, d.String())
						}
					}
					if (len(mainErrors) != 0) != (test.wantError || typeOnly) {
						t.Errorf("unexpected main diagnostics: %v", mainErrors)
					}
					if typeOnly && !strings.Contains(strings.Join(mainErrors, "\n"), "type") {
						t.Errorf("runtime collision lost type-only diagnostic: %v", mainErrors)
					}
					file := p.GetSourceFile("/src/main.ts")
					c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
					defer release()
					var taggedContainer bool
					for _, node := range memberNodes(p.GetSourceFile("/src/lib.ts"), ast.KindInterfaceDeclaration) {
						if node.Name().Text() == test.member && ast.IsModuleBlock(node.Parent) {
							taggedContainer = len(c.NeoscriptCompanionTags(c.GetSymbolAtLocation(node.Name()))) != 0
						}
					}
					if !taggedContainer {
						t.Fatal("runtime fixture did not register its colliding companion")
					}
					if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, "result"))); got != test.wantType {
						t.Errorf("type=%s, want %s", got, test.wantType)
					}
					for _, node := range memberNodes(file, ast.KindPropertyAccessExpression) {
						if result, ok := c.NeoscriptResult(node); ok && len(result.Plan.Operations) != 0 {
							t.Errorf("runtime member lost to companion: %+v", result)
						}
					}
				})
			}
		}
	}
}

func TestNeoscriptQualifiedCompanionExportEquals(t *testing.T) {
	t.Parallel()

	for _, originalTypes := range []bool{false, true} {
		for _, intermediate := range []bool{false, true} {
			for _, typeOnly := range []bool{false, true} {
				t.Run(fmt.Sprintf("originalTypes=%v/intermediate=%v/typeOnly=%v", originalTypes, intermediate, typeOnly), func(t *testing.T) {
					t.Parallel()

					types := `
/** @@ companion QualifiedBoxOps */ export interface Clash { value: number }
/** @@ companion QualifiedBoxOps */ export interface Free { value: number }
`
					lib := `declare const api: { Clash: { empty: "runtime" } };`
					if originalTypes {
						// Separate type exports intentionally retain the ordinary TS2309 diagnostic.
						lib += types
					} else {
						lib += "\ndeclare namespace api {" + types + "}\n"
					}
					lib += "\nexport = api;"
					importText := "import "
					if typeOnly {
						importText += "type "
					}
					receiver := "P"
					if intermediate {
						importText += `* as P from "./barrel.js";`
						receiver += ".Sub"
					} else {
						importText += `* as P from "./cjs.js";`
					}
					p := newProgram(t, map[string]string{
						"/src/lib.ts":    qualifiedCompanionLibrary,
						"/src/cjs.d.ts":  lib,
						"/src/barrel.ts": `export * as Sub from "./cjs.js";`,
						"/src/main.ts": importText + `
import "./lib.js";
export const clash = ` + receiver + `.Clash.empty;
export const free = ` + receiver + `.Free.empty;
`,
					}, []string{"/src/main.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2020, Module: core.ModuleKindCommonJS, Strict: core.TSTrue, Types: []string{}})
					var mainErrors []string
					for _, d := range diagnostics(t.Context(), p) {
						if d.File() != nil && d.File().FileName() == "/src/main.ts" {
							mainErrors = append(mainErrors, d.String())
						}
					}
					if typeOnly {
						if len(mainErrors) != 1 || !strings.Contains(mainErrors[0], "type") {
							t.Errorf("collision lost ordinary type-only diagnostic: %v", mainErrors)
						}
					} else if len(mainErrors) != 0 {
						t.Errorf("unexpected diagnostics: %v", mainErrors)
					}
					file := p.GetSourceFile("/src/main.ts")
					c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
					defer release()
					clash := neoscriptNamedNode(t, file, "clash")
					if got := c.TypeToString(c.GetTypeAtLocation(clash)); got != `"runtime"` {
						t.Errorf("collision type=%s, want runtime literal", got)
					}
					if result, ok := c.NeoscriptResult(clash.Initializer()); ok && len(result.Plan.Operations) != 0 {
						t.Error("export-equals runtime member lost to companion")
					}
					free := neoscriptNamedNode(t, file, "free").Initializer()
					result, ok := c.NeoscriptResult(free)
					if !ok || len(result.Plan.Operations) != 1 || result.Plan.Operations[0].ExportName != "empty" || result.Plan.Operations[0].Receiver != nil {
						t.Errorf("export-equals lost its pure type export: %+v", result)
					}
				})
			}
		}
	}
}

func TestNeoscriptQualifiedCompanionMergedAliases(t *testing.T) {
	t.Parallel()

	t.Run("localValue", func(t *testing.T) {
		t.Parallel()

		p := newProgram(t, map[string]string{
			"/src/lib.ts": `export namespace Remote {
/** @@ companion RemoteOps */ export interface Own {}
/** @@ companion RemoteOps */ export interface Fallback {}
}
/** @@ static RemoteOps empty */ export const remoteEmpty = "remote";
/** @@ static LocalOps empty */ export const localEmpty = "local";
`,
			"/src/barrel.ts": `export { Remote as N } from "./lib.js";
export declare const N: { Own: { empty: "runtimeOwn" }; Fallback: { empty: "runtimeFallback" } };
export declare namespace N {
/** @@ companion LocalOps */ export interface Own {}
}
`,
			"/src/main.ts": `import * as P from "./barrel.js";
export const own = P.N.Own.empty;
export const fallback = P.N.Fallback.empty;
`,
		}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
		var conflict bool
		for _, d := range diagnostics(t.Context(), p) {
			if d.File() != nil && d.File().FileName() == "/src/main.ts" {
				t.Error(d.String())
			}
			conflict = conflict || d.Code() == 2484
		}
		if !conflict {
			t.Fatal("fixture lost its ordinary alias/value conflict diagnostic")
		}
		file := p.GetSourceFile("/src/main.ts")
		c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
		defer release()
		for name, want := range map[string]string{"own": `"runtimeOwn"`, "fallback": `"runtimeFallback"`} {
			node := neoscriptNamedNode(t, file, name)
			if got := c.TypeToString(c.GetTypeAtLocation(node)); got != want {
				t.Errorf("%s has type %s, want %s", name, got, want)
			}
			if result, ok := c.NeoscriptResult(node.Initializer()); ok && len(result.Plan.Operations) != 0 {
				t.Errorf("%s selected a companion instead of its local runtime value: %+v", name, result)
			}
		}
	})

	p := newProgram(t, map[string]string{
		"/src/lib.ts": `export namespace Target {
/** @@ companion RemoteOps */ export interface Own { remote: true }
/** @@ companion RemoteOps */ export interface Fallback { remote: true }
export namespace Block {
/** @@ companion RemoteOps */ export interface X { remote: true }
}
}
/** @@ static RemoteOps empty */ export const remoteEmpty = "remote";
/** @@ static LocalOps empty */ export const localEmpty = "local";
`,
		"/src/barrel.ts": `export { Target as N } from "./lib.js";
export declare namespace N {
/** @@ companion LocalOps */ export interface Own { local: true }
export const Block: number;
}
export { Missing as Unknown } from "./lib.js";
export declare namespace Unknown {
/** @@ companion LocalOps */ export interface Own { local: true }
}
`,
		"/src/main.ts": `import * as P from "./barrel.js";
export const own = P.N.Own.empty;
export const fallback = P.N.Fallback.empty;
export const unknownOwn = P.Unknown.Own.empty;
export const blocked = P.N.Block.X.empty;
export const missing = P.Unknown.Absent.empty;
`,
	}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) == 0 {
		t.Fatal("merged alias fixture lost its ordinary conflict/missing-export diagnostics")
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	t.Cleanup(release)
	for name, want := range map[string]string{"own": "localEmpty", "fallback": "remoteEmpty", "unknownOwn": "localEmpty"} {
		node := neoscriptNamedNode(t, file, name).Initializer()
		result, ok := c.NeoscriptResult(node)
		if !ok || len(result.Plan.Operations) != 1 || result.Plan.Operations[0].ExportName != want || result.Plan.Operations[0].Receiver != nil {
			t.Errorf("%s did not select %s: %+v", name, want, result)
		}
	}
	for _, name := range []string{"blocked", "missing"} {
		node := neoscriptNamedNode(t, file, name).Initializer()
		if result, ok := c.NeoscriptResult(node); ok && len(result.Plan.Operations) != 0 {
			t.Errorf("%s committed a rejected operation: %+v", name, result)
		}
		if symbol := c.GetSymbolAtLocation(node.Expression()); symbol != nil && len(c.NeoscriptCompanionTags(symbol)) != 0 {
			t.Errorf("%s cached a rejected companion", name)
		}
	}
}

func TestNeoscriptQualifiedCompanionTerminalAliasValue(t *testing.T) {
	t.Parallel()

	for _, exportKind := range []string{"export", "export type"} {
		t.Run(exportKind, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{
				"/src/lib.ts": qualifiedCompanionLibrary,
				"/src/barrel.ts": exportKind + ` { Box } from "./lib.js";
export const Box = { empty: "runtime" as const };
`,
				"/src/main.ts": `import * as P from "./barrel.js"; export const result = P.Box.empty;`,
			}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			var conflict bool
			for _, d := range diagnostics(t.Context(), p) {
				if d.File() != nil && d.File().FileName() == "/src/main.ts" {
					t.Error(d.String())
				}
				conflict = conflict || d.Code() == 2323 || d.Code() == 2484
			}
			if !conflict {
				t.Fatal("fixture lost its ordinary conflicting-export diagnostic")
			}
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			node := neoscriptNamedNode(t, file, "result")
			if got := c.TypeToString(c.GetTypeAtLocation(node)); got != `"runtime"` {
				t.Errorf("terminal alias/value has type %s, want runtime literal", got)
			}
			if result, ok := c.NeoscriptResult(node.Initializer()); ok && len(result.Plan.Operations) != 0 {
				t.Errorf("terminal alias/value selected a companion: %+v", result)
			}
			if symbol := c.GetSymbolAtLocation(node.Initializer().Expression()); symbol != nil && symbol.Flags()&ast.SymbolFlagsValue == 0 && len(c.NeoscriptCompanionTags(symbol)) != 0 {
				t.Error("terminal alias/value cached a synthetic companion")
			}
		})
	}
}

func TestNeoscriptQualifiedCompanionOrdinaryFallback(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name       string
		lib        string
		main       string
		wantErrors bool
	}{
		{"shadow", qualifiedCompanionLibrary, `import * as P from "./lib.js";
function local(P: { Box: { empty: "runtime" } }): "runtime" { return P.Box.empty }
export const result = local({ Box: { empty: "runtime" } });`, false},
		{"valueTerminal", qualifiedCompanionLibrary + `export const Box = { empty: "runtime" as const };`, `import * as P from "./lib.js"; export const result: "runtime" = P.Box.empty;`, false},
		{"typeOnlyValue", qualifiedCompanionLibrary + `export const runtime = 1;`, `import type * as P from "./lib.js"; export const result = P.runtime;`, true},
		{"typeOnlyClass", qualifiedCompanionLibrary + `export class Runtime { static empty = 1 }`, `import type * as P from "./lib.js"; export const result = P.Runtime.empty;`, true},
		{"typeOnlyNamedClass", qualifiedCompanionLibrary + `export class Runtime { static empty = 1 }`, `import * as P from "./typeNamed.js"; export const result = P.Runtime.empty;`, true},
		{"typeOnlyStarClass", qualifiedCompanionLibrary + `export class Runtime { static empty = 1 }`, `import * as P from "./typeStar.js"; export const result = P.Runtime.empty;`, true},
		{"typeOnlyNamespaceClass", qualifiedCompanionLibrary + `export class Runtime { static empty = 1 }`, `import * as P from "./typeNamespace.js"; export const result = P.Nested.Runtime.empty;`, true},
		{"missing", qualifiedCompanionLibrary, `import * as P from "./lib.js"; P.Missing.empty;`, true},
		{"nonNamespace", qualifiedCompanionLibrary, `import * as P from "./lib.js"; P.Box.Missing.empty;`, true},
		{"unknownAlias", `export * as Unknown from "./missing.js";`, `import * as P from "./lib.js"; P.Unknown.Box.empty;`, true},
		{"missingStatic", qualifiedCompanionLibrary, `import * as P from "./lib.js"; P.Box.missing;`, true},
		{"invalidCall", qualifiedCompanionLibrary, `import * as P from "./lib.js"; P.Box<number>("invalid");`, true},
		{"failedOverloads", `/** @@ companion Overloads */ export interface Box { value: unknown }
/** @@ static Overloads __call */ export declare function make(value: number): Box;
export declare function make(value: string): Box;`, `import * as P from "./lib.js"; P.Box(true);`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{
				"/src/lib.ts":           test.lib,
				"/src/main.ts":          test.main,
				"/src/typeNamed.ts":     `export type { Runtime } from "./lib.js";`,
				"/src/typeStar.ts":      `export type * from "./lib.js";`,
				"/src/typeNamespace.ts": `export type * as Nested from "./lib.js";`,
			}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			ds := diagnostics(t.Context(), p)
			if test.wantErrors {
				if len(ds) == 0 {
					t.Fatal("ordinary checking did not reject invalid use")
				}
			} else {
				requireNoDiagnostics(t, ds)
			}
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			for _, kind := range []ast.Kind{ast.KindPropertyAccessExpression, ast.KindCallExpression} {
				for _, node := range memberNodes(file, kind) {
					if result, ok := c.NeoscriptResult(node); ok && len(result.Plan.Operations) != 0 {
						t.Fatalf("ordinary or rejected use selected an operation: %+v", result)
					}
				}
			}
		})
	}
}

func TestNeoscriptQualifiedCompanionUnsupportedUses(t *testing.T) {
	t.Parallel()

	for _, expression := range []string{
		"P.Plain.empty", "P.Box", "consume(P.Box)", `P["Box"].empty`, `P.Box["empty"]`,
		"P?.Box.empty", "P.Box.empty?.()", "P.Box.empty = { value: 1 }", "P.Box.empty++", "delete P.Box.empty",
	} {
		t.Run(expression, func(t *testing.T) {
			t.Parallel()

			p := newProgram(t, map[string]string{
				"/src/lib.ts": qualifiedCompanionLibrary + "\nexport interface Plain {}",
				"/src/main.ts": `import * as P from "./lib.js";
function consume(value: unknown) {}
` + expression + ";",
			}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			if len(diagnostics(t.Context(), p)) == 0 {
				t.Fatal("unsupported companion use lost ordinary diagnostics")
			}
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			for _, kind := range []ast.Kind{ast.KindPropertyAccessExpression, ast.KindElementAccessExpression, ast.KindCallExpression} {
				for _, node := range memberNodes(file, kind) {
					if result, ok := c.NeoscriptResult(node); ok && len(result.Plan.Operations) != 0 {
						t.Errorf("unsupported use selected an operation: %+v", result)
					}
					if ast.IsPropertyAccessExpression(node) && node.Name().Text() == "Box" {
						if symbol := c.GetSymbolAtLocation(node); symbol != nil && len(c.NeoscriptCompanionTags(symbol)) != 0 {
							t.Error("unsupported use cached a synthetic companion")
						}
					}
				}
			}
		})
	}
	t.Run("disabled", func(t *testing.T) {
		p := newProgram(t, map[string]string{
			"/src/lib.ts":  qualifiedCompanionLibrary,
			"/src/main.ts": `import * as P from "./lib.js"; export const result = P.Box.empty;`,
		}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, NeoscriptEnabled: core.TSFalse, Types: []string{}})
		ds := diagnostics(t.Context(), p)
		if len(ds) != 1 || ds[0].Code() != 2339 {
			t.Fatalf("disabled neoscript changed ordinary diagnostics: %v", ds)
		}
	})
}

func TestNeoscriptCompanionOptionalParents(t *testing.T) {
	t.Parallel()

	for _, importText := range []string{
		`import { Box } from "./lib.js";`,
		`import type { Box } from "./lib.js";`,
		`import * as P from "./lib.js";`,
		`import type * as P from "./lib.js";`,
	} {
		for _, suffix := range []string{"?.empty", "?.({ initial: 1, combine: (left: number, right: number) => left + right })"} {
			t.Run(importText+suffix, func(t *testing.T) {
				t.Parallel()

				companion := "Box"
				if strings.Contains(importText, "* as P") {
					companion = "P.Box"
				}
				p := newProgram(t, map[string]string{
					"/src/lib.ts":  qualifiedCompanionLibrary,
					"/src/main.ts": importText + "\nexport const result = " + companion + suffix + ";",
				}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
				file := p.GetSourceFile("/src/main.ts")
				c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
				for _, kind := range []ast.Kind{ast.KindPropertyAccessExpression, ast.KindCallExpression} {
					for _, node := range memberNodes(file, kind) {
						if ast.IsOptionalChain(node) {
							if symbol := c.GetSymbolAtLocation(node.Expression()); symbol != nil && len(c.NeoscriptCompanionTags(symbol)) != 0 {
								t.Error("optional parent cached a synthetic companion")
							}
						}
					}
				}
				release()
				if len(diagnostics(t.Context(), p)) == 0 {
					t.Fatal("optional companion use lost ordinary diagnostics")
				}
			})
		}
	}
}

func TestNeoscriptCompanionScopeAndRuntimePrecedence(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{
		"/src/a.ts": `
/** @@ companion Ops */ export interface Box { instance: number }
export const Box = { native: 1 };
export const runtime = Box.native;
/** @@ companion ClassOps */ export interface Class { instance: number }
export class Class { static native = 1 }
export const classRuntime = Class.native;
export const constructed = new Class();
export const Outer = { outer: 1 };
export const Alias = { outer: 1 };
export namespace Inner {
 /** @@ companion InnerOps */ export interface Outer { inner: number }
 /** @@ companion AliasOps */ export type Alias = { inner: number };
 /** @@ static InnerOps inner */ export const inner: number = 1;
 /** @@ static AliasOps inner */ export const aliasInner: number = 1;
 export const scoped = Outer.inner;
 export const alias = Alias.inner;
 export const OuterValue = { native: 1 };
 /** @@ companion ValueOps */ export interface OuterValue { instance: number }
 export const nearerRuntime = OuterValue.native;
}
declare global { const Global: { global: number } }
`,
		"/src/b.ts": `import { Type as Global } from "pkg"; export const importedScope = Global.inner;`,
		"/src/node_modules/pkg/index.d.ts": `/** @@ companion ImportedOps */ export interface Type { inner: number }
/** @@ static ImportedOps inner */ export declare const inner: number;`,
	}, []string{"/src/a.ts", "/src/b.ts"}, &core.CompilerOptions{Strict: core.TSTrue})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	for file, names := range map[string][]string{
		"/src/a.ts": {"runtime", "classRuntime", "scoped", "alias", "nearerRuntime"},
		"/src/b.ts": {"importedScope"},
	} {
		source := p.GetSourceFile(tspath.RootedFilePathFromNormalized(file))
		c, release := p.GetTypeCheckerForFileExclusive(t.Context(), source)
		for _, name := range names {
			if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, source, name))); got != "number" {
				t.Errorf("%s has type %s, want number", name, got)
			}
		}
		release()
	}
}
