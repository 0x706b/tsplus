package checker

import (
	"context"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func TestTsPlusCandidatePublication(t *testing.T) {
	t.Parallel()

	node := &ast.Node{}
	original, instantiated, editor := &Signature{}, &Signature{}, &Signature{}
	result := TsPlusResult{
		Selections: []TsPlusSelection{{Original: original, Instantiated: instantiated, Editor: editor}},
		Plan:       tsplus.NodePlan{Lazy: []tsplus.LazyConversion{{Expression: node}}},
	}
	c := &Checker{}
	rejected := c.beginTsPlusCandidate(t.Context(), CheckModeNormal)
	rejected.set(node, result)
	if _, ok := c.TsPlusResult(node); ok {
		t.Fatal("candidate published before selection")
	}
	if rejected.finish(false) {
		t.Fatal("rejected candidate succeeded")
	}
	if _, ok := c.TsPlusResult(node); ok {
		t.Fatal("rejected candidate leaked lazy conversion")
	}

	selected := c.beginTsPlusCandidate(t.Context(), CheckModeNormal)
	selected.set(node, result)
	result.Plan.Lazy[0].Expression = nil
	result.Selections[0].Original = nil
	if !selected.finish(true) || selected.finish(true) {
		t.Fatal("selection must commit exactly once")
	}
	got, ok := c.TsPlusResult(node)
	if !ok || got.Plan.Lazy[0].Expression != node || got.Selections[0].Original != original || got.Selections[0].Instantiated != instantiated || got.Selections[0].Editor != editor {
		t.Fatalf("lost selected signatures/plan: %+v", got)
	}
	got.Plan.Lazy[0].Expression = nil
	got.Selections[0].Editor = nil
	again, _ := c.TsPlusResult(node)
	if again.Plan.Lazy[0].Expression != node || again.Selections[0].Editor != editor {
		t.Fatal("service query mutated selected result")
	}
}

func TestTsPlusSpeculationAndCancellation(t *testing.T) {
	t.Parallel()

	for _, mode := range []CheckMode{CheckModeIsForSignatureHelp, CheckModeContextual, CheckModeInferential, CheckModeTypeOnly} {
		c := &Checker{}
		tx := c.beginTsPlusCandidate(t.Context(), mode)
		tx.set(&ast.Node{}, TsPlusResult{})
		if tx.finish(true) || len(c.tsPlus.results) != 0 {
			t.Fatalf("probe mode %v published a decision", mode)
		}
	}
	for _, cancelAfterChild := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		c := &Checker{}
		root := c.beginTsPlusCandidate(ctx, CheckModeNormal)
		child := c.beginTsPlusCandidate(ctx, CheckModeNormal)
		child.set(&ast.Node{}, TsPlusResult{})
		if cancelAfterChild && !child.finish(true) {
			t.Fatal("successful child did not stage")
		}
		cancel()
		if !cancelAfterChild && child.finish(true) {
			t.Fatal("canceled child committed")
		}
		if root.finish(true) || len(c.tsPlus.results) != 0 {
			t.Fatal("canceled request leaked nested decisions")
		}
	}
}

func TestTsPlusRequestCancellationAfterSelection(t *testing.T) {
	t.Parallel()

	index := tsplus.NewIndex([]tsplus.FileAnnotations{tsplus.NewFileAnnotations(tsplus.FileKey{}, []tsplus.Annotation{{Kind: tsplus.AnnotationType}}, nil)})
	for _, mode := range []CheckMode{CheckModeNormal, CheckModeIsForSignatureHelp} {
		ctx, cancel := context.WithCancel(t.Context())
		c := &Checker{tsPlus: tsPlusState{index: index}}
		finish := c.beginTsPlusRequest(ctx, mode)
		winner := c.beginTsPlusCandidate(ctx, CheckModeNormal)
		winner.set(&ast.Node{}, TsPlusResult{})
		winner.finish(true)
		if len(c.tsPlus.results) != 0 {
			t.Fatal("winning overload escaped the containing request")
		}
		cancel()
		finish()
		if len(c.tsPlus.results) != 0 || c.tsPlus.candidate != nil {
			t.Fatal("canceled request published decisions or retained staging")
		}
	}
	c := &Checker{tsPlus: tsPlusState{index: index}}
	finish := c.beginTsPlusRequest(t.Context(), CheckModeNormal)
	winner := c.beginTsPlusCandidate(t.Context(), CheckModeNormal)
	node := &ast.Node{}
	winner.set(node, TsPlusResult{})
	winner.finish(true)
	finish()
	if _, ok := c.TsPlusResult(node); !ok {
		t.Fatal("successful containing request did not publish")
	}
}

func TestTsPlusNestedCandidatesInRequest(t *testing.T) {
	t.Parallel()

	index := tsplus.NewIndex([]tsplus.FileAnnotations{tsplus.NewFileAnnotations(tsplus.FileKey{}, []tsplus.Annotation{{Kind: tsplus.AnnotationType}}, nil)})
	for _, mode := range []CheckMode{CheckModeNormal, CheckModeIsForSignatureHelp} {
		c := &Checker{tsPlus: tsPlusState{index: index}}
		finish := c.beginTsPlusRequest(t.Context(), CheckModeNormal)
		outer := c.beginTsPlusCandidate(t.Context(), mode)
		inner := c.beginTsPlusCandidate(t.Context(), CheckModeNormal)
		node := &ast.Node{}
		inner.set(node, TsPlusResult{Plan: tsplus.NodePlan{Lazy: []tsplus.LazyConversion{{Expression: node}}}})
		if got := inner.finish(true); got != (mode == CheckModeNormal) {
			t.Fatalf("nested mode %v: committed=%v", mode, got)
		}
		outer.finish(mode != CheckModeNormal)
		finish()
		if _, ok := c.TsPlusResult(node); ok || c.tsPlus.candidate != nil {
			t.Fatal("nested applicability escaped rejected/probe outer candidate")
		}
	}
}

func TestTsPlusNestedRejectionAndCheckerIsolation(t *testing.T) {
	t.Parallel()

	index := tsplus.NewIndex(nil)
	first := &Checker{tsPlus: tsPlusState{index: index}}
	second := &Checker{tsPlus: tsPlusState{index: index}}
	node := &ast.Node{}
	root := first.beginTsPlusCandidate(t.Context(), CheckModeNormal)
	child := first.beginTsPlusCandidate(t.Context(), CheckModeNormal)
	child.set(node, TsPlusResult{})
	if !child.finish(true) || len(first.tsPlus.results) != 0 {
		t.Fatal("nested work was published globally")
	}
	root.finish(false)
	if _, ok := first.TsPlusResult(node); ok {
		t.Fatal("rejected parent leaked child")
	}
	if root.finish(true) {
		t.Fatal("closed candidate committed twice")
	}
	winner := first.beginTsPlusCandidate(t.Context(), CheckModeNormal)
	winner.set(node, TsPlusResult{})
	winner.finish(true)
	if _, ok := second.TsPlusResult(node); ok {
		t.Fatal("checkers share selected results")
	}
	if _, ok := first.TsPlusResult(node); !ok {
		t.Fatal("second checker changed the first")
	}
}
