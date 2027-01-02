package neoscripttest

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func requireOnlyDiagnosticCode(t *testing.T, ds []*ast.Diagnostic, want int32) {
	t.Helper()
	if len(ds) == 0 {
		t.Fatalf("expected TS%d, got no diagnostics", want)
	}
	found := false
	for _, d := range ds {
		if d.Code() == want {
			found = true
		} else {
			t.Errorf("unexpected diagnostic TS%d: %s", d.Code(), d.String())
		}
	}
	if !found {
		t.Fatalf("expected TS%d, got %v", want, ds)
	}
}

func TestNeoscriptDerivationLocalAndWellKnownSymbolKeys(t *testing.T) {
	t.Parallel()

	const source = `
const modKey: unique symbol = Symbol("mod");
export const expKey: unique symbol = Symbol("exp");
const siblingKey: unique symbol = Symbol("sibling"), siblingDerived = Derive<{ [siblingKey]: "sib" }>();

function localCase() {
	const lexKey: unique symbol = Symbol("lex");
	const obj = Derive<{
		[lexKey]: "lexVal";
		[modKey]: "modVal";
		[expKey]: "expVal";
		[Symbol.iterator]: "iterVal";
		plain: "strVal";
		__proto__: "protoVal";
	}>();
	const syms = Object.getOwnPropertySymbols(obj);
	return (
		obj[lexKey] === "lexVal" &&
		obj[modKey] === "modVal" &&
		obj[expKey] === "expVal" &&
		obj[Symbol.iterator] === "iterVal" &&
		obj.plain === "strVal" &&
		Object.prototype.hasOwnProperty.call(obj, "__proto__") &&
		(obj as any)["__proto__"] === "protoVal" &&
		Object.getPrototypeOf(obj) === Object.prototype &&
		syms.length === 4 &&
		syms.includes(lexKey) &&
		syms.includes(modKey) &&
		syms.includes(expKey) &&
		syms.includes(Symbol.iterator)
	);
}

function implicitOrderA() {
	/** @@ implicit local */
	const key: unique symbol = Symbol("implicitA");
	const direct: typeof key = Derive<typeof key>();
	const obj = Derive<{ [key]: "x" }>();
	return direct === key && obj[key] === "x" && obj[direct] === "x";
}

function implicitOrderB() {
	/** @@ implicit local */
	const key: unique symbol = Symbol("implicitB");
	const obj = Derive<{ [key]: "x" }>();
	const direct: typeof key = Derive<typeof key>();
	return direct === key && obj[key] === "x" && obj[direct] === "x";
}

function autoEvidenceKey() {
	const autoKey: unique symbol = Symbol("auto");
	function take(/** @@ auto */ v: { [autoKey]: "ok" }) {
		return v[autoKey] === "ok";
	}
	return take();
}

function deferredDestructuredDefault({ x = Derive<{ [laterKey]: "destructured" }>() } = {}) {
	return x[laterKey] === "destructured";
}
const laterKey: unique symbol = Symbol("later");

export const result = [
	localCase(),
	siblingDerived[siblingKey] === "sib",
	implicitOrderA(),
	implicitOrderB(),
	autoEvidenceKey(),
	deferredDestructuredDefault(),
];
`

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String(), func(t *testing.T) {
			t.Parallel()
			opts := &core.CompilerOptions{
				Target:         core.ScriptTargetES2020,
				Module:         module,
				Strict:         core.TSTrue,
				NoUnusedLocals: core.TSTrue,
				OutDir:         "/out",
				Types:          []string{},
			}
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, opts)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if got := execute(t, out, module, "m.result"); got != "[true,true,true,true,true,true]" {
				t.Fatalf("runtime = %s, want [true,true,true,true,true,true]\n%s", got, out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptDerivationUnavailableLocalSymbolKeys(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
		code   int32
	}{
		{
			name: "shadowed-const-root",
			source: `
const key: unique symbol = Symbol();
type T = { [key]: "x" };
export function f() {
	const key = Symbol();
	void key;
	return Derive<T>();
}
`,
			code: 60000,
		},
		{
			name: "shadowed-const-dep",
			source: `
const key: unique symbol = Symbol();
type T = { inner: { [key]: "x" } };
export function f() {
	const key = Symbol();
	void key;
	return Derive<T>();
}
`,
			code: 60001,
		},
		{
			name: "shadowed-global-Symbol-root",
			source: `
type T = { [Symbol.iterator]: "x" };
export function f() {
	const Symbol = { iterator: "not-a-symbol" };
	void Symbol;
	return Derive<T>();
}
`,
			code: 60000,
		},
		{
			name: "shadowed-global-Symbol-dep",
			source: `
type T = { inner: { [Symbol.iterator]: "x" } };
export function f() {
	const Symbol = { iterator: "not-a-symbol" };
	void Symbol;
	return Derive<T>();
}
`,
			code: 60001,
		},
		{
			name: "escaped-local-root",
			source: `
function make() {
	const secret: unique symbol = Symbol();
	return { [secret]: "x" as const };
}
type Escaped = ReturnType<typeof make>;
export const x = Derive<Escaped>();
`,
			code: 60000,
		},
		{
			name: "escaped-local-dep",
			source: `
function make() {
	const secret: unique symbol = Symbol();
	return { [secret]: "x" as const };
}
type Escaped = { inner: ReturnType<typeof make> };
export const x = Derive<Escaped>();
`,
			code: 60001,
		},
		{
			name: "before-declaration-root",
			source: `
export const x = Derive<{ [key]: "x" }>();
const key: unique symbol = Symbol();
void key;
`,
			code: 60000,
		},
		{
			name: "before-declaration-dep",
			source: `
export const x = Derive<{ inner: { [key]: "x" } }>();
const key: unique symbol = Symbol();
void key;
`,
			code: 60001,
		},
		{
			name: "before-declaration-non-null-iife-root",
			source: `
export const x = (() => Derive<{ [key]: "x" }>())!();
const key: unique symbol = Symbol();
void key;
`,
			code: 60000,
		},
		{
			name: "before-declaration-type-assertion-iife-dep",
			source: `
export const x = ((() => Derive<{ inner: { [key]: "x" } }>()) as () => { inner: { [key]: "x" } })();
const key: unique symbol = Symbol();
void key;
`,
			code: 60001,
		},
		{
			name: "before-declaration-new-iife-root",
			source: `
export const x = new (function (this: any) {
	this.v = Derive<{ [key]: "x" }>();
} as any)();
const key: unique symbol = Symbol();
void key;
`,
			code: 60000,
		},
		{
			name: "during-initialization-root",
			source: `
export const key: unique symbol = Symbol(Object.keys(Derive<{ [key]: "x" }>()).join());
`,
			code: 60000,
		},
		{
			name: "during-initialization-dep",
			source: `
export const key: unique symbol = Symbol(Object.keys(Derive<{ inner: { [key]: "x" } }>().inner).join());
`,
			code: 60001,
		},
		{
			name: "during-initialization-non-null-iife-root",
			source: `
export const key: unique symbol = Symbol((() => Object.keys(Derive<{ [key]: "x" }>()).join())!());
`,
			code: 60000,
		},
		{
			name: "during-initialization-type-assertion-iife-root",
			source: `
export const key: unique symbol = Symbol(((() => Object.keys(Derive<{ [key]: "x" }>()).join()) as () => string)());
`,
			code: 60000,
		},
		{
			name: "same-file-ambient-const-root",
			source: `
declare const key: unique symbol;
export const x = Derive<{ [key]: "x" }>();
`,
			code: 60000,
		},
		{
			name: "same-file-ambient-const-dep",
			source: `
declare const key: unique symbol;
export const x = Derive<{ inner: { [key]: "x" } }>();
`,
			code: 60001,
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
				p := newProgram(t, map[string]string{"/src/main.ts": tc.source}, []string{"/src/main.ts"}, opts)
				ds := diagnostics(t.Context(), p)
				requireOnlyDiagnosticCode(t, ds, tc.code)
				if !slices.ContainsFunc(ds, func(d *ast.Diagnostic) bool { return d.Code() == tc.code }) {
					t.Fatalf("expected TS%d", tc.code)
				}
			})
		}
	}
}

func TestNeoscriptDerivationSameFileNamespaceAndClassKeys(t *testing.T) {
	t.Parallel()

	const source = `
namespace Outer {
	export namespace Inner {
		export const key: unique symbol = Symbol("ns-key");
		export const insideDirect = Derive<{ [key]: "inside" }>();
	}
}

class Holder {
	static readonly key: unique symbol = Symbol("cls-key");
	protected static readonly protKey: unique symbol = Symbol("prot-key");
	private static readonly privKey: unique symbol = Symbol("priv-key");

	inst = Derive<{ [Holder.key]: "inst" }>();

	method() {
		const a = Derive<{ [Holder.key]: "method" }>();
		const b = Derive<{ [Holder.protKey]: "prot" }>();
		const c = Derive<{ [Holder.privKey]: "priv" }>();
		return a[Holder.key] === "method" && b[Holder.protKey] === "prot" && c[Holder.privKey] === "priv";
	}

	static defaultParam(x = Derive<{ [Holder.key]: "defaultParam" }>()) {
		return x[Holder.key] === "defaultParam";
	}

	static destructuredDefaultParam({ x = Derive<{ [Holder.key]: "destructuredDefault" }>() } = {}) {
		return x[Holder.key] === "destructuredDefault";
	}
}

class SubHolder extends Holder {
	subMethod() {
		const b = Derive<{ [Holder.protKey]: "subProt" }>();
		return b[Holder.protKey] === "subProt";
	}
}

namespace UnusedNS {
	export const k: unique symbol = Symbol("unused-ns");
}

function unusedRootCheck() {
	class LocalCls {
		static readonly k: unique symbol = Symbol("local-cls");
	}
	const o = Derive<{ [UnusedNS.k]: 1; [LocalCls.k]: 2 }>();
	return Object.getOwnPropertySymbols(o).length === 2;
}

export namespace LocalClassNamespace {
	class PrivateClass {
		static readonly key: unique symbol = Symbol("ns-private-cls");
	}
	export function deriveInside() {
		return Derive<{ [PrivateClass.key]: "ns-priv-ok" }>()[PrivateClass.key];
	}
}

const topObj = Derive<{ [Outer.Inner.key]: "ns"; [Holder.key]: "cls" }>();
const h = new Holder();
const sh = new SubHolder();

export const result = [
	Outer.Inner.insideDirect[Outer.Inner.key] === "inside",
	topObj[Outer.Inner.key] === "ns",
	topObj[Holder.key] === "cls",
	h.inst[Holder.key] === "inst",
	h.method(),
	sh.subMethod(),
	unusedRootCheck(),
	LocalClassNamespace.deriveInside() === "ns-priv-ok",
	Holder.defaultParam(),
	Holder.destructuredDefaultParam(),
];
`

	for _, module := range []core.ModuleKind{core.ModuleKindCommonJS, core.ModuleKindESNext} {
		t.Run(module.String(), func(t *testing.T) {
			t.Parallel()
			opts := &core.CompilerOptions{
				Target:         core.ScriptTargetES2020,
				Module:         module,
				Strict:         core.TSTrue,
				NoUnusedLocals: core.TSTrue,
				OutDir:         "/out",
				Types:          []string{},
			}
			p := newProgram(t, map[string]string{"/src/main.ts": source}, []string{"/src/main.ts"}, opts)
			requireNoDiagnostics(t, diagnostics(t.Context(), p))
			out := emit(t, p)
			if got := execute(t, out, module, "m.result"); got != "[true,true,true,true,true,true,true,true,true,true]" {
				t.Fatalf("runtime = %s, want [true,true,true,true,true,true,true,true,true,true]\n%s", got, out["/out/main.js"])
			}
		})
	}
}

func TestNeoscriptDerivationUnavailableNamespaceAndClassKeys(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
		code   int32
	}{
		{
			name: "unexported-namespace-member-root",
			source: `
namespace N {
	const hidden: unique symbol = Symbol();
	export type T = { [hidden]: "x" };
}
export const x = Derive<N.T>();
`,
			code: 60000,
		},
		{
			name: "unexported-namespace-segment-dep",
			source: `
namespace Outer {
	namespace Hidden {
		export const k: unique symbol = Symbol();
	}
	export type T = { inner: { [Hidden.k]: "x" } };
}
export const x = Derive<Outer.T>();
`,
			code: 60001,
		},
		{
			name: "shadowed-namespace-root",
			source: `
namespace N {
	export const k: unique symbol = Symbol();
}
type T = { [N.k]: "x" };
export function f() {
	const N = { k: Symbol() };
	void N;
	return Derive<T>();
}
`,
			code: 60000,
		},
		{
			name: "ambient-namespace-root",
			source: `
declare namespace N {
	export const k: unique symbol;
}
export const x = Derive<{ [N.k]: "x" }>();
`,
			code: 60000,
		},
		{
			name: "ambient-class-root",
			source: `
declare class C {
	static readonly k: unique symbol;
}
export const x = Derive<{ [C.k]: "x" }>();
`,
			code: 60000,
		},
		{
			name: "inaccessible-private-static-root",
			source: `
class C {
	private static readonly k: unique symbol = Symbol();
	static make(): { [C.k]: "x" } { return { [C.k]: "x" }; }
}
type T = ReturnType<typeof C.make>;
export const x = Derive<T>();
`,
			code: 60000,
		},
		{
			name: "inaccessible-protected-static-dep",
			source: `
class C {
	protected static readonly k: unique symbol = Symbol();
	static make(): { [C.k]: "x" } { return { [C.k]: "x" }; }
}
type T = { inner: ReturnType<typeof C.make> };
export const x = Derive<T>();
`,
			code: 60001,
		},
		{
			name: "private-identifier-class-member-root",
			source: `
class C {
	static readonly #k = Symbol();
	static make() {
		return { [C.#k]: "x" as const };
	}
}
type T = ReturnType<typeof C.make>;
export const x = Derive<T>();
`,
			code: 60000,
		},
		{
			name: "eager-static-key-init-root",
			source: `
export class C {
	static readonly k: unique symbol = Symbol(Object.keys(Derive<{ [C.k]: "x" }>()).join());
}
`,
			code: 60000,
		},
		{
			name: "eager-iife-static-init-root",
			source: `
export class C {
	static readonly k: unique symbol = Symbol((() => Object.keys(Derive<{ [C.k]: "x" }>()).join())());
}
`,
			code: 60000,
		},
		{
			name: "eager-static-block-before-key-root",
			source: `
export class C {
	static {
		void Derive<{ [C.k]: "x" }>();
	}
	static readonly k: unique symbol = Symbol();
}
`,
			code: 60000,
		},
		{
			name: "shadowed-class-root-dep",
			source: `
class C {
	static readonly k: unique symbol = Symbol();
}
type T = { inner: { [C.k]: "x" } };
export function f() {
	const C = { k: Symbol() };
	void C;
	return Derive<T>();
}
`,
			code: 60001,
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
				p := newProgram(t, map[string]string{"/src/main.ts": tc.source}, []string{"/src/main.ts"}, opts)
				ds := diagnostics(t.Context(), p)
				requireOnlyDiagnosticCode(t, ds, tc.code)
			})
		}
	}
}
