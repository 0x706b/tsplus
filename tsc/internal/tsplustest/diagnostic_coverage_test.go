package tsplustest

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func diagnosticHasCode(d *ast.Diagnostic, code int32) bool {
	if d.Code() == code {
		return true
	}
	for _, child := range d.MessageChain() {
		if diagnosticHasCode(child, code) {
			return true
		}
	}
	for _, child := range d.RelatedInformation() {
		if diagnosticHasCode(child, code) {
			return true
		}
	}
	return false
}

func TestTsPlusDiagnosticCoverage(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, library, source string
		code                  int32
	}{
		{"lazy-any", `/** @tsplus type tsplus/LazyArgument */ export interface Lazy<A> {():A}
export declare function defer(a:Lazy<number>):void;`, `declare const a:any; defer(a);`, 50004},
		{"lazy-never", `/** @tsplus type tsplus/LazyArgument */ export interface Lazy<A> {():A}
export declare function defer(a:Lazy<number>):void;`, `declare const a:never; defer(a);`, 50004},
		{"rest-receiver", `/** @tsplus type Box */ export interface Box {value:number}
/** @tsplus fluent Box read */ export declare function read(...self:Box[]):number;`, `declare const b:Box; b.read();`, 50019},
		{"missing-flatMap", strings.Replace(doLibrary, "@tsplus fluent DoBox flatMap", "flatMap", 1), `Do($=>{const a=$(box(1));const b=$(box(a));return b})`, 51004},
		{"no-binds", doLibrary, `Do($=>{return 1})`, 51003},
		{"derivation-chain", "export {};", `Derive<{nested:{value:number}}>();`, 60003},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			p := newProgram(t, map[string]string{"/src/main.ts": test.library + "\n" + test.source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
			ds := diagnostics(t.Context(), p)
			for _, d := range ds {
				if diagnosticHasCode(d, test.code) {
					return
				}
			}
			t.Fatalf("missing TS%d (including related diagnostics): %v", test.code, ds)
		})
	}
}
