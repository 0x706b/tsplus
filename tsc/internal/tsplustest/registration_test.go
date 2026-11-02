package tsplustest

import (
	"slices"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func tsPlusNamedNode(t *testing.T, file *ast.SourceFile, name string) *ast.Node {
	t.Helper()
	var result *ast.Node
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindVariableDeclaration, ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration, ast.KindClassDeclaration, ast.KindParameter:
			if node.Name() != nil && node.Name().Text() == name {
				result = node
				return true
			}
		}
		return node.ForEachChild(visit)
	}
	visit(file.AsNode())
	if result == nil {
		t.Fatalf("missing declaration %s", name)
	}
	return result
}

func registrationNames(entries []checker.TsPlusRegistration) []string {
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Operation.ExportName)
	}
	return names
}

func TestTsPlusRegistrationOrder(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/src/a.ts": `/** @tsplus type Box */ export interface Box { value: number }
/** @tsplus pipeable Box map 0 */ export declare function curried(x: number): (self: Box) => Box;
/** @tsplus fluent Box map 2 */ export declare function late(self: Box): Box;
/** @tsplus fluent Box map 0 */ export declare function first(self: Box): Box;
/** @tsplus pipeable-operator Box + 0 */ export declare function curriedAdd(x: Box): (self: Box) => Box;
/** @tsplus static Ops make */ export declare const value: number;
/** @tsplus getter Box get */ export declare function getA(self: Box): number;
/** @tsplus index Box */ export declare function indexA(self: Box, n: number): number;
/** @tsplus unify Box */ export declare function unifyA<A>(self: A): A;
/** @tsplus implicit */ export declare const evidence: Box;
/** @tsplus derive Box<_> 0 */ export declare function rule<A>(...args: []): Box;`,
		"/src/b.ts": `/** @tsplus fluent Box map 0 */ export declare function second(self: unknown): unknown;
/** @tsplus operator Box + 0 */ export declare function add(self: unknown, x: unknown): unknown;
/** @tsplus static Ops make */ export declare function factory(): number;
/** @tsplus getter Box get */ export declare function getB(self: unknown): number;
/** @tsplus pipeable-index Box */ export declare function indexB(n: number): (self: unknown) => number;
/** @tsplus unify Box */ export declare function unifyB<A>(self: A): A;`,
	}
	for _, reverse := range []bool{false, true} {
		roots := []string{"/src/a.ts", "/src/b.ts"}
		if reverse {
			slices.Reverse(roots)
		}
		count := 2
		p := newProgram(t, files, roots, &core.CompilerOptions{Checkers: &count})
		var mu sync.Mutex
		var identities []*checker.Checker
		p.ForEachCheckerParallel(func(_ int, c *checker.Checker) {
			mu.Lock()
			identities = append(identities, c)
			mu.Unlock()
			for range 2 {
				expected := []string{"first", "second", "late"}
				getter, index, unifier := "getB", "indexB", "unifyB"
				if reverse {
					expected = []string{"second", "first", "late"}
					getter, index, unifier = "getA", "indexA", "unifyA"
				}
				check := func(kind tsplus.AnnotationKind, target, name string, want []string) {
					t.Helper()
					entries := c.TsPlusRegistrations(kind, target, name)
					if got := registrationNames(entries); !slices.Equal(got, want) {
						t.Errorf("reverse=%v kind=%v got %v want %v", reverse, kind, got, want)
					}
					if len(entries) != 0 {
						entries[0].Operation.ExportName = "mutated"
					}
				}
				check(tsplus.AnnotationFluent, "Box", "map", expected)
				check(tsplus.AnnotationOperator, "Box", "+", []string{"add", "curriedAdd"})
				check(tsplus.AnnotationStatic, "Ops", "make", []string{"value"})
				check(tsplus.AnnotationGetter, "Box", "get", []string{getter})
				check(tsplus.AnnotationIndexer, "Box", "", []string{index})
				check(tsplus.AnnotationUnifier, "Box", "", []string{unifier})
				for _, kind := range []tsplus.AnnotationKind{tsplus.AnnotationGetter, tsplus.AnnotationIndexer, tsplus.AnnotationImplicit, tsplus.AnnotationDerive} {
					want := 2
					if kind == tsplus.AnnotationIndexer || kind == tsplus.AnnotationImplicit || kind == tsplus.AnnotationDerive {
						want = 1
					}
					if got := len(c.TsPlusDefiningFiles(kind, "Box")); kind != tsplus.AnnotationImplicit && kind != tsplus.AnnotationDerive && got != want {
						t.Errorf("defining files kind %v: %d want %d", kind, got, want)
					}
					if (kind == tsplus.AnnotationImplicit || kind == tsplus.AnnotationDerive) && len(c.TsPlusDefiningFiles(kind, "")) != 1 {
						t.Errorf("missing evidence dependency kind %v", kind)
					}
				}
			}
		})
		if len(identities) != 2 || identities[0] == identities[1] {
			t.Fatal("test requires two distinct checkers")
		}
	}
}

func TestTsPlusRelevantTags(t *testing.T) {
	t.Parallel()

	source := `/** @tsplus type Base */ export interface Base { base: number }
/** @tsplus type Extra */ export interface Extra { extra: number }
export interface Left extends Base { left: number }
export interface Right extends Base { right: number }
export type Common = Left | Right;
export type Combined = Base & Extra;
/** @tsplus no-inherit Base */ export interface Excluded extends Base, Extra { own: number }
/** @tsplus type Tagged */ export type Tagged = Left | Right;
/** @tsplus type Both */ export type Both = Base & Extra;
export interface Structural { base: number }
/** @tsplus type Shared */ export interface DistinctA { a: number }
/** @tsplus type Shared */ export interface DistinctB { b: number }
export type DistinctUnion = DistinctA | DistinctB;
/** @tsplus no-inherit Object */ export interface PrimitiveExclusion { own: number }
export declare function generic<T extends Extra>(parameter: T): void;
/** @tsplus type MultiA @tsplus type MultiB */ export interface Multi { multi: number }
/** @tsplus no-inherit MultiA */ export interface SkipMulti extends Multi { own: number }
export class Parent { parent = 1 }
/** @tsplus type Parent */ export interface Parent {}
export class Child extends Parent implements Extra { extra = 1 }
export function mixin(base: typeof Parent) { class Result extends base implements Extra { extra = 1 }; return Result; }
export class Mixed extends mixin(Parent) {}
export type Cycle = Left | Right;
`
	// Type tags on the global declaration's nested interface follow the source's
	// global-module collection rule.
	source += `declare global {
/** @tsplus type String */ interface String {}
/** @tsplus type Number */ interface Number {}
/** @tsplus type Boolean */ interface Boolean {}
/** @tsplus type BigInt */ interface BigInt {}
/** @tsplus type Function */ interface Function {}
/** @tsplus type Object */ interface Object {}
/** @tsplus type Array */ interface Array<T> {}
/** @tsplus type ReadonlyArray */ interface ReadonlyArray<T> {}
}
export declare const text: "hi";
export declare const number: 42;
export declare const boolean: true;
export declare const bigint: 1n;
export declare const fn: () => void;
export declare const tuple: [number];
export declare const readonlyTuple: readonly [number];
export declare const array: number[];
export declare const nil: null;
`
	tests := map[string][]string{
		"Common":             {"Tagged", "Both", "Base"},
		"Combined":           {"Both", "Base", "Extra"},
		"Excluded":           {"Both", "Extra", "Object"},
		"Structural":         {"Object"},
		"DistinctUnion":      nil,
		"PrimitiveExclusion": {"Object"},
		"parameter":          {"Both", "Extra", "Object"},
		"SkipMulti":          {"Object"},
		"Child":              {"Parent", "Both", "Extra", "Object"},
		"Mixed":              {"Parent", "Both", "Extra", "Object"},
		"text":               {"String"}, "number": {"Number"}, "boolean": {"Boolean"}, "bigint": {"BigInt"},
		"fn": {"Function", "Object"}, "tuple": {"Array", "Object"}, "readonlyTuple": {"ReadonlyArray", "Object"},
		"array": {"Array", "Object"}, "nil": nil,
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// Checkers carry mutable query caches, so each parallel case owns its program.
			p := newProgram(t, map[string]string{"/src/a.ts": source, "/src/b.ts": "export {};"}, []string{"/src/a.ts", "/src/b.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Target: core.ScriptTargetESNext})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			file := p.GetSourceFile("/src/a.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			node := tsPlusNamedNode(t, file, name)
			got := c.TsPlusRelevantTags(c.GetTypeAtLocation(node))
			if !slices.Equal(got, want) {
				t.Errorf("got %v want %v", got, want)
			}
		})
	}
}

func TestTsPlusNames(t *testing.T) {
	t.Parallel()

	for _, disabled := range []bool{false, true} {
		options := &core.CompilerOptions{Strict: core.TSTrue, ModuleResolution: core.ModuleResolutionKindNodeNext, Module: core.ModuleKindNodeNext}
		if disabled {
			options.TsPlusEnabled = core.TSFalse
		}
		p := newProgram(t, map[string]string{
			"/src/a.ts": `/** @tsplus global */ import { first as Selected, first as GlobalValue, Type as GlobalType, Companion as GlobalCompanion } from "pkg-a";
/** @tsplus global */ import type { Companion as TypeOnlyGlobal } from "pkg-a"; export {};`,
			"/src/b.ts": `/** @tsplus global */ import { second as Selected } from "pkg-b"; export {};`,
			"/src/use.ts": `import { Companion as ImportedCompanion } from "pkg-a";
import type { Companion as TypeOnlyCompanion } from "pkg-a";
export const selected: "b" = Selected;
export const global: "a" = GlobalValue;
export const typed: GlobalType = { value: 1 };
export const companion = GlobalCompanion.value;
export const imported = ImportedCompanion.value;
export const typeOnlyImported = TypeOnlyCompanion.value;
export const typeOnlyGlobal = TypeOnlyGlobal.value;
export const missingGlobal = GlobalCompanion.missing;
export const missingImported = ImportedCompanion.missing;
/** @tsplus companion LocalOps */ export interface Local { value: number }
/** @tsplus static LocalOps value */ export const localValue: number = 1;
export const localCompanion = Local.value;
{ const Selected = 1; const local: number = Selected; }
{ type GlobalValue = {}; const hidden = GlobalValue; }
export const notCompanion = GlobalType.value;`,
			"/src/node_modules/pkg-a/index.d.ts": `export declare const first: "a"; export interface Type { value: number }
/** @tsplus companion Ops */ export interface Companion { value: number }
/** @tsplus static Ops value */ export declare const companionValue: number;`,
			"/src/node_modules/pkg-b/index.d.ts": `export declare const second: "b";`,
		}, []string{"/src/a.ts", "/src/b.ts", "/src/use.ts"}, options)
		file := p.GetSourceFile("/src/use.ts")
		c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
		selected := tsPlusNamedNode(t, file, "selected").Initializer()
		// Resolve silently before diagnostics, including the checker reuse path.
		if !disabled && c.GetSymbolAtLocation(selected) == nil {
			t.Error("silent global lookup failed")
		}
		ds := c.GetDiagnostics(t.Context(), file)
		if disabled {
			release()
			if len(ds) < 7 {
				t.Fatalf("disabled fallback unexpectedly resolved: %v", ds)
			}
			continue
		}
		// A local type hides the global value, and an untagged interface is not a
		// companion. Both remain ordinary TypeScript errors.
		if len(ds) != 4 {
			for _, d := range ds {
				t.Error(d.String())
			}
			t.Fatalf("got %d diagnostics want 4", len(ds))
		}
		var codes []int32
		for _, d := range ds {
			codes = append(codes, d.Code())
		}
		slices.Sort(codes)
		if !slices.Equal(codes, []int32{2339, 2339, 2693, 2693}) {
			t.Errorf("unexpected errors: %v", codes)
		}
		for _, name := range []string{"companion", "imported", "localCompanion", "typeOnlyImported", "typeOnlyGlobal"} {
			node := tsPlusNamedNode(t, file, name)
			if got := c.TypeToString(c.GetTypeAtLocation(node)); got != "number" {
				t.Errorf("%s has type %s, want number", name, got)
			}
		}
		result, ok := c.TsPlusResult(selected)
		if !ok || len(result.Plan.Globals) != 1 || result.Plan.Globals[0].Operation.Location != "pkg-b" || result.Plan.Globals[0].Operation.ExportName != "second" {
			t.Errorf("missing selected global provenance: %+v", result)
		}
		if len(c.TsPlusDefiningFiles(tsplus.AnnotationGlobalImport, "")) != 2 {
			t.Error("global dependency files missing")
		}
		release()
	}
}

func TestTsPlusGlobalsPrepareAfterSilentQueries(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{
		"/src/a.ts":                        `/** @tsplus global */ import { value as GlobalValue, Type as GlobalType } from "pkg"; export {};`,
		"/src/b.ts":                        `export const result: GlobalType = GlobalValue;`,
		"/src/node_modules/pkg/index.d.ts": `export declare const value: number; export type Type = number;`,
	}, []string{"/src/a.ts", "/src/b.ts"}, &core.CompilerOptions{NoCheck: core.TSTrue})
	file := p.GetSourceFile("/src/b.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	declaration := tsPlusNamedNode(t, file, "result")
	value := declaration.Initializer()
	typeName := declaration.Type().AsTypeReferenceNode().TypeName
	if c.GetSymbolAtLocation(value) == nil || c.GetSymbolAtLocation(typeName) == nil {
		t.Fatal("silent lookup failed")
	}
	for _, kind := range []tsplus.EmitKind{tsplus.EmitJavaScript, tsplus.EmitDeclaration} {
		prepared, err := c.PrepareTsPlusEmit(t.Context(), file, kind)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for node := range prepared.Nodes() {
			for _, global := range node.Plan.Globals {
				names = append(names, global.Operation.ExportName)
			}
		}
		slices.Sort(names)
		want := []string{"Type", "value"}
		if kind == tsplus.EmitJavaScript {
			want = []string{"value"}
		}
		if !slices.Equal(names, want) {
			t.Errorf("kind %v lost cached fallback provenance: %v", kind, names)
		}
	}
}

func TestTsPlusRelativeGlobalImport(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{
		"/src/a.ts":   `/** @tsplus global */ import { value } from "./b"; export {};`,
		"/src/b.ts":   `export const value = 1;`,
		"/src/use.ts": `export const result = value;`,
	}, []string{"/src/a.ts", "/src/b.ts", "/src/use.ts"}, &core.CompilerOptions{})
	ds := diagnostics(t.Context(), p)
	var codes []int32
	for _, d := range ds {
		codes = append(codes, d.Code())
	}
	slices.Sort(codes)
	if !slices.Equal(codes, []int32{2304, 50022}) {
		t.Fatalf("diagnostics: %v", codes)
	}
}
