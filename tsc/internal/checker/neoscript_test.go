package checker

import (
	"context"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func TestNeoscriptCandidatePublication(t *testing.T) {
	t.Parallel()

	node := &ast.Node{}
	original, instantiated, editor := &Signature{}, &Signature{}, &Signature{}
	result := NeoscriptResult{
		Selections: []NeoscriptSelection{{Original: original, Instantiated: instantiated, Editor: editor}},
		Plan:       neoscript.NodePlan{Lazy: []neoscript.LazyConversion{{Expression: node}}},
	}
	c := &Checker{}
	rejected := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
	rejected.set(node, result)
	if _, ok := c.NeoscriptResult(node); ok {
		t.Fatal("candidate published before selection")
	}
	if rejected.finish(false) {
		t.Fatal("rejected candidate succeeded")
	}
	if _, ok := c.NeoscriptResult(node); ok {
		t.Fatal("rejected candidate leaked lazy conversion")
	}

	selected := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
	selected.set(node, result)
	result.Plan.Lazy[0].Expression = nil
	result.Selections[0].Original = nil
	if !selected.finish(true) || selected.finish(true) {
		t.Fatal("selection must commit exactly once")
	}
	got, ok := c.NeoscriptResult(node)
	if !ok || got.Plan.Lazy[0].Expression != node || got.Selections[0].Original != original || got.Selections[0].Instantiated != instantiated || got.Selections[0].Editor != editor {
		t.Fatalf("lost selected signatures/plan: %+v", got)
	}
	got.Plan.Lazy[0].Expression = nil
	got.Selections[0].Editor = nil
	again, _ := c.NeoscriptResult(node)
	if again.Plan.Lazy[0].Expression != node || again.Selections[0].Editor != editor {
		t.Fatal("service query mutated selected result")
	}
}

func TestNeoscriptSpeculationAndCancellation(t *testing.T) {
	t.Parallel()

	for _, mode := range []CheckMode{CheckModeIsForSignatureHelp, CheckModeContextual, CheckModeInferential, CheckModeTypeOnly} {
		c := &Checker{}
		tx := c.beginNeoscriptCandidate(t.Context(), mode)
		tx.set(&ast.Node{}, NeoscriptResult{})
		if tx.finish(true) || len(c.neoscript.results) != 0 {
			t.Fatalf("probe mode %v published a decision", mode)
		}
	}
	for _, cancelAfterChild := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		c := &Checker{}
		root := c.beginNeoscriptCandidate(ctx, CheckModeNormal)
		child := c.beginNeoscriptCandidate(ctx, CheckModeNormal)
		child.set(&ast.Node{}, NeoscriptResult{})
		if cancelAfterChild && !child.finish(true) {
			t.Fatal("successful child did not stage")
		}
		cancel()
		if !cancelAfterChild && child.finish(true) {
			t.Fatal("canceled child committed")
		}
		if root.finish(true) || len(c.neoscript.results) != 0 {
			t.Fatal("canceled request leaked nested decisions")
		}
	}
}

func TestNeoscriptRequestCancellationAfterSelection(t *testing.T) {
	t.Parallel()

	index := neoscript.NewIndex([]neoscript.FileAnnotations{neoscript.NewFileAnnotations(neoscript.FileKey{}, []neoscript.Annotation{{Kind: neoscript.AnnotationType}}, nil)})
	for _, mode := range []CheckMode{CheckModeNormal, CheckModeIsForSignatureHelp} {
		ctx, cancel := context.WithCancel(t.Context())
		c := &Checker{neoscript: neoscriptState{index: index}}
		finish := c.beginNeoscriptRequest(ctx, mode)
		winner := c.beginNeoscriptCandidate(ctx, CheckModeNormal)
		winner.set(&ast.Node{}, NeoscriptResult{})
		winner.finish(true)
		if len(c.neoscript.results) != 0 {
			t.Fatal("winning overload escaped the containing request")
		}
		cancel()
		finish()
		if len(c.neoscript.results) != 0 || c.neoscript.candidate != nil {
			t.Fatal("canceled request published decisions or retained staging")
		}
	}
	c := &Checker{neoscript: neoscriptState{index: index}}
	finish := c.beginNeoscriptRequest(t.Context(), CheckModeNormal)
	winner := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
	node := &ast.Node{}
	winner.set(node, NeoscriptResult{})
	winner.finish(true)
	finish()
	if _, ok := c.NeoscriptResult(node); !ok {
		t.Fatal("successful containing request did not publish")
	}
}

func TestNeoscriptNestedCandidatesInRequest(t *testing.T) {
	t.Parallel()

	index := neoscript.NewIndex([]neoscript.FileAnnotations{neoscript.NewFileAnnotations(neoscript.FileKey{}, []neoscript.Annotation{{Kind: neoscript.AnnotationType}}, nil)})
	for _, mode := range []CheckMode{CheckModeNormal, CheckModeIsForSignatureHelp} {
		c := &Checker{neoscript: neoscriptState{index: index}}
		finish := c.beginNeoscriptRequest(t.Context(), CheckModeNormal)
		outer := c.beginNeoscriptCandidate(t.Context(), mode)
		inner := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
		node := &ast.Node{}
		inner.set(node, NeoscriptResult{Plan: neoscript.NodePlan{Lazy: []neoscript.LazyConversion{{Expression: node}}}})
		if got := inner.finish(true); got != (mode == CheckModeNormal) {
			t.Fatalf("nested mode %v: committed=%v", mode, got)
		}
		outer.finish(mode != CheckModeNormal)
		finish()
		if _, ok := c.NeoscriptResult(node); ok || c.neoscript.candidate != nil {
			t.Fatal("nested applicability escaped rejected/probe outer candidate")
		}
	}
}

func TestNeoscriptNestedRejectionAndCheckerIsolation(t *testing.T) {
	t.Parallel()

	index := neoscript.NewIndex(nil)
	first := &Checker{neoscript: neoscriptState{index: index}}
	second := &Checker{neoscript: neoscriptState{index: index}}
	node := &ast.Node{}
	root := first.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
	child := first.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
	child.set(node, NeoscriptResult{})
	if !child.finish(true) || len(first.neoscript.results) != 0 {
		t.Fatal("nested work was published globally")
	}
	root.finish(false)
	if _, ok := first.NeoscriptResult(node); ok {
		t.Fatal("rejected parent leaked child")
	}
	if root.finish(true) {
		t.Fatal("closed candidate committed twice")
	}
	winner := first.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
	winner.set(node, NeoscriptResult{})
	winner.finish(true)
	if _, ok := second.NeoscriptResult(node); ok {
		t.Fatal("checkers share selected results")
	}
	if _, ok := first.NeoscriptResult(node); !ok {
		t.Fatal("second checker changed the first")
	}
}
