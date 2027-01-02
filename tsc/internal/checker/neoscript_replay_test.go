package checker

import (
	"context"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func TestNeoscriptCachedExpressionPlanIsolation(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"rejected", "probe", "canceled", "blocked", "blockedThenUnblocked"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			index := neoscript.NewIndex([]neoscript.FileAnnotations{neoscript.NewFileAnnotations(neoscript.FileKey{}, []neoscript.Annotation{{Kind: neoscript.AnnotationType}}, nil)})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			c := &Checker{ctx: ctx, neoscript: neoscriptState{index: index}}
			mode := CheckModeNormal
			if scenario == "probe" {
				mode = CheckModeIsForSignatureHelp
			}
			parent := c.beginNeoscriptCandidate(ctx, mode)
			node, descendant := &ast.Node{}, &ast.Node{}
			c.isInferencePartiallyBlocked = scenario == "blocked" || scenario == "blockedThenUnblocked"
			finish := c.beginNeoscriptExpressionRequest(node, CheckModeNormal)
			resolved := &Type{}
			c.typeNodeLinks.Get(node).resolvedType = resolved
			c.neoscript.candidate.set(descendant, NeoscriptResult{Plan: neoscript.NodePlan{Lazy: []neoscript.LazyConversion{{Expression: descendant}}}})
			if scenario == "canceled" {
				cancel()
			}
			if scenario == "blockedThenUnblocked" {
				c.isInferencePartiallyBlocked = false
			}
			finish()
			parent.finish(scenario != "rejected")
			if len(c.neoscript.results) != 0 || c.neoscript.candidate != nil {
				t.Fatal("speculative expression published results or retained an open transaction")
			}
			if scenario != "rejected" {
				if len(c.neoscript.expressionPlans) != 0 {
					t.Fatal("probe, cancellation, or blocked inference retained expression provenance")
				}
				return
			}
			if c.neoscript.expressionPlans[node].resolvedType != resolved {
				t.Fatal("rejected parent discarded independently cached expression provenance")
			}
			finish = c.beginNeoscriptExpressionRequest(node, CheckModeNormal)
			finish()
			if result, ok := c.NeoscriptResult(descendant); !ok || len(result.Plan.Lazy) != 1 {
				t.Fatal("normal cached expression did not replay descendant provenance")
			}
		})
	}
}

func TestNeoscriptLazyApplicabilityPasses(t *testing.T) {
	t.Parallel()
	index := neoscript.NewIndex([]neoscript.FileAnnotations{neoscript.NewFileAnnotations(neoscript.FileKey{}, []neoscript.Annotation{{Kind: neoscript.AnnotationType}}, nil)})
	c := &Checker{ctx: t.Context(), neoscript: neoscriptState{index: index}}
	owner, a, b := &ast.Node{}, &ast.Node{}, &ast.Node{}
	attempt := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
	c.stageNeoscriptLazy(owner, nil)
	if attempt.pending != nil {
		t.Fatal("empty first pass wrote a plan")
	}
	attempt.set(owner, NeoscriptResult{Plan: neoscript.NodePlan{Macro: "pipe"}})
	both := []neoscript.LazyConversion{{Expression: a}, {Expression: b}}
	for _, inputs := range [][]neoscript.LazyConversion{both, both, both[1:], nil} {
		c.stageNeoscriptLazy(owner, inputs)
		plan := c.currentNeoscriptResult(owner).Plan
		if plan.Macro != "pipe" || !slices.Equal(plan.Lazy, inputs) {
			t.Fatalf("pass with %v: got %+v", inputs, plan)
		}
	}
	rejected := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
	c.stageNeoscriptLazy(owner, both)
	rejected.finish(false)
	attempt.finish(true)
	if result, ok := c.NeoscriptResult(owner); !ok || result.Plan.Macro != "pipe" || len(result.Plan.Lazy) != 0 {
		t.Fatalf("published stale conversions: %+v", result.Plan)
	}
}

func TestNeoscriptLazySignatureReplay(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"child", "consumer", "rejected"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			index := neoscript.NewIndex([]neoscript.FileAnnotations{neoscript.NewFileAnnotations(neoscript.FileKey{}, []neoscript.Annotation{{Kind: neoscript.AnnotationType}}, nil)})
			c := &Checker{ctx: t.Context(), neoscript: neoscriptState{index: index}}
			node, signature := &ast.Node{}, &Signature{}
			consumer, winning := &ast.Node{}, &Signature{}
			parent := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
			finishConsumer := c.beginNeoscriptSignatureRequest(consumer, CheckModeNormal)
			finish := c.beginNeoscriptSignatureRequest(node, CheckModeNormal)
			c.signatureLinks.Get(node).resolvedSignature = signature
			c.neoscript.candidate.set(node, NeoscriptResult{Plan: neoscript.NodePlan{Operations: []neoscript.Operation{{ExportName: "update"}}}})
			finish()
			attempt := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
			c.stageNeoscriptPlan(consumer, func(plan *neoscript.NodePlan) {
				plan.Lazy = []neoscript.LazyConversion{{Expression: node}}
			})
			attempt.finish(scenario != "rejected")
			c.stageNeoscriptPlan(consumer, func(plan *neoscript.NodePlan) {
				plan.Operations = []neoscript.Operation{{ExportName: "choose"}}
			})
			c.replayNeoscriptSignature(node, signature)
			c.signatureLinks.Get(consumer).resolvedSignature = winning
			finishConsumer()
			if scenario == "consumer" {
				parent.finish(false)
				parent = c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
				c.replayNeoscriptSignature(consumer, winning)
			}
			parent.finish(true)
			child, ok := c.NeoscriptResult(node)
			if !ok || len(child.Plan.Operations) != 1 || len(child.Plan.Lazy) != 0 {
				t.Fatalf("replayed child: %+v", child.Plan)
			}
			result, ok := c.NeoscriptResult(consumer)
			lazy := result.Plan.Lazy
			if !ok || len(result.Plan.Operations) != 1 || (scenario == "rejected" && len(lazy) != 0) ||
				(scenario != "rejected" && (len(lazy) != 1 || lazy[0].Expression != node)) {
				t.Fatalf("replayed consumer: %+v", result.Plan)
			}
		})
	}
}

func TestNeoscriptTransientFlowSignatureDoesNotPublish(t *testing.T) {
	t.Parallel()
	index := neoscript.NewIndex([]neoscript.FileAnnotations{neoscript.NewFileAnnotations(neoscript.FileKey{}, []neoscript.Annotation{{Kind: neoscript.AnnotationType}}, nil)})
	c := &Checker{ctx: t.Context(), neoscript: neoscriptState{index: index}, flowLoopStack: []FlowLoopInfo{{}}}
	parent := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
	node, descendant := &ast.Node{}, &ast.Node{}
	finish := c.beginNeoscriptSignatureRequest(node, CheckModeNormal)
	c.neoscript.candidate.set(node, NeoscriptResult{Plan: neoscript.NodePlan{Lazy: []neoscript.LazyConversion{{Expression: node}}}})

	// A nested signature resolved outside the transient flow retains its own cache.
	c.flowLoopStack = nil
	finishDescendant := c.beginNeoscriptSignatureRequest(descendant, CheckModeNormal)
	signature := &Signature{}
	c.signatureLinks.Get(descendant).resolvedSignature = signature
	c.neoscript.candidate.set(descendant, NeoscriptResult{Plan: neoscript.NodePlan{Lazy: []neoscript.LazyConversion{{Expression: descendant}}}})
	finishDescendant()
	c.flowLoopStack = []FlowLoopInfo{{}}
	// Upstream restores the previously uncached signature before returning.
	finish()
	if parent.pending != nil || len(c.neoscript.results) != 0 || c.signatureLinks.Get(node).resolvedSignature != nil || c.neoscript.signaturePlans[node].signature != nil {
		t.Fatal("transient signature published or retained its decisions")
	}
	parent.finish(true)
	c.flowLoopStack = nil
	replay := c.beginNeoscriptSignatureRequest(descendant, CheckModeNormal)
	c.replayNeoscriptSignature(descendant, signature)
	replay()
	if result, ok := c.NeoscriptResult(descendant); !ok || len(result.Plan.Lazy) != 1 {
		t.Fatal("stable descendant provenance was not available for normal replay")
	}
	if _, ok := c.NeoscriptResult(node); ok {
		t.Fatal("transient signature decision was published on replay")
	}
}

func TestNeoscriptTransientFlowRestoredSignature(t *testing.T) {
	t.Parallel()
	index := neoscript.NewIndex([]neoscript.FileAnnotations{neoscript.NewFileAnnotations(neoscript.FileKey{}, []neoscript.Annotation{{Kind: neoscript.AnnotationType}}, nil)})
	c := &Checker{ctx: t.Context(), neoscript: neoscriptState{index: index}, flowLoopStack: []FlowLoopInfo{{}}}
	node := &ast.Node{}
	previous := &Signature{}
	c.signatureLinks.Get(node).resolvedSignature = previous
	finish := c.beginNeoscriptSignatureRequest(node, CheckModeNormal)
	c.neoscript.candidate.set(node, NeoscriptResult{Plan: neoscript.NodePlan{Lazy: []neoscript.LazyConversion{{Expression: node}}}})
	finish()
	if c.signatureLinks.Get(node).resolvedSignature != previous || len(c.neoscript.results) != 0 || len(c.neoscript.signaturePlans) != 0 {
		t.Fatal("transient decisions were published or associated with the restored signature")
	}
}

func TestNeoscriptBlockedSignaturePlansDoNotPublish(t *testing.T) {
	t.Parallel()
	index := neoscript.NewIndex([]neoscript.FileAnnotations{neoscript.NewFileAnnotations(neoscript.FileKey{}, []neoscript.Annotation{{Kind: neoscript.AnnotationType}}, nil)})
	c := &Checker{ctx: t.Context(), neoscript: neoscriptState{index: index}, isInferencePartiallyBlocked: true}
	node := &ast.Node{}
	finish := c.beginNeoscriptSignatureRequest(node, CheckModeNormal)
	c.signatureLinks.Get(node).resolvedSignature = &Signature{}
	c.neoscript.candidate.set(node, NeoscriptResult{})
	finish()
	if len(c.neoscript.results) != 0 || len(c.neoscript.signaturePlans) != 0 || c.signatureLinks.Get(node).resolvedSignature != nil {
		t.Fatal("blocked signature request published decisions or retained speculative caches")
	}
}
