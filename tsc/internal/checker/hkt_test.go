package checker

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

func BenchmarkForallSharedTypeGraph(b *testing.B) {
	c := &Checker{ctx: b.Context()}
	target := c.newTypeParameter(nil)
	graph := c.newIntrinsicType(TypeFlagsString, "string")
	for range 18 {
		graph = c.getTypeApplicationType(target, []*Type{graph, graph})
	}
	for b.Loop() {
		if (quantifiedScope{c: c}).uses(graph) {
			b.Fatal("ordinary shared types must not expose a quantified parameter")
		}
	}
}

func TestForallConstraintIdentity(t *testing.T) {
	t.Parallel()
	c := &Checker{ctx: t.Context()}
	c.couldContainTypeVariables = c.couldContainTypeVariablesWorker
	c.noConstraintType = c.newAnonymousType(nil, nil, nil, nil, nil)
	c.circularConstraintType = c.newAnonymousType(nil, nil, nil, nil, nil)
	target := c.newSymbol(ast.SymbolFlagsInterface, "Dep")
	outer := c.newTypeParameter(nil)
	outer.AsTypeParameter().constraint = c.noConstraintType
	constructor := func() *Type {
		p := c.newTypeParameter(c.newSymbol(ast.SymbolFlagsTypeParameter, "B"))
		p.AsTypeParameter().quantified = true
		p.AsTypeParameter().constraint = outer
		return c.getTypeConstructorType(target, nil, []*Type{outer, p, nil}, 1)
	}
	parameter := func(ct *Type) *Type { return ct.AsTypeConstructorType().fixedArguments[1] }
	instantiate := func(ct, bound *Type) *Type {
		return c.instantiateHigherKindedType(ct, newSimpleTypeMapper(outer, bound))
	}
	original := constructor()
	a := c.newIntrinsicType(TypeFlagsString, "string")
	b := c.newIntrinsicType(TypeFlagsNumber, "number")
	first := instantiate(original, a)
	second := instantiate(original, b)
	if parameter(first).AsTypeParameter().constraint != a || parameter(second).AsTypeParameter().constraint != b || parameter(original).AsTypeParameter().constraint != outer {
		t.Fatal("each instantiation must retain its own constraint")
	}
	if again := instantiate(original, a); again != first || parameter(again) != parameter(first) {
		t.Fatal("repeated substitution must reuse the parameter and constructor")
	}
	if parameter(instantiate(constructor(), a)) == parameter(first) {
		t.Fatal("distinct original parameters must remain distinct")
	}
}
