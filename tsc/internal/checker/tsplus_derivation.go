package checker

import (
	"cmp"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/jsnum"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func (c *Checker) hasTsPlusAnnotation(node *ast.Node, kind tsplus.AnnotationKind, payload string) bool {
	for _, a := range c.tsPlus.annotations[node] {
		if a.Kind == kind && (payload == "" || a.Payload == payload) {
			return true
		}
	}
	return false
}

func (c *Checker) currentTsPlusResult(node *ast.Node) TsPlusResult {
	for candidate := c.tsPlus.candidate; candidate != nil; candidate = candidate.parent {
		if result, ok := candidate.get(node); ok {
			return result.clone()
		}
	}
	return c.tsPlus.results[node].clone()
}

func (c *Checker) stageTsPlusPlan(node *ast.Node, update func(*tsplus.NodePlan)) {
	if c.isInferencePartiallyBlocked {
		return
	}
	result := c.currentTsPlusResult(node)
	update(&result.Plan)
	candidate := c.beginTsPlusCandidate(c.ctx, CheckModeNormal)
	candidate.set(node, result)
	candidate.finish(true)
}

func (c *Checker) stageTsPlusDiagnostic(node *ast.Node, diagnostic *ast.Diagnostic) {
	if c.isInferencePartiallyBlocked {
		return
	}
	result := c.currentTsPlusResult(node)
	result.Diagnostics = append(result.Diagnostics, diagnostic)
	candidate := c.beginTsPlusCandidate(c.ctx, CheckModeNormal)
	candidate.set(node, result)
	candidate.finish(true)
}

func (c *Checker) tsPlusMacroAnnotationOwner(declaration *ast.Node, payload string) *ast.Node {
	for declaration != nil {
		if c.hasTsPlusAnnotation(declaration, tsplus.AnnotationMacro, payload) {
			return declaration
		}
		if ast.IsArrowFunction(declaration) || ast.IsFunctionExpression(declaration) {
			if declaration.Parent != nil && ast.IsVariableDeclaration(declaration.Parent) {
				declaration = declaration.Parent
				continue
			}
		}
		if ast.IsTypeNode(declaration) || ast.IsCallSignatureDeclaration(declaration) {
			declaration = declaration.Parent
			continue
		}
		break
	}
	return nil
}

func (c *Checker) tsPlusMacro(signature *Signature, name string) bool {
	if signature == nil {
		return false
	}
	for s := signature; s != nil; s = s.target {
		if c.tsPlusMacroAnnotationOwner(s.declaration, "macro "+name) != nil {
			return true
		}
		if info, ok := c.tsPlus.fluentSignatures[s]; ok && info.registration.Operation.Declaration != nil && ast.IsVariableDeclaration(info.registration.Operation.Declaration) && c.hasTsPlusAnnotation(info.registration.Operation.Declaration, tsplus.AnnotationMacro, "macro "+name) {
			return true
		}
	}
	return false
}

func (c *Checker) deriveTsPlusCall(node *ast.Node, signature *Signature, target *Type, mode CheckMode) *Type {
	if !ast.IsCallExpression(node) || !c.tsPlusCallMacro(node, signature, "Derive") || signature.flags&SignatureFlagsIsSignatureCandidateForOverloadFailure != 0 {
		return nil
	}
	candidate := c.beginTsPlusCandidate(c.ctx, c.tsPlusResolutionMode(mode))
	defer candidate.finish(true)
	search := tsPlusDeriver{c: c, location: node, root: target, isDeriveCall: true}
	evidence := search.derive(target, nil, nil, nil)
	c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) { plan.Evidence = []tsplus.Derivation{evidence} })
	if search.failure != nil {
		c.stageTsPlusDiagnostic(node, search.failure)
		return c.errorType
	}
	if len(node.Arguments()) != 0 {
		c.stageTsPlusDiagnostic(node, NewDiagnosticForNode(node, diagnostics.Deriving_type_0_1, c.TypeToString(target), describeTsPlusDerivation(evidence)))
		return c.errorType
	}
	return target
}

func (c *Checker) isTsPlusAutoParameter(node *ast.Node) bool {
	return c.hasTsPlusAnnotation(node, tsplus.AnnotationAuto, "")
}

func (c *Checker) deriveTsPlusAuto(node *ast.Node, args []*ast.Node, signature *Signature) {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() || c.isInferencePartiallyBlocked {
		return
	}
	if active := c.tsPlus.candidate; active != nil && active.mode != CheckModeNormal {
		return
	}
	defer c.traceTsPlusCall(node, args, signature)
	for position := len(args); position < len(signature.parameters); position++ {
		parameter := signature.parameters[position]
		decl := parameter.ValueDeclaration()
		if !c.isTsPlusAutoParameter(decl) {
			continue
		}
		if message := c.tsPlusUnsupportedAutoInvocation(node); message != nil {
			c.stageTsPlusDiagnostic(node, NewDiagnosticForNode(node, message))
			if ast.IsCallExpression(node) || ast.IsNewExpression(node) || ast.IsTaggedTemplateExpression(node) {
				c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) { plan.Evidence = []tsplus.Derivation{{Kind: tsplus.DerivationInvalid}} })
			}
			return
		}
		optional := ast.HasQuestionToken(decl)
		var target *Type
		if optional && decl.Type() != nil {
			// Resolve the annotation so explicit undefined survives instantiation.
			target = c.instantiateType(c.getTypeFromTypeNode(decl.Type()), c.valueSymbolLinks.Get(parameter).mapper)
		} else {
			target = c.getTypeAtPosition(signature, position)
		}
		search := tsPlusDeriver{c: c, location: node, root: target}
		evidence := search.deriveAuto(decl.Type(), optional)
		if optional && !search.fatal && evidence.Kind == tsplus.DerivationInvalid {
			continue
		}
		if search.failure != nil {
			c.stageTsPlusDiagnostic(node, search.failure)
		}
		c.stageTsPlusPlan(node, func(plan *tsplus.NodePlan) {
			plan.SuppliedArguments = len(args)
			for i := range plan.Auto {
				if plan.Auto[i].Position == position {
					plan.Auto[i].Evidence = evidence
					return
				}
			}
			plan.Auto = append(plan.Auto, tsplus.AutoArgument{Position: position, Evidence: evidence})
		})
	}
}

func (c *Checker) tsPlusStructuralObject(t *Type) bool {
	return t.flags&TypeFlagsObject != 0 && !c.isArrayOrTupleType(t) &&
		len(c.getSignaturesOfType(t, SignatureKindCall)) == 0 &&
		len(c.getSignaturesOfType(t, SignatureKindConstruct)) == 0 && len(c.getIndexInfosOfType(t)) == 0
}

func (d *tsPlusDeriver) deriveAuto(annotation *ast.Node, optional bool) tsplus.Derivation {
	c, target := d.c, d.root
	for annotation != nil && ast.IsParenthesizedTypeNode(annotation) {
		annotation = annotation.Type()
	}
	if annotation == nil || !ast.IsTypeLiteralNode(annotation) || !c.tsPlusStructuralObject(target) || len(c.getPropertiesOfType(target)) == 0 {
		return d.derive(target, nil, nil, nil)
	}

	result := tsplus.Derivation{Kind: tsplus.DerivationObject}
	chain := []*Type{target}
	var missing *ast.Diagnostic
	for _, property := range c.getPropertiesOfType(target) {
		fieldOptional := property.Flags()&ast.SymbolFlagsOptional != 0
		var typ *Type
		if decl := property.ValueDeclaration(); fieldOptional && decl != nil && ast.IsPropertySignatureDeclaration(decl) && decl.Type() != nil {
			typ = c.instantiateType(c.getTypeFromTypeNode(decl.Type()), c.valueSymbolLinks.Get(property).mapper)
		} else {
			typ = c.getTypeOfSymbol(property)
		}
		// Isolate failures, but keep reference IDs unique across the emitted object.
		field := *d
		child := field.deriveProperty(property, typ, nil, chain, chain)
		d.nextID = field.nextID
		if field.fatal {
			d.fatal, d.failure = true, field.failure
			return tsplus.Derivation{Kind: tsplus.DerivationInvalid}
		}
		if field.failure == nil {
			result.Inputs = append(result.Inputs, child)
		} else if !fieldOptional && missing == nil {
			missing = field.failure
		}
	}
	if missing == nil && len(result.Inputs) > 0 {
		return result
	}
	if whole := d.evidence(target, true); whole != nil {
		return *whole
	}
	if missing == nil && !optional {
		return tsplus.Derivation{Kind: tsplus.DerivationEmptyObject}
	}
	d.failure = missing
	return tsplus.Derivation{Kind: tsplus.DerivationInvalid}
}

func (c *Checker) tsPlusUnsupportedAutoInvocation(node *ast.Node) *diagnostics.Message {
	switch node.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		for _, arg := range node.Arguments() {
			if !ast.IsSpreadElement(arg) {
				continue
			}
			typ := c.checkExpressionCached(arg.Expression())
			if !isTupleType(typ) || typ.TargetTupleType().combinedFlags&ElementFlagsNonRequired != 0 {
				return diagnostics.Omitted_auto_arguments_require_fixed_length_tuple_spreads_without_optional_elements
			}
		}
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression, ast.KindBinaryExpression:
		return nil
	default:
		return diagnostics.Omitted_auto_arguments_are_not_supported_for_this_invocation_form_supply_them_explicitly
	}
	return nil
}

type tsPlusActiveDerivation struct {
	typ  *Type
	id   int
	used *bool
}
type tsPlusDeriver struct {
	c            *Checker
	location     *ast.Node
	root         *Type
	isDeriveCall bool
	failure      *ast.Diagnostic
	fatal        bool
	nextID       int
}

func (d *tsPlusDeriver) report(node *ast.Node, message *diagnostics.Message) {
	d.fatal = true
	d.c.stageTsPlusDiagnostic(d.location, NewDiagnosticForNode(node, message))
}

func (d *tsPlusDeriver) fail(t *Type, chain []*Type, cyclic bool) tsplus.Derivation {
	// A missing dependency must not mask a cycle in a later dependency.
	if d.failure == nil || cyclic && !d.fatal {
		d.fatal = d.fatal || cyclic
		if cyclic {
			d.failure = NewDiagnosticForNode(d.location, diagnostics.Cannot_derive_type_0_the_derivation_requires_a_lazy_rule_to_be_in_scope_as_it_is_cyclic_for_the_type_1, d.c.TypeToString(d.root), d.c.TypeToString(t))
		} else if len(chain) > 0 {
			d.failure = NewDiagnosticForNode(d.location, diagnostics.Cannot_derive_type_0_you_may_want_to_try_add_an_implicit_for_1_in_scope, d.c.TypeToString(d.root), d.c.TypeToString(t))
		} else {
			d.failure = NewDiagnosticForNode(d.location, diagnostics.Cannot_derive_type_0_and_no_derivation_rules_are_found, d.c.TypeToString(t))
		}
		for _, step := range chain {
			d.failure.AddRelatedInfo(NewDiagnosticForNode(d.location, diagnostics.Failed_derivation_of_type_0, d.c.TypeToString(step)))
		}
	}
	return tsplus.Derivation{Kind: tsplus.DerivationInvalid}
}

func (c *Checker) tsPlusImplicitTags(t *Type, requiredOnly bool) []string {
	var tags []string
	isNominal := func(symbol *ast.Symbol) bool {
		return symbol != nil && slices.ContainsFunc(symbol.Declarations(), func(decl *ast.Node) bool {
			return c.hasTsPlusAnnotation(decl, tsplus.AnnotationDerive, "derive nominal")
		})
	}
	var visit func(*Type, string, int)
	visit = func(t *Type, prefix string, depth int) {
		if depth > 64 {
			return
		}
		add := func(tag string) {
			if prefix != "" {
				tag = prefix + "." + tag
			}
			tags = appendTsPlusUnique(tags, tag)
		}
		visitArguments := func(name string, args []*Type) {
			if prefix != "" {
				name = prefix + "." + name
			}
			for _, arg := range args {
				visit(arg, name, depth+1)
			}
		}
		if alias := tsPlusAliasSymbol(t); isNominal(alias) {
			if len(t.alias.typeArguments) > 0 {
				visitArguments(alias.Name(), t.alias.typeArguments)
			} else {
				add(alias.Name())
			}
			return
		}
		if t.flags&TypeFlagsUnionOrIntersection != 0 {
			for _, part := range t.Types() {
				visit(part, prefix, depth+1)
			}
			return
		}
		symbol := t.symbol
		if t.flags&TypeFlagsHigherKinded != 0 {
			symbol, _ = c.tsPlusConstructorTarget(t)
		}
		if isNominal(symbol) {
			if t.ObjectFlags()&ObjectFlagsReference != 0 {
				visitArguments(symbol.Name(), c.getTypeArguments(t))
			} else {
				add(symbol.Name())
			}
		} else if t.flags&(TypeFlagsIntrinsic|TypeFlagsStringLiteral|TypeFlagsNumberLiteral|TypeFlagsTypeParameter) != 0 {
			add(c.TypeToString(t))
		} else {
			properties := c.getPropertiesOfType(t)
			for _, property := range properties {
				if requiredOnly && property.Flags()&ast.SymbolFlagsOptional != 0 {
					continue
				}
				add(property.Name())
			}
			if len(properties) == 0 {
				add("_")
			}
		}
	}
	visit(t, "", 0)
	return tags
}

func tsPlusInitializing(declaration, location *ast.Node) bool {
	owner := declaration
	if ast.IsVariableDeclaration(owner) {
		owner = owner.Parent.Parent
	}
	for node := location; node != nil; node = node.Parent {
		if node == owner {
			return true
		}
	}
	return false
}

func (d *tsPlusDeriver) evidence(t *Type, requiredOnly bool) *tsplus.Derivation {
	c := d.c
	tags := c.tsPlusImplicitTags(t, requiredOnly)
	matchesTags := func(typ *Type) bool {
		if requiredOnly && len(tags) == 0 {
			return typ.flags&(TypeFlagsAny|TypeFlagsNever) == 0
		}
		implicitTags := c.tsPlusImplicitTags(typ, false)
		return core.Every(tags, func(tag string) bool { return slices.Contains(implicitTags, tag) })
	}
	eligible := func(symbol *ast.Symbol) bool {
		decl := symbol.ValueDeclaration()
		if decl == nil || decl.Name() == nil || !ast.IsIdentifier(decl.Name()) || tsPlusInitializing(decl, d.location) || !c.isBlockScopedNameDeclaredBeforeUse(decl, d.location) {
			return false
		}
		typ := c.getTypeOfSymbol(symbol)
		if base := c.instantiatedBaseFor(typ, t); base != nil {
			typ = base
		}
		return matchesTags(typ) && c.isTypeAssignableTo(typ, t)
	}
	local := func(decl, scope *ast.Node) *tsplus.Derivation {
		if !tsplus.PreserveEvidenceBinding(decl) && tsPlusScopeHasDirectEval(scope) {
			d.report(d.location, diagnostics.Local_evidence_cannot_be_hygienically_renamed_in_a_scope_containing_direct_eval)
			failed := d.fail(t, nil, false)
			return &failed
		}
		if ast.IsParameterPropertyDeclaration(decl, decl.Parent) {
			inBody := false
			for current := d.location; current != nil; current = current.Parent {
				if current == decl.Parent.Body() {
					inBody = true
					break
				}
			}
			if !inBody {
				d.report(d.location, diagnostics.Parameter_property_evidence_is_not_available_in_constructor_parameter_initializers)
				failed := d.fail(t, nil, false)
				return &failed
			}
		}
		return &tsplus.Derivation{Kind: tsplus.DerivationLocal, Expression: decl.Name()}
	}
	for scope := ast.GetEnclosingBlockScopeContainer(d.location); scope != nil; scope = ast.GetEnclosingBlockScopeContainer(scope) {
		var symbols []*ast.Symbol
		if scope.Locals() != nil {
			for _, symbol := range scope.Locals().All() {
				symbol = c.getExportSymbolOfValueSymbolIfExported(symbol)
				if symbol.ValueDeclaration() != nil {
					symbols = append(symbols, symbol)
				}
			}
		}
		slices.SortStableFunc(symbols, func(a, b *ast.Symbol) int {
			return cmp.Compare(a.ValueDeclaration().Pos(), b.ValueDeclaration().Pos())
		})
		for _, symbol := range symbols {
			decl := symbol.ValueDeclaration()
			if decl == nil || !(ast.IsParameterDeclaration(decl) || c.hasTsPlusAnnotation(decl, tsplus.AnnotationImplicitLocal, "implicit local")) || !eligible(symbol) {
				continue
			}
			return local(decl, scope)
		}
		for _, symbol := range symbols {
			decl := symbol.ValueDeclaration()
			if !ast.IsParameterDeclaration(decl) || decl.Name() == nil || !ast.IsIdentifier(decl.Name()) || !c.isTsPlusAutoParameter(decl) || tsPlusInitializing(decl, d.location) || !c.isBlockScopedNameDeclaredBeforeUse(decl, d.location) || ast.HasQuestionToken(decl) && decl.Initializer() == nil {
				continue
			}
			annotation := decl.Type()
			for annotation != nil && ast.IsParenthesizedTypeNode(annotation) {
				annotation = annotation.Type()
			}
			paramType := c.getTypeOfSymbol(symbol)
			if annotation == nil || !ast.IsTypeLiteralNode(annotation) || !c.tsPlusStructuralObject(paramType) {
				continue
			}
			for _, property := range c.getPropertiesOfType(paramType) {
				if isLateBoundName(property.Name()) {
					continue
				}
				propType := c.getTypeOfSymbol(property)
				if base := c.instantiatedBaseFor(propType, t); base != nil {
					propType = base
				}
				if !matchesTags(propType) || !c.isTypeAssignableTo(propType, t) {
					continue
				}
				result := local(decl, scope)
				if result.Kind == tsplus.DerivationLocal {
					result.HasMember = true
					result.Member = property.Name()
				}
				return result
			}
		}
	}
	allowFactory := c.hktEnabled() && c.hasConstructorArgument(t)
	for _, registration := range c.tsPlus.registry.defining {
		if registration.Annotation.Kind != tsplus.AnnotationImplicit {
			continue
		}
		decl := registration.Operation.Declaration
		if ast.IsVariableDeclaration(decl) {
			if decl.Parent.Parent.Parent.Kind != ast.KindSourceFile || !c.isBlockScopedNameDeclaredBeforeUse(decl, d.location) {
				continue
			}
			if eligible(registration.Symbol) {
				return &tsplus.Derivation{Kind: tsplus.DerivationExported, Operation: registration.Operation}
			}
		} else if !ast.IsFunctionDeclaration(decl) || decl.Parent.Kind != ast.KindSourceFile {
			continue
		}
		if !allowFactory || tsPlusInitializing(decl, d.location) {
			continue
		}
		for _, signature := range c.getSignaturesOfType(c.getTypeOfSymbol(registration.Symbol), SignatureKindCall) {
			if len(signature.TypeParameters()) == 0 || c.getMinArgumentCount(signature) != 0 || slices.ContainsFunc(signature.parameters, func(p *ast.Symbol) bool {
				return c.isTsPlusAutoParameter(p.ValueDeclaration())
			}) {
				continue
			}
			instantiated := d.inferProvider(t, signature)
			if instantiated == nil || c.getMinArgumentCount(instantiated) != 0 {
				continue
			}
			if thisType := c.getThisTypeOfSignature(instantiated); thisType != nil && !c.isTypeAssignableTo(c.voidType, thisType) {
				continue
			}
			if signatureHasRestParameter(instantiated) && !c.isTypeAssignableTo(c.createTupleType(nil), c.getTypeOfSymbol(core.LastOrNil(instantiated.parameters))) {
				continue
			}
			result := c.getReturnTypeOfSignature(instantiated)
			if base := c.instantiatedBaseFor(result, t); base != nil {
				result = base
			}
			if matchesTags(result) {
				return &tsplus.Derivation{Kind: tsplus.DerivationRule, Operation: registration.Operation}
			}
		}
	}
	return nil
}

// Parentheses and runtime-erased wrappers preserve direct-eval semantics.
func tsPlusIsDirectEval(node *ast.Node) bool {
	if !ast.IsCallExpression(node) || ast.IsOptionalChain(node) {
		return false
	}
	callee := ast.SkipOuterExpressions(node.Expression(), ast.OEKAll)
	return ast.IsIdentifier(callee) && callee.Text() == "eval"
}

// Direct eval may refer to a binding by text, including from nested functions.
// Such references cannot be redirected by the symbol-based emit renamer.
func tsPlusScopeHasDirectEval(scope *ast.Node) bool {
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		return tsPlusIsDirectEval(node) || node.ForEachChild(visit)
	}
	return visit(scope)
}

var (
	tsPlusRulePattern         = regexp.MustCompile(`^derive ([^<]*)<([^>]*)> (.*)$`)
	tsPlusLazyRulePattern     = regexp.MustCompile(`^derive ([^<]*) lazy$`)
	tsPlusRulePriorityPattern = regexp.MustCompile(`^[+-]?(?:Infinity|(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?)`)
)

func tsPlusRulePriority(text string) float64 {
	prefix := tsPlusRulePriorityPattern.FindString(strings.TrimSpace(text))
	value, err := strconv.ParseFloat(prefix, 64)
	if err != nil {
		return math.NaN()
	}
	return value
}

type tsPlusRule struct {
	registration TsPlusRegistration
	actions      []string
	priority     float64
	noRecursion  bool
	lazy         bool
}

func (c *Checker) registerTsPlusDeriveRule(registration TsPlusRegistration) {
	decl := registration.Operation.Declaration
	owner := decl.Parent
	if ast.IsVariableDeclaration(decl) {
		owner = decl.Parent.Parent.Parent
	}
	if owner == nil || owner.Kind != ast.KindSourceFile || c.hasTsPlusAnnotation(decl, tsplus.AnnotationImplicit, "") {
		return
	}
	rules := c.tsPlus.registry.deriveRulesByTarget
	text := registration.Annotation.Payload
	if match := tsPlusLazyRulePattern.FindStringSubmatch(text); match != nil {
		rules[match[1]] = append(rules[match[1]], tsPlusRule{registration: registration, lazy: true})
		return
	}
	match := tsPlusRulePattern.FindStringSubmatch(text)
	if match == nil {
		return
	}
	options := strings.Split(match[3], " ")
	actions := strings.Split(match[2], ",")
	for i := range actions {
		actions[i] = strings.TrimSpace(actions[i])
	}
	rules[match[1]] = append(rules[match[1]], tsPlusRule{
		registration: registration,
		actions:      actions,
		priority:     tsPlusRulePriority(options[0]),
		noRecursion:  slices.Contains(options[1:], "no-recursion"),
	})
}

func (d *tsPlusDeriver) rules(targetSymbol *ast.Symbol, args []*Type) ([]tsPlusRule, *tsplus.Operation) {
	c := d.c
	var keys []string
	tags := c.tsPlus.registry.tags[targetSymbol]
	for _, tag := range tags {
		keys = appendTsPlusUnique(keys, tag)
		products := []string{""}
		for _, arg := range args {
			var next []string
			for _, prefix := range products {
				for _, choice := range append([]string{"_"}, c.TsPlusRelevantTags(arg)...) {
					if prefix != "" {
						next = append(next, prefix+","+choice)
					} else {
						next = append(next, choice)
					}
				}
			}
			products = next
		}
		for _, product := range products {
			keys = appendTsPlusUnique(keys, tag+"["+product+"]")
		}
	}
	var rules []tsPlusRule
	var lazy *tsplus.Operation
	seen := map[*ast.Node]bool{}
	for _, key := range keys {
		for _, rule := range c.tsPlus.registry.deriveRulesByTarget[key] {
			if rule.lazy {
				op := rule.registration.Operation
				lazy = &op
				continue
			}
			decl := rule.registration.Operation.Declaration
			if !seen[decl] {
				seen[decl] = true
				rules = append(rules, rule)
			}
		}
	}
	slices.SortStableFunc(rules, func(a, b tsPlusRule) int {
		if math.IsNaN(a.priority - b.priority) {
			return 0
		}
		return cmp.Compare(a.priority, b.priority)
	})
	return rules, lazy
}

func (d *tsPlusDeriver) deriveProperty(property *ast.Symbol, typ *Type, active []tsPlusActiveDerivation, prohibited, chain []*Type) tsplus.Derivation {
	var key *tsplus.DerivationPropertyKey
	if isLateBoundName(property.Name()) {
		key = d.resolveSymbolPropertyKey(property, len(chain) == 1)
		if key == nil {
			return d.fail(chain[len(chain)-1], chain[:len(chain)-1], false)
		}
	}
	child := d.derive(typ, active, prohibited, chain)
	if key != nil {
		child.PropertyKey = key
	} else {
		child.Property = property.Name()
	}
	return child
}

func (d *tsPlusDeriver) derive(t *Type, active []tsPlusActiveDerivation, prohibited, chain []*Type) tsplus.Derivation {
	c := d.c
	c.checkNotCanceled()
	if c.isTypeIdenticalTo(t, c.emptyObjectType) {
		return tsplus.Derivation{Kind: tsplus.DerivationEmptyObject}
	}
	for _, prior := range active {
		if c.isTypeAssignableTo(prior.typ, t) {
			*prior.used = true
			return tsplus.Derivation{Kind: tsplus.DerivationReference, Reference: prior.id}
		}
	}
	if evidence := d.evidence(t, false); evidence != nil {
		return *evidence
	}
	for _, prior := range prohibited {
		if c.isTypeIdenticalTo(prior, t) {
			return d.fail(t, chain, true)
		}
	}
	if len(chain) > 100 {
		return d.fail(t, chain, true)
	}
	var targetSymbol *ast.Symbol
	var args []*Type
	if t.flags&TypeFlagsObject != 0 && t.ObjectFlags()&ObjectFlagsReference != 0 && !isTupleType(t) && t.symbol != nil {
		targetSymbol, args = t.symbol, c.getTypeArguments(t)
	} else if alias := tsPlusAliasSymbol(t); alias != nil {
		targetSymbol, args = alias, t.alias.typeArguments
	}
	if targetSymbol != nil {
		rules, lazy := d.rules(targetSymbol, args)
		for _, rule := range rules {
			if len(rule.actions) != len(args) {
				continue
			}
			var transformed []*Type
			for i, action := range rule.actions {
				arg := args[i]
				switch action {
				case "_":
					// The wildcard accepts the original argument without conversion.
				case "[]":
					if !isTupleType(arg) {
						arg = nil
					}
				case "|":
					if arg.flags&TypeFlagsUnion == 0 {
						arg = nil
					} else {
						arg = c.createTupleType(arg.Types())
					}
				case "&":
					if arg.flags&TypeFlagsIntersection == 0 {
						arg = nil
					} else {
						arg = c.createTupleType(arg.Types())
					}
				case "index":
					infos := c.getIndexInfosOfType(arg)
					if len(infos) == 0 {
						arg = nil
					} else {
						entries := make([]*Type, len(infos))
						for j, info := range infos {
							keySym := c.newSymbol(ast.SymbolFlagsProperty, "key")
							c.valueSymbolLinks.Get(keySym).resolvedType = info.keyType
							valSym := c.newSymbol(ast.SymbolFlagsProperty, "value")
							c.valueSymbolLinks.Get(valSym).resolvedType = info.valueType
							members := ast.NewSymbolTable()
							members.Set("key", keySym)
							members.Set("value", valSym)
							entries[j] = c.newAnonymousType(nil, members, nil, nil, nil)
						}
						arg = c.createTupleType(entries)
					}
				default:
					arg = nil
				}
				if arg == nil {
					break
				}
				transformed = append(transformed, arg)
			}
			if len(transformed) != len(args) {
				continue
			}
			for _, signature := range c.getSignaturesOfType(c.getTypeOfSymbol(rule.registration.Symbol), SignatureKindCall) {
				parameters := signature.TypeParameters()
				var instantiated *Signature
				inferFirst := c.hktEnabled() && c.hasConstructorArgument(t)
				if !inferFirst && len(parameters) == len(transformed) && d.validRuleArguments(parameters, transformed) {
					instantiated = c.getSignatureInstantiation(signature, transformed, false, nil)
				} else {
					instantiated = d.inferProvider(t, signature)
				}
				dependencies := c.tsPlusRuleDependencies(instantiated)
				if dependencies == nil {
					continue
				}
				if !c.isTypeAssignableTo(c.getReturnTypeOfSignature(instantiated), t) {
					dependencies = c.tsPlusRuleDependencies(d.inferProvider(t, signature))
					if dependencies == nil {
						d.report(rule.registration.Operation.Declaration, diagnostics.The_instantiated_derivation_rule_result_is_not_assignable_to_the_requested_type)
						return d.fail(t, chain, false)
					}
				}
				id := d.nextID
				d.nextID++
				used := false
				nextActive := slices.Clone(active)
				nextProhibited := slices.Clone(prohibited)
				if lazy != nil && !rule.noRecursion {
					nextActive = append(nextActive, tsPlusActiveDerivation{typ: t, id: id, used: &used})
				} else {
					nextProhibited = append(nextProhibited, t)
				}
				result := tsplus.Derivation{Kind: tsplus.DerivationRule, Operation: rule.registration.Operation, Reference: id, LazyRule: lazy}
				for _, dependency := range c.getTypeArguments(dependencies) {
					result.Inputs = append(result.Inputs, d.derive(dependency, nextActive, nextProhibited, append(slices.Clone(chain), t)))
				}
				if used && !d.validLazyRule(lazy, args, t) {
					return d.fail(t, chain, false)
				}
				if d.failure != nil {
					return tsplus.Derivation{Kind: tsplus.DerivationInvalid}
				}
				result.Lazy = used
				return result
			}
		}
	}
	nextChain := append(slices.Clone(chain), t)
	nextProhibited := append(slices.Clone(prohibited), t)
	result := tsplus.Derivation{}
	switch {
	case isTupleType(t):
		if t.Target().AsTupleType().combinedFlags&ElementFlagsVariable != 0 {
			return d.fail(t, chain, false)
		}
		result.Kind = tsplus.DerivationTuple
		for _, part := range c.getTypeArguments(t) {
			result.Inputs = append(result.Inputs, d.derive(part, active, nextProhibited, nextChain))
		}
	case t.flags&TypeFlagsIntersection != 0:
		for _, part := range t.Types() {
			if part.flags&TypeFlagsObject == 0 || c.isArrayOrTupleType(part) || len(c.getSignaturesOfType(part, SignatureKindCall)) != 0 || len(c.getSignaturesOfType(part, SignatureKindConstruct)) != 0 {
				return d.fail(t, chain, false)
			}
		}
		result.Kind = tsplus.DerivationIntersection
		for _, part := range t.Types() {
			result.Inputs = append(result.Inputs, d.derive(part, active, nextProhibited, nextChain))
		}
	case c.tsPlusStructuralObject(t):
		result.Kind = tsplus.DerivationObject
		for _, property := range c.getPropertiesOfType(t) {
			child := d.deriveProperty(property, c.getTypeOfSymbol(property), active, nextProhibited, nextChain)
			if isLateBoundName(property.Name()) && child.PropertyKey == nil {
				return child
			}
			result.Inputs = append(result.Inputs, child)
		}
	case t.flags&TypeFlagsStringLiteral != 0:
		result.Kind = tsplus.DerivationLiteral
		result.LiteralKind = tsplus.DerivationLiteralString
		result.Name = t.AsLiteralType().Value().(string)
	case t.flags&TypeFlagsNumberLiteral != 0:
		result.Kind = tsplus.DerivationLiteral
		result.LiteralKind = tsplus.DerivationLiteralNumber
		result.Name = t.AsLiteralType().Value().(jsnum.Number).String()
	case t.flags&TypeFlagsBigIntLiteral != 0:
		result.Kind = tsplus.DerivationLiteral
		result.LiteralKind = tsplus.DerivationLiteralBigInt
		result.Name = pseudoBigIntToString(t.AsLiteralType().Value().(jsnum.PseudoBigInt)) + "n"
	case t.flags&TypeFlagsBooleanLiteral != 0:
		result.Kind = tsplus.DerivationLiteral
		result.LiteralKind = tsplus.DerivationLiteralBoolean
		result.Name = core.IfElse(t.AsLiteralType().Value().(bool), "true", "false")
	case t.flags&TypeFlagsNull != 0:
		result.Kind = tsplus.DerivationLiteral
		result.LiteralKind = tsplus.DerivationLiteralNull
		result.Name = "null"
	default:
		return d.fail(t, chain, false)
	}
	if d.failure != nil {
		return tsplus.Derivation{Kind: tsplus.DerivationInvalid}
	}
	return result
}

func (c *Checker) inferFromRequestedTypeToReturnType(context *InferenceContext, request, result *Type) {
	if c.hasConstructorArgument(request) && c.getTargetType(result) != request.Target() {
		if base := c.instantiatedBaseFor(result, request); base != nil {
			result = base
		}
	}
	c.inferTypes(context.inferences, request, result, InferencePriorityNone, false)
}

func (c *Checker) tsPlusRuleDependencies(signature *Signature) *Type {
	if signature == nil || len(signature.parameters) != 1 {
		return nil
	}
	parameter := signature.parameters[0]
	if decl := parameter.ValueDeclaration(); decl == nil || !isRestParameter(decl) {
		return nil
	}
	dependencies := c.getTypeOfSymbol(parameter)
	if !isTupleType(dependencies) || dependencies.TargetTupleType().combinedFlags&ElementFlagsVariable != 0 {
		return nil
	}
	return dependencies
}

func (d *tsPlusDeriver) inferProvider(request *Type, signature *Signature) *Signature {
	c := d.c
	parameters := signature.TypeParameters()
	context := c.newInferenceContext(parameters, signature, InferenceFlagsNoConstraintChecks, nil)
	c.inferFromRequestedTypeToReturnType(context, request, c.getReturnTypeOfSignature(signature))
	arguments := c.getInferredTypes(context)
	if !core.Every(context.inferences, hasInferenceCandidatesOrDefault) || len(parameters) != len(arguments) || !d.validRuleArguments(parameters, arguments) {
		return nil
	}
	instantiated := c.getSignatureInstantiation(signature, arguments, false, nil)
	if !c.isTypeAssignableTo(c.getReturnTypeOfSignature(instantiated), request) {
		return nil
	}
	return instantiated
}

func (d *tsPlusDeriver) validRuleArguments(parameters, arguments []*Type) bool {
	c := d.c
	mapper := newTypeMapper(parameters, arguments)
	for i, parameter := range parameters {
		arg := arguments[i]
		if c.isConstructorTypeParameter(parameter) {
			if arg == parameter || !c.isValidTypeConstructorArgument(arg, parameter, mapper) {
				return false
			}
			continue
		}
		if arg.kind == typeKindTypeConstructor {
			return false
		}
		if constraint := c.getConstraintOfTypeParameter(parameter); constraint != nil && !c.isTypeAssignableTo(arg, c.instantiateType(constraint, mapper)) {
			return false
		}
	}
	return true
}

func (d *tsPlusDeriver) validLazyRule(operation *tsplus.Operation, arguments []*Type, target *Type) bool {
	if operation == nil {
		return false
	}
	c := d.c
	symbol := c.getSymbolOfDeclaration(operation.Declaration)
	for _, signature := range c.getSignaturesOfType(c.getTypeOfSymbol(symbol), SignatureKindCall) {
		parameters := signature.TypeParameters()
		if len(parameters) != len(arguments) || !d.validRuleArguments(parameters, arguments) {
			continue
		}
		instantiated := c.getSignatureInstantiation(signature, arguments, false, nil)
		if c.getMinArgumentCount(instantiated) > 1 || c.getParameterCount(instantiated) != 1 || !c.isTypeAssignableTo(c.getReturnTypeOfSignature(instantiated), target) {
			continue
		}
		callback := c.getTypeAtPosition(instantiated, 0)
		self := c.newSymbol(ast.SymbolFlagsFunctionScopedVariable|ast.SymbolFlagsTransient, "self")
		c.valueSymbolLinks.Get(self).resolvedType = target
		generatedSignature := c.newSignature(SignatureFlagsNone, nil, nil, nil, []*ast.Symbol{self}, target, c.noTypePredicate, 1)
		generated := c.newAnonymousType(nil, nil, []*Signature{generatedSignature}, nil, nil)
		if c.isTypeAssignableTo(generated, callback) {
			return true
		}
	}
	d.report(operation.Declaration, diagnostics.The_lazy_derivation_rule_must_accept_a_fixed_point_callback_and_return_the_requested_type)
	return false
}

// Unused checks run inside the source-file transaction. Inspect only the final
// pending/committed plans, never speculative evidence from rejected overloads.
func (c *Checker) markTsPlusEvidenceReferences() {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return
	}
	results := make(map[*ast.Node]TsPlusResult, len(c.tsPlus.results))
	maps.Copy(results, c.tsPlus.results)
	var pending []*tsPlusCandidate
	for candidate := c.tsPlus.candidate; candidate != nil; candidate = candidate.parent {
		pending = append(pending, candidate)
	}
	for _, candidate := range slices.Backward(pending) {
		collectTsPlusProvenance(candidate.pending, results)
	}
	var mark func(tsplus.Derivation)
	mark = func(d tsplus.Derivation) {
		if d.Kind == tsplus.DerivationLocal && d.Expression != nil {
			declaration := d.Expression.Parent
			symbol := c.getSymbolOfDeclaration(declaration)
			if ast.IsParameterPropertyDeclaration(declaration, declaration.Parent) {
				symbol = c.getSymbol(declaration.Parent.Locals(), declaration.Name().Text(), ast.SymbolFlagsValue)
			}
			if symbol != nil {
				c.symbolReferenceLinks.Get(symbol).referenceKinds |= ast.SymbolFlagsValue
			}
		}
		if d.PropertyKey != nil && d.PropertyKey.Kind == tsplus.PropertyKeyLocal && d.PropertyKey.Expression != nil {
			declaration := d.PropertyKey.Expression.Parent
			if symbol := c.getSymbolOfDeclaration(declaration); symbol != nil {
				c.symbolReferenceLinks.Get(symbol).referenceKinds |= ast.SymbolFlagsValue
			}
		}
		for _, input := range d.Inputs {
			mark(input)
		}
	}
	for _, result := range results {
		for _, trace := range result.Plan.Traces {
			if trace.Expression != nil {
				mark(tsplus.Derivation{Kind: tsplus.DerivationLocal, Expression: trace.Expression})
			}
		}
		for _, d := range result.Plan.Evidence {
			mark(d)
		}
		for _, arg := range result.Plan.Auto {
			mark(arg.Evidence)
		}
	}
}

func describeTsPlusDerivation(d tsplus.Derivation) string {
	name := "structure"
	switch d.Kind {
	case tsplus.DerivationInvalid:
		name = "invalid"
	case tsplus.DerivationLocal:
		name = "using local " + d.Expression.Text()
		if d.HasMember {
			name += "." + d.Member
		}
	case tsplus.DerivationExported:
		name = "using implicit " + d.Operation.ExportName
	case tsplus.DerivationRule:
		name = "using rule " + d.Operation.ExportName
	case tsplus.DerivationReference:
		name = "using recursive reference"
	case tsplus.DerivationLiteral:
		name = "using literal " + d.Name
	}
	var inputs []string
	for _, input := range d.Inputs {
		inputs = append(inputs, describeTsPlusDerivation(input))
	}
	if len(inputs) != 0 {
		name += " (" + strings.Join(inputs, ", ") + ")"
	}
	return name
}
