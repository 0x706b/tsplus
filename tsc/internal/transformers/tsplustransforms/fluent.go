package tsplustransforms

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// FluentTransformer lowers only operations selected on the original call nodes.
// All names and imports are materialized before the printer releases the checker.
type FluentTransformer struct {
	transformers.Transformer
	resolver    printer.EmitResolver
	operations  map[*ast.Node]tsplus.Operation
	traces      map[*ast.Node][]tsplus.Trace
	locations   map[*ast.SourceFile]string
	imports     map[string]*ast.Node
	importOrder []string
	reused      map[string]*ast.Node
	locals      map[*ast.Node]*ast.Node
	localOrder  []tsplus.Operation
	source      *ast.SourceFile
}

func NewFluentTransformer(opts *transformers.TransformOptions, plan *tsplus.PreparedFile, locations map[*ast.SourceFile]string) *transformers.Transformer {
	tx := &FluentTransformer{resolver: opts.EmitResolver, operations: map[*ast.Node]tsplus.Operation{}, traces: map[*ast.Node][]tsplus.Trace{}, locations: locations, imports: map[string]*ast.Node{}, reused: map[string]*ast.Node{}, locals: map[*ast.Node]*ast.Node{}}
	if plan != nil {
		for entry := range plan.Nodes() {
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
	name := tx.Factory().NewUniqueNameEx("tsplus_module", printer.AutoGenerateOptions{Flags: printer.GeneratedIdentifierFlagsFileLevel | printer.GeneratedIdentifierFlagsAllowNameSubstitution})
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
func namespacePath(declaration *ast.Node) []*ast.Node {
	var names []*ast.Node
	for node := declaration.Parent; node != nil; node = node.Parent {
		if ast.IsModuleDeclaration(node) && ast.IsIdentifier(node.Name()) {
			names = append(names, node.Name())
		}
	}
	slices.Reverse(names)
	return names
}

func (tx *FluentTransformer) implementation(op tsplus.Operation) *ast.Node {
	if op.Source == tx.source {
		if name := tx.locals[op.Declaration]; name != nil {
			return tx.Factory().NewCallExpression(name, nil, nil, tx.Factory().NewNodeList(nil), ast.NodeFlagsNone)
		}
		name := tx.Factory().NewUniqueNameEx("tsplus_"+op.Declaration.Name().Text(), printer.AutoGenerateOptions{Flags: printer.GeneratedIdentifierFlagsFileLevel})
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
	return tx.Factory().NewPropertyAccessExpression(reference, nil, tx.Factory().NewIdentifier(op.ExportName), ast.NodeFlagsNone)
}

func (tx *FluentTransformer) visit(node *ast.Node) *ast.Node {
	if node.Kind == ast.KindSourceFile {
		return tx.visitSourceFile(node.AsSourceFile())
	}
	if op, ok := tx.operations[node]; ok {
		if result := tx.lowerExtension(node, op); result != nil {
			result.Loc = node.Loc
			tx.EmitContext().SetOriginal(result, node)
			return result
		}
	}
	return tx.Visitor().VisitEachChild(node)
}

func (tx *FluentTransformer) localImplementation(op tsplus.Operation) *ast.Node {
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
	if len(tx.operations) == 0 {
		return file.AsNode()
	}
	tx.source = file
	paths := map[string]bool{}
	for _, op := range tx.operations {
		if op.Source != file {
			path := op.Location
			if path == "" {
				path = tx.locations[op.Source]
			}
			paths[path] = true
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
	prologue, rest := tx.Factory().SplitStandardPrologue(visited.Statements.Nodes)
	statements := slices.Clone(prologue)
	for _, path := range tx.importOrder {
		if original := tx.reused[path]; original != nil {
			reference := tx.Factory().NewIdentifier(original.Name().Text())
			tx.resolver.SetReferencedImportDeclaration(reference, original)
			// A hoisted accessor, unlike a const alias, is available when an ESM
			// dependency calls back into this module during cyclic initialization.
			body := tx.Factory().NewBlock(tx.Factory().NewNodeList([]*ast.Node{tx.Factory().NewReturnStatement(reference)}), true)
			statements = append(statements, tx.Factory().NewFunctionDeclaration(nil, nil, tx.imports[path].Name(), nil, tx.Factory().NewNodeList(nil), nil, nil, body))
		} else {
			clause := tx.Factory().NewImportClause(ast.KindUnknown, nil, tx.imports[path])
			declaration := tx.Factory().NewImportDeclaration(nil, clause, tx.Factory().NewStringLiteral(path, ast.TokenFlagsNone), nil)
			statements = append(statements, declaration)
		}
	}
	// Hoisted accessors retain live local function and value bindings without
	// capturing a same-spelled parameter at an extension use site.
	for _, op := range tx.localOrder {
		body := tx.Factory().NewBlock(tx.Factory().NewNodeList([]*ast.Node{tx.Factory().NewReturnStatement(tx.localImplementation(op))}), true)
		statements = append(statements, tx.Factory().NewFunctionDeclaration(nil, nil, tx.locals[op.Declaration], nil, tx.Factory().NewNodeList(nil), nil, nil, body))
	}
	statements = append(statements, rest...)
	return tx.Factory().UpdateSourceFile(visited, tx.Factory().NewNodeList(statements), visited.EndOfFileToken)
}
