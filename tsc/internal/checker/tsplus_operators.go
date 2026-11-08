package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// Indexers and operators use ordinary data-first signatures. Pipeable signatures
// enter this same lane after the shared pipeable adapter has flattened them.
func (c *Checker) tsPlusOperationSignatures(registration TsPlusRegistration) []*Signature {
	if registration.Annotation.Kind == tsplus.AnnotationPipeableOperator || registration.Annotation.Kind == tsplus.AnnotationPipeableIndexer {
		return c.getTsPlusPipeableSignatures(registration)
	}
	return c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
}

func (c *Checker) instantiateTsPlusOperation(node *ast.Node, args []*ast.Node, original *Signature, mode CheckMode) *Signature {
	if len(original.TypeParameters()) == 0 {
		return original
	}
	context := c.newInferenceContext(original.TypeParameters(), original, InferenceFlagsNone, nil)
	types := c.inferTypeArguments(node, original, args, mode, context)
	return c.getSignatureInstantiation(original, types, false, context.inferredTypeParameters)
}

func (c *Checker) tsPlusOperationHasArity(signature *Signature, count int) bool {
	return c.getMinArgumentCount(signature) <= count && (c.hasEffectiveRestParameter(signature) || c.getParameterCount(signature) >= count)
}

func (c *Checker) selectTsPlusOperation(node *ast.Node, registration TsPlusRegistration, original, signature *Signature, receiver *ast.Node, mode CheckMode) {
	if c.isInferencePartiallyBlocked {
		return
	}
	operation := registration.Operation
	operation.Receiver = receiver
	if curried := c.tsPlus.pipeable.originals[original]; curried != nil {
		original = curried
	}
	candidate := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
	result := c.currentTsPlusResult(node)
	result.Selections = []TsPlusSelection{{Operation: operation, Original: original, Instantiated: signature, Editor: signature, Symbol: registration.Symbol}}
	result.Plan.Operations = []tsplus.Operation{operation}
	candidate.set(node, result)
	c.selectTsPlusMacro(node, signature, mode)
	candidate.finish(true)
}

func (c *Checker) checkTsPlusIndexer(node *ast.Node, receiverType *Type, mode CheckMode) *Type {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return nil
	}
	isTarget := getAssignmentTargetKind(node) != AssignmentKindNone || isDeleteTarget(node)
	if isTarget {
		indexType := c.checkExpressionEx(node.AsElementAccessExpression().ArgumentExpression, mode)
		// A native reference stays native even when reads prefer an extension.
		// Leave readonly and value-assignability diagnostics to ordinary checking.
		if c.getIndexedAccessTypeOrUndefined(receiverType, indexType, AccessFlagsWriting, nil, nil) != nil {
			return nil
		}
	}
	for _, tag := range c.TsPlusRelevantTags(receiverType) {
		entries := c.TsPlusRegistrations(tsplus.AnnotationIndexer, tag, "")
		if len(entries) == 0 {
			continue
		}
		// Only the first selected slot and its first signature are probed. A failed
		// check resumes native indexing, never another extension slot.
		registration := entries[0]
		signatures := c.tsPlusOperationSignatures(registration)
		if len(signatures) == 0 {
			return nil
		}
		original := signatures[0]
		if !c.tsPlusOperationHasArity(original, 2) {
			return nil
		}
		args := []*ast.Node{node.Expression(), node.AsElementAccessExpression().ArgumentExpression}
		candidate := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
		signature := c.instantiateTsPlusOperation(node, args, original, mode|CheckModeSkipContextSensitive)
		if !c.isSignatureApplicable(node, args, signature, c.assignableRelation, mode|CheckModeSkipContextSensitive, false, nil) {
			candidate.finish(false)
			return nil
		}
		if ast.IsOptionalChain(node) {
			c.error(node, diagnostics.Optional_chain_index_extensions_are_not_supported)
			candidate.finish(false)
			return c.errorType
		}
		if isTarget {
			c.error(node, diagnostics.Index_extensions_cannot_be_assignment_update_or_delete_targets)
			candidate.finish(false)
			return c.errorType
		}
		signature = c.instantiateTsPlusOperation(node, args, original, mode)
		if !c.isSignatureApplicable(node, args, signature, c.assignableRelation, mode, false, nil) {
			candidate.finish(false)
			return nil
		}
		c.deriveTsPlusAuto(node, args, signature)
		c.selectTsPlusOperation(node, registration, original, signature, node.Expression(), mode)
		candidate.finish(true)
		return c.getReturnTypeOfSignature(signature)
	}
	return nil
}

func tsPlusBinaryOperator(kind ast.Kind) bool {
	switch kind {
	case ast.KindPlusToken, ast.KindMinusToken, ast.KindAsteriskToken, ast.KindAsteriskAsteriskToken,
		ast.KindSlashToken, ast.KindPercentToken, ast.KindLessThanToken, ast.KindLessThanEqualsToken,
		ast.KindGreaterThanToken, ast.KindGreaterThanEqualsToken, ast.KindEqualsEqualsToken,
		ast.KindEqualsEqualsEqualsToken, ast.KindExclamationEqualsToken, ast.KindExclamationEqualsEqualsToken,
		ast.KindLessThanLessThanToken, ast.KindGreaterThanGreaterThanToken, ast.KindGreaterThanGreaterThanGreaterThanToken,
		ast.KindAmpersandToken, ast.KindBarToken, ast.KindCaretToken, ast.KindAmpersandAmpersandToken,
		ast.KindBarBarToken, ast.KindQuestionQuestionToken:
		return true
	}
	return false
}

func (c *Checker) checkTsPlusBinary(node *ast.Node, mode CheckMode) (result, leftType, rightType *Type) {
	operator := node.AsBinaryExpression().OperatorToken.Kind
	if c.tsPlus.index == nil || !tsPlusBinaryOperator(operator) || !c.tsPlus.index.HasOperator(scanner.TokenToString(operator)) {
		return nil, nil, nil
	}
	if c.tsPlus.resolvingOperators == nil {
		c.tsPlus.resolvingOperators = make(map[*ast.Node]bool)
	}
	if c.tsPlus.resolvingOperators[node] {
		return nil, nil, nil
	}
	c.tsPlus.resolvingOperators[node] = true
	defer delete(c.tsPlus.resolvingOperators, node)
	c.checkNotCanceled()
	var resolved *Signature
	cached, finish := c.beginTsPlusOperatorRequest(node, mode)
	if finish != nil {
		defer func() { finish(resolved) }()
	}
	if cached != nil {
		resolved = cached
		return c.getReturnTypeOfSignature(cached), nil, nil
	}
	binary := node.AsBinaryExpression()
	args := []*ast.Node{binary.Left, binary.Right}
	// Contextual and inferential modes belong to the enclosing expression.
	// Operand checks below supply their own contextual type and inference context.
	operandMode := mode &^ (CheckModeContextual | CheckModeInferential)
	// Only context-sensitive operands need a deferred check. Check independent
	// operands in their final mode so native binary prefixes are traversed once,
	// while callbacks still wait for the selected signature's contextual type.
	leftType = c.checkTsPlusOperatorOperand(binary.Left, operandMode)
	seen := make(map[*Signature]bool)
	var last *Signature
	for i := range 2 {
		operandType := leftType
		if i == 1 {
			rightType = c.checkTsPlusOperatorOperand(binary.Right, operandMode)
			operandType = rightType
		}
		for _, tag := range c.TsPlusRelevantTags(operandType) {
			for _, registration := range c.TsPlusRegistrations(tsplus.AnnotationOperator, tag, scanner.TokenToString(binary.OperatorToken.Kind)) {
				for _, original := range c.tsPlusOperationSignatures(registration) {
					if seen[original] {
						continue
					}
					seen[original] = true
					candidate := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
					signature := c.instantiateTsPlusOperation(node, args, original, operandMode|CheckModeSkipContextSensitive)
					last = signature
					if !c.tsPlusOperationHasArity(signature, 2) || !c.isSignatureApplicable(node, args, signature, c.assignableRelation, operandMode|CheckModeSkipContextSensitive, false, nil) {
						candidate.finish(false)
						continue
					}
					// A retained winner must include complete argument checks, just as
					// ordinary call resolution does, even during operand discovery.
					argumentMode := operandMode
					complete := finish != nil && (mode&CheckModeSkipGenericFunctions == 0 || !c.isGenericFunctionReturningFunction(original))
					if complete {
						argumentMode = CheckModeNormal
					}
					signature = c.instantiateTsPlusOperation(node, args, original, argumentMode)
					last = signature
					if !c.isSignatureApplicable(node, args, signature, c.assignableRelation, argumentMode, false, nil) {
						candidate.finish(false)
						continue
					}
					c.deriveTsPlusAuto(node, args, signature)
					c.selectTsPlusOperation(node, registration, original, signature, binary.Left, mode)
					candidate.finish(true)
					result = c.getReturnTypeOfSignature(signature)
					if complete && result != c.errorType && result != c.silentNeverType {
						resolved = signature
					}
					return result, nil, nil
				}
			}
		}
	}
	if last != nil {
		if !c.tsPlusOperationHasArity(last, 2) {
			c.error(node, diagnostics.Operator_extensions_must_accept_both_operands)
		} else {
			// Recovery reports diagnostics without publishing conversions from the
			// failed candidate, including conversions of an earlier valid operand.
			recovery := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
			defer recovery.finish(false)
			c.isSignatureApplicable(node, args, last, c.assignableRelation, operandMode, true, nil)
		}
		return c.errorType, nil, nil
	}
	// A nil operand asks native fallback to complete a deferred contextual check.
	// Inferential checks must also replay their effects (such as marking skipped
	// generic functions for higher-order inference), not merely reuse their types.
	if mode&CheckModeInferential != 0 || mode&CheckModeSkipContextSensitive == 0 && c.tsPlusOperatorOperandNeedsContext(binary.Left) {
		leftType = nil
	}
	if mode&CheckModeInferential != 0 || mode&CheckModeSkipContextSensitive == 0 && c.tsPlusOperatorOperandNeedsContext(binary.Right) {
		rightType = nil
	}
	return nil, leftType, rightType
}

func (c *Checker) checkTsPlusOperatorOperand(node *ast.Node, mode CheckMode) *Type {
	if mode&CheckModeSkipContextSensitive == 0 && c.tsPlusOperatorOperandNeedsContext(node) {
		mode |= CheckModeSkipContextSensitive
	}
	return c.checkExpressionEx(node, mode)
}

// tsPlusOperatorOperandNeedsContext classifies syntax, not types. Logical
// operators can forward an enclosing operand context, including && (which is
// not context-sensitive for ordinary overload inference). Calls and arithmetic
// binaries check their arguments under their own contexts; they do not forward
// an operand context to nested callbacks. Containers must use this same predicate
// recursively so forwarding expressions nested inside them remain deferred.
func (c *Checker) tsPlusOperatorOperandNeedsContext(node *ast.Node) bool {
	if sensitive, ok := c.tsPlus.operatorOperandContext[node]; ok {
		return sensitive
	}
	var sensitive bool
	switch node.Kind {
	case ast.KindBinaryExpression:
		binary := node.AsBinaryExpression()
		if ast.IsLogicalOrCoalescingBinaryOperator(binary.OperatorToken.Kind) {
			sensitive = c.tsPlusOperatorOperandNeedsContext(binary.Left) || c.tsPlusOperatorOperandNeedsContext(binary.Right)
		} else if binary.OperatorToken.Kind == ast.KindCommaToken {
			sensitive = c.tsPlusOperatorOperandNeedsContext(binary.Right)
		}
	case ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindMethodDeclaration, ast.KindFunctionDeclaration:
		sensitive = true
	case ast.KindObjectLiteralExpression, ast.KindJsxAttributes:
		sensitive = core.Some(node.Properties(), c.tsPlusOperatorOperandNeedsContext)
		if node.Kind == ast.KindJsxAttributes && ast.IsJsxOpeningElement(node.Parent) {
			sensitive = sensitive || core.Some(node.Parent.Parent.Children().Nodes, c.tsPlusOperatorOperandNeedsContext)
		}
	case ast.KindArrayLiteralExpression:
		sensitive = core.Some(node.Elements(), c.tsPlusOperatorOperandNeedsContext)
	case ast.KindPropertyAssignment, ast.KindJsxAttribute:
		sensitive = node.Initializer() != nil && c.tsPlusOperatorOperandNeedsContext(node.Initializer())
	case ast.KindYieldExpression, ast.KindJsxExpression, ast.KindSpreadAssignment, ast.KindSpreadElement:
		sensitive = node.Expression() != nil && c.tsPlusOperatorOperandNeedsContext(node.Expression())
	case ast.KindAsExpression, ast.KindTypeAssertionExpression:
		sensitive = ast.IsConstAssertion(node) && c.tsPlusOperatorOperandNeedsContext(node.Expression())
	case ast.KindParenthesizedExpression:
		sensitive = c.tsPlusOperatorOperandNeedsContext(node.Expression())
	case ast.KindConditionalExpression:
		sensitive = c.tsPlusOperatorOperandNeedsContext(node.AsConditionalExpression().WhenTrue) || c.tsPlusOperatorOperandNeedsContext(node.AsConditionalExpression().WhenFalse)
	default:
		sensitive = c.isContextSensitive(node)
	}
	c.tsPlus.operatorOperandContext[node] = sensitive
	return sensitive
}
