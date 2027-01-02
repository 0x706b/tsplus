package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
)

// Indexers and operators use ordinary data-first signatures. Pipeable signatures
// enter this same lane after the shared pipeable adapter has flattened them.
func (c *Checker) neoscriptOperationSignatures(registration NeoscriptRegistration) []*Signature {
	if registration.Annotation.Kind == neoscript.AnnotationPipeableOperator || registration.Annotation.Kind == neoscript.AnnotationPipeableIndexer {
		return c.getNeoscriptPipeableSignatures(registration)
	}
	return c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
}

func (c *Checker) instantiateNeoscriptOperation(node *ast.Node, args []*ast.Node, original *Signature, mode CheckMode) *Signature {
	if len(original.TypeParameters()) == 0 {
		return original
	}
	context := c.newInferenceContext(original.TypeParameters(), original, InferenceFlagsNone, nil)
	types := c.inferTypeArguments(node, original, args, mode, context)
	return c.getSignatureInstantiation(original, types, false, context.inferredTypeParameters)
}

func (c *Checker) neoscriptOperationHasArity(signature *Signature, count int) bool {
	return c.getMinArgumentCount(signature) <= count && (c.hasEffectiveRestParameter(signature) || c.getParameterCount(signature) >= count)
}

func (c *Checker) selectNeoscriptOperation(node *ast.Node, registration NeoscriptRegistration, original, signature *Signature, receiver *ast.Node, mode CheckMode) {
	if c.isInferencePartiallyBlocked {
		return
	}
	operation := registration.Operation
	operation.Receiver = receiver
	if curried := c.neoscript.pipeable.originals[original]; curried != nil {
		original = curried
	}
	candidate := c.beginNeoscriptCandidate(c.ctx, c.neoscriptResolutionMode(mode))
	result := c.currentNeoscriptResult(node)
	result.Selections = []NeoscriptSelection{{Operation: operation, Original: original, Instantiated: signature, Editor: signature, Symbol: registration.Symbol}}
	result.Plan.Operations = []neoscript.Operation{operation}
	candidate.set(node, result)
	c.selectNeoscriptMacro(node, signature, mode)
	candidate.finish(true)
}

func (c *Checker) checkNeoscriptIndexer(node *ast.Node, receiverType *Type, mode CheckMode) *Type {
	if c.neoscript.index == nil || c.neoscript.index.Empty() {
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
	for _, tag := range c.NeoscriptRelevantTags(receiverType) {
		entries := c.NeoscriptRegistrations(neoscript.AnnotationIndexer, tag, "")
		if len(entries) == 0 {
			continue
		}
		// Only the first selected slot and its first signature are probed. A failed
		// check resumes native indexing, never another extension slot.
		registration := entries[0]
		signatures := c.neoscriptOperationSignatures(registration)
		if len(signatures) == 0 {
			return nil
		}
		original := signatures[0]
		if !c.neoscriptOperationHasArity(original, 2) {
			return nil
		}
		args := []*ast.Node{node.Expression(), node.AsElementAccessExpression().ArgumentExpression}
		candidate := c.beginNeoscriptCandidate(c.ctx, c.neoscriptResolutionMode(mode))
		signature := c.instantiateNeoscriptOperation(node, args, original, mode|CheckModeSkipContextSensitive)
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
		signature = c.instantiateNeoscriptOperation(node, args, original, mode)
		if !c.isSignatureApplicable(node, args, signature, c.assignableRelation, mode, false, nil) {
			candidate.finish(false)
			return nil
		}
		c.deriveNeoscriptAuto(node, args, signature)
		c.selectNeoscriptOperation(node, registration, original, signature, node.Expression(), mode)
		candidate.finish(true)
		return c.getReturnTypeOfSignature(signature)
	}
	return nil
}

func neoscriptBinaryOperator(kind ast.Kind) bool {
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

func (c *Checker) checkNeoscriptBinary(node *ast.Node, mode CheckMode) (result, leftType, rightType *Type) {
	operator := node.AsBinaryExpression().OperatorToken.Kind
	if c.neoscript.index == nil || !neoscriptBinaryOperator(operator) || !c.neoscript.index.HasOperator(scanner.TokenToString(operator)) {
		return nil, nil, nil
	}
	if c.neoscript.resolvingOperators == nil {
		c.neoscript.resolvingOperators = make(map[*ast.Node]bool)
	}
	if c.neoscript.resolvingOperators[node] {
		return nil, nil, nil
	}
	c.neoscript.resolvingOperators[node] = true
	defer delete(c.neoscript.resolvingOperators, node)
	c.checkNotCanceled()
	var resolved *Signature
	cached, finish := c.beginNeoscriptOperatorRequest(node, mode)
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
	leftType = c.checkNeoscriptOperatorOperand(binary.Left, operandMode)
	seen := make(map[*Signature]bool)
	var last *Signature
	for i := range 2 {
		operandType := leftType
		if i == 1 {
			rightType = c.checkNeoscriptOperatorOperand(binary.Right, operandMode)
			operandType = rightType
		}
		for _, tag := range c.NeoscriptRelevantTags(operandType) {
			for _, registration := range c.NeoscriptRegistrations(neoscript.AnnotationOperator, tag, scanner.TokenToString(binary.OperatorToken.Kind)) {
				for _, original := range c.neoscriptOperationSignatures(registration) {
					if seen[original] {
						continue
					}
					seen[original] = true
					candidate := c.beginNeoscriptCandidate(c.ctx, c.neoscriptResolutionMode(mode))
					signature := c.instantiateNeoscriptOperation(node, args, original, operandMode|CheckModeSkipContextSensitive)
					last = signature
					if !c.neoscriptOperationHasArity(signature, 2) || !c.isSignatureApplicable(node, args, signature, c.assignableRelation, operandMode|CheckModeSkipContextSensitive, false, nil) {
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
					signature = c.instantiateNeoscriptOperation(node, args, original, argumentMode)
					last = signature
					if !c.isSignatureApplicable(node, args, signature, c.assignableRelation, argumentMode, false, nil) {
						candidate.finish(false)
						continue
					}
					c.deriveNeoscriptAuto(node, args, signature)
					c.selectNeoscriptOperation(node, registration, original, signature, binary.Left, mode)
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
		if !c.neoscriptOperationHasArity(last, 2) {
			c.error(node, diagnostics.Operator_extensions_must_accept_both_operands)
		} else {
			// Recovery reports diagnostics without publishing conversions from the
			// failed candidate, including conversions of an earlier valid operand.
			recovery := c.beginNeoscriptCandidate(c.ctx, c.neoscriptResolutionMode(mode))
			defer recovery.finish(false)
			c.isSignatureApplicable(node, args, last, c.assignableRelation, operandMode, true, nil)
		}
		return c.errorType, nil, nil
	}
	// A nil operand asks native fallback to complete a deferred contextual check.
	// Inferential checks must also replay their effects (such as marking skipped
	// generic functions for higher-order inference), not merely reuse their types.
	if mode&CheckModeInferential != 0 || mode&CheckModeSkipContextSensitive == 0 && c.neoscriptOperatorOperandNeedsContext(binary.Left) {
		leftType = nil
	}
	if mode&CheckModeInferential != 0 || mode&CheckModeSkipContextSensitive == 0 && c.neoscriptOperatorOperandNeedsContext(binary.Right) {
		rightType = nil
	}
	return nil, leftType, rightType
}

func (c *Checker) checkNeoscriptOperatorOperand(node *ast.Node, mode CheckMode) *Type {
	if mode&CheckModeSkipContextSensitive == 0 && c.neoscriptOperatorOperandNeedsContext(node) {
		mode |= CheckModeSkipContextSensitive
	}
	return c.checkExpressionEx(node, mode)
}

// neoscriptOperatorOperandNeedsContext classifies syntax, not types. Logical
// operators can forward an enclosing operand context, including && (which is
// not context-sensitive for ordinary overload inference). Calls and arithmetic
// binaries check their arguments under their own contexts; they do not forward
// an operand context to nested callbacks. Containers must use this same predicate
// recursively so forwarding expressions nested inside them remain deferred.
func (c *Checker) neoscriptOperatorOperandNeedsContext(node *ast.Node) bool {
	if sensitive, ok := c.neoscript.operatorOperandContext[node]; ok {
		return sensitive
	}
	var sensitive bool
	switch node.Kind {
	case ast.KindBinaryExpression:
		binary := node.AsBinaryExpression()
		if ast.IsLogicalOrCoalescingBinaryOperator(binary.OperatorToken.Kind) {
			sensitive = c.neoscriptOperatorOperandNeedsContext(binary.Left) || c.neoscriptOperatorOperandNeedsContext(binary.Right)
		} else if binary.OperatorToken.Kind == ast.KindCommaToken {
			sensitive = c.neoscriptOperatorOperandNeedsContext(binary.Right)
		}
	case ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindMethodDeclaration, ast.KindFunctionDeclaration:
		sensitive = true
	case ast.KindObjectLiteralExpression, ast.KindJsxAttributes:
		sensitive = core.Some(node.Properties(), c.neoscriptOperatorOperandNeedsContext)
		if node.Kind == ast.KindJsxAttributes && ast.IsJsxOpeningElement(node.Parent) {
			sensitive = sensitive || core.Some(node.Parent.Parent.Children().Nodes, c.neoscriptOperatorOperandNeedsContext)
		}
	case ast.KindArrayLiteralExpression:
		sensitive = core.Some(node.Elements(), c.neoscriptOperatorOperandNeedsContext)
	case ast.KindPropertyAssignment, ast.KindJsxAttribute:
		sensitive = node.Initializer() != nil && c.neoscriptOperatorOperandNeedsContext(node.Initializer())
	case ast.KindYieldExpression, ast.KindJsxExpression, ast.KindSpreadAssignment, ast.KindSpreadElement:
		sensitive = node.Expression() != nil && c.neoscriptOperatorOperandNeedsContext(node.Expression())
	case ast.KindAsExpression, ast.KindTypeAssertionExpression:
		sensitive = ast.IsConstAssertion(node) && c.neoscriptOperatorOperandNeedsContext(node.Expression())
	case ast.KindParenthesizedExpression:
		sensitive = c.neoscriptOperatorOperandNeedsContext(node.Expression())
	case ast.KindConditionalExpression:
		sensitive = c.neoscriptOperatorOperandNeedsContext(node.AsConditionalExpression().WhenTrue) || c.neoscriptOperatorOperandNeedsContext(node.AsConditionalExpression().WhenFalse)
	default:
		sensitive = c.isContextSensitive(node)
	}
	c.neoscript.operatorOperandContext[node] = sensitive
	return sensitive
}
