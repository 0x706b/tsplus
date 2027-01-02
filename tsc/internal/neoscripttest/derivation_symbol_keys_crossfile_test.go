package neoscripttest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
)

func TestNeoscriptDerivationCrossFileOrdinaryImports(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		roots []string
		want  string
	}{
		{
			name: "relative-import-no-config",
			files: map[string]string{
				"/src/keys.ts": `
export const key: unique symbol = Symbol("key");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import { key, type Obj } from "./keys.js";
const derived = Derive<Obj>();
export const result = derived[key] === "ok" && Object.getOwnPropertySymbols(derived).includes(key);
`,
			},
			roots: []string{"/src/main.ts"},
			want:  "true",
		},
		{
			name: "renamed-export",
			files: map[string]string{
				"/src/keys.ts": `
const internalKey: unique symbol = Symbol("renamed");
export { internalKey as publicKey };
export type Obj = { [internalKey]: "renamedVal" };
`,
				"/src/main.ts": `
import { publicKey, type Obj } from "./keys.js";
const derived = Derive<Obj>();
export const result = derived[publicKey] === "renamedVal";
`,
			},
			roots: []string{"/src/main.ts"},
			want:  "true",
		},
		{
			name: "module-scope-alias-export",
			files: map[string]string{
				"/src/origin.ts": `
export const origKey: unique symbol = Symbol("orig");
`,
				"/src/barrel.ts": `
export { origKey as aliasedKey } from "./origin.js";
export type Obj = { [K in typeof import("./origin.js").origKey]: "aliasedVal" };
`,
				"/src/main.ts": `
import { aliasedKey, type Obj } from "./barrel.js";
const derived = Derive<Obj>();
export const result = derived[aliasedKey] === "aliasedVal";
`,
			},
			roots: []string{"/src/main.ts"},
			want:  "true",
		},
		{
			name: "existing-namespace-import",
			files: map[string]string{
				"/src/keys.ts": `
export const key: unique symbol = Symbol("ns-import");
export const other = 1;
export type Obj = { [key]: "nsVal" };
`,
				"/src/main.ts": `
import * as K from "./keys.js";
const derived = Derive<K.Obj>();
export const result = derived[K.key] === "nsVal" && K.other === 1;
`,
			},
			roots: []string{"/src/main.ts"},
			want:  "true",
		},
		{
			name: "side-effect-import-provides-route",
			files: map[string]string{
				"/src/keys.ts": `
export const key: unique symbol = Symbol("side-effect");
export type Obj = { [key]: "seVal" };
`,
				"/src/main.ts": `
import "./keys.js";
import type { Obj } from "./keys.js";
const derived = Derive<Obj>();
export const result = Object.getOwnPropertySymbols(derived).length === 1;
`,
			},
			roots: []string{"/src/main.ts"},
			want:  "true",
		},
		{
			name: "string-literal-export-name",
			files: map[string]string{
				"/src/keys.ts": `
const internal: unique symbol = Symbol("str-export");
export { internal as "my-key" };
export type Obj = { [internal]: "strVal" };
`,
				"/src/main.ts": `
import { "my-key" as myKey, type Obj } from "./keys.js";
const derived = Derive<Obj>();
export const result = derived[myKey] === "strVal";
`,
			},
			roots: []string{"/src/main.ts"},
			want:  "true",
		},
	}

	for _, tc := range cases {
		for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
			t.Run(tc.name+"/"+module.String(), func(t *testing.T) {
				t.Parallel()
				opts := &core.CompilerOptions{
					Target: core.ScriptTargetES2020,
					Module: module,
					Strict: core.TSTrue,
					OutDir: "/out",
					Types:  []string{},
				}
				p := newProgram(t, tc.files, tc.roots, opts)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != tc.want {
					t.Fatalf("runtime = %s, want %s\n%s", got, tc.want, out["/out/main.js"])
				}
			})
		}
	}
}

func TestNeoscriptDerivationCrossFileUnavailableOrdinaryImports(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		roots []string
		code  int32
	}{
		{
			name: "unexported-cross-file-key-root",
			files: map[string]string{
				"/src/keys.ts": `
const secret: unique symbol = Symbol("secret");
export const visible = 1;
export type Obj = { [secret]: "x" };
`,
				"/src/main.ts": `
import { visible, type Obj } from "./keys.js";
void visible;
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/main.ts"},
			code:  60000,
		},
		{
			name: "unexported-cross-file-key-dep",
			files: map[string]string{
				"/src/keys.ts": `
const secret: unique symbol = Symbol("secret");
export const visible = 1;
export type Obj = { inner: { [secret]: "x" } };
`,
				"/src/main.ts": `
import { visible, type Obj } from "./keys.js";
void visible;
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/main.ts"},
			code:  60001,
		},
		{
			name: "type-only-export-alias-in-imported-module",
			files: map[string]string{
				"/src/origin.ts": `
export const key: unique symbol = Symbol("origin");
`,
				"/src/barrel.ts": `
export type { key } from "./origin.js";
export const runtimeMarker = 1;
export type Obj = { [K in typeof import("./origin.js").key]: "x" };
`,
				"/src/main.ts": `
import { runtimeMarker, type Obj } from "./barrel.js";
void runtimeMarker;
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/main.ts"},
			code:  60000,
		},
		{
			name: "type-only-import-without-fallback",
			files: map[string]string{
				"/src/keys.ts": `
export const key: unique symbol = Symbol("key");
export type Obj = { [key]: "x" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/main.ts"},
			code:  60000,
		},
		{
			name: "value-clause-with-only-type-bindings-is-not-runtime-import",
			files: map[string]string{
				"/src/keys.ts": `
export const key: unique symbol = Symbol("key");
export type Obj = { [key]: "x" };
`,
				"/src/main.ts": `
import { Obj } from "./keys.js";
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/main.ts"},
			code:  60000,
		},
	}

	for _, tc := range cases {
		for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
			t.Run(tc.name+"/"+module.String(), func(t *testing.T) {
				t.Parallel()
				opts := &core.CompilerOptions{
					Target: core.ScriptTargetES2020,
					Module: module,
					Strict: core.TSTrue,
					OutDir: "/out",
					Types:  []string{},
				}
				p := newProgram(t, tc.files, tc.roots, opts)
				ds := diagnostics(t.Context(), p)
				requireOnlyDiagnosticCode(t, ds, tc.code)
			})
		}
	}
}

func TestNeoscriptDerivationAnnotatedFallbackClearRoutes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		roots []string
	}{
		{
			name: "direct-import-type-object-with-location",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("annotated");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
const derived = Derive<Obj>();
export const result = Object.getOwnPropertySymbols(derived).length === 1;
`,
			},
			roots: []string{"/src/keys.ts", "/src/main.ts"},
		},
		{
			name: "direct-import-type-with-local-nongeneric-alias",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("aliased");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
type LocalObj = Obj;
const derived = Derive<LocalObj>();
export const result = Object.getOwnPropertySymbols(derived).length === 1;
`,
			},
			roots: []string{"/src/keys.ts", "/src/main.ts"},
		},
		{
			name: "direct-import-type-key-in-type-literal",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("literal");
`,
				"/src/main.ts": `
import type { key } from "./keys.js";
const derived = Derive<{ [key]: "ok" }>();
export const result = Object.getOwnPropertySymbols(derived).length === 1;
`,
			},
			roots: []string{"/src/keys.ts", "/src/main.ts"},
		},
		{
			name: "unrelated-type-only-barrel-does-not-veto-clear-route",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("clear");
export type Obj = { [key]: "ok" };
`,
				"/src/barrel.ts": `
export type { key, Obj } from "./keys.js";
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
import type { Obj as BlockedObj } from "./barrel.js";
export type UnusedCheck = BlockedObj;
const derived = Derive<Obj>();
export const result = Object.getOwnPropertySymbols(derived).length === 1;
`,
			},
			roots: []string{"/src/keys.ts", "/src/barrel.ts", "/src/main.ts"},
		},
		{
			name: "separate-ordinary-runtime-import-overrides-blocked-barrel",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("override");
export type Obj = { [key]: "ok" };
`,
				"/src/barrel.ts": `
export type { Obj } from "./keys.js";
`,
				"/src/main.ts": `
import { key } from "./keys.js";
import type { Obj } from "./barrel.js";
const derived = Derive<Obj>();
export const result = derived[key] === "ok";
`,
			},
			roots: []string{"/src/keys.ts", "/src/barrel.ts", "/src/main.ts"},
		},
		{
			name: "separate-ordinary-runtime-import-overrides-unknown-mapped-route",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("mapped-override");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import { key, type Obj } from "./keys.js";
type Copy<T> = { [K in keyof T]: T[K] };
const derived = Derive<Copy<Obj>>();
export const result = derived[key] === "ok";
`,
			},
			roots: []string{"/src/keys.ts", "/src/main.ts"},
		},
	}

	for _, tc := range cases {
		for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
			t.Run(tc.name+"/"+module.String(), func(t *testing.T) {
				t.Parallel()
				opts := &core.CompilerOptions{
					Target: core.ScriptTargetES2020,
					Module: module,
					Strict: core.TSTrue,
					OutDir: "/out",
					Types:  []string{},
				}
				p := newProgram(t, tc.files, tc.roots, opts)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != "true" {
					t.Fatalf("runtime = %s, want true\n%s", got, out["/out/main.js"])
				}
			})
		}
	}
}

func TestNeoscriptDerivationAnnotatedFallbackBlockedAndUnknownRoutes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		roots []string
		code  int32
	}{
		{
			name: "named-type-only-barrel-exporting-only-T",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/barrel.ts": `
export type { Obj } from "./keys.js";
`,
				"/src/main.ts": `
import type { Obj } from "./barrel.js";
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/barrel.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "star-type-only-barrel",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/barrel.ts": `
export type * from "./keys.js";
`,
				"/src/main.ts": `
import type { Obj } from "./barrel.js";
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/barrel.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "transitive-named-type-only-barrel",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/inner.ts": `
export type { Obj } from "./keys.js";
`,
				"/src/outer.ts": `
export * from "./inner.js";
`,
				"/src/main.ts": `
import type { Obj } from "./outer.js";
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/inner.ts", "/src/outer.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "transitive-star-type-only-barrel",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/inner.ts": `
export type * from "./keys.js";
`,
				"/src/outer.ts": `
export * from "./inner.js";
`,
				"/src/main.ts": `
import type { Obj } from "./outer.js";
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/inner.ts", "/src/outer.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "unknown-generic-alias-blocks-fallback",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
type Id<T> = T;
export const x = Derive<Id<Obj>>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "unknown-auto-argument-blocks-fallback",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
function take(/** @@ auto */ v: Obj) {
	return v;
}
export const x = take();
`,
			},
			roots: []string{"/src/keys.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "unrelated-type-arg-on-auto-call-blocks-barrel-bypass",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
export type Other = { [key]: "other" };
`,
				"/src/barrel.ts": `
export type { Obj } from "./keys.js";
`,
				"/src/main.ts": `
import type { Obj } from "./barrel.js";
import type { Other } from "./keys.js";
function take<T>(/** @@ auto */ v: Obj): Obj {
	void (undefined as unknown as T);
	return v;
}
export const x = take<Other>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/barrel.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "unknown-dependency-blocks-fallback",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./keys.js" */
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
export const x = Derive<{ inner: Obj }>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/main.ts"},
			code:  60001,
		},
	}

	for _, tc := range cases {
		for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
			t.Run(tc.name+"/"+module.String(), func(t *testing.T) {
				t.Parallel()
				opts := &core.CompilerOptions{
					Target: core.ScriptTargetES2020,
					Module: module,
					Strict: core.TSTrue,
					OutDir: "/out",
					Types:  []string{},
				}
				p := newProgram(t, tc.files, tc.roots, opts)
				ds := diagnostics(t.Context(), p)
				requireOnlyDiagnosticCode(t, ds, tc.code)
			})
		}
	}
}

func TestNeoscriptDerivationImportMapFallback(t *testing.T) {
	t.Parallel()

	t.Run("matching-importMap-clear-route", func(t *testing.T) {
		t.Parallel()
		files := map[string]string{
			"/src/maps.json": `{"importMap":{"^/src/keys\\.ts$":"./keys.js"}}`,
			"/src/keys.ts": `
export const key: unique symbol = Symbol("mapped");
export type Obj = { [key]: "mappedVal" };
`,
			"/src/main.ts": `
import type { Obj } from "./keys.js";
const derived = Derive<Obj>();
export const result = Object.getOwnPropertySymbols(derived).length === 1;
`,
		}
		for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
			t.Run(module.String(), func(t *testing.T) {
				t.Parallel()
				opts := &core.CompilerOptions{
					Target:          core.ScriptTargetES2020,
					Module:          module,
					Strict:          core.TSTrue,
					OutDir:          "/out",
					Types:           []string{},
					ConfigFilePath:  "/src/tsconfig.json",
					NeoscriptConfig: "./maps.json",
				}
				p := newProgram(t, files, []string{"/src/keys.ts", "/src/main.ts"}, opts)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != "true" {
					t.Fatalf("runtime = %s, want true\n%s", got, out["/out/main.js"])
				}
			})
		}
	})

	t.Run("separate-runtime-import-with-importMap-blocked-barrel", func(t *testing.T) {
		t.Parallel()
		files := map[string]string{
			"/src/maps.json": `{"importMap":{"^/src/keys\\.ts$":"./keys.js"}}`,
			"/src/keys.ts": `
export const key: unique symbol = Symbol("mapped-override");
export type Obj = { [key]: "ok" };
`,
			"/src/barrel.ts": `
export type { Obj } from "./keys.js";
`,
			"/src/main.ts": `
import { key } from "./keys.js";
import type { Obj } from "./barrel.js";
const derived = Derive<Obj>();
export const result = derived[key] === "ok";
`,
		}
		for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
			t.Run(module.String(), func(t *testing.T) {
				t.Parallel()
				opts := &core.CompilerOptions{
					Target:          core.ScriptTargetES2020,
					Module:          module,
					Strict:          core.TSTrue,
					OutDir:          "/out",
					Types:           []string{},
					ConfigFilePath:  "/src/tsconfig.json",
					NeoscriptConfig: "./maps.json",
				}
				p := newProgram(t, files, []string{"/src/keys.ts", "/src/barrel.ts", "/src/main.ts"}, opts)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != "true" {
					t.Fatalf("runtime = %s, want true\n%s", got, out["/out/main.js"])
				}
			})
		}
	})

	failureCases := []struct {
		name            string
		files           map[string]string
		roots           []string
		neoscriptConfig string
		code            int32
	}{
		{
			name: "missing-importMap-entry-root",
			files: map[string]string{
				"/src/maps.json": `{"importMap":{"^/src/other\\.ts$":"./other.js"}}`,
				"/src/keys.ts": `
export const key: unique symbol = Symbol("unmapped");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
export const x = Derive<Obj>();
`,
			},
			roots:           []string{"/src/keys.ts", "/src/main.ts"},
			neoscriptConfig: "./maps.json",
			code:            60000,
		},
		{
			name: "missing-importMap-entry-dep",
			files: map[string]string{
				"/src/maps.json": `{"importMap":{"^/src/other\\.ts$":"./other.js"}}`,
				"/src/keys.ts": `
export const key: unique symbol = Symbol("unmapped");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
export const x = Derive<{ inner: Obj }>();
`,
			},
			roots:           []string{"/src/keys.ts", "/src/main.ts"},
			neoscriptConfig: "./maps.json",
			code:            60001,
		},
		{
			name: "no-mapping-config-rejects-raw-filename",
			files: map[string]string{
				"/src/keys.ts": `
export const key: unique symbol = Symbol("unconfigured");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "unresolved-annotated-location",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./missing.js" */
export const key: unique symbol = Symbol("missing-loc");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "annotated-location-exports-only-type-alias",
			files: map[string]string{
				"/src/keys.ts": `
/** @@ location "./type-only-target.js" */
export const key: unique symbol = Symbol("type-only-loc");
export type Obj = { [key]: "ok" };
`,
				"/src/type-only-target.ts": `
export type { key } from "./keys.js";
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/keys.ts", "/src/type-only-target.ts", "/src/main.ts"},
			code:  60000,
		},
		{
			name: "importMap-does-not-bypass-type-only-barrel",
			files: map[string]string{
				"/src/maps.json": `{"importMap":{"^/src/keys\\.ts$":"./keys.js"}}`,
				"/src/keys.ts": `
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/barrel.ts": `
export type { Obj } from "./keys.js";
`,
				"/src/main.ts": `
import type { Obj } from "./barrel.js";
export const x = Derive<Obj>();
`,
			},
			roots:           []string{"/src/keys.ts", "/src/barrel.ts", "/src/main.ts"},
			neoscriptConfig: "./maps.json",
			code:            60000,
		},
		{
			name: "importMap-does-not-bypass-unknown-transformed-root",
			files: map[string]string{
				"/src/maps.json": `{"importMap":{"^/src/keys\\.ts$":"./keys.js"}}`,
				"/src/keys.ts": `
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
type Copy<T> = { [K in keyof T]: T[K] };
export const x = Derive<Copy<Obj>>();
`,
			},
			roots:           []string{"/src/keys.ts", "/src/main.ts"},
			neoscriptConfig: "./maps.json",
			code:            60000,
		},
		{
			name: "importMap-does-not-bypass-unknown-dependency",
			files: map[string]string{
				"/src/maps.json": `{"importMap":{"^/src/keys\\.ts$":"./keys.js"}}`,
				"/src/keys.ts": `
export const key: unique symbol = Symbol("k");
export type Obj = { [key]: "ok" };
`,
				"/src/main.ts": `
import type { Obj } from "./keys.js";
export const x = Derive<{ inner: Obj }>();
`,
			},
			roots:           []string{"/src/keys.ts", "/src/main.ts"},
			neoscriptConfig: "./maps.json",
			code:            60001,
		},
	}

	for _, tc := range failureCases {
		for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
			t.Run(tc.name+"/"+module.String(), func(t *testing.T) {
				t.Parallel()
				opts := &core.CompilerOptions{
					Target: core.ScriptTargetES2020,
					Module: module,
					Strict: core.TSTrue,
					OutDir: "/out",
					Types:  []string{},
				}
				if tc.neoscriptConfig != "" {
					opts.ConfigFilePath = "/src/tsconfig.json"
					opts.NeoscriptConfig = tc.neoscriptConfig
				}
				p := newProgram(t, tc.files, tc.roots, opts)
				ds := diagnostics(t.Context(), p)
				requireOnlyDiagnosticCode(t, ds, tc.code)
			})
		}
	}
}

func TestNeoscriptDerivationCrossFileMemberPaths(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		files         map[string]string
		roots         []string
		wantSubstring string
		forbidSubstr  string
	}{
		{
			name: "imported-namespace-and-class-chains",
			files: map[string]string{
				"/src/lib.ts": `
namespace Outer {
	export namespace Inner {
		export const key: unique symbol = Symbol("ns-key");
	}
}
export class Holder {
	static readonly key: unique symbol = Symbol("cls-key");
}
export { Outer as "dash-ns" };
export type Obj = {
	[Outer.Inner.key]: "ns";
	[Holder.key]: "cls";
};
`,
				"/src/main.ts": `
import { "dash-ns" as DashNS, Holder, type Obj } from "./lib.js";
const derived = Derive<Obj>();
export const result =
	derived[DashNS.Inner.key] === "ns" &&
	derived[Holder.key] === "cls";
`,
			},
			roots:         []string{"/src/main.ts"},
			wantSubstring: `["dash-ns"].Inner.key`,
			forbidSubstr:  "Outer",
		},
		{
			name: "renamed-barrel-exports-of-namespace-and-class-roots",
			files: map[string]string{
				"/src/origin.ts": `
export namespace OrigNS {
	export const key: unique symbol = Symbol("orig-ns");
}
export class OrigCls {
	static readonly key: unique symbol = Symbol("orig-cls");
}
export type Obj = { [OrigNS.key]: "ns"; [OrigCls.key]: "cls" };
`,
				"/src/barrel.ts": `
export { OrigNS as PublicNS, OrigCls as PublicCls, type Obj } from "./origin.js";
`,
				"/src/main.ts": `
import { PublicNS, PublicCls, type Obj } from "./barrel.js";
const derived = Derive<Obj>();
export const result = derived[PublicNS.key] === "ns" && derived[PublicCls.key] === "cls";
`,
			},
			roots:         []string{"/src/main.ts"},
			wantSubstring: ".PublicNS.key",
			forbidSubstr:  "OrigNS",
		},
		{
			name: "namespace-member-reexported-directly-as-top-level-value",
			files: map[string]string{
				"/src/origin.ts": `
namespace InternalNS {
	export const key: unique symbol = Symbol("leaf-reexport");
}
export import topKey = InternalNS.key;
export type Obj = { [InternalNS.key]: "leaf" };
`,
				"/src/main.ts": `
import { topKey, type Obj } from "./origin.js";
const derived = Derive<Obj>();
export const result = derived[topKey] === "leaf";
`,
			},
			roots:         []string{"/src/main.ts"},
			wantSubstring: ".topKey",
			forbidSubstr:  "InternalNS",
		},
	}

	for _, tc := range cases {
		for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
			t.Run(tc.name+"/"+module.String(), func(t *testing.T) {
				t.Parallel()
				opts := &core.CompilerOptions{
					Target: core.ScriptTargetES2020,
					Module: module,
					Strict: core.TSTrue,
					OutDir: "/out",
					Types:  []string{},
				}
				p := newProgram(t, tc.files, tc.roots, opts)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != "true" {
					t.Fatalf("runtime = %s, want true\n%s", got, out["/out/main.js"])
				}
				emitted := out["/out/main.js"]
				if tc.wantSubstring != "" && !strings.Contains(emitted, tc.wantSubstring) {
					t.Fatalf("expected emitted JS to contain %q:\n%s", tc.wantSubstring, emitted)
				}
				if tc.forbidSubstr != "" && strings.Contains(emitted, tc.forbidSubstr) {
					t.Fatalf("expected emitted JS NOT to contain %q:\n%s", tc.forbidSubstr, emitted)
				}
				// Verify computed property syntax in parsed JS.
				parsed := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/out/main.js"}, emitted, core.ScriptKindJS)
				foundComputed := false
				var visit func(*ast.Node) bool
				visit = func(node *ast.Node) bool {
					if ast.IsComputedPropertyName(node) {
						foundComputed = true
					}
					return node.ForEachChild(visit)
				}
				visit(parsed.AsNode())
				if !foundComputed {
					t.Fatalf("expected computed property name in emitted JS:\n%s", emitted)
				}
			})
		}
	}
}

func TestNeoscriptDerivationCrossFileInvalidMemberPaths(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		roots []string
		code  int32
	}{
		{
			name: "cross-file-unexported-namespace-segment",
			files: map[string]string{
				"/src/lib.ts": `
export namespace Outer {
	namespace Hidden {
		export const k: unique symbol = Symbol("hidden");
	}
	export type Obj = { [Hidden.k]: "x" };
}
`,
				"/src/main.ts": `
import { Outer } from "./lib.js";
void Outer;
export const x = Derive<Outer.Obj>();
`,
			},
			roots: []string{"/src/main.ts"},
			code:  60000,
		},
		{
			name: "cross-file-inaccessible-private-class-member",
			files: map[string]string{
				"/src/lib.ts": `
export class Holder {
	private static readonly k: unique symbol = Symbol("priv");
	static make(): { [Holder.k]: "x" } { return { [Holder.k]: "x" }; }
}
export type Obj = ReturnType<typeof Holder.make>;
`,
				"/src/main.ts": `
import { Holder, type Obj } from "./lib.js";
void Holder;
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/main.ts"},
			code:  60000,
		},
		{
			name: "cross-file-inaccessible-protected-class-member-dep",
			files: map[string]string{
				"/src/lib.ts": `
export class Holder {
	protected static readonly k: unique symbol = Symbol("prot");
	static make(): { [Holder.k]: "x" } { return { [Holder.k]: "x" }; }
}
export type Obj = { inner: ReturnType<typeof Holder.make> };
`,
				"/src/main.ts": `
import { Holder, type Obj } from "./lib.js";
void Holder;
export const x = Derive<Obj>();
`,
			},
			roots: []string{"/src/main.ts"},
			code:  60001,
		},
	}

	for _, tc := range cases {
		for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
			t.Run(tc.name+"/"+module.String(), func(t *testing.T) {
				t.Parallel()
				opts := &core.CompilerOptions{
					Target: core.ScriptTargetES2020,
					Module: module,
					Strict: core.TSTrue,
					OutDir: "/out",
					Types:  []string{},
				}
				p := newProgram(t, tc.files, tc.roots, opts)
				ds := diagnostics(t.Context(), p)
				requireOnlyDiagnosticCode(t, ds, tc.code)
			})
		}
	}
}

func TestNeoscriptDerivationDeclarationConsumerSymbolKeys(t *testing.T) {
	t.Parallel()

	const library = `
export const key: unique symbol = Symbol("decl-key");
export namespace NS {
	export const nsKey: unique symbol = Symbol("decl-ns-key");
}
export class Cls {
	static readonly clsKey: unique symbol = Symbol("decl-cls-key");
}
export type Obj = {
	[key]: "k";
	[NS.nsKey]: "ns";
	[Cls.clsKey]: "cls";
};
`
	const consumerSource = `
import { key, NS, Cls, type Obj } from "./lib.js";
const derived = Derive<Obj>();
export const result =
	derived[key] === "k" &&
	derived[NS.nsKey] === "ns" &&
	derived[Cls.clsKey] === "cls" &&
	Object.getOwnPropertySymbols(derived).length === 3;
`

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		for _, removeComments := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/removeComments=%v", module, removeComments), func(t *testing.T) {
				t.Parallel()
				producerOpts := &core.CompilerOptions{
					Target:         core.ScriptTargetES2020,
					Module:         module,
					Strict:         core.TSTrue,
					Declaration:    core.TSTrue,
					RemoveComments: core.IfElse(removeComments, core.TSTrue, core.TSFalse),
					OutDir:         "/out",
					Types:          []string{},
				}
				producer := newProgram(t, map[string]string{"/src/lib.ts": library}, []string{"/src/lib.ts"}, producerOpts)
				requireNoDiagnostics(t, diagnostics(t.Context(), producer))
				producerOut := emit(t, producer)

				consumerOpts := &core.CompilerOptions{
					Target: core.ScriptTargetES2020,
					Module: module,
					Strict: core.TSTrue,
					OutDir: "/out",
					Types:  []string{},
				}
				consumer := newProgram(t, map[string]string{
					"/src/lib.d.ts": producerOut["/out/lib.d.ts"],
					"/src/main.ts":  consumerSource,
				}, []string{"/src/main.ts"}, consumerOpts)
				requireNoDiagnostics(t, diagnostics(t.Context(), consumer))
				consumerOut := emit(t, consumer)
				consumerOut["/out/lib.js"] = producerOut["/out/lib.js"]

				if got := execute(t, consumerOut, module, "m.result"); got != "true" {
					t.Fatalf("runtime = %s, want true\n%s\n--- lib.d.ts ---\n%s", got, consumerOut["/out/main.js"], producerOut["/out/lib.d.ts"])
				}
			})
		}
	}

	t.Run("external-ambient-module-declaration", func(t *testing.T) {
		t.Parallel()
		const ambientDecl = `
declare module "ambient-lib" {
	export const key: unique symbol;
	export namespace Inner {
		export const nestedKey: unique symbol;
	}
	export type Obj = { [key]: "ok"; [Inner.nestedKey]: "nested" };
}
`
		const mainSource = `
import { key, Inner, type Obj } from "ambient-lib";
const derived = Derive<Obj>();
export const result = derived[key] === "ok" && derived[Inner.nestedKey] === "nested";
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
				p := newProgram(t, map[string]string{
					"/src/ambient.d.ts": ambientDecl,
					"/src/main.ts":      mainSource,
				}, []string{"/src/ambient.d.ts", "/src/main.ts"}, opts)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if module == core.ModuleKindCommonJS {
					out["/out/node_modules/ambient-lib/package.json"] = `{"name":"ambient-lib","main":"index.js"}`
					out["/out/node_modules/ambient-lib/index.js"] = `const key = Symbol("ambient-k"); const nestedKey = Symbol("ambient-nested"); exports.key = key; exports.Inner = { nestedKey };`
				} else {
					out["/out/node_modules/ambient-lib/package.json"] = `{"name":"ambient-lib","type":"module","exports":"./index.js"}`
					out["/out/node_modules/ambient-lib/index.js"] = `export const key = Symbol("ambient-k"); export const Inner = { nestedKey: Symbol("ambient-nested") };`
				}
				if got := execute(t, out, module, "m.result"); got != "true" {
					t.Fatalf("runtime = %s, want true\n%s", got, out["/out/main.js"])
				}
			})
		}
	})
}
