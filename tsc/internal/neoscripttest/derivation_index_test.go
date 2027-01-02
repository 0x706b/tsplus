package neoscripttest

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestNeoscriptDerivationIndexAction(t *testing.T) {
	t.Parallel()

	const source = `
/** @@ type Evidence
 * @@ derive nominal
 */
export interface Evidence<A> {
	readonly _A?: (a: A) => A;
	readonly tag: string;
	readonly entries?: ReadonlyArray<{ readonly key: string; readonly value: string }>;
}

/** @@ implicit */
export const evString: Evidence<string> = { tag: "string" };
/** @@ implicit */
export const evNumber: Evidence<number> = { tag: "number" };
/** @@ implicit */
export const evBool: Evidence<boolean> = { tag: "boolean" };
/** @@ implicit */
export const evUnknown: Evidence<unknown> = { tag: "unknown" };
/** @@ implicit */
export const evFooTemplate: Evidence<` + "`foo${string}`" + `> = { tag: "template:foo" };
/** @@ implicit */
export const evBarTemplate: Evidence<` + "`bar${number}`" + `> = { tag: "template:bar" };

type RequireNoOptional<E extends { key: any; value: any }> = ({} extends Pick<E, "key"> ? never : true) & ({} extends Pick<E, "value"> ? never : true);

type IndexEntries<T extends ReadonlyArray<{ key: any; value: any }>> = {
	[I in keyof T]: RequireNoOptional<T[I]> extends true
		? T[I] extends { key: infer K; value: infer V }
			? { key: Evidence<K>; value: Evidence<V> }
			: never
		: never;
};

/** @@ derive Evidence<index> 10 */
export function deriveIndex<Entries extends ReadonlyArray<{ key: any; value: any }>>(
	...args: [entries: IndexEntries<Entries>]
): Evidence<any> {
	return {
		tag: "index",
		entries: args[0].map((e) => ({ key: e.key.tag, value: e.value.tag })),
	};
}

/** @@ derive Evidence<_> 20 */
export function deriveFallback<A>(...args: [value: A]): Evidence<A> {
	return { tag: "fallback:" + JSON.stringify(args[0]) };
}

// Verify template literal key is NOT widened to string, string/number/multiple signatures work,
// and a no-index type does not match the index rule (falling back to priority 20).
const tmpl = Derive<Evidence<{ [k: ` + "`foo${string}`" + `]: number }>>();
const strIdx = Derive<Evidence<{ [k: string]: boolean }>>();
const numIdx = Derive<Evidence<{ [k: number]: string }>>();
const multi = Derive<Evidence<{ [k: string]: unknown; [n: number]: number; [t: ` + "`bar${number}`" + `]: string }>>();
const noIndex = Derive<Evidence<{ a: "plain" }>>();

// Verify key and value are required properties (not optional) by constraining Entries strictly.
export const result = {
	tmpl,
	strIdx,
	numIdx,
	multiCount: multi.entries?.length,
	multiHasStringUnknown: multi.entries?.some((e) => e.key === "string" && e.value === "unknown"),
	multiHasNumberNumber: multi.entries?.some((e) => e.key === "number" && e.value === "number"),
	multiHasTemplateBar: multi.entries?.some((e) => e.key === "template:bar" && e.value === "string"),
	noIndex,
};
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
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, opts)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)

			want := `{"tmpl":{"tag":"index","entries":[{"key":"template:foo","value":"number"}]},"strIdx":{"tag":"index","entries":[{"key":"string","value":"boolean"}]},"numIdx":{"tag":"index","entries":[{"key":"number","value":"string"}]},"multiCount":3,"multiHasStringUnknown":true,"multiHasNumberNumber":true,"multiHasTemplateBar":true,"noIndex":{"tag":"fallback:{\"a\":\"plain\"}"}}`
			if got := execute(t, out, module, "m.result"); got != want {
				t.Fatalf("runtime =\n%s\nwant:\n%s\n%s", got, want, out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptDerivationIndexPriorityAndFailures(t *testing.T) {
	t.Parallel()

	t.Run("higher-priority-rule-wins-over-index", func(t *testing.T) {
		t.Parallel()
		const source = `
/** @@ type Evidence
 * @@ derive nominal
 */
export interface Evidence<A> {
	readonly _A?: (a: A) => A;
	readonly winner: string;
}
/** @@ implicit */
export const evString: Evidence<string> = { winner: "str" };
/** @@ implicit */
export const evNumber: Evidence<number> = { winner: "num" };
/** @@ derive Evidence<_> 1 */
export function highPriority<A>(...args: []): Evidence<A> {
	return { winner: "high" };
}
/** @@ derive Evidence<index> 10 */
export function lowPriorityIndex<Entries extends ReadonlyArray<{ key: any; value: any }>>(
	...args: [Entries]
): Evidence<any> {
	return { winner: "index" };
}
export const result = Derive<Evidence<{ [k: string]: number }>>().winner;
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
				p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, opts)
				requireNoDiagnostics(t, diagnostics(t.Context(), p))
				out := emit(t, p)
				if got := execute(t, out, module, "m.result"); got != `"high"` {
					t.Fatalf("runtime = %s, want \"high\"\n%s", got, out["/out/main.js"])
				}
			})
		}
	})

	failureCases := []struct {
		name   string
		source string
		codes  []int32
	}{
		{
			name:   "template-index-without-rule-root",
			source: "export const x = Derive<{ [k: `foo${string}`]: { v: 1 } }>();",
			codes:  []int32{60000},
		},
		{
			name:   "template-index-without-rule-dep",
			source: "export const x = Derive<{ inner: { [k: `foo${string}`]: { v: 1 } } }>();",
			codes:  []int32{60001},
		},
		{
			name: "missing-key-evidence-for-index-rule",
			source: `
/** @@ type Evidence
 * @@ derive nominal
 */
export interface Evidence<A> { readonly _A?: (a: A) => A; readonly tag: string }
/** @@ implicit */
export const evNumber: Evidence<number> = { tag: "number" };
type IndexEntries<T extends ReadonlyArray<{ key: any; value: any }>> = {
	[I in keyof T]: T[I] extends { key: infer K; value: infer V } ? { key: Evidence<K>; value: Evidence<V> } : never;
};
/** @@ derive Evidence<index> 10 */
export function deriveIndex<Entries extends ReadonlyArray<{ key: any; value: any }>>(
	...args: [IndexEntries<Entries>]
): Evidence<any> { return { tag: "index" }; }
export const x = Derive<Evidence<{ [k: symbol]: number }>>();
`,
			codes: []int32{60001},
		},
		{
			name: "missing-value-evidence-for-index-rule",
			source: `
/** @@ type Evidence
 * @@ derive nominal
 */
export interface Evidence<A> { readonly _A?: (a: A) => A; readonly tag: string }
/** @@ implicit */
export const evString: Evidence<string> = { tag: "string" };
type IndexEntries<T extends ReadonlyArray<{ key: any; value: any }>> = {
	[I in keyof T]: T[I] extends { key: infer K; value: infer V } ? { key: Evidence<K>; value: Evidence<V> } : never;
};
/** @@ derive Evidence<index> 10 */
export function deriveIndex<Entries extends ReadonlyArray<{ key: any; value: any }>>(
	...args: [IndexEntries<Entries>]
): Evidence<any> { return { tag: "index" }; }
export const x = Derive<Evidence<{ [k: string]: number }>>();
`,
			codes: []int32{60001},
		},
		{
			name: "unassignable-index-provider-return",
			source: `
/** @@ type Evidence
 * @@ derive nominal
 */
export interface Evidence<A> { readonly _A?: (a: A) => A; readonly tag: string }
/** @@ derive Evidence<index> 10 */
export function badIndex<Entries extends ReadonlyArray<{ key: any; value: any }>>(
	...args: []
): string { return "bad"; }
export const x = Derive<Evidence<{ [k: string]: number }>>();
`,
			codes: []int32{50221, 60000},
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
				p := newProgram(t, map[string]string{"/src/main.ts": tc.source}, []string{"/src/main.ts"}, opts)
				ds := diagnostics(t.Context(), p)
				var gotCodes []int32
				for _, d := range ds {
					gotCodes = append(gotCodes, d.Code())
				}
				if len(gotCodes) != len(tc.codes) {
					t.Fatalf("diagnostics = %v (codes %v), want codes %v", ds, gotCodes, tc.codes)
				}
				for _, want := range tc.codes {
					if !slices.Contains(gotCodes, want) {
						t.Fatalf("missing expected TS%d in %v (%v)", want, gotCodes, ds)
					}
				}
			})
		}
	}
}
