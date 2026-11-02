package ls

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
)

func (l *LanguageService) tsPlusReferenceEntries(ctx context.Context, c *checker.Checker, node *ast.Node, files []*ast.SourceFile) []*SymbolAndEntries {
	nodes, err := c.TsPlusReferenceNodes(ctx, node, files)
	if err != nil || len(nodes) == 0 {
		return nil
	}
	symbol := c.GetSymbolAtLocation(node)
	if selection, ok := c.TsPlusSelectionAtLocation(node); ok {
		symbol = selection.Symbol
	}
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = c.GetAliasedSymbol(symbol)
	}
	entries := make([]*ReferenceEntry, 0, len(nodes))
	for _, reference := range nodes {
		entries = append(entries, &ReferenceEntry{kind: entryKindNode, node: reference})
	}
	return []*SymbolAndEntries{NewSymbolAndEntries(definitionKindSymbol, nil, symbol, entries)}
}

func deduplicateTsPlusReferences(groups []*SymbolAndEntries) []*SymbolAndEntries {
	seen := make(map[*ast.Node]bool)
	for _, group := range groups {
		entries := group.references[:0]
		for _, entry := range group.references {
			if entry.node == nil || !seen[entry.node] {
				entries = append(entries, entry)
				if entry.node != nil {
					seen[entry.node] = true
				}
			}
		}
		group.references = entries
	}
	return groups
}
