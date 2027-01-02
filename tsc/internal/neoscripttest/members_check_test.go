package neoscripttest

import (
	"fmt"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

const membersBox = `/** @@ type Box
 * @@ companion BoxOps
 */
export interface Box<A> { value: A }
/** @@ static BoxOps make */
export declare function make<A>(value: A): Box<A>;
/** @@ static BoxOps empty */
export declare const empty: Box<never>;
/** @@ static BoxOps __call */
export declare function from<A>(value: A): Box<A>;
/** @@ getter Box content */
export declare function content<A>(self: Box<A>): A;
/** @@ static Box version */
export declare const version: "v1";
/** @@ static Box identity */
export declare function identity<A>(value: A): A;
`

func memberNodes(file *ast.SourceFile, kind ast.Kind) []*ast.Node {
	var nodes []*ast.Node
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == kind {
			nodes = append(nodes, node)
		}
		node.ForEachChild(visit)
		return false
	}
	visit(file.AsNode())
	return nodes
}

func TestNeoscriptMembersQualifiedCompanionSelection(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{
		"/src/lib.ts": qualifiedCompanionLibrary,
		"/src/main.ts": `import * as P from "./lib.js";
export const explicit = P.Box<number>({ initial: 1, combine: (left, right) => left + right });
export const inferred = P.Box({ initial: "a", combine: (left, right) => left + right });
export const empty = P.Box.empty;
`,
	}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	companion := c.GetSymbolAtLocation(neoscriptNamedNode(t, p.GetSourceFile("/src/lib.ts"), "Box").Name())
	for _, node := range memberNodes(file, ast.KindPropertyAccessExpression) {
		if node.Name().Text() == "Box" && c.GetSymbolAtLocation(node) != companion {
			t.Fatal("qualified lookup lost terminal companion identity")
		}
	}
	for name, want := range map[string]string{"explicit": "Box<number>", "inferred": "Box<string>", "empty": "Box<number>"} {
		if got := c.TypeToString(c.GetTypeAtLocation(neoscriptNamedNode(t, file, name))); got != want {
			t.Errorf("%s has type %s, want %s", name, got, want)
		}
	}
	prepared, err := c.PrepareNeoscriptEmit(t.Context(), file, neoscript.EmitJavaScript)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for item := range prepared.Nodes() {
		for _, op := range item.Plan.Operations {
			counts[op.ExportName]++
			if op.Receiver != nil || op.Kind != neoscript.AnnotationStatic {
				t.Fatalf("qualified companion has a runtime receiver: %+v", op)
			}
		}
	}
	if counts["make"] != 2 || counts["empty"] != 1 || len(counts) != 2 {
		t.Fatalf("wrong qualified selections: %v", counts)
	}
}

func TestNeoscriptQualifiedCompanionQueryOrder(t *testing.T) {
	t.Parallel()

	for _, typeOnly := range []bool{false, true} {
		for _, queryFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("typeOnly=%v/queryFirst=%v", typeOnly, queryFirst), func(t *testing.T) {
				t.Parallel()

				importText := "import "
				if typeOnly {
					importText += "type "
				}
				p := newProgram(t, map[string]string{
					"/src/lib.ts": qualifiedCompanionLibrary,
					"/src/main.ts": importText + `* as P from "./lib.js";
export const result = P.Box<number>({ initial: 1, combine: (left, right) => left + right });
`,
				}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, NoUnusedLocals: core.TSTrue, Types: []string{}})
				file := p.GetSourceFile("/src/main.ts")
				companionNode := memberNodes(file, ast.KindCallExpression)[0].Expression()
				var first *ast.Symbol
				if queryFirst {
					c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
					first = c.GetSymbolAtLocation(companionNode)
					release()
				}
				for range 2 {
					requireNoDiagnostics(t, diagnostics(t.Context(), p))
					c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
					symbol := c.GetSymbolAtLocation(companionNode)
					if symbol == nil || len(c.NeoscriptCompanionTags(symbol)) == 0 || (first != nil && first != symbol) {
						t.Error("query order changed companion identity")
					}
					first = symbol
					resultNode := neoscriptNamedNode(t, file, "result")
					if got := c.TypeToString(c.GetTypeAtLocation(resultNode)); got != "Box<number>" {
						t.Errorf("repeated check has type %s", got)
					}
					result, ok := c.NeoscriptResult(resultNode.Initializer())
					if !ok || len(result.Plan.Operations) != 1 || result.Plan.Operations[0].ExportName != "make" || result.Plan.Operations[0].Receiver != nil {
						t.Errorf("query order changed committed operation: %+v", result)
					}
					release()
				}
			})
		}
	}
}

func TestNeoscriptMembersSelectionAndPreparation(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"checked", "direct", "noCheck", "declaration"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			options := &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}}
			if mode == "noCheck" {
				options.NoCheck = core.TSTrue
			}
			p := newProgram(t, map[string]string{
				"/src/lib.ts": membersBox,
				"/src/main.ts": `import { Box as B } from "./lib.js";
declare const box: B<number>;
export const a: B<string> = B.make("a");
export const b: B<never> = B.empty;
export const c: B<boolean> = B(true);
export const d: number = box.content;
export const e: "v1" = box.version;
export const f: string = box.identity("f");
export const extracted = box.identity;
export const g: boolean = extracted(true);
`,
			}, []string{"/src/lib.ts", "/src/main.ts"}, options)
			if mode == "checked" {
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
			}
			file := p.GetSourceFile("/src/main.ts")
			c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
			defer release()
			kind := neoscript.EmitJavaScript
			if mode == "declaration" {
				kind = neoscript.EmitDeclaration
			}
			prepared, err := c.PrepareNeoscriptEmit(t.Context(), file, kind)
			if err != nil {
				t.Fatal(err)
			}
			counts := map[string]int{}
			for item := range prepared.Nodes() {
				for _, op := range item.Plan.Operations {
					counts[op.ExportName]++
					if op.Source != p.GetSourceFile("/src/lib.ts") || op.Annotation == (neoscript.AnnotationID{}) {
						t.Fatalf("lost provenance: %+v", op)
					}
					if op.Kind == neoscript.AnnotationGetter {
						if !ast.IsPropertyAccessExpression(item.Node) || op.Receiver != item.Node.Expression() {
							t.Fatalf("getter shape: %+v", item)
						}
						result, _ := c.NeoscriptResult(item.Node)
						if result.Selections[0].Original == nil || result.Selections[0].Instantiated == nil {
							t.Fatal("getter lost inference signatures")
						}
					} else if op.Name == "__call" {
						if !ast.IsCallExpression(item.Node) || op.Kind != neoscript.AnnotationStatic || op.Receiver != nil {
							t.Fatalf("companion call shape: %+v", item)
						}
					} else {
						if !ast.IsPropertyAccessExpression(item.Node) || op.Kind != neoscript.AnnotationStatic {
							t.Fatalf("static shape: %+v", item)
						}
						synthetic := item.Node.Expression().Text() == "B"
						if synthetic != (op.Receiver == nil) {
							t.Fatalf("runtime companion classification: %+v", item)
						}
					}
				}
			}
			if counts["make"] != 1 || counts["empty"] != 1 || counts["from"] != 1 || counts["content"] != 1 || counts["version"] != 1 || counts["identity"] != 2 || len(counts) != 6 {
				t.Fatalf("wrong selections: %v", counts)
			}
		})
	}
}

func TestNeoscriptMembersCallableInferenceAndPrecedence(t *testing.T) {
	t.Parallel()

	source := membersBox + `
/** @@ fluent Box __call */
export declare function apply<A, B>(self: Box<A>, f: (a: A) => B): Box<B>;
declare const box: Box<number>;
export const result: Box<string> = box(n => n.toFixed());
export const explicit: Box<boolean> = box<number, boolean>(n => n > 0);
declare const native: Box<number> & { (n: number): "native"; content: "own"; version: "own"; };
export const n: "native" = native(1);
export const own1: "own" = native.content;
export const own2: "own" = native.version;
/** @@ type StaticCallable */
export interface StaticCallable { value: number }
/** @@ static StaticCallable __call */
export declare function staticCall(value: string): number;
/** @@ fluent StaticCallable __call */
export declare function ignored(self: StaticCallable, value: boolean): string;
declare const callable: StaticCallable;
export const staticResult: number = callable("hello");
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	counts := map[string]int{}
	for _, node := range memberNodes(file, ast.KindCallExpression) {
		if result, ok := c.NeoscriptResult(node); ok {
			op := result.Plan.Operations[0]
			counts[op.ExportName]++
			if op.Receiver != node.Expression() {
				t.Fatalf("call receiver lost: %+v", op)
			}
		}
	}
	if counts["apply"] != 2 || counts["staticCall"] != 1 || len(counts) != 2 {
		t.Fatalf("wrong callable selection: %v", counts)
	}
}

func TestNeoscriptMembersPrecedence(t *testing.T) {
	t.Parallel()

	source := membersBox + `
/** @@ fluent Box collide */
export declare function fluent(self: Box<number>): "fluent";
/** @@ getter Box collide */
export declare function getter(self: Box<number>): () => "getter";
/** @@ static Box collide */
export declare function stat(): "static";
/** @@ static BoxOps collide */
export declare function companion(): "companion";
declare const box: Box<number>;
export const a: "companion" = Box.collide();
export const b: "fluent" = box.collide();
export const c: () => "getter" = box.collide;
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestNeoscriptMembersRejectedFluentStopsLookup(t *testing.T) {
	t.Parallel()

	source := membersBox + `
/** @@ fluent Box collide */
export declare function invalid(self: Box<string>): "fluent";
/** @@ getter Box collide */
export declare function getter(self: Box<number>): () => "getter";
/** @@ static Box collide */
export declare function stat(): "static";
declare const box: Box<number>;
box.collide();
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	ds := diagnostics(t.Context(), p)
	if len(ds) != 1 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("got %d diagnostics", len(ds))
	}
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, node := range memberNodes(file, ast.KindPropertyAccessExpression) {
		if result, ok := c.NeoscriptResult(node); ok {
			t.Fatalf("invalid fluent fell through: %+v", result)
		}
	}
}

func TestNeoscriptMembersCallablePredicates(t *testing.T) {
	t.Parallel()

	source := `/** @@ type Check */
export interface Check { value: unknown }
/** @@ fluent Check __call */
export declare function check(self: Check, other: unknown): other is string;
export function test(check: Check, other: unknown) {
 if (check(other)) { const s: string = other; }
}
/** @@ type Guard */
export interface Guard { value: unknown }
/** @@ fluent Guard __call */
export declare function guard(self: Guard): self is Guard & { value: string };
export function predicate(guard: Guard) {
 if (guard()) { const s: string = guard.value; }
}
/** @@ type Assert */
export interface Assert { value: unknown }
/** @@ fluent Assert __call */
export declare function assert(self: Assert): asserts self is Assert & { value: string };
export function assertion(assert: Assert) {
 assert(); const s: string = assert.value;
}
`
	p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	requireNoDiagnostics(t, diagnostics(t.Context(), p))
}

func TestNeoscriptMembersSignatureHelpDoesNotSelect(t *testing.T) {
	t.Parallel()

	p := newProgram(t, map[string]string{"/src/main.ts": membersBox + `declare const box: Box<number>; export const x = Box(1); export const y = box.identity(1);`}, []string{"/src/main.ts"}, &core.CompilerOptions{Strict: core.TSTrue, Types: []string{}})
	file := p.GetSourceFile("/src/main.ts")
	c, release := p.GetTypeCheckerForFileExclusive(t.Context(), file)
	defer release()
	for _, call := range memberNodes(file, ast.KindCallExpression) {
		checker.GetResolvedSignatureForSignatureHelp(call, 1, c)
	}
	for _, kind := range []ast.Kind{ast.KindCallExpression, ast.KindPropertyAccessExpression} {
		for _, node := range memberNodes(file, kind) {
			if _, ok := c.NeoscriptResult(node); ok {
				t.Fatal("signature help published selection")
			}
		}
	}
	if _, err := c.PrepareNeoscriptEmit(t.Context(), file, neoscript.EmitJavaScript); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, kind := range []ast.Kind{ast.KindCallExpression, ast.KindPropertyAccessExpression} {
		for _, node := range memberNodes(file, kind) {
			if _, ok := c.NeoscriptResult(node); ok {
				count++
			}
		}
	}
	if count != 2 {
		t.Fatalf("lost normal selections after probe: %d", count)
	}
}
