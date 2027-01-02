package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// The callback's Bind calls are checked during inference, before the enclosing
// Do has a resolved signature. Only an unambiguous tagged candidate opens it.
func (c *Checker) prepareNeoscriptDo(node *ast.Node, signatures []*Signature) {
	if ast.IsCallExpression(node) && len(signatures) == 1 && c.neoscriptCallMacro(node, signatures[0], "Do") {
		if c.neoscript.doCalls == nil {
			c.neoscript.doCalls = map[*ast.Node]bool{}
		}
		c.neoscript.doCalls[node] = true
	} else if c.neoscript.doCalls != nil {
		delete(c.neoscript.doCalls, node)
	}
}

func neoscriptDoStatement(call *ast.Node) (statement, binding *ast.Node) {
	parent := call.Parent
	if parent == nil {
		return nil, nil
	}
	if ast.IsVariableDeclaration(parent) && parent.Initializer() == call {
		list := parent.Parent
		if list != nil && ast.IsVariableDeclarationList(list) && list.Flags&ast.NodeFlagsConst != 0 && len(list.AsVariableDeclarationList().Declarations.Nodes) == 1 {
			return list.Parent, parent.Name()
		}
	} else if ast.IsExpressionStatement(parent) || ast.IsReturnStatement(parent) {
		return parent, nil
	}
	return nil, nil
}

func (c *Checker) neoscriptDoOwner(call *ast.Node) *ast.Node {
	statement, _ := neoscriptDoStatement(call)
	if statement == nil || statement.Parent == nil || !ast.IsBlock(statement.Parent) {
		return nil
	}
	arrow := statement.Parent.Parent
	if arrow == nil || !ast.IsArrowFunction(arrow) || arrow.Body() != statement.Parent {
		return nil
	}
	owner := arrow.Parent
	if owner != nil && ast.IsCallExpression(owner) && len(owner.Arguments()) == 1 && owner.Arguments()[0] == arrow && c.neoscript.doCalls[owner] {
		return owner
	}
	return nil
}

type neoscriptDoOperation struct {
	registration NeoscriptRegistration
	signature    *Signature
}

// Reuse the ordered fluent registry, including the flattened pipeable lane.
func (c *Checker) neoscriptDoOperations(effect *Type, name string) []neoscriptDoOperation {
	var result []neoscriptDoOperation
	seen := map[*Signature]bool{}
	for _, tag := range append(c.NeoscriptRelevantTags(effect), "global") {
		for _, registration := range c.NeoscriptRegistrations(neoscript.AnnotationFluent, tag, name) {
			signatures := c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall)
			if registration.Annotation.Kind == neoscript.AnnotationPipeable {
				signatures = c.getNeoscriptPipeableSignatures(registration)
			}
			for _, signature := range signatures {
				if seen[signature] {
					continue
				}
				seen[signature] = true
				if len(signature.TypeParameters()) == 0 || len(signature.parameters) < 2 || !c.neoscriptOperationHasArity(signature, 2) {
					continue
				}
				result = append(result, neoscriptDoOperation{registration, signature})
			}
		}
	}
	return result
}

func (c *Checker) neoscriptDoBound(effect *Type) *Type {
	for _, operation := range c.neoscriptDoOperations(effect, "map") {
		original := operation.signature
		context := c.newInferenceContext(original.TypeParameters(), original, InferenceFlagsNone, nil)
		c.inferTypes(context.inferences, effect, c.getTypeOfSymbol(original.parameters[0]), InferencePriorityNone, false)
		signature := c.getSignatureInstantiation(original, c.getInferredTypes(context), false, nil)
		if !c.isTypeAssignableTo(effect, c.getTypeOfSymbol(signature.parameters[0])) {
			continue
		}
		callbacks := c.getSignaturesOfType(c.getTypeOfSymbol(signature.parameters[1]), SignatureKindCall)
		if len(callbacks) != 0 && len(callbacks[0].parameters) == 1 && !c.hasEffectiveRestParameter(callbacks[0]) {
			return c.getTypeOfSymbol(callbacks[0].parameters[0])
		}
	}
	return nil
}

func (c *Checker) checkNeoscriptDoCall(node *ast.Node, signature *Signature, checked *Type, mode CheckMode) (resultType *Type) {
	if !ast.IsCallExpression(node) || signature.flags&SignatureFlagsIsSignatureCandidateForOverloadFailure != 0 {
		return nil
	}
	defer func() {
		if resultType == c.errorType {
			candidate := c.beginNeoscriptCandidate(c.ctx, c.neoscriptResolutionMode(mode))
			c.stageNeoscriptPlan(node, func(plan *neoscript.NodePlan) {
				plan.Evidence = []neoscript.Derivation{{Kind: neoscript.DerivationInvalid}}
			})
			candidate.finish(true)
		}
	}()
	if (c.neoscriptCallMacro(node, signature, "Bind") || c.neoscriptCallMacro(node, signature, "Do")) && ast.IsOptionalChain(node) {
		c.error(node, diagnostics.Optional_chain_Do_and_Bind_macros_are_not_supported)
		return c.errorType
	}
	if c.neoscriptCallMacro(node, signature, "Bind") {
		if c.neoscriptDoOwner(node) == nil || len(node.Arguments()) != 1 || ast.IsSpreadElement(node.Arguments()[0]) {
			c.error(node, diagnostics.A_call_to_bind_is_only_allowed_in_the_context_of_a_Do)
			return c.errorType
		}
		if bound := c.neoscriptDoBound(checked); bound != nil {
			return bound
		}
		c.error(node, diagnostics.Cannot_find_a_valid_map_extension_for_type_0, c.TypeToString(checked))
		return c.errorType
	}
	if !c.neoscriptCallMacro(node, signature, "Do") {
		return nil
	}
	if len(node.Arguments()) != 1 || !ast.IsArrowFunction(node.Arguments()[0]) || !ast.IsBlock(node.Arguments()[0].Body()) {
		c.error(node, diagnostics.The_first_argument_of_a_Do_must_be_an_arrow_function)
		return c.errorType
	}
	arrow := node.Arguments()[0]
	// Moving async/generator suspension or callback parameters into continuations
	// would change the execution environment rather than merely sequence effects.
	if len(arrow.Parameters()) != 1 || ast.GetCombinedModifierFlags(arrow)&ast.ModifierFlagsAsync != 0 {
		c.error(node, diagnostics.Do_requires_a_synchronous_arrow_with_one_Bind_parameter)
		return c.errorType
	}
	var steps []neoscript.DoStep
	var effects []*Type
	valid := c.validateNeoscriptDoBody(node, arrow)
	statements := arrow.Body().Statements()
	for i, statement := range statements {
		c.checkSourceElement(statement)
		var call *ast.Node
		if ast.IsVariableStatement(statement) {
			declarations := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes
			if len(declarations) == 1 {
				call = declarations[0].Initializer()
			}
		} else if ast.IsExpressionStatement(statement) || ast.IsReturnStatement(statement) {
			call = statement.Expression()
		}
		if call != nil && ast.IsCallExpression(call) && c.neoscriptCallMacro(call, c.getResolvedSignature(call, nil, mode), "Bind") && c.neoscriptDoOwner(call) == node && len(call.Arguments()) == 1 && !ast.IsSpreadElement(call.Arguments()[0]) {
			if ast.IsOptionalChain(call) {
				valid = false
			}
			_, binding := neoscriptDoStatement(call)
			effect := c.checkExpressionEx(call.Arguments()[0], mode)
			steps = append(steps, neoscript.DoStep{Statement: statement, Binding: binding, Call: call, Effect: call.Arguments()[0], ReturnBound: ast.IsReturnStatement(statement)})
			effects = append(effects, effect)
		}
		// A return before later statements cannot be moved past their effects. Nested
		// returns cannot acquire the effect wrapper of a straight-line continuation.
		var scan func(*ast.Node) bool
		scan = func(child *ast.Node) bool {
			if ast.IsFunctionLike(child) {
				return false
			}
			if ast.IsReturnStatement(child) && (child != statement || i != len(statements)-1) {
				c.error(child, diagnostics.Do_only_supports_a_terminal_direct_return)
				valid = false
			}
			if child.Kind == ast.KindAwaitExpression || child.Kind == ast.KindYieldExpression {
				c.error(child, diagnostics.Do_continuations_cannot_contain_await_or_yield)
				valid = false
			}
			child.ForEachChild(scan)
			return false
		}
		scan(statement)
	}
	if len(steps) == 0 {
		c.error(node, diagnostics.A_Do_block_must_contain_at_least_1_bound_value)
		return c.errorType
	}
	if !c.validateNeoscriptDoScopes(arrow, steps) {
		valid = false
	}
	if !valid {
		return c.errorType
	}
	mapOperation := c.chooseNeoscriptDoOperation(effects, "map")
	flatMapOperation := c.chooseNeoscriptDoOperation(effects, "flatMap")
	if mapOperation == nil || flatMapOperation == nil {
		name := "map"
		if mapOperation != nil {
			name = "flatMap"
		}
		c.error(node, diagnostics.Cannot_find_a_valid_0_that_can_handle_all_the_types_of_1, name, c.TypeToString(c.getUnionType(effects)))
		return c.errorType
	}
	candidate := c.beginNeoscriptCandidate(c.ctx, c.neoscriptResolutionMode(mode))
	defer func() { candidate.finish(valid) }()
	current := checked
	selections := make([]NeoscriptSelection, len(steps))
	for i := len(steps) - 1; i >= 0; i-- {
		step := &steps[i]
		if step.ReturnBound {
			current = effects[i]
			continue
		}
		operation := flatMapOperation
		if i == len(steps)-1 {
			operation = mapOperation
		}
		callback := c.newAnonymousType(nil, nil, []*Signature{c.newSignature(SignatureFlagsNone, nil, nil, nil, nil, current, nil, 0)}, nil, nil)
		args := []*ast.Node{c.createSyntheticExpression(step.Call, effects[i], false, nil), c.createSyntheticExpression(step.Call, callback, false, nil)}
		instantiated := c.instantiateNeoscriptOperation(step.Call, args, operation.signature, mode)
		if !c.isSignatureApplicable(step.Call, args, instantiated, c.assignableRelation, mode, true, nil) {
			valid = false
			return c.errorType
		}
		c.deriveNeoscriptAuto(step.Call, args, instantiated)
		step.Traces = c.currentNeoscriptResult(step.Call).Plan.Traces
		step.Operation = operation.registration.Operation
		selections[i] = NeoscriptSelection{Operation: step.Operation, Original: operation.signature, Instantiated: instantiated, Editor: instantiated, Symbol: operation.registration.Symbol}
		current = c.getReturnTypeOfSignature(instantiated)
	}
	result := c.currentNeoscriptResult(node)
	result.Selections = selections
	result.Plan.Do = steps
	candidate.set(node, result)
	return current
}

func (c *Checker) chooseNeoscriptDoOperation(effects []*Type, name string) *neoscriptDoOperation {
	for _, effect := range effects {
		for _, operation := range c.neoscriptDoOperations(effect, name) {
			parameters := operation.signature.TypeParameters()
			types := make([]*Type, len(parameters))
			for i := range types {
				types[i] = c.anyType
			}
			signature := c.getSignatureInstantiation(operation.signature, types, false, nil)
			receiver := c.getTypeOfSymbol(signature.parameters[0])
			valid := true
			for _, target := range effects {
				if !c.isTypeAssignableTo(target, receiver) {
					valid = false
					break
				}
			}
			if valid {
				return &operation
			}
		}
	}
	return nil
}

// Splitting a block into closures cannot preserve function/var hoisting or a
// first-class Bind value. Reject these rather than change their runtime scope.
func (c *Checker) validateNeoscriptDoBody(owner, arrow *ast.Node) bool {
	valid := true
	parameter := arrow.Parameters()[0]
	if !ast.IsIdentifier(parameter.Name()) || parameter.Initializer() != nil || parameter.AsParameterDeclaration().DotDotDotToken != nil {
		c.error(parameter, diagnostics.Do_requires_a_simple_Bind_parameter)
		return false
	}
	if neoscriptScopeHasDirectEval(arrow.Body()) {
		c.error(arrow, diagnostics.Do_continuations_do_not_support_direct_eval)
		valid = false
	}
	bindSymbol := c.getSymbolOfDeclaration(parameter)
	var escapes func(*ast.Node) bool
	escapes = func(node *ast.Node) bool {
		// Resolving unrelated identifiers can force contextual checks while the
		// surrounding Do is still being inferred. Compare symbols only for names
		// that could refer to the Bind parameter.
		if ast.IsIdentifier(node) && node.Text() == parameter.Name().Text() && c.neoscriptDoReferenceSymbol(node) == bindSymbol {
			parent := node.Parent
			if parent == nil || !ast.IsCallExpression(parent) || parent.Expression() != node || c.neoscriptDoOwner(parent) != owner {
				c.error(node, diagnostics.Bind_cannot_escape_its_direct_Do_statement)
				valid = false
			}
		}
		node.ForEachChild(escapes)
		return false
	}
	escapes(arrow.Body())
	var hoisting func(*ast.Node) bool
	hoisting = func(node *ast.Node) bool {
		if ast.IsFunctionDeclaration(node) {
			c.error(node, diagnostics.Do_continuations_do_not_support_hoisted_function_declarations)
			valid = false
			return false
		}
		if ast.IsFunctionLike(node) {
			return false
		}
		if ast.IsVariableDeclarationList(node) && node.Flags&ast.NodeFlagsBlockScoped == 0 {
			c.error(node, diagnostics.Do_continuations_do_not_support_var_declarations)
			valid = false
		}
		node.ForEachChild(hoisting)
		return false
	}
	hoisting(arrow.Body())
	return valid
}

func (c *Checker) neoscriptDoReferenceSymbol(node *ast.Node) *ast.Symbol {
	if node.Parent != nil && ast.IsShorthandPropertyAssignment(node.Parent) {
		return c.GetShorthandAssignmentValueSymbol(node.Parent)
	}
	return c.getSymbolAtLocation(node, true)
}

func (c *Checker) validateNeoscriptDoScopes(arrow *ast.Node, steps []neoscript.DoStep) bool {
	boundaries := map[*ast.Node]bool{}
	bindings := map[*ast.Node]*ast.Node{}
	var lastSplit *ast.Node
	for _, step := range steps {
		boundaries[step.Statement] = true
		bindings[step.Statement] = step.Binding
		if !step.ReturnBound {
			lastSplit = step.Statement
		}
	}
	valid := true
	declarations := map[*ast.Symbol]int{}
	segment := 0
	for _, statement := range arrow.Body().Statements() {
		// Only resources declared directly in the Do body stay in scope until its end.
		if statement == lastSplit {
			lastSplit = nil
		}
		if lastSplit != nil && ast.IsVariableStatement(statement) {
			list := statement.AsVariableStatement().DeclarationList
			if list.Flags&ast.NodeFlagsUsing != 0 {
				for _, decl := range list.AsVariableDeclarationList().Declarations.Nodes {
					c.error(decl, diagnostics.A_using_declaration_cannot_span_a_Bind_continuation)
					valid = false
				}
			}
		}
		declarationSegment := segment
		if boundaries[statement] {
			declarationSegment++
		}
		var collect func(*ast.Node) bool
		collect = func(node *ast.Node) bool {
			if ast.IsFunctionLike(node) {
				return false
			}
			if (ast.IsVariableDeclaration(node) || ast.IsBindingElement(node) || ast.IsClassDeclaration(node)) && node.Name() != nil && ast.IsIdentifier(node.Name()) {
				declarations[c.getSymbolOfDeclaration(node)] = declarationSegment
			}
			node.ForEachChild(collect)
			return false
		}
		collect(statement)
		if boundaries[statement] {
			segment++
		}
	}
	segment = 0
	for _, statement := range arrow.Body().Statements() {
		var check func(*ast.Node) bool
		check = func(node *ast.Node) bool {
			// Binding-pattern defaults run inside the new continuation, not
			// while its effect argument is being constructed.
			if node == bindings[statement] {
				segment++
				defer func() { segment-- }()
			}
			if ast.IsIdentifier(node) && !ast.IsDeclarationName(node) {
				if declared, ok := declarations[c.neoscriptDoReferenceSymbol(node)]; ok && declared > segment {
					c.error(node, diagnostics.Do_cannot_capture_a_later_declaration_across_a_Bind_continuation)
					valid = false
				}
			}
			node.ForEachChild(check)
			return false
		}
		check(statement)
		if boundaries[statement] {
			segment++
		}
	}
	return valid
}
