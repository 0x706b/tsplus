package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// Declaration collection must not follow JavaScript macro erasure: type uses
// inside an erased expression can still appear in the public declaration.
func (c *Checker) prepareNeoscriptDeclarations(file *ast.SourceFile) *neoscript.PreparedFile {
	var nodes []neoscript.PreparedNode
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsIdentifier(node) {
			c.neoscriptPreparedIdentifierSymbol(node)
		}
		result, selected := c.neoscript.results[node]
		plan := result.Plan.Clone()
		if global, ok := c.NeoscriptGlobalAtLocation(node); ok && ast.IsIdentifier(node) {
			plan.Globals = []neoscript.Global{{Identifier: node, Operation: global.Operation}}
		}
		if selected || len(plan.Globals) != 0 {
			c.prepareNeoscriptExportReferences(&plan, file)
			nodes = append(nodes, neoscript.PreparedNode{Node: node, Plan: plan})
		}
		node.ForEachChild(visit)
		return false
	}
	visit(file.AsNode())
	return neoscript.NewPreparedFile(file, neoscript.EmitDeclaration, nodes)
}

func (b *NodeBuilderImpl) neoscriptMacroCallSignature(signature *Signature) bool {
	for s := signature; s != nil; s = s.target {
		if b.ch.neoscriptMacroAnnotationOwner(s.declaration, "") != nil {
			return true
		}
	}
	return false
}

// Signature serialization creates fresh nodes rather than updating the source
// declaration. Preserve semantic annotation provenance for declaration emit.
func (b *NodeBuilderImpl) neoscriptDeclarationOrigin(node, declaration *ast.Node) {
	if declaration == nil {
		return
	}
	if ast.IsParameterDeclaration(declaration) {
		if !b.ch.hasNeoscriptAnnotation(declaration, neoscript.AnnotationAuto, "") {
			return
		}
	} else {
		declaration = b.ch.neoscriptMacroAnnotationOwner(declaration, "")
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
