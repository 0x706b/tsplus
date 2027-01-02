package neoscripttest

import (
	"fmt"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptEmitDiagnosticStability(t *testing.T) {
	t.Parallel()
	for _, enabled := range []core.Tristate{core.TSFalse, core.TSTrue} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/main.ts": `export {};
function f() { let writeOnly; writeOnly = 1; }
f();
switch (2) {
 case 0: let x;
 case 1: x = 0;
}`}, []string{"/src/main.ts"}, &core.CompilerOptions{NeoscriptEnabled: enabled, NoUnusedLocals: core.TSTrue, Declaration: core.TSTrue, Types: []string{}, OutDir: "/out"})
			before := diagnostics(t.Context(), p)
			emit(t, p)
			after := diagnostics(t.Context(), p)
			if len(before) == 0 || len(before) != len(after) {
				t.Fatalf("diagnostics changed across emit: before=%v after=%v", before, after)
			}
			for i := range before {
				if before[i].Code() != after[i].Code() || before[i].String() != after[i].String() {
					t.Fatalf("diagnostic changed across emit: before=%v after=%v", before, after)
				}
			}
			if !slices.ContainsFunc(after, func(d *ast.Diagnostic) bool { return d.Code() == 6133 }) {
				t.Fatal("unused write-only local was not diagnosed")
			}
		})
	}
}

func TestNeoscriptOrdinaryLoopCallFlow(t *testing.T) {
	t.Parallel()
	for _, enabled := range []core.Tristate{core.TSFalse, core.TSTrue} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/main.ts": `export {};
declare const cond: boolean;
function f() {
 let x: string | number | boolean = 0;
 while (cond) {
  if (typeof x === "number") x = "abc";
  else x = x.slice();
 }
}`}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, NeoscriptEnabled: enabled, Types: []string{}})
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			emit(t, p)
		})
	}
}
