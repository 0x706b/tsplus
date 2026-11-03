package checker

import (
	"context"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func operatorCacheChecker(t *testing.T) (*Checker, *ast.Node) {
	t.Helper()
	index := tsplus.NewIndex([]tsplus.FileAnnotations{tsplus.NewFileAnnotations(tsplus.FileKey{}, []tsplus.Annotation{{Kind: tsplus.AnnotationType}}, nil)})
	c := &Checker{ctx: t.Context(), tsPlus: tsPlusState{index: index}}
	f := ast.NewNodeFactory(ast.NodeFactoryHooks{})
	node := f.NewBinaryExpression(nil, f.NewIdentifier("left"), nil, f.NewToken(ast.KindPlusToken), f.NewIdentifier("right"))
	return c, node
}

func TestTsPlusOperatorCacheRejectedParentReplay(t *testing.T) {
	t.Parallel()
	c, node := operatorCacheChecker(t)
	parent := c.beginTsPlusCandidate(t.Context(), CheckModeNormal)
	cached, finish := c.beginTsPlusOperatorRequest(node, CheckModeSkipContextSensitive|CheckModeInferential)
	if cached != nil || finish == nil {
		t.Fatal("normal containing transaction did not open an operator request")
	}
	descendant := &ast.Node{}
	c.tsPlus.candidate.set(descendant, TsPlusResult{Plan: tsplus.NodePlan{Lazy: []tsplus.LazyConversion{{Expression: descendant}}}})
	signature := &Signature{}
	finish(signature)
	parent.finish(false)
	if len(c.tsPlus.results) != 0 {
		t.Fatal("rejected parent published the cached subtree")
	}
	cached, finish = c.beginTsPlusOperatorRequest(node, CheckModeNormal)
	if cached != signature || finish == nil {
		t.Fatal("completed operator resolution was not retained")
	}
	if _, ok := c.TsPlusResult(descendant); ok {
		t.Fatal("cache hit published outside its transaction")
	}
	finish(cached)
	if result, ok := c.TsPlusResult(descendant); !ok || len(result.Plan.Lazy) != 1 {
		t.Fatal("cached operator did not replay descendant plans")
	}
}

func TestTsPlusOperatorCacheExcludesSpeculativeChecks(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"typeOnly", "signatureHelp", "standaloneSkip", "probeParent", "blocked", "flow"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			c, node := operatorCacheChecker(t)
			_, finish := c.beginTsPlusOperatorRequest(node, CheckModeNormal)
			c.tsPlus.candidate.set(node, TsPlusResult{})
			signature := &Signature{}
			finish(signature)
			mode := CheckModeNormal
			var parent *tsPlusCandidate
			switch scenario {
			case "typeOnly":
				mode = CheckModeTypeOnly
			case "signatureHelp":
				mode = CheckModeIsForSignatureHelp
			case "standaloneSkip":
				mode = CheckModeSkipContextSensitive
			case "probeParent":
				parent = c.beginTsPlusCandidate(t.Context(), CheckModeIsForSignatureHelp)
			case "blocked":
				c.isInferencePartiallyBlocked = true
			case "flow":
				c.flowLoopStack = []FlowLoopInfo{{}}
			}
			cached, finish := c.beginTsPlusOperatorRequest(node, mode)
			if cached != nil || finish != nil {
				t.Fatal("speculative or transient check reused an operator signature")
			}
			if c.tsPlus.operatorPlans[node].signature != signature {
				t.Fatal("speculative check replaced the normal cache")
			}
			if parent != nil {
				parent.finish(false)
			}
		})
	}
}

func TestTsPlusOperatorCacheRequiresCompletedPlans(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"failed", "canceled", "blocked", "flow", "noPlans"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			c, node := operatorCacheChecker(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			c.ctx = ctx
			_, finish := c.beginTsPlusOperatorRequest(node, CheckModeNormal)
			if scenario != "noPlans" {
				c.tsPlus.candidate.set(node, TsPlusResult{})
			}
			signature := &Signature{}
			switch scenario {
			case "failed":
				signature = nil
			case "canceled":
				cancel()
			case "blocked":
				c.isInferencePartiallyBlocked = true
			case "flow":
				c.flowLoopStack = []FlowLoopInfo{{}}
			}
			finish(signature)
			cancel()
			c.ctx = t.Context()
			c.isInferencePartiallyBlocked = false
			c.flowLoopStack = nil
			cached, finish := c.beginTsPlusOperatorRequest(node, CheckModeNormal)
			if cached != nil {
				t.Fatal("incomplete operator check was cached")
			}
			finish(nil)
		})
	}
}
