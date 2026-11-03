package checker

import (
	"context"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func TestTsPlusCachedExpressionPlanIsolation(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"rejected", "probe", "canceled", "blocked", "blockedThenUnblocked"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			index := tsplus.NewIndex([]tsplus.FileAnnotations{tsplus.NewFileAnnotations(tsplus.FileKey{}, []tsplus.Annotation{{Kind: tsplus.AnnotationType}}, nil)})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			c := &Checker{ctx: ctx, tsPlus: tsPlusState{index: index}}
			mode := CheckModeNormal
			if scenario == "probe" {
				mode = CheckModeIsForSignatureHelp
			}
			parent := c.beginTsPlusCandidate(ctx, mode)
			node, descendant := &ast.Node{}, &ast.Node{}
			c.isInferencePartiallyBlocked = scenario == "blocked" || scenario == "blockedThenUnblocked"
			finish := c.beginTsPlusExpressionRequest(node, CheckModeNormal)
			resolved := &Type{}
			c.typeNodeLinks.Get(node).resolvedType = resolved
			c.tsPlus.candidate.set(descendant, TsPlusResult{Plan: tsplus.NodePlan{Lazy: []tsplus.LazyConversion{{Expression: descendant}}}})
			if scenario == "canceled" {
				cancel()
			}
			if scenario == "blockedThenUnblocked" {
				c.isInferencePartiallyBlocked = false
			}
			finish()
			parent.finish(scenario != "rejected")
			if len(c.tsPlus.results) != 0 || c.tsPlus.candidate != nil {
				t.Fatal("speculative expression published results or retained an open transaction")
			}
			if scenario != "rejected" {
				if len(c.tsPlus.expressionPlans) != 0 {
					t.Fatal("probe, cancellation, or blocked inference retained expression provenance")
				}
				return
			}
			if c.tsPlus.expressionPlans[node].resolvedType != resolved {
				t.Fatal("rejected parent discarded independently cached expression provenance")
			}
			finish = c.beginTsPlusExpressionRequest(node, CheckModeNormal)
			finish()
			if result, ok := c.TsPlusResult(descendant); !ok || len(result.Plan.Lazy) != 1 {
				t.Fatal("normal cached expression did not replay descendant provenance")
			}
		})
	}
}

func TestTsPlusTransientFlowSignatureDoesNotPublish(t *testing.T) {
	t.Parallel()
	index := tsplus.NewIndex([]tsplus.FileAnnotations{tsplus.NewFileAnnotations(tsplus.FileKey{}, []tsplus.Annotation{{Kind: tsplus.AnnotationType}}, nil)})
	c := &Checker{ctx: t.Context(), tsPlus: tsPlusState{index: index}, flowLoopStack: []FlowLoopInfo{{}}}
	parent := c.beginTsPlusCandidate(t.Context(), CheckModeNormal)
	node, descendant := &ast.Node{}, &ast.Node{}
	finish := c.beginTsPlusSignatureRequest(node, CheckModeNormal)
	c.tsPlus.candidate.set(node, TsPlusResult{Plan: tsplus.NodePlan{Lazy: []tsplus.LazyConversion{{Expression: node}}}})

	// A nested signature resolved outside the transient flow retains its own cache.
	c.flowLoopStack = nil
	finishDescendant := c.beginTsPlusSignatureRequest(descendant, CheckModeNormal)
	signature := &Signature{}
	c.signatureLinks.Get(descendant).resolvedSignature = signature
	c.tsPlus.candidate.set(descendant, TsPlusResult{Plan: tsplus.NodePlan{Lazy: []tsplus.LazyConversion{{Expression: descendant}}}})
	finishDescendant()
	c.flowLoopStack = []FlowLoopInfo{{}}
	// Upstream restores the previously uncached signature before returning.
	finish()
	if parent.pending != nil || len(c.tsPlus.results) != 0 || c.signatureLinks.Get(node).resolvedSignature != nil || c.tsPlus.signaturePlans[node].signature != nil {
		t.Fatal("transient signature published or retained its decisions")
	}
	parent.finish(true)
	c.flowLoopStack = nil
	replay := c.beginTsPlusSignatureRequest(descendant, CheckModeNormal)
	c.replayTsPlusSignature(descendant, signature)
	replay()
	if result, ok := c.TsPlusResult(descendant); !ok || len(result.Plan.Lazy) != 1 {
		t.Fatal("stable descendant provenance was not available for normal replay")
	}
	if _, ok := c.TsPlusResult(node); ok {
		t.Fatal("transient signature decision was published on replay")
	}
}

func TestTsPlusTransientFlowRestoredSignature(t *testing.T) {
	t.Parallel()
	index := tsplus.NewIndex([]tsplus.FileAnnotations{tsplus.NewFileAnnotations(tsplus.FileKey{}, []tsplus.Annotation{{Kind: tsplus.AnnotationType}}, nil)})
	c := &Checker{ctx: t.Context(), tsPlus: tsPlusState{index: index}, flowLoopStack: []FlowLoopInfo{{}}}
	node := &ast.Node{}
	previous := &Signature{}
	c.signatureLinks.Get(node).resolvedSignature = previous
	finish := c.beginTsPlusSignatureRequest(node, CheckModeNormal)
	c.tsPlus.candidate.set(node, TsPlusResult{Plan: tsplus.NodePlan{Lazy: []tsplus.LazyConversion{{Expression: node}}}})
	finish()
	if c.signatureLinks.Get(node).resolvedSignature != previous || len(c.tsPlus.results) != 0 || len(c.tsPlus.signaturePlans) != 0 {
		t.Fatal("transient decisions were published or associated with the restored signature")
	}
}

func TestTsPlusBlockedSignaturePlansDoNotPublish(t *testing.T) {
	t.Parallel()
	index := tsplus.NewIndex([]tsplus.FileAnnotations{tsplus.NewFileAnnotations(tsplus.FileKey{}, []tsplus.Annotation{{Kind: tsplus.AnnotationType}}, nil)})
	c := &Checker{ctx: t.Context(), tsPlus: tsPlusState{index: index}, isInferencePartiallyBlocked: true}
	node := &ast.Node{}
	finish := c.beginTsPlusSignatureRequest(node, CheckModeNormal)
	c.signatureLinks.Get(node).resolvedSignature = &Signature{}
	c.tsPlus.candidate.set(node, TsPlusResult{})
	finish()
	if len(c.tsPlus.results) != 0 || len(c.tsPlus.signaturePlans) != 0 || c.signatureLinks.Get(node).resolvedSignature != nil {
		t.Fatal("blocked signature request published decisions or retained speculative caches")
	}
}
