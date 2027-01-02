package checker

import "github.com/microsoft/TypeScript/tsc/internal/ast"

// A cached enclosing signature may bypass its arguments after an outer overload
// rejects them. Keep successful descendant provenance with that exact signature,
// independently of publication, so replay still participates in the new attempt.
type neoscriptSignaturePlans struct {
	signature *Signature
	results   *neoscriptProvenance
}

func (c *Checker) beginNeoscriptSignatureRequest(node *ast.Node, mode CheckMode) func() {
	if c.neoscript.index == nil || c.neoscript.index.Empty() {
		return func() {}
	}
	previous := c.signatureLinks.Get(node).resolvedSignature
	blocked := c.isInferencePartiallyBlocked
	// A signature computed during loop analysis can depend on temporary flow
	// types, even when the signature link is restored to an earlier value.
	transientFlow := len(c.flowLoopStack) != 0
	request := c.beginNeoscriptCandidate(c.ctx, mode)
	return func() {
		valid := !c.wasCanceled && request.ctx.Err() == nil && !blocked && !c.isInferencePartiallyBlocked && !transientFlow && len(c.flowLoopStack) == 0
		signature := c.signatureLinks.Get(node).resolvedSignature
		if valid && !c.isInferencePartiallyBlocked && request.mode == CheckModeNormal && signature != nil && signature != c.resolvingSignature && request.pending != nil {
			results := request.pending
			if c.neoscript.signaturePlans == nil {
				c.neoscript.signaturePlans = make(map[*ast.Node]neoscriptSignaturePlans)
			}
			c.neoscript.signaturePlans[node] = neoscriptSignaturePlans{signature: signature, results: results}
		}
		request.finish(valid)
		// Probe rollback must include descendant call caches, not just the
		// requested call and its ancestors. Otherwise normal checking can skip
		// arguments whose successful selections were deliberately not published.
		if request.mode != CheckModeNormal || blocked || c.isInferencePartiallyBlocked {
			c.signatureLinks.Get(node).resolvedSignature = previous
		}
	}
}

// Cached expression types can outlive the overload attempt that first checked
// them. Retain their descendant plans so a later initializer check can replay
// those selections without publishing the rejected attempt's other decisions.
type neoscriptExpressionPlans struct {
	resolvedType *Type
	results      *neoscriptProvenance
}

func (c *Checker) beginNeoscriptExpressionRequest(node *ast.Node, mode CheckMode) func() {
	if c.neoscript.index == nil || c.neoscript.index.Empty() || mode != CheckModeNormal {
		return func() {}
	}
	previous := c.typeNodeLinks.Get(node).resolvedType
	blocked := c.isInferencePartiallyBlocked
	request := c.beginNeoscriptCandidate(c.ctx, c.neoscriptResolutionMode(mode))
	if cached := c.neoscript.expressionPlans[node]; previous != nil && cached.resolvedType == previous && !c.isInferencePartiallyBlocked {
		request.pending = joinNeoscriptProvenance(request.pending, cached.results)
	}
	return func() {
		valid := !c.wasCanceled && request.ctx.Err() == nil && !blocked && !c.isInferencePartiallyBlocked
		t := c.typeNodeLinks.Get(node).resolvedType
		if valid && !c.isInferencePartiallyBlocked && request.mode == CheckModeNormal && t != nil && request.pending != nil {
			results := request.pending
			if c.neoscript.expressionPlans == nil {
				c.neoscript.expressionPlans = make(map[*ast.Node]neoscriptExpressionPlans)
			}
			c.neoscript.expressionPlans[node] = neoscriptExpressionPlans{resolvedType: t, results: results}
		}
		request.finish(valid)
		if request.mode != CheckModeNormal || blocked || c.isInferencePartiallyBlocked {
			c.typeNodeLinks.Get(node).resolvedType = previous
		}
	}
}

// A completed operator selection retains its own argument provenance, independently
// of an enclosing overload's success. It never shares native binary signature links.
type neoscriptOperatorPlans struct {
	signature *Signature
	results   *neoscriptProvenance
}

func (c *Checker) beginNeoscriptOperatorRequest(node *ast.Node, mode CheckMode) (*Signature, func(*Signature)) {
	if c.neoscriptResolutionMode(mode) != CheckModeNormal || c.neoscript.candidate != nil && c.neoscript.candidate.mode != CheckModeNormal || c.isInferencePartiallyBlocked || len(c.flowLoopStack) != 0 {
		return nil, nil
	}
	request := c.beginNeoscriptCandidate(c.ctx, CheckModeNormal)
	cached := c.neoscript.operatorPlans[node]
	if mode&CheckModeSkipGenericFunctions != 0 && cached.signature != nil && c.isFunctionType(c.getReturnTypeOfSignature(cached.signature)) {
		cached = neoscriptOperatorPlans{}
	}
	request.pending = cached.results
	return cached.signature, func(signature *Signature) {
		valid := !c.wasCanceled && request.ctx.Err() == nil && !c.isInferencePartiallyBlocked && len(c.flowLoopStack) == 0
		if valid && signature != nil && request.pending != nil {
			if c.neoscript.operatorPlans == nil {
				c.neoscript.operatorPlans = make(map[*ast.Node]neoscriptOperatorPlans)
			}
			c.neoscript.operatorPlans[node] = neoscriptOperatorPlans{signature: signature, results: request.pending}
		}
		request.finish(valid)
	}
}

func (c *Checker) replayNeoscriptSignature(node *ast.Node, signature *Signature) {
	if c.isInferencePartiallyBlocked || c.neoscript.candidate == nil {
		return
	}
	cached := c.neoscript.signaturePlans[node]
	if cached.signature != signature {
		return
	}
	c.neoscript.candidate.pending = joinNeoscriptProvenance(c.neoscript.candidate.pending, cached.results)
}
