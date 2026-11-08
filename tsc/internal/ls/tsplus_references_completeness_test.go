package ls

import "testing"

func TestTsPlusNavigationEscapedReferences(t *testing.T) {
	t.Parallel()
	for _, query := range []string{"mapDecl", "plain", "escaped", "escapedStart"} {
		t.Run(query, func(t *testing.T) {
			t.Parallel()
			f := newTsPlusNavigationFixture(t, map[string]string{
				"/model.ts": tsPlusNavigationModel,
				"/use.ts": `import { Box } from "./model";
					declare const box: Box<number>;
					box./*plain*/map(n => n);
					box./*escaped*/m\u0061p(n => n);
					box./*escapedStart*/\u{6d}ap(n => n);
					const text = "m\\u0061p";`,
			}, false)
			f.verifyReferences(t, query, "mapDecl", "plain", "escaped", "escapedStart")
			f.l.program.GetSemanticDiagnostics(t.Context(), nil)
			f.verifyReferences(t, query, "mapDecl", "plain", "escaped", "escapedStart")
		})
	}
	for _, query := range []string{"alias", "plain", "escaped"} {
		t.Run("global/"+query, func(t *testing.T) {
			t.Parallel()
			f := newTsPlusNavigationFixture(t, map[string]string{
				"/world.ts": `declare module "world" { export const first: number; }`,
				"/registration.ts": `/** @tsplus global */
					import { first as /*alias*/WorldFirst } from "world"; export {};`,
				"/use.ts": `export const plain = /*plain*/WorldFirst;
					export const escaped = /*escaped*/World\u0046irst;`,
			}, false)
			f.verifyReferences(t, query, "alias", "plain", "escaped")
			f.l.program.GetSemanticDiagnostics(t.Context(), nil)
			f.verifyReferences(t, query, "alias", "plain", "escaped")
		})
	}
}

func TestTsPlusNavigationCallNamedMembers(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"getter NavBox", "static NavBoxOps"} {
		for _, query := range []string{"decl", "use"} {
			t.Run(kind+"/"+query, func(t *testing.T) {
				t.Parallel()
				receiver := "box"
				if kind == "static NavBoxOps" {
					receiver = "Box"
				}
				f := newTsPlusNavigationFixture(t, map[string]string{
					"/model.ts": `/** @tsplus type NavBox
						* @tsplus companion NavBoxOps */
						export interface Box { value: number }
						/** @tsplus ` + kind + ` __call */
						export declare function /*decl*/callValue(self: Box): number;`,
					"/use.ts": `import { Box } from "./model";
						declare const box: Box;
						` + receiver + `./*use*/__call;`,
				}, false)
				f.verifyReferences(t, query, "decl", "use")
				f.l.program.GetSemanticDiagnostics(t.Context(), nil)
				f.verifyReferences(t, query, "decl", "use")
			})
		}
	}
}
