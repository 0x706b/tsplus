package neoscripttransforms

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
)

// FluentTransformer lowers checker-selected operations and evidence on original nodes.
// All names and imports are materialized before the printer releases the checker.
type FluentTransformer struct {
	transformers.Transformer
	resolver      printer.EmitResolver
	operations    map[*ast.Node]neoscript.Operation
	traces        map[*ast.Node][]neoscript.Trace
	plans         map[*ast.Node]neoscript.NodePlan
	lazy          map[*ast.Node]bool
	aliases       map[*ast.Node]*ast.Node
	evidenceNames map[int]*ast.Node
	locations     map[*ast.SourceFile]string
	imports       map[string]*ast.Node
	importOrder   []string
	reused        map[string]*ast.Node
	locals        map[*ast.Node]*ast.Node
	localOrder    []neoscript.Operation
	source        *ast.SourceFile
	importUses    map[*ast.Node]bool
	erasedImports map[*ast.Node]bool
	verbatim      bool
	sourceMap     bool

	// Binding ownership is collected before lowering; generated nodes need not
	// have parents, and nested evidence can refer to an enclosing constructor.
	evidenceDeclarations map[*ast.Node]*ast.Node
	parameterProperties  map[*ast.Node]bool
}

func newNodeListWithLoc(f *printer.NodeFactory, nodes []*ast.Node, original *ast.NodeList) *ast.NodeList {
	list := f.NewNodeList(nodes)
	if original != nil {
		list.Loc = original.Loc
	}
	return list
}

func NewFluentTransformer(opts *transformers.TransformOptions, plan *neoscript.PreparedFile, locations map[*ast.SourceFile]string) *transformers.Transformer {
	tx := &FluentTransformer{plans: map[*ast.Node]neoscript.NodePlan{}, lazy: map[*ast.Node]bool{}, aliases: map[*ast.Node]*ast.Node{}, resolver: opts.EmitResolver, operations: map[*ast.Node]neoscript.Operation{}, traces: map[*ast.Node][]neoscript.Trace{}, locations: locations, imports: map[string]*ast.Node{}, reused: map[string]*ast.Node{}, locals: map[*ast.Node]*ast.Node{}}
	tx.importUses = map[*ast.Node]bool{}
	tx.erasedImports = map[*ast.Node]bool{}
	tx.verbatim = opts.CompilerOptions.VerbatimModuleSyntax.IsTrue()
	tx.sourceMap = opts.CompilerOptions.SourceMap.IsTrue() || opts.CompilerOptions.InlineSourceMap.IsTrue()
	if plan != nil {
		for entry := range plan.Nodes() {
			tx.plans[entry.Node] = entry.Plan
			for _, conversion := range entry.Plan.Lazy {
				tx.lazy[conversion.Expression] = true
			}
			for _, op := range entry.Plan.Operations {
				if isRuntimeExtension(op.Kind) {
					tx.operations[entry.Node] = op
				}
			}
			tx.traces[entry.Node] = entry.Plan.Traces
		}
	}
	return tx.NewTransformer(tx.visit, opts.Context)
}

func (tx *FluentTransformer) namespace(path string) *ast.Node {
	if binding := tx.imports[path]; binding != nil {
		return tx.namespaceReference(path, binding.Name())
	}
	name := tx.Factory().NewUniqueNameEx("neoscript_module", printer.AutoGenerateOptions{Flags: printer.GeneratedIdentifierFlagsAllowNameSubstitution})
	binding := tx.Factory().NewNamespaceImport(name)
	if tx.reused[path] == nil {
		tx.resolver.SetReferencedImportDeclaration(name, binding)
	}
	tx.imports[path] = binding
	tx.importOrder = append(tx.importOrder, path)
	return tx.namespaceReference(path, name)
}

func (tx *FluentTransformer) namespaceReference(path string, name *ast.Node) *ast.Node {
	if tx.reused[path] != nil {
		return tx.Factory().NewCallExpression(name, nil, nil, tx.Factory().NewNodeList(nil), ast.NodeFlagsNone)
	}
	return name
}

// namespacePath follows syntactic namespace ownership, not exposed fluent names.
// String-literal ambient modules are import locations rather than runtime members.
// The only inputs are Operation.Declaration from checker-prepared metadata: these
// are original parsed declarations, including declarations in other source files,
// never nodes from a transform visitor. Their parsed ancestry is stable, so the
// AST ancestry accessor is safe here (unlike parents on emit-local nodes).
func namespacePath(declaration *ast.Node) []*ast.Node {
	var names []*ast.Node
	for node := declaration; node != nil; {
		child := node
		node = ast.FindAncestor(child, func(ancestor *ast.Node) bool {
			return ancestor != child && ast.IsModuleDeclaration(ancestor)
		})
		if node != nil && ast.IsIdentifier(node.Name()) {
			names = append(names, node.Name())
		}
	}
	slices.Reverse(names)
	return names
}

func (tx *FluentTransformer) memberAccess(reference *ast.Node, name string) *ast.Node {
	if !scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
		return tx.Factory().NewElementAccessExpression(reference, nil, tx.Factory().NewStringLiteral(name, ast.TokenFlagsNone), ast.NodeFlagsNone)
	}
	return tx.Factory().NewPropertyAccessExpression(reference, nil, tx.Factory().NewIdentifier(name), ast.NodeFlagsNone)
}

func (tx *FluentTransformer) implementation(op neoscript.Operation) *ast.Node {
	if op.Source == tx.source {
		if name := tx.locals[op.Declaration]; name != nil {
			return tx.Factory().NewCallExpression(name, nil, nil, tx.Factory().NewNodeList(nil), ast.NodeFlagsNone)
		}
		name := tx.Factory().NewUniqueName("neoscript_" + op.Declaration.Name().Text())
		tx.locals[op.Declaration] = name
		tx.localOrder = append(tx.localOrder, op)
		return tx.Factory().NewCallExpression(name, nil, nil, tx.Factory().NewNodeList(nil), ast.NodeFlagsNone)
	}
	path := op.Location
	if path == "" {
		path = tx.locations[op.Source]
	}
	reference := tx.namespace(path)
	for _, name := range namespacePath(op.Declaration) {
		reference = tx.Factory().NewPropertyAccessExpression(reference, nil, tx.Factory().NewIdentifier(name.Text()), ast.NodeFlagsNone)
	}
	return tx.memberAccess(reference, op.ExportName)
}

func (tx *FluentTransformer) visit(node *ast.Node) *ast.Node {
	if node.Kind == ast.KindSourceFile {
		return tx.visitSourceFile(node.AsSourceFile())
	}
	plan := tx.plans[node]
	if plan.ImportBinding != nil {
		tx.importUses[plan.ImportBinding] = true
	}
	if ast.IsIdentifier(node) && len(plan.Globals) != 0 {
		replacement := tx.implementation(plan.Globals[0].Operation)
		tx.EmitContext().AssignCommentAndSourceMapRanges(replacement, node)
		return tx.wrapLazy(node, replacement)
	}
	if ast.IsShorthandPropertyAssignment(node) {
		if global := tx.plans[node.Name()].Globals; len(global) != 0 {
			value := tx.implementation(global[0].Operation)
			tx.EmitContext().AssignSourceMapRange(value, node.Name())
			if initializer := node.AsShorthandPropertyAssignment().ObjectAssignmentInitializer; initializer != nil {
				value = tx.Factory().NewBinaryExpression(nil, value, nil, tx.Factory().NewToken(ast.KindEqualsToken), tx.Visitor().VisitNode(initializer))
			}
			prop := tx.Factory().NewPropertyAssignment(nil, node.Name(), nil, nil, value)
			tx.EmitContext().AssignCommentAndSourceMapRanges(prop, node)
			return prop
		}
	}
	if plan.Macro != "" {
		if result := tx.lowerMacro(node, plan.Macro); result != nil {
			return tx.wrapLazy(node, result)
		}
	}
	if plan.Pipeable != nil {
		tx.discardMacroImports(node.Expression())
		result := tx.generatePipeable(plan.Pipeable)
		tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)
		return tx.wrapLazy(node, result)
	}
	if len(plan.LocalAliases) != 0 {
		name := tx.localEvidenceName(plan.LocalAliases[0].Declaration).AsIdentifier().Clone(tx.Factory())
		if ast.IsShorthandPropertyAssignment(node) {
			tx.EmitContext().AssignSourceMapRange(name, node.Name())
			var value *ast.Node = name
			if initializer := node.AsShorthandPropertyAssignment().ObjectAssignmentInitializer; initializer != nil {
				value = tx.Factory().NewBinaryExpression(nil, name, nil, tx.Factory().NewToken(ast.KindEqualsToken), tx.Visitor().VisitNode(initializer))
			}
			prop := tx.Factory().NewPropertyAssignment(nil, node.Name(), nil, nil, value)
			tx.EmitContext().AssignCommentAndSourceMapRanges(prop, node)
			return prop
		}
		if ast.IsIdentifier(node) {
			tx.EmitContext().AssignCommentAndSourceMapRanges(name, node)
			return tx.wrapLazy(node, name)
		}
	}
	if len(plan.Evidence) != 0 {
		tx.discardMacroImports(node)
		tx.evidenceNames = map[int]*ast.Node{}
		result := tx.derivation(plan.Evidence[0])
		if tx.EmitContext().Original(result) != nil {
			result = tx.Factory().NewPartiallyEmittedExpression(result)
		}
		result.Loc = core.NewTextRange(-1, node.Loc.End())
		tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)
		tx.EmitContext().SetOriginal(result, node)
		return tx.wrapLazy(node, result)
	}
	if result := tx.optimizePipeableCall(node); result != nil {
		return tx.wrapLazy(node, result)
	}
	if len(plan.Do) != 0 {
		tx.discardMacroImports(node.Expression())
		return tx.lowerDo(node, plan.Do)
	}
	if op, ok := tx.operations[node]; ok {
		if result := tx.lowerExtension(node, op); result != nil {
			result.Loc = core.NewTextRange(-1, node.Loc.End())
			hasLeadingChild := (op.Kind == neoscript.AnnotationStatic && op.Receiver != nil) ||
				(op.Kind != neoscript.AnnotationStatic && (op.Receiver != nil || !ast.IsCallExpression(node)))
			if hasLeadingChild {
				tx.EmitContext().AssignSourceMapRange(result, node)
			} else {
				tx.EmitContext().AssignCommentAndSourceMapRanges(result, node)
			}
			tx.EmitContext().SetOriginal(result, node)
			return tx.wrapLazy(node, result)
		}
	}
	result := tx.Visitor().VisitEachChild(node)
	if ast.IsConstructorDeclaration(node) {
		result = tx.evidenceConstructor(node, result)
	}
	if (len(plan.Auto) != 0 || len(plan.Traces) != 0) && (ast.IsCallExpression(node) || ast.IsNewExpression(node)) {
		args := tx.traceArguments(node, tx.autoArguments(node, result.Arguments(), 0), 0)
		if ast.IsCallExpression(node) {
			call := result.AsCallExpression()
			result = tx.Factory().UpdateCallExpression(call, call.Expression, call.QuestionDotToken, call.TypeArguments, newNodeListWithLoc(tx.Factory(), args, call.Arguments), node.Flags)
		} else {
			call := result.AsNewExpression()
			result = tx.Factory().UpdateNewExpression(call, call.Expression, call.TypeArguments, newNodeListWithLoc(tx.Factory(), args, call.Arguments))
		}
	}
	return tx.wrapLazy(node, result)
}

func (tx *FluentTransformer) localImplementation(op neoscript.Operation) *ast.Node {
	names := namespacePath(op.Declaration)
	root := op.Declaration.Name()
	if len(names) > 0 {
		root = names[0]
	}
	reference := tx.Factory().NewIdentifier(root.Text())
	tx.EmitContext().SetOriginal(reference, root)
	var result *ast.Node = reference
	if len(names) > 0 {
		for _, name := range names[1:] {
			result = tx.Factory().NewPropertyAccessExpression(result, nil, tx.Factory().NewIdentifier(name.Text()), ast.NodeFlagsNone)
		}
	}
	if len(names) > 0 {
		result = tx.Factory().NewPropertyAccessExpression(result, nil, tx.Factory().NewIdentifier(op.Declaration.Name().Text()), ast.NodeFlagsNone)
	}
	return result
}

func (tx *FluentTransformer) visitSourceFile(file *ast.SourceFile) *ast.Node {
	if len(tx.plans) == 0 {
		return file.AsNode()
	}
	tx.source = file
	tx.collectEvidenceBindings(file.AsNode())
	paths := map[string]bool{}
	for _, plan := range tx.plans {
		for op := range plan.ReferencedOperations() {
			if op.Source != file {
				path := op.Location
				if path == "" {
					path = tx.locations[op.Source]
				}
				paths[path] = true
			}
		}
	}
	// Keep original namespace imports and every ordinary reference unchanged.
	// Reuse only the leading import block so CommonJS requires execute before
	// ordinary initializers can reach a reused namespace binding.
	for _, statement := range file.Statements.Nodes {
		if ast.IsPrologueDirective(statement) {
			continue
		}
		if !ast.IsImportDeclaration(statement) {
			break
		}
		decl := statement.AsImportDeclaration()
		clause := decl.ImportClause
		if clause == nil || clause.IsTypeOnly() {
			continue
		}
		binding := clause.AsImportClause().NamedBindings
		if binding != nil && ast.IsNamespaceImport(binding) && paths[decl.ModuleSpecifier.Text()] && tx.reused[decl.ModuleSpecifier.Text()] == nil {
			path := decl.ModuleSpecifier.Text()
			tx.reused[path] = binding
			tx.EmitContext().AddEmitFlags(binding, printer.EFReferencedAlias)
		}
	}
	visited := tx.Visitor().VisitEachChild(file.AsNode()).AsSourceFile()
	visited = tx.cleanMacroImports(visited)
	prologue, rest := tx.Factory().SplitStandardPrologue(visited.Statements.Nodes)
	statements := slices.Clone(prologue)
	for _, path := range tx.importOrder {
		if original := tx.reused[path]; original != nil {
			reference := tx.Factory().NewIdentifier(original.Name().Text())
			tx.resolver.SetReferencedImportDeclaration(reference, original)
			// A hoisted accessor, unlike a const alias, is available when an ESM
			// dependency calls back into this module during cyclic initialization.
			body := tx.Factory().NewBlock(tx.Factory().NewNodeList([]*ast.Node{tx.Factory().NewReturnStatement(reference)}), true)
			accessor := tx.Factory().NewFunctionDeclaration(nil, nil, tx.imports[path].Name(), nil, tx.Factory().NewNodeList(nil), nil, nil, body)
			tx.EmitContext().AddEmitFlags(accessor, printer.EFNoNestedSourceMaps)
			statements = append(statements, accessor)
		} else {
			clause := tx.Factory().NewImportClause(ast.KindUnknown, nil, tx.imports[path])
			declaration := tx.Factory().NewImportDeclaration(nil, clause, tx.Factory().NewStringLiteral(path, ast.TokenFlagsNone), nil)
			tx.EmitContext().AddEmitFlags(declaration, printer.EFNoNestedSourceMaps)
			statements = append(statements, declaration)
		}
	}
	// Hoisted accessors retain live local function and value bindings without
	// capturing a same-spelled parameter at an extension use site.
	for _, op := range tx.localOrder {
		body := tx.Factory().NewBlock(tx.Factory().NewNodeList([]*ast.Node{tx.Factory().NewReturnStatement(tx.localImplementation(op))}), true)
		accessor := tx.Factory().NewFunctionDeclaration(nil, nil, tx.locals[op.Declaration], nil, tx.Factory().NewNodeList(nil), nil, nil, body)
		tx.EmitContext().AddEmitFlags(accessor, printer.EFNoNestedSourceMaps)
		statements = append(statements, accessor)
	}
	statements = append(statements, rest...)
	return tx.Factory().UpdateSourceFile(visited, newNodeListWithLoc(tx.Factory(), statements, visited.Statements), visited.EndOfFileToken)
}
