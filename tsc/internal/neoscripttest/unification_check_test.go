package neoscripttest

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

const unificationTypes = `/** @@ type A */
export interface A { kind: "a" }
/** @@ type B */
export interface B { kind: "b" }
export interface Unified<T> { unified: T }
/** @@ unify A */
export declare function unify<T extends A | B>(self: T): Unified<T>;
declare const a: A;
declare const b: B;
`

func TestNeoscriptUnionUnificationAndAliasEligibility(t *testing.T) {
	t.Parallel()

	source := unificationTypes + `
export const inferred = Math.random() ? a : b;
export type Named = A | B;
const check: Unified<Named> = inferred;
export declare const named: Named;
export const namedCopy = named;
export const singleton = a;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for name, want := range map[string]string{"inferred": "Unified<A | B>", "namedCopy": "Named", "singleton": "A"} {
		if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, name))); got != want {
			t.Fatalf("%s = %s, want %s", name, got, want)
		}
	}
}

func TestNeoscriptUnionUnifierFirstConstituentOnly(t *testing.T) {
	t.Parallel()

	source := `/** @@ type A */
export interface A { kind: "a" }
/** @@ type B */
export interface B { kind: "b" }
/** @@ unify B */
export declare function unify<T extends A | B>(self: T): "wrong";
declare const a: A;
declare const b: B;
export const inferred = Math.random() ? a : b;
const check: A | B = inferred;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, "inferred"))); got != "A | B" {
		t.Fatalf("second constituent's unifier was used: %s", got)
	}
}

func TestNeoscriptUnionUnificationGrowthAndRecursionGuards(t *testing.T) {
	t.Parallel()

	source := `/** @@ type A */
export interface A { kind: "a" }
export interface B { kind: "b" }
export interface C { kind: "c" }
/** @@ unify A */
export declare function unify<T>(self: T): A | B | C;
declare const a: A;
declare const b: B;
export const inferred = Math.random() ? a : b;
const check: A | B = inferred;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, "inferred"))); got != "A | B" {
		t.Fatalf("growing union accepted: %s", got)
	}
}

func TestNeoscriptUnionWithoutRegisteredUnifier(t *testing.T) {
	t.Parallel()

	source := `/** @@ type A */
export interface A { kind: "a" }
/** @@ type B */
export interface B { kind: "b" }
declare const a: A;
declare const b: B;
export const inferred = Math.random() ? a : b;`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, "inferred"))); got != "A | B" {
		t.Fatalf("union without a unifier = %s", got)
	}
}

func TestNeoscriptUnionUnificationDisabled(t *testing.T) {
	t.Parallel()

	source := unificationTypes + `export const inferred = Math.random() ? a : b; const check: A | B = inferred;`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, NeoscriptEnabled: core.TSFalse})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, "inferred"))); got != "A | B" {
		t.Fatalf("disabled unification = %s", got)
	}
}
