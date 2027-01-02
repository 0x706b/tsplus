package printer

import "github.com/0x706b/neoscript/tsc/internal/ast"

// Declaration metadata is part of the consumable API, not removable prose.
func (p *Printer) emitSemanticLeadingComments(node *ast.Node) {
	if p.currentSourceFile == nil || ast.IsSourceFile(node) || p.emitContext.EmitFlags(node)&EFNoLeadingComments != 0 {
		return
	}
	for _, comment := range p.emitContext.GetSyntheticLeadingComments(node) {
		if comment.Semantic {
			p.emitLeadingSynthesizedComment(comment)
		}
	}
}
