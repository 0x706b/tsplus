package checker

import "github.com/microsoft/TypeScript/tsc/internal/ast"

// A cached enclosing signature may bypass its arguments after an outer overload
// rejects them. Keep successful descendant provenance with that exact signature,
// independently of publication, so replay still participates in the new attempt.
type tsPlusSignaturePlans struct {
	signature *Signature
	results   *tsPlusProvenance
}

func (c *Checker) beginTsPlusSignatureRequest(node *ast.Node, mode CheckMode) func() {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return func() {}
	}
	previous := c.signatureLinks.Get(node).resolvedSignature
	blocked := c.isInferencePartiallyBlocked
	// A signature computed during loop analysis can depend on temporary flow
	// types, even when the signature link is restored to an earlier value.
	transientFlow := len(c.flowLoopStack) != 0
	request := c.beginTsPlusCandidate(c.ctx, mode)
	return func() {
		valid := !c.wasCanceled && request.ctx.Err() == nil && !blocked && !c.isInferencePartiallyBlocked && !transientFlow && len(c.flowLoopStack) == 0
		signature := c.signatureLinks.Get(node).resolvedSignature
		if valid && !c.isInferencePartiallyBlocked && request.mode == CheckModeNormal && signature != nil && signature != c.resolvingSignature && request.pending != nil {
			results := request.pending
			if c.tsPlus.signaturePlans == nil {
				c.tsPlus.signaturePlans = make(map[*ast.Node]tsPlusSignaturePlans)
			}
			c.tsPlus.signaturePlans[node] = tsPlusSignaturePlans{signature: signature, results: results}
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
type tsPlusExpressionPlans struct {
	resolvedType *Type
	results      *tsPlusProvenance
}

func (c *Checker) beginTsPlusExpressionRequest(node *ast.Node, mode CheckMode) func() {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() || mode != CheckModeNormal {
		return func() {}
	}
	previous := c.typeNodeLinks.Get(node).resolvedType
	blocked := c.isInferencePartiallyBlocked
	request := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
	if cached := c.tsPlus.expressionPlans[node]; previous != nil && cached.resolvedType == previous && !c.isInferencePartiallyBlocked {
		request.pending = joinTsPlusProvenance(request.pending, cached.results)
	}
	return func() {
		valid := !c.wasCanceled && request.ctx.Err() == nil && !blocked && !c.isInferencePartiallyBlocked
		t := c.typeNodeLinks.Get(node).resolvedType
		if valid && !c.isInferencePartiallyBlocked && request.mode == CheckModeNormal && t != nil && request.pending != nil {
			results := request.pending
			if c.tsPlus.expressionPlans == nil {
				c.tsPlus.expressionPlans = make(map[*ast.Node]tsPlusExpressionPlans)
			}
			c.tsPlus.expressionPlans[node] = tsPlusExpressionPlans{resolvedType: t, results: results}
		}
		request.finish(valid)
		if request.mode != CheckModeNormal || blocked || c.isInferencePartiallyBlocked {
			c.typeNodeLinks.Get(node).resolvedType = previous
		}
	}
}

// A completed operator selection retains its own argument provenance, independently
// of an enclosing overload's success. It never shares native binary signature links.
type tsPlusOperatorPlans struct {
	signature *Signature
	results   *tsPlusProvenance
}

func (c *Checker) beginTsPlusOperatorRequest(node *ast.Node, mode CheckMode) (*Signature, func(*Signature)) {
	if c.tsPlusResolutionMode(mode) != CheckModeNormal || c.tsPlus.candidate != nil && c.tsPlus.candidate.mode != CheckModeNormal || c.isInferencePartiallyBlocked || len(c.flowLoopStack) != 0 {
		return nil, nil
	}
	request := c.beginTsPlusCandidate(c.ctx, CheckModeNormal)
	cached := c.tsPlus.operatorPlans[node]
	if mode&CheckModeSkipGenericFunctions != 0 && cached.signature != nil && c.isFunctionType(c.getReturnTypeOfSignature(cached.signature)) {
		cached = tsPlusOperatorPlans{}
	}
	request.pending = cached.results
	return cached.signature, func(signature *Signature) {
		valid := !c.wasCanceled && request.ctx.Err() == nil && !c.isInferencePartiallyBlocked && len(c.flowLoopStack) == 0
		if valid && signature != nil && request.pending != nil {
			if c.tsPlus.operatorPlans == nil {
				c.tsPlus.operatorPlans = make(map[*ast.Node]tsPlusOperatorPlans)
			}
			c.tsPlus.operatorPlans[node] = tsPlusOperatorPlans{signature: signature, results: request.pending}
		}
		request.finish(valid)
	}
}

func (c *Checker) replayTsPlusSignature(node *ast.Node, signature *Signature) {
	if c.isInferencePartiallyBlocked || c.tsPlus.candidate == nil {
		return
	}
	cached := c.tsPlus.signaturePlans[node]
	if cached.signature != signature {
		return
	}
	c.tsPlus.candidate.pending = joinTsPlusProvenance(c.tsPlus.candidate.pending, cached.results)
}
