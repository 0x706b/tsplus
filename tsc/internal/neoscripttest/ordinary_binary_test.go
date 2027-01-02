package neoscripttest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

const unrelatedOperator = `
/** @@ type Box */
export interface Box {value:number}
/** @@ operator Box + */
export function add(self:Box, other:Box):Box {return {value:self.value+other.value}}
`

func TestNeoscriptOrdinaryBinaryChain(t *testing.T) {
	t.Parallel()
	for _, prefix := range []string{"", unrelatedOperator} {
		for _, enabled := range []core.Tristate{core.TSFalse, core.TSTrue} {
			t.Run(fmt.Sprintf("operator=%t/%v", prefix != "", enabled), func(t *testing.T) {
				t.Parallel()
				source := prefix + "export const result = " + strings.Repeat("1 + ", 64) + "1;"
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, NeoscriptEnabled: enabled})
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
			})
		}
	}
}

func TestNeoscriptNativeOperatorFallback(t *testing.T) {
	t.Parallel()
	for _, source := range []string{
		`export const result=(1+(x=>x))+2;`,
		`declare const cond:boolean; export function f(){let x:string|number|boolean=0;while(cond){if(typeof x==="number")x="abc";else x=x.slice();}}`,
	} {
		t.Run(source, func(t *testing.T) {
			t.Parallel()
			var want []int32
			for _, enabled := range []core.Tristate{core.TSFalse, core.TSTrue} {
				p := newProgram(t, map[string]string{"/src/main.ts": unrelatedOperator + source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}, NeoscriptEnabled: enabled})
				var codes []int32
				for _, d := range diagnostics(t.Context(), p) {
					codes = append(codes, d.Code())
				}
				slices.Sort(codes)
				codes = slices.Compact(codes)
				if enabled == core.TSFalse {
					want = codes
					if strings.Contains(source, "x=>x") && !slices.Contains(codes, 7006) {
						t.Fatalf("missing implicit-any diagnostic: %v", codes)
					}
				} else if !slices.Equal(codes, want) {
					t.Fatalf("native fallback diagnostic codes changed: got %v, want %v", codes, want)
				}
			}
		})
	}
}
