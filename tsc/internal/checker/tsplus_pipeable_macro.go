package checker

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// Generated signatures retain their data-first origin without replacing bound
// symbols or mutating parsed declarations (which may be shared by checkers).
func (c *Checker) generateTsPlusPipeable(node *ast.Node, signature *Signature, mode CheckMode) *Type {
	if !ast.IsCallExpression(node) || !c.tsPlusCallMacro(node, signature, "pipeable") || signature.flags&SignatureFlagsIsSignatureCandidateForOverloadFailure != 0 {
		return nil
	}
	candidate := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
	defer candidate.finish(true)
	invalid := func(message *diagnostics.Message) *Type {
		c.stageTsPlusDiagnostic(node, NewDiagnosticForNode(node, message))
		c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) { plan.Evidence = []tsplus.Derivation{{Kind: tsplus.DerivationInvalid}} })
		return c.errorType
	}
	if ast.IsOptionalChain(node) {
		return invalid(diagnostics.Pipeable_Colon_optional_calls_are_not_supported)
	}
	declaration := node.Parent
	if !ast.IsVariableDeclaration(declaration) || declaration.Initializer() != node {
		c.stageTsPlusDiagnostic(node, NewDiagnosticForNode(node, diagnostics.Pipeable_macro_is_only_allowed_in_variable_declarations))
		c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) { plan.Evidence = []tsplus.Derivation{{Kind: tsplus.DerivationInvalid}} })
		return c.errorType
	}
	if !ast.IsIdentifier(declaration.Name()) {
		return invalid(diagnostics.Pipeable_Colon_requires_an_identifier_variable_initializer)
	}
	if len(declaration.Parent.AsVariableDeclarationList().Declarations.Nodes) != 1 {
		return invalid(diagnostics.Pipeable_Colon_requires_a_single_variable_declaration_per_statement)
	}
	if len(node.Arguments()) != 1 || ast.IsSpreadElement(node.Arguments()[0]) {
		return invalid(diagnostics.Pipeable_Colon_requires_one_non_spread_data_first_function)
	}
	argument := node.Arguments()[0]
	signatures := c.getSignaturesOfType(c.checkExpression(argument), SignatureKindCall)
	if len(signatures) != 1 {
		return invalid(diagnostics.Pipeable_Colon_requires_one_data_first_signature)
	}
	original := signatures[0]
	if original.declaration == nil || len(original.parameters) == 0 || original.ThisParameter() != nil {
		return invalid(diagnostics.Pipeable_Colon_requires_a_discoverable_function_with_a_self_parameter_and_no_explicit_this)
	}
	if original.HasRestParameter() {
		return invalid(diagnostics.Pipeable_Colon_rest_parameters_are_not_supported)
	}
	if c.getTypePredicateOfSignature(original) != nil {
		return invalid(diagnostics.Pipeable_Colon_type_predicates_are_not_supported)
	}
	// Partition by non-self parameter syntax, not return usage. Resolve identifier
	// symbols rather than matching text, so nested/shadowed type parameters do not
	// accidentally migrate to the outer function.
	typeParameters := original.TypeParameters()
	outerSet := map[*ast.Symbol]bool{}
	available := map[*ast.Symbol]bool{}
	for _, parameter := range typeParameters {
		available[parameter.symbol] = true
	}
	var scan func(*ast.Node) bool
	scan = func(n *ast.Node) bool {
		if ast.IsIdentifier(n) {
			symbol := c.getSymbolAtLocation(n, true)
			if available[symbol] {
				outerSet[symbol] = true
			}
		}
		n.ForEachChild(scan)
		return false
	}
	for _, parameter := range original.parameters[1:] {
		if d := parameter.ValueDeclaration(); d != nil && d.Type() != nil {
			scan(d.Type())
		}
	}
	for {
		count := len(outerSet)
		for _, parameter := range typeParameters {
			if outerSet[parameter.symbol] {
				for _, d := range parameter.symbol.Declarations() {
					scan(d)
				}
			}
		}
		if count == len(outerSet) {
			break
		}
	}
	var outerParameters, innerParameters []*Type
	for _, parameter := range typeParameters {
		if outerSet[parameter.symbol] {
			outerParameters = append(outerParameters, parameter)
		} else {
			innerParameters = append(innerParameters, parameter)
		}
	}
	inner := c.newSignature(original.flags&SignatureFlagsHasLiteralTypes, nil, innerParameters, nil, original.parameters[:1], c.getReturnTypeOfSignature(original), c.noTypePredicate, min(1, int(original.minArgumentCount)))
	// The inner callable closes over outer type parameters. Give its anonymous
	// type a checker-local declaration and explicit dependency list so ordinary
	// anonymous-type instantiation applies the outer call's inference mapper.
	innerDeclaration := c.factory.NewTypeLiteralNode(c.factory.NewNodeList(nil))
	innerSymbol := c.newSymbol(ast.SymbolFlagsTypeLiteral, ast.InternalSymbolNameType)
	innerSymbol.SetDeclarations([]*ast.Node{innerDeclaration})
	c.typeNodeLinks.Get(innerDeclaration).setOuterTypeParameters(c, outerParameters)
	innerType := c.newAnonymousType(innerSymbol, nil, []*Signature{inner}, nil, nil)
	outer := c.newSignature(original.flags&SignatureFlagsHasLiteralTypes, nil, outerParameters, nil, original.parameters[1:], innerType, c.noTypePredicate, max(0, int(original.minArgumentCount)-1))
	generation := tsplus.PipeableGeneration{DataFirst: argument}
	for _, parameter := range original.parameters {
		generation.Parameters = append(generation.Parameters, parameter.ValueDeclaration())
	}
	// Only fluent annotations on the actual backing declaration generate public
	// pipeable metadata. Equal-spelled unrelated functions never opt in.
	backingDeclaration := original.declaration
	if (ast.IsArrowFunction(backingDeclaration) || ast.IsFunctionExpression(backingDeclaration)) && ast.IsVariableDeclaration(backingDeclaration.Parent) {
		backingDeclaration = backingDeclaration.Parent
	}
	var backingSymbol *ast.Symbol
	if ast.IsIdentifier(argument) || ast.IsPropertyAccessExpression(argument) || ast.IsElementAccessExpression(argument) {
		backingSymbol = c.getSymbolAtLocation(argument, true)
		if backingSymbol != nil && backingSymbol.Flags()&ast.SymbolFlagsAlias != 0 {
			backingSymbol = c.resolveAlias(backingSymbol)
		}
	}
	for _, a := range c.tsPlus.annotations[backingDeclaration] {
		if a.Kind != tsplus.AnnotationFluent || backingSymbol == nil || backingSymbol.ValueDeclaration() != backingDeclaration {
			continue
		}
		a.Kind = tsplus.AnnotationPipeable
		a.Declaration = declaration
		a.VariableStatement = nil
		a.Payload = "pipeable" + strings.TrimPrefix(a.Payload, "fluent")
		a.ID.Origin = tsplus.OriginExternal // generated semantic metadata must be printed
		a.ID.File.Source = ast.GetSourceFileOfNode(declaration)
		a.Location = ""
		generation.Annotations = append(generation.Annotations, a)
	}
	c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) { plan.Pipeable = &generation })
	if len(generation.Annotations) != 0 && ast.IsIdentifier(argument) {
		if operation, ok := c.tsPlusPipeableBacking(backingDeclaration, original); ok {
			if c.tsPlus.pipeable.generated == nil {
				c.tsPlus.pipeable.generated = map[*Signature]tsplus.Operation{}
			}
			c.tsPlus.pipeable.generated[outer] = operation
		}
	}
	return c.newAnonymousType(nil, nil, []*Signature{outer}, nil, nil)
}

func (c *Checker) tsPlusPipeableBacking(declaration *ast.Node, dataFirst *Signature) (tsplus.Operation, bool) {
	for _, registration := range c.tsPlus.registry.defining {
		if registration.Annotation.Kind != tsplus.AnnotationFluent || registration.Operation.Declaration != declaration {
			continue
		}
		// Eligibility excludes pipeable-derived families and requires assignability
		// to the entire selected data-first surface, not only a matching tag spelling.
		family := c.TsPlusRegistrations(tsplus.AnnotationFluent, registration.Annotation.Target, registration.Annotation.Name)
		for _, entry := range family {
			if entry.Annotation.Kind != tsplus.AnnotationFluent {
				return tsplus.Operation{}, false
			}
		}
		if c.isTypeAssignableTo(c.getTypeOfSymbol(registration.Symbol), c.newAnonymousType(nil, nil, []*Signature{dataFirst}, nil, nil)) {
			return registration.Operation, true
		}
	}
	return tsplus.Operation{}, false
}

// selectTsPlusPipeableBacking publishes stage provenance; both f(args)(self)
// and the pipe macro consume this same detached operation.
func (c *Checker) selectTsPlusPipeableBacking(node *ast.Node, signature *Signature, mode CheckMode) {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() || !ast.IsCallExpression(node) || signature.flags&SignatureFlagsIsSignatureCandidateForOverloadFailure != 0 {
		return
	}
	var operation tsplus.Operation
	found := false
	for s := signature; s != nil; s = s.target {
		if operation, found = c.tsPlus.pipeable.generated[s]; found {
			break
		}
	}
	if !found {
		symbol := c.getResolvedSymbolOrNil(ast.SkipParentheses(node.Expression()))
		if symbol == nil {
			return
		}
		if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
			symbol = c.resolveAlias(symbol)
		}
		for _, registration := range c.tsPlus.registry.pipeablesBySymbol[symbol] {
			flattened := c.getTsPlusPipeableSignatures(registration)
			if len(flattened) == 0 {
				return
			}
			c.checkTsPlusPipeableAgreement(registration, flattened)
			backing := c.tsPlus.pipeable.backing[registration]
			if backing != nil {
				operation, found = backing.Operation, true
				break
			}
		}
	}
	if found {
		candidate := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
		c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) { plan.DataFirst = &operation })
		candidate.finish(true)
	}
}
