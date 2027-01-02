package neoscripttransforms

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
)

// TailRecTransformer consumes complete validated function plans after neoscript
// expression lowering. Original-node links preserve identity across that pass.
type TailRecTransformer struct {
	transformers.Transformer
	plans map[*ast.Node]neoscript.NodePlan
}

func NewTailRecTransformer(opts *transformers.TransformOptions, prepared *neoscript.PreparedFile) *transformers.Transformer {
	tx := &TailRecTransformer{plans: map[*ast.Node]neoscript.NodePlan{}}
	if !opts.CompilerOptions.NeoscriptEnabled.IsFalse() && prepared != nil {
		for entry := range prepared.Nodes() {
			if entry.Plan.TailRecursion != nil && neoscript.TailRecFunction(entry.Plan.TailRecursion.Declaration) == entry.Node {
				tx.plans[entry.Node] = entry.Plan
			}
		}
	}
	return tx.NewTransformer(tx.visit, opts.Context)
}

func (tx *TailRecTransformer) visit(node *ast.Node) *ast.Node {
	if len(tx.plans) == 0 {
		return node
	}
	plan, ok := tx.plans[tx.EmitContext().MostOriginal(node)]
	if !ok {
		return tx.Visitor().VisitEachChild(node)
	}
	f := tx.Factory()
	tail := plan.TailRecursion
	label := f.NewUniqueName("tailRec")
	live := make([]*ast.Node, len(tail.Parameters))
	current := make([]*ast.Node, len(tail.Parameters))
	var declarations, iterationDeclarations []*ast.Node
	for i, parameter := range tail.Parameters {
		live[i] = f.NewUniqueName(parameter.Name().Text())
		current[i] = f.NewUniqueName(parameter.Name().Text())
		declarations = append(declarations, f.NewVariableDeclaration(live[i], nil, nil, node.Parameters()[i].Name()))
		iterationDeclarations = append(iterationDeclarations, f.NewVariableDeclaration(current[i], nil, nil, live[i]))
	}
	references := map[*ast.Node]int{}
	for _, reference := range tail.References {
		references[reference.Node] = reference.Parameter
	}
	for i, parameter := range node.Parameters() {
		// Earlier lowering may hygienically rename a trace parameter and all
		// references to it using a shared generated identifier.
		references[tx.EmitContext().MostOriginal(parameter.Name())] = i
	}
	calls := map[*ast.Node]bool{}
	for _, call := range plan.TailCalls {
		calls[call.Call] = true
	}
	var visitor *ast.NodeVisitor
	rewrite := func(n *ast.Node) *ast.Node {
		original := tx.EmitContext().MostOriginal(n)
		if ast.IsFunctionLike(n) && tx.plans[original].TailRecursion != nil {
			// Lower independent inner plans before redirecting their captures of
			// the outer logical call's parameter bindings.
			n = tx.visit(n)
		}
		if i, isReference := references[original]; isReference {
			value := current[i].AsIdentifier().Clone(f)
			if ast.IsShorthandPropertyAssignment(n) {
				tx.EmitContext().AssignSourceMapRange(value, n.Name())
				if initializer := n.AsShorthandPropertyAssignment().ObjectAssignmentInitializer; initializer != nil {
					value = f.NewBinaryExpression(nil, value, nil, f.NewToken(ast.KindEqualsToken), visitor.VisitNode(initializer))
				}
				prop := f.NewPropertyAssignment(nil, n.Name(), nil, nil, value)
				tx.EmitContext().AssignSourceMapRange(prop, n)
				return prop
			}
			tx.EmitContext().AssignSourceMapRange(value, n)
			return value
		}
		if ast.IsReturnStatement(n) && n.Expression() != nil && calls[tx.EmitContext().MostOriginal(n.Expression())] {
			var next, statements []*ast.Node
			arguments := n.Expression().Arguments()
			for i := range tail.Parameters {
				argument := f.NewVoidZeroExpression()
				if i < len(arguments) {
					argument = visitor.VisitNode(arguments[i])
				}
				name := f.NewUniqueName("next")
				next = append(next, name)
				decl := f.NewVariableDeclaration(name, nil, nil, argument)
				stmt := f.NewVariableStatement(nil, f.NewVariableDeclarationList(f.NewNodeList([]*ast.Node{decl}), ast.NodeFlagsConst))
				if i < len(arguments) {
					tx.EmitContext().AssignSourceMapRange(decl, arguments[i])
					tx.EmitContext().AssignSourceMapRange(stmt, arguments[i])
				}
				statements = append(statements, stmt)
			}
			for i, name := range next {
				value := name
				if initializer := tail.Parameters[i].AsParameterDeclaration().Initializer; initializer != nil {
					undefined := f.NewBinaryExpression(nil, name, nil, f.NewToken(ast.KindEqualsEqualsEqualsToken), f.NewVoidZeroExpression())
					value = f.NewConditionalExpression(undefined, f.NewToken(ast.KindQuestionToken), initializer, f.NewToken(ast.KindColonToken), name)
				}
				assignment := f.NewBinaryExpression(nil, live[i], nil, f.NewToken(ast.KindEqualsToken), value)
				statements = append(statements, f.NewExpressionStatement(assignment))
			}
			cont := f.NewContinueStatement(label)
			tx.EmitContext().AssignSourceMapRange(cont, n)
			statements = append(statements, cont)
			block := f.NewBlock(f.NewNodeList(statements), true)
			tx.EmitContext().AssignSourceMapRange(block, n)
			return block
		}
		return visitor.VisitEachChild(n)
	}
	visitor = tx.EmitContext().NewNodeVisitor(rewrite)
	body := visitor.VisitNode(node.Body())
	if !ast.IsBlock(body) {
		body = f.NewBlock(f.NewNodeList([]*ast.Node{f.NewReturnStatement(body)}), true)
	}
	prologue, rest := f.SplitStandardPrologue(body.AsBlock().Statements.Nodes)
	// Each logical call owns fresh mutable parameter bindings. Closures retain
	// that iteration's bindings rather than observing the next tail-call update.
	if len(iterationDeclarations) != 0 {
		iteration := f.NewVariableStatement(nil, f.NewVariableDeclarationList(f.NewNodeList(iterationDeclarations), ast.NodeFlagsLet))
		rest = append([]*ast.Node{iteration}, rest...)
	}
	rest = append(slices.Clip(rest), f.NewReturnStatement(nil))
	loopBody := f.UpdateBlock(body.AsBlock(), f.NewNodeList(rest), true)
	tx.EmitContext().AddEmitFlags(loopBody, printer.EFNoSourceMap|printer.EFNoTokenSourceMaps)
	loop := f.NewLabeledStatement(label, f.NewWhileStatement(f.NewTrueExpression(), loopBody))
	statements := slices.Clone(prologue)
	if len(declarations) != 0 {
		statements = append(statements, f.NewVariableStatement(nil, f.NewVariableDeclarationList(f.NewNodeList(declarations), ast.NodeFlagsLet)))
	}
	statements = append(statements, loop)
	body = f.NewBlock(newNodeListWithLoc(f, statements, body.AsBlock().Statements), true)
	if ast.IsFunctionDeclaration(node) {
		n := node.AsFunctionDeclaration()
		return f.UpdateFunctionDeclaration(n, n.Modifiers(), n.AsteriskToken, n.Name(), n.TypeParameters, n.Parameters, n.Type, n.FullSignature, body)
	}
	n := node.AsArrowFunction()
	return f.UpdateArrowFunction(n, n.Modifiers(), n.TypeParameters, n.Parameters, n.Type, n.FullSignature, n.EqualsGreaterThanToken, body)
}
