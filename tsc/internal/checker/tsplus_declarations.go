package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// Declaration collection must not follow JavaScript macro erasure: type uses
// inside an erased expression can still appear in the public declaration.
func (c *Checker) prepareTsPlusDeclarations(file *ast.SourceFile) *tsplus.PreparedFile {
	var nodes []tsplus.PreparedNode
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsIdentifier(node) {
			c.tsPlusPreparedIdentifierSymbol(node)
		}
		result, selected := c.tsPlus.results[node]
		plan := result.Plan.Clone()
		if global, ok := c.TsPlusGlobalAtLocation(node); ok && ast.IsIdentifier(node) {
			plan.Globals = []tsplus.Global{{Identifier: node, Operation: global.Operation}}
		}
		if selected || len(plan.Globals) != 0 {
			c.prepareTsPlusExportReferences(&plan, file)
			nodes = append(nodes, tsplus.PreparedNode{Node: node, Plan: plan})
		}
		node.ForEachChild(visit)
		return false
	}
	visit(file.AsNode())
	return tsplus.NewPreparedFile(file, tsplus.EmitDeclaration, nodes)
}

func (b *NodeBuilderImpl) tsPlusMacroCallSignature(signature *Signature) bool {
	for s := signature; s != nil; s = s.target {
		if b.ch.tsPlusMacroAnnotationOwner(s.declaration, "") != nil {
			return true
		}
	}
	return false
}

// Signature serialization creates fresh nodes rather than updating the source
// declaration. Preserve semantic annotation provenance for declaration emit.
func (b *NodeBuilderImpl) tsPlusDeclarationOrigin(node, declaration *ast.Node) {
	if declaration == nil {
		return
	}
	if ast.IsParameterDeclaration(declaration) {
		if !b.ch.hasTsPlusAnnotation(declaration, tsplus.AnnotationAuto, "") {
			return
		}
	} else {
		declaration = b.ch.tsPlusMacroAnnotationOwner(declaration, "")
		if declaration == nil {
			return
		}
		if ast.IsVariableDeclaration(declaration) {
			declaration = declaration.Parent.Parent
		}
	}
	b.e.SetOriginal(node, declaration)
	if b.ctx.enclosingFile == ast.GetSourceFileOfNode(declaration) {
		b.e.AssignCommentRange(node, declaration)
	}
}
