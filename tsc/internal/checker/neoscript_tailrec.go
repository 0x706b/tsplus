package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func (c *Checker) checkNeoscriptTailRecursions(file *ast.SourceFile) {
	if file.IsDeclarationFile || c.compilerOptions.NeoscriptEnabled.IsFalse() {
		return
	}
	for a := range c.neoscript.index.SourceAnnotations(file) {
		if a.Kind == neoscript.AnnotationTailRec {
			c.checkNeoscriptTailRecursion(a.Declaration)
		}
	}
}

func (c *Checker) checkNeoscriptTailRecursion(declaration *ast.Node) {
	valid := true
	reject := func(node *ast.Node, message *diagnostics.Message, args ...any) {
		valid = false
		c.stageNeoscriptDiagnostic(declaration, NewDiagnosticForNode(node, message, args...))
	}
	unsupported := func(node *ast.Node, message *diagnostics.Message) {
		reject(node, message)
	}
	function := neoscript.TailRecFunction(declaration)
	if function == nil {
		reject(declaration, diagnostics.Invalid_declaration_annotated_as_tailRec)
		return
	}
	if ast.HasSyntacticModifier(function, ast.ModifierFlagsAsync) || ast.IsFunctionDeclaration(function) && function.AsFunctionDeclaration().AsteriskToken != nil {
		unsupported(function, diagnostics.TailRec_Colon_async_and_generator_functions_are_not_supported)
		return
	}
	parameters := function.Parameters()
	parameterSymbols := map[*ast.Symbol]int{}
	for i, parameter := range parameters {
		if !ast.IsIdentifier(parameter.Name()) {
			reject(parameter, diagnostics.Parameter_destructuring_is_not_allowed_in_a_tailRec_annotated_function)
			continue
		}
		p := parameter.AsParameterDeclaration()
		if p.DotDotDotToken != nil || parameter.Name().Text() == "this" || p.Initializer != nil && !neoscriptTailRecLiteralDefault(p.Initializer) {
			unsupported(parameter, diagnostics.TailRec_Colon_parameters_must_be_identifiers_without_rest_or_nonliteral_defaults)
		}
		parameterSymbols[c.getSymbolOfDeclaration(parameter)] = i
	}
	self := c.getSymbolOfDeclaration(declaration)
	if self == nil || len(self.Declarations()) != 1 {
		unsupported(declaration, diagnostics.TailRec_Colon_the_recursive_binding_must_have_a_single_declaration)
		return
	}
	file := ast.GetSourceFileOfNode(declaration)
	if ast.IsFunctionDeclaration(declaration) && declaration.Parent == file.AsNode() && !ast.IsExternalOrCommonJSModule(file) {
		unsupported(declaration, diagnostics.TailRec_Colon_script_global_function_bindings_can_be_replaced_through_the_global_object_use_a_module_or_a_const_arrow)
		return
	}
	plan := &neoscript.TailRecursion{Declaration: declaration, Parameters: parameters}
	for i, parameter := range parameters {
		// Trace propagation can synthesize a reference to the declaration name.
		plan.References = append(plan.References, neoscript.TailReference{Node: parameter.Name(), Parameter: i})
	}
	var calls []neoscript.TailCall
	var visit func(*ast.Node, int)
	visit = func(node *ast.Node, nested int) {
		c.checkNotCanceled()
		if ast.IsPartOfTypeNode(node) {
			return
		}
		if ast.IsClassLike(node) {
			unsupported(node, diagnostics.TailRec_Colon_nested_classes_require_separate_capture_validation)
		}
		if ast.IsFunctionLike(node) || ast.IsClassLike(node) {
			nested++
		}
		if neoscriptTailRecOwnsFrame(node, function) {
			if node.Kind == ast.KindThisKeyword && !ast.IsArrowFunction(function) {
				unsupported(node, diagnostics.TailRec_Colon_dynamic_this_is_not_supported)
			}
			if node.Kind == ast.KindSuperKeyword || node.Kind == ast.KindMetaProperty {
				unsupported(node, diagnostics.TailRec_Colon_call_frame_sensitive_expressions_are_not_supported)
			}
		}
		if nested == 0 {
			switch node.Kind {
			case ast.KindTryStatement, ast.KindWithStatement, ast.KindForOfStatement:
				unsupported(node, diagnostics.TailRec_Colon_protected_regions_iterator_cleanup_and_with_statements_are_not_supported)
			case ast.KindAwaitExpression, ast.KindYieldExpression:
				unsupported(node, diagnostics.TailRec_Colon_call_frame_sensitive_and_suspending_expressions_are_not_supported)
			case ast.KindVariableDeclarationList:
				if node.Flags&ast.NodeFlagsBlockScoped == 0 || node.Flags&ast.NodeFlagsUsing != 0 {
					unsupported(node, diagnostics.TailRec_Colon_function_scoped_var_and_resource_management_locals_are_not_supported)
				}
			}
		}
		if neoscriptIsDirectEval(node) {
			unsupported(node, diagnostics.TailRec_Colon_direct_eval_is_not_supported)
		}
		result := c.currentNeoscriptResult(node).Plan
		if len(result.Evidence) != 0 || len(result.Auto) != 0 || len(result.Do) != 0 || result.Pipeable != nil {
			unsupported(node, diagnostics.TailRec_Colon_evidence_Do_and_generated_pipeables_require_per_call_capture_validation)
		}
		if ast.IsShorthandPropertyAssignment(node) {
			if node.Name().Text() == "arguments" {
				unsupported(node, diagnostics.TailRec_Colon_arguments_is_not_supported)
			}
			if c.GetShorthandAssignmentValueSymbol(node) == self {
				reject(node, diagnostics.A_recursive_call_must_be_in_a_tail_position_of_a_tailRec_annotated_function)
			}
			if i, ok := parameterSymbols[c.GetShorthandAssignmentValueSymbol(node)]; ok {
				plan.References = append(plan.References, neoscript.TailReference{Node: node, Parameter: i})
			}
		}
		if ast.IsIdentifier(node) && !ast.IsDeclarationName(node) && !(node.Parent != nil && ast.IsShorthandPropertyAssignment(node.Parent)) {
			if node.Text() == "arguments" {
				unsupported(node, diagnostics.TailRec_Colon_arguments_is_not_supported)
			}
			symbol := c.getSymbolAtLocation(node, true)
			if i, ok := parameterSymbols[symbol]; ok {
				plan.References = append(plan.References, neoscript.TailReference{Node: node, Parameter: i})
			}
			if symbol == self {
				call := node.Parent
				if nested != 0 {
					reject(node, diagnostics.A_recursive_call_cannot_cross_a_function_boundary_in_a_tailRec_annotated_function)
				} else if !ast.IsCallExpression(call) || call.Expression() != node || call.Parent.Kind != ast.KindReturnStatement || call.Parent.Expression() != call {
					reject(node, diagnostics.A_recursive_call_must_be_in_a_tail_position_of_a_tailRec_annotated_function)
				} else if len(call.Arguments()) > len(parameters) || call.AsCallExpression().QuestionDotToken != nil {
					unsupported(call, diagnostics.TailRec_Colon_recursive_calls_must_be_direct_calls_without_extra_arguments)
				} else {
					for _, parameter := range parameters[len(call.Arguments()):] {
						p := parameter.AsParameterDeclaration()
						if p.QuestionToken == nil && p.Initializer == nil {
							unsupported(call, diagnostics.TailRec_Colon_recursive_calls_must_supply_every_required_parameter)
						}
					}
					for _, arg := range call.Arguments() {
						if ast.IsSpreadElement(arg) {
							unsupported(arg, diagnostics.TailRec_Colon_spread_recursive_arguments_are_not_supported)
						}
					}
					if p := c.currentNeoscriptResult(call).Plan; p.Macro != "" || len(p.Operations) != 0 {
						unsupported(call, diagnostics.TailRec_Colon_recursive_calls_cannot_also_be_macros_or_extensions)
					}
					calls = append(calls, neoscript.TailCall{Call: call, Function: function, Arguments: call.Arguments()})
				}
			}
		}
		node.ForEachChild(func(child *ast.Node) bool { visit(child, nested); return false })
	}
	visit(function.Body(), 0)
	if !c.neoscriptTailRecTerminates(function.Body()) {
		unsupported(function.Body(), diagnostics.TailRec_Colon_the_function_must_end_with_an_unconditional_return_or_throw)
	}
	if !valid || len(calls) == 0 {
		return
	}

	safety := c.getNeoscriptTailRecSafety()
	if safety == nil {
		return
	}
	for _, node := range safety.writes[self] {
		unsupported(node, diagnostics.TailRec_Colon_the_recursive_function_binding_must_not_be_reassigned)
	}
	for _, node := range safety.directEvals[file] {
		unsupported(node, diagnostics.TailRec_Colon_direct_eval_in_the_containing_file_can_mutate_the_recursive_binding)
	}
	if valid {
		c.stageNeoscriptPlan(function, func(p *neoscript.NodePlan) {
			p.TailRecursion = plan
			p.TailCalls = calls
		})
	}
}

type neoscriptTailRecSafety struct {
	writes      map[*ast.Symbol][]*ast.Node
	directEvals map[*ast.SourceFile][]*ast.Node
}

func (c *Checker) getNeoscriptTailRecSafety() *neoscriptTailRecSafety {
	if c.neoscript.tailRecSafety != nil {
		return c.neoscript.tailRecSafety
	}
	safety := &neoscriptTailRecSafety{
		writes:      make(map[*ast.Symbol][]*ast.Node),
		directEvals: make(map[*ast.SourceFile][]*ast.Node),
	}
	for _, source := range c.program.SourceFiles() {
		if source.IsDeclarationFile {
			continue
		}
		var visit func(*ast.Node) bool
		visit = func(node *ast.Node) bool {
			c.checkNotCanceled()
			if c.isCanceled() {
				return true
			}
			if ast.IsIdentifier(node) && ast.IsAssignmentTarget(node) {
				var symbol *ast.Symbol
				if ast.IsShorthandPropertyAssignment(node.Parent) {
					// The shorthand name also declares a property; resolve its write to the lexical binding.
					symbol = c.GetShorthandAssignmentValueSymbol(node.Parent)
				} else {
					symbol = c.getSymbolAtLocation(node, true)
				}
				if symbol != nil {
					safety.writes[symbol] = append(safety.writes[symbol], node)
				}
			}
			if neoscriptIsDirectEval(node) {
				safety.directEvals[source] = append(safety.directEvals[source], node)
			}
			return node.ForEachChild(visit)
		}
		if visit(source.AsNode()) {
			return nil
		}
	}
	if c.isCanceled() {
		return nil
	}
	c.neoscript.tailRecSafety = safety
	return safety
}

// Arrows retain their enclosing call frame; ordinary nested functions do not.
func neoscriptTailRecOwnsFrame(node, function *ast.Node) bool {
	for scope := node.Parent; scope != nil; scope = scope.Parent {
		if scope == function {
			return true
		}
		if ast.IsClassLike(scope) || ast.IsFunctionLike(scope) && !ast.IsArrowFunction(scope) {
			return false
		}
	}
	return false
}

// Literal defaults can be reapplied on each logical call without evaluating
// expressions that depend on the original function's parameter environment.
func neoscriptTailRecLiteralDefault(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword, ast.KindNumericLiteral, ast.KindStringLiteral, ast.KindBigIntLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return true
	default:
		return false
	}
}

// Check that the function has no fallthrough path within its declared types.
// Switches require complete coverage and cannot contain escaping breaks.
func (c *Checker) neoscriptTailRecTerminates(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindReturnStatement, ast.KindThrowStatement:
		return true
	case ast.KindBlock:
		statements := node.AsBlock().Statements.Nodes
		return len(statements) != 0 && c.neoscriptTailRecTerminates(statements[len(statements)-1])
	case ast.KindIfStatement:
		n := node.AsIfStatement()
		return n.ElseStatement != nil && c.neoscriptTailRecTerminates(n.ThenStatement) && c.neoscriptTailRecTerminates(n.ElseStatement)
	case ast.KindSwitchStatement:
		clauses := node.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses.Nodes
		if len(clauses) == 0 {
			return false
		}
		hasDefault := false
		var hasBreak func(*ast.Node) bool
		hasBreak = func(n *ast.Node) bool {
			if ast.IsFunctionLike(n) || ast.IsClassLike(n) {
				return false
			}
			return ast.IsBreakStatement(n) || n.ForEachChild(hasBreak)
		}
		for _, clause := range clauses {
			hasDefault = hasDefault || clause.Kind == ast.KindDefaultClause
			if hasBreak(clause) {
				return false
			}
		}
		if !hasDefault && !c.isExhaustiveSwitchStatement(node) {
			return false
		}
		// Earlier clauses may return or fall through, but every fallthrough path
		// must eventually reach the terminal final clause.
		last := clauses[len(clauses)-1].Statements()
		return len(last) != 0 && c.neoscriptTailRecTerminates(last[len(last)-1])
	default:
		return !ast.IsBlock(node) && ast.IsExpression(node)
	}
}
