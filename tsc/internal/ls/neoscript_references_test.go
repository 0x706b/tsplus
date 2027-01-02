package ls

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
)

func TestNeoscriptNavigationReferencesCheckOnlyCandidates(t *testing.T) {
	t.Parallel()
	f := newNeoscriptNavigationFixture(t, map[string]string{
		"/model.ts": neoscriptNavigationModel,
		"/use.ts": `import { Box } from "./model";
			declare const box: Box<number>;
			box./*use*/map(n => n);
			box./*sameFile*/get;`,
		"/unrelated.ts": `import { Box } from "./model";
			declare const box: Box<number>;
			box./*otherFile*/get;`,
	}, false)
	c, done := f.l.program.GetTypeChecker(t.Context())
	defer done()
	if err := c.PrepareNeoscriptLocation(t.Context(), f.node("use")); err != nil {
		t.Fatal(err)
	}
	groups := f.l.neoscriptReferenceEntries(t.Context(), c, f.node("use"), f.l.program.SourceFiles())
	if len(groups) != 1 || len(groups[0].references) != 2 {
		t.Fatalf("expected declaration and use, got %+v", groups)
	}
	for _, name := range []string{"sameFile", "otherFile"} {
		if _, ok := c.NeoscriptSelectionAtLocation(f.node(name)); ok {
			t.Fatalf("reference search checked unrelated expression %s", name)
		}
		// Verify that the untouched expression really would publish a selection.
		if err := c.PrepareNeoscriptLocation(t.Context(), f.node(name)); err != nil {
			t.Fatal(err)
		}
		if _, ok := c.NeoscriptSelectionAtLocation(f.node(name)); !ok {
			t.Fatalf("missing selection after explicitly checking %s", name)
		}
	}
}

func TestNeoscriptNavigationReferenceCandidateFiltering(t *testing.T) {
	t.Parallel()
	f := newNeoscriptNavigationFixture(t, map[string]string{
		"/use.ts": `declare const box: any;
			box./*named*/map();
			// map + [ (
			const text = "map + [ (";
			const longer = "mapping";
			box /*operator*/+ box;
			box /*index*/["key"];
			/*call*/box();
			const array = [1];
			const unary = +1;
			const increment = 1;
			const wrapped = (1);`,
		"/unrelated.ts": `export const unrelated = 1;`,
	}, false)
	file := f.markers["named"].file
	for _, test := range []struct {
		name   string
		search checker.NeoscriptReferenceSearch
		marker string
	}{
		{"named", checker.NeoscriptReferenceSearch{Names: []string{"map"}}, "named"},
		{"operator", checker.NeoscriptReferenceSearch{Operators: []string{"+"}}, "operator"},
		{"index", checker.NeoscriptReferenceSearch{Indexers: true}, "index"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			candidates := neoscriptReferenceCandidates(t.Context(), file, &test.search)
			if len(candidates) != 1 || candidates[0] != f.node(test.marker) {
				t.Fatalf("expected only %s, got %v", test.marker, candidates)
			}
			unrelated := f.l.program.GetSourceFileByPath("/unrelated.ts")
			if got := neoscriptReferenceCandidates(t.Context(), unrelated, &test.search); len(got) != 0 {
				t.Fatalf("unrelated file produced candidates: %v", got)
			}
		})
	}
	// Callable extensions have no fixed receiver name. Only call targets, not
	// parentheses in comments, strings, or grouping expressions, are candidates.
	calls := neoscriptReferenceCandidates(t.Context(), file, &checker.NeoscriptReferenceSearch{Calls: true})
	if len(calls) != 2 || !slices.Contains(calls, f.node("named")) || !slices.Contains(calls, f.node("call")) {
		t.Fatalf("expected the two call targets, got %v", calls)
	}
	for _, candidate := range calls {
		if !ast.IsIdentifier(candidate) {
			t.Fatalf("non-identifier call candidate: %v", candidate)
		}
	}
}

func TestNeoscriptNavigationPunctuationReferencesBeforeAndAfterDiagnostics(t *testing.T) {
	t.Parallel()
	for _, family := range []struct {
		queries []string
		want    []string
	}{
		{[]string{"plusDecl", "plusUse", "plusUse2"}, []string{"plusDecl", "plusUse", "plusUse2"}},
		{[]string{"indexDecl", "indexUse", "indexUse2"}, []string{"indexDecl", "indexUse", "indexUse2"}},
	} {
		for _, query := range family.queries {
			t.Run(query, func(t *testing.T) {
				t.Parallel()
				f := newNeoscriptNavigationFixture(t, map[string]string{
					"/model.ts": neoscriptNavigationModel,
					"/use.ts": `import { Box } from "./model";
						declare const box: Box<number>;
						box /*plusUse*/+ box;
						box /*plusUse2*/+ box;
						box /*indexUse*/["key"];
						const key = "key";
						box /*indexUse2*/[key];
						const native = 1 + 2;
						const indexed = [1][0];`,
				}, false)
				f.verifyReferences(t, query, family.want...)
				f.l.program.GetSemanticDiagnostics(t.Context(), nil)
				f.verifyReferences(t, query, family.want...)
			})
		}
	}
}
