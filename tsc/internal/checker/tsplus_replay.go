package checker

import "github.com/microsoft/TypeScript/tsc/internal/ast"

// A cached enclosing signature may bypass its arguments after an outer overload
// rejects them. Keep successful descendant provenance with that exact signature,
// independently of publication, so replay still participates in the new attempt.
type tsPlusSignaturePlans struct {
	signature *Signature
	results   map[*ast.Node]TsPlusResult
}

func (c *Checker) beginTsPlusSignatureRequest(node *ast.Node, mode CheckMode) func() {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return func() {}
	}
	previous := c.signatureLinks.Get(node).resolvedSignature
	request := c.beginTsPlusCandidate(c.ctx, mode)
	return func() {
		valid := !c.wasCanceled && request.ctx.Err() == nil
		signature := c.signatureLinks.Get(node).resolvedSignature
		if valid && !c.isInferencePartiallyBlocked && request.mode == CheckModeNormal && signature != nil && signature != c.resolvingSignature && len(request.pending) != 0 {
			results := make(map[*ast.Node]TsPlusResult, len(request.pending))
			for node, result := range request.pending {
				results[node] = result.clone()
			}
			if c.tsPlus.signaturePlans == nil {
				c.tsPlus.signaturePlans = make(map[*ast.Node]tsPlusSignaturePlans)
			}
			c.tsPlus.signaturePlans[node] = tsPlusSignaturePlans{signature: signature, results: results}
		}
		request.finish(valid)
		// Probe rollback must include descendant call caches, not just the
		// requested call and its ancestors. Otherwise normal checking can skip
		// arguments whose successful selections were deliberately not published.
		if request.mode != CheckModeNormal || c.isInferencePartiallyBlocked {
			c.signatureLinks.Get(node).resolvedSignature = previous
		}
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
	for node, result := range cached.results {
		c.tsPlus.candidate.set(node, result)
	}
}
