package checker

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func TestNeoscriptLazyPipeStage(t *testing.T) {
	t.Parallel()
	for _, shape := range []string{"call", "binary", "callee"} {
		t.Run(shape, func(t *testing.T) {
			t.Parallel()
			f := ast.NewNodeFactory(ast.NodeFactoryHooks{})
			call := func(fn *ast.Node, args ...*ast.Node) *ast.Node {
				return f.NewCallExpression(fn, nil, nil, f.NewNodeList(args), ast.NodeFlagsNone)
			}
			input, sibling := f.NewIdentifier("input"), f.NewIdentifier("value")
			stage := call(f.NewIdentifier("addP"), input)
			parent := neoscript.NodePlan{Macro: "pipe"}
			switch shape {
			case "call":
				stage.Parent = call(f.NewIdentifier("pipe"), sibling, stage)
			case "binary":
				stage.Parent = f.NewBinaryExpression(nil, sibling, nil, f.NewToken(ast.KindBarToken), stage)
			case "callee":
				stage.Parent = call(stage, sibling)
				parent.Macro = ""
			}
			plan := neoscript.NodePlan{Lazy: []neoscript.LazyConversion{{Expression: input}}}
			c := &Checker{}
			parent.Lazy = []neoscript.LazyConversion{{Expression: sibling}}
			c.neoscript.results = map[*ast.Node]NeoscriptResult{stage.Parent: {Plan: parent}}
			if !c.neoscriptOptimizedPipeStage(stage, plan) {
				t.Error("input or sibling conversion disabled optimization")
			}
			if shape != "callee" {
				parent.Lazy = append(parent.Lazy, neoscript.LazyConversion{Expression: stage})
				c.neoscript.results[stage.Parent] = NeoscriptResult{Plan: parent}
				if c.neoscriptOptimizedPipeStage(stage, plan) {
					t.Error("optimized a wrapped stage")
				}
			}
		})
	}
}
