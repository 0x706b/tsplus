package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func (c *Checker) checkTsPlusTailRecursions(file *ast.SourceFile) {
	if file.IsDeclarationFile || c.compilerOptions.TsPlusEnabled.IsFalse() {
		return
	}
	for _, entry := range c.tsPlus.declarations {
		a := entry.annotation
		if a.Kind == tsplus.AnnotationTailRec && a.ID.File.Source == file {
			c.checkTsPlusTailRecursion(a.Declaration)
		}
	}
}

func (c *Checker) checkTsPlusTailRecursion(declaration *ast.Node) {
	valid := true
	reject := func(node *ast.Node, message *diagnostics.Message, args ...any) {
		valid = false
		c.stageTsPlusDiagnostic(declaration, NewDiagnosticForNode(node, message, args...))
	}
	unsupported := func(node *ast.Node, reason string) {
		reject(node, diagnostics.Invalid_ts_plus_input_Colon_0, "tailRec: "+reason)
	}
	function := tsplus.TailRecFunction(declaration)
	if function == nil {
		reject(declaration, diagnostics.Invalid_declaration_annotated_as_tailRec)
		return
	}
	if ast.HasSyntacticModifier(function, ast.ModifierFlagsAsync) || ast.IsFunctionDeclaration(function) && function.AsFunctionDeclaration().AsteriskToken != nil {
		unsupported(function, "async and generator functions are not supported")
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
		if p.Initializer != nil || p.DotDotDotToken != nil || p.QuestionToken != nil || parameter.Name().Text() == "this" {
			unsupported(parameter, "parameters must be required identifiers without defaults or rest")
		}
		parameterSymbols[c.getSymbolOfDeclaration(parameter)] = i
	}
	self := c.getSymbolOfDeclaration(declaration)
	if self == nil || len(self.Declarations()) != 1 {
		unsupported(declaration, "the recursive binding must have a single declaration")
		return
	}
	file := ast.GetSourceFileOfNode(declaration)
	if ast.IsFunctionDeclaration(declaration) && declaration.Parent == file.AsNode() && !ast.IsExternalOrCommonJSModule(file) {
		unsupported(declaration, "script-global function bindings can be replaced through the global object; use a module or a const arrow")
		return
	}
	plan := &tsplus.TailRecursion{Declaration: declaration, Parameters: parameters}
	var calls []tsplus.TailCall
	var visit func(*ast.Node, int)
	visit = func(node *ast.Node, nested int) {
		c.checkNotCanceled()
		if ast.IsPartOfTypeNode(node) {
			return
		}
		if ast.IsFunctionLike(node) || ast.IsClassLike(node) {
			unsupported(node, "nested functions and classes can capture per-call bindings")
			nested++
		}
		switch node.Kind {
		case ast.KindTryStatement, ast.KindWithStatement, ast.KindConditionalExpression, ast.KindForOfStatement:
			unsupported(node, "protected regions, iterator cleanup, with statements, and ternaries are not supported")
		case ast.KindThisKeyword, ast.KindSuperKeyword, ast.KindMetaProperty, ast.KindAwaitExpression, ast.KindYieldExpression:
			unsupported(node, "call-frame-sensitive and suspending expressions are not supported")
		case ast.KindVariableDeclarationList:
			if node.Flags&ast.NodeFlagsBlockScoped == 0 || node.Flags&ast.NodeFlagsUsing != 0 {
				unsupported(node, "function-scoped var and resource-management locals are not supported")
			}
		}
		if tsPlusTailRecDirectEval(node) {
			unsupported(node, "direct eval is not supported")
		}
		result := c.currentTsPlusResult(node).Plan
		if len(result.Lazy) != 0 || len(result.Evidence) != 0 || len(result.Auto) != 0 || len(result.Do) != 0 || result.Pipeable != nil || len(result.Traces) != 0 {
			unsupported(node, "evidence, lazy conversion, Do, generated pipeables, and injected traces require per-call capture validation")
		}
		if ast.IsShorthandPropertyAssignment(node) {
			if node.Name().Text() == "arguments" {
				unsupported(node, "arguments is not supported")
			}
			if c.GetShorthandAssignmentValueSymbol(node) == self {
				reject(node, diagnostics.A_recursive_call_must_be_in_a_tail_position_of_a_tailRec_annotated_function)
			}
			if i, ok := parameterSymbols[c.GetShorthandAssignmentValueSymbol(node)]; ok {
				plan.References = append(plan.References, tsplus.TailReference{Node: node, Parameter: i})
			}
		}
		if ast.IsIdentifier(node) && !ast.IsDeclarationName(node) && !(node.Parent != nil && ast.IsShorthandPropertyAssignment(node.Parent)) {
			if node.Text() == "arguments" {
				unsupported(node, "arguments is not supported")
			}
			symbol := c.getSymbolAtLocation(node, true)
			if i, ok := parameterSymbols[symbol]; ok {
				plan.References = append(plan.References, tsplus.TailReference{Node: node, Parameter: i})
			}
			if symbol == self {
				call := node.Parent
				if nested != 0 {
					reject(node, diagnostics.A_recursive_call_cannot_cross_a_function_boundary_in_a_tailRec_annotated_function)
				} else if !ast.IsCallExpression(call) || call.Expression() != node || call.Parent.Kind != ast.KindReturnStatement || call.Parent.Expression() != call {
					reject(node, diagnostics.A_recursive_call_must_be_in_a_tail_position_of_a_tailRec_annotated_function)
				} else if len(call.Arguments()) != len(parameters) || call.AsCallExpression().QuestionDotToken != nil {
					unsupported(call, "recursive calls must supply every parameter in a direct call")
				} else {
					for _, arg := range call.Arguments() {
						if ast.IsSpreadElement(arg) {
							unsupported(arg, "spread recursive arguments are not supported")
						}
					}
					if p := c.currentTsPlusResult(call).Plan; p.Macro != "" || len(p.Operations) != 0 {
						unsupported(call, "recursive calls cannot also be macros or extensions")
					}
					calls = append(calls, tsplus.TailCall{Call: call, Function: function, Arguments: call.Arguments()})
				}
			}
		}
		node.ForEachChild(func(child *ast.Node) bool { visit(child, nested); return false })
	}
	visit(function.Body(), 0)
	if !tsPlusTailRecTerminates(function.Body()) {
		unsupported(function.Body(), "the function must end with an unconditional return or throw")
	}
	// A mutable self binding could select a different function on the next call.
	// Eval in the same file can mutate bindings without an assignment AST node.
	var checkWrites func(*ast.Node) bool
	checkWrites = func(node *ast.Node) bool {
		c.checkNotCanceled()
		if ast.IsIdentifier(node) && ast.IsAssignmentTarget(node) && c.getSymbolAtLocation(node, true) == self {
			unsupported(node, "the recursive function binding must not be reassigned")
		}
		if tsPlusTailRecDirectEval(node) && ast.GetSourceFileOfNode(node) == file {
			unsupported(node, "direct eval in the containing file can mutate the recursive binding")
		}
		node.ForEachChild(checkWrites)
		return false
	}
	for _, source := range c.program.SourceFiles() {
		if !source.IsDeclarationFile {
			checkWrites(source.AsNode())
		}
	}
	if valid && len(calls) != 0 {
		c.stageTsPlusPlan(function, func(p *tsplus.NodePlan) {
			p.TailRecursion = plan
			p.TailCalls = calls
		})
	}
}

// Parentheses and runtime-erased wrappers preserve direct-eval semantics.
func tsPlusTailRecDirectEval(node *ast.Node) bool {
	if !ast.IsCallExpression(node) {
		return false
	}
	callee := ast.SkipOuterExpressions(node.Expression(), ast.OEKAll)
	return ast.IsIdentifier(callee) && callee.Text() == "eval"
}

// This deliberately proves only structural termination, rather than assuming a
// loop executes or a switch is exhaustive. A final return covers either case.
func tsPlusTailRecTerminates(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindReturnStatement, ast.KindThrowStatement:
		return true
	case ast.KindBlock:
		statements := node.AsBlock().Statements.Nodes
		return len(statements) != 0 && tsPlusTailRecTerminates(statements[len(statements)-1])
	case ast.KindIfStatement:
		n := node.AsIfStatement()
		return n.ElseStatement != nil && tsPlusTailRecTerminates(n.ThenStatement) && tsPlusTailRecTerminates(n.ElseStatement)
	default:
		return !ast.IsBlock(node) && ast.IsExpression(node)
	}
}
