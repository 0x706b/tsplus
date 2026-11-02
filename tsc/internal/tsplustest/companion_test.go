package tsplustest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func TestTsPlusCompanionScopeAndRuntimePrecedence(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{
		"/src/a.ts": `
/** @tsplus companion Ops */ export interface Box { instance: number }
export const Box = { native: 1 };
export const runtime = Box.native;
/** @tsplus companion ClassOps */ export interface Class { instance: number }
export class Class { static native = 1 }
export const classRuntime = Class.native;
export const constructed = new Class();
export const Outer = { outer: 1 };
export const Alias = { outer: 1 };
export namespace Inner {
 /** @tsplus companion InnerOps */ export interface Outer { inner: number }
 /** @tsplus companion AliasOps */ export type Alias = { inner: number };
 /** @tsplus static InnerOps inner */ export const inner: number = 1;
 /** @tsplus static AliasOps inner */ export const aliasInner: number = 1;
 export const scoped = Outer.inner;
 export const alias = Alias.inner;
 export const OuterValue = { native: 1 };
 /** @tsplus companion ValueOps */ export interface OuterValue { instance: number }
 export const nearerRuntime = OuterValue.native;
}
declare global { const Global: { global: number } }
`,
		"/src/b.ts": `import { Type as Global } from "pkg"; export const importedScope = Global.inner;`,
		"/src/node_modules/pkg/index.d.ts": `/** @tsplus companion ImportedOps */ export interface Type { inner: number }
/** @tsplus static ImportedOps inner */ export declare const inner: number;`,
	}, []string{"/src/a.ts", "/src/b.ts"}, &core.CompilerOptions{Strict: core.TSTrue})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	for file, names := range map[string][]string{
		"/src/a.ts": {"runtime", "classRuntime", "scoped", "alias", "nearerRuntime"},
		"/src/b.ts": {"importedScope"},
	} {
		source := p.GetSourceFile(tspath.RootedFilePathFromNormalized(file))
		c, release := p.GetTypeCheckerForFileExclusive(t.Context(), source)
		for _, name := range names {
			if got := c.TypeToString(c.GetTypeAtLocation(tsPlusNamedNode(t, source, name))); got != "number" {
				t.Errorf("%s has type %s, want number", name, got)
			}
		}
		release()
	}
}
