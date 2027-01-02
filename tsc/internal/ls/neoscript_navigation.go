package ls

import (
	"context"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/astnav"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
)

func (l *LanguageService) neoscriptReferenceEntries(ctx context.Context, c *checker.Checker, node *ast.Node, files []*ast.SourceFile) []*SymbolAndEntries {
	search := c.NeoscriptReferencesAtLocation(node)
	if search == nil {
		return nil
	}
	var nodes []*ast.Node
	for _, file := range files {
		if ctx.Err() != nil {
			return nil
		}
		var references []*ast.Node
		seen := make(map[*ast.Node]bool)
		for _, declaration := range search.Declarations {
			if ast.GetSourceFileOfNode(declaration) == file {
				references = append(references, declaration)
				seen[declaration] = true
			}
		}
		for _, candidate := range neoscriptReferenceCandidates(ctx, file, search) {
			matches, err := c.NeoscriptReferenceMatches(ctx, search, candidate)
			if err != nil {
				return nil
			}
			if matches && !seen[candidate] {
				seen[candidate] = true
				references = append(references, candidate)
			}
		}
		slices.SortStableFunc(references, func(a, b *ast.Node) int { return a.Pos() - b.Pos() })
		nodes = append(nodes, references...)
	}
	if ctx.Err() != nil || len(nodes) == 0 {
		return nil
	}
	symbol := c.GetSymbolAtLocation(node)
	if selection, ok := c.NeoscriptSelectionAtLocation(node); ok {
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

// neoscriptReferenceCandidates shares ordinary reference search's name-table and
// token-position filtering. Punctuation families enumerate only their source
// tokens, then use AST token ownership to exclude comments, strings, and native
// syntax before asking the checker about semantics.
func neoscriptReferenceCandidates(ctx context.Context, file *ast.SourceFile, search *checker.NeoscriptReferenceSearch) []*ast.Node {
	var candidates []*ast.Node
	seen := make(map[*ast.Node]bool)
	add := func(node *ast.Node) {
		if node != nil && !seen[node] {
			seen[node] = true
			candidates = append(candidates, node)
		}
	}
	for _, name := range search.Names {
		if _, ok := file.GetNameTable()[name]; !ok {
			continue
		}
		for _, pos := range astnav.GetPossibleSymbolReferencePositions(file, name, nil) {
			if ctx.Err() != nil {
				return nil
			}
			node := astnav.GetTouchingPropertyName(file, pos)
			if isValidReferencePosition(node, name) && ast.IsIdentifier(node) {
				add(node)
			}
		}
		// The ordinary raw-name search does not find Unicode escapes. Locate
		// escape-bearing tokens without falling back to a whole-file AST walk.
		for offset := 0; offset < len(file.Text()); {
			if ctx.Err() != nil {
				return nil
			}
			index := strings.Index(file.Text()[offset:], `\u`)
			if index < 0 {
				break
			}
			pos := offset + index
			offset = pos + 2
			node := astnav.GetTokenAtPosition(file, pos)
			if ast.IsIdentifier(node) && node.Text() == name && scanner.GetTokenPosOfNode(node, file, false) <= pos && pos < node.End() {
				add(node)
			}
		}
	}
	punctuation := slices.Clone(search.Operators)
	if search.Indexers {
		punctuation = append(punctuation, "[")
	}
	if search.Calls {
		punctuation = append(punctuation, "(")
	}
	for _, text := range punctuation {
		if text == "" {
			continue
		}
		for offset := 0; offset < len(file.Text()); {
			if ctx.Err() != nil {
				return nil
			}
			index := strings.Index(file.Text()[offset:], text)
			if index < 0 {
				break
			}
			pos := offset + index
			offset = pos + len(text)
			token := astnav.GetTokenAtPosition(file, pos)
			if scanner.GetTokenPosOfNode(token, file, false) != pos {
				continue
			}
			parent := token.Parent
			if parent == nil {
				continue
			}
			switch {
			case text == "[" && token.Kind == ast.KindOpenBracketToken && ast.IsElementAccessExpression(parent):
				add(token)
			case text == "(" && token.Kind == ast.KindOpenParenToken && ast.IsCallExpression(parent):
				callee := ast.SkipOuterExpressions(parent.Expression(), ast.OEKParentheses|ast.OEKTypeAssertions|ast.OEKNonNullAssertions|ast.OEKSatisfies)
				if ast.IsIdentifier(callee) {
					add(callee)
				} else if ast.IsPropertyAccessExpression(callee) {
					add(callee.Name())
				} else {
					add(token)
				}
			case ast.IsBinaryExpression(parent) && parent.AsBinaryExpression().OperatorToken == token && scanner.TokenToString(token.Kind) == text:
				add(token)
			}
		}
	}
	return candidates
}

func deduplicateNeoscriptReferences(groups []*SymbolAndEntries) []*SymbolAndEntries {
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
