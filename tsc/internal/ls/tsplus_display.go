package ls

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/ls/autoimport"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/spanmap"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// tsPlusCompanionAutoImport only inspects symbols owned by the acquired
// checker; exports from an auxiliary auto-import program remain ordinary types.
func tsPlusCompanionAutoImport(c *checker.Checker, program *compiler.Program, export *autoimport.Export) bool {
	var module *ast.Symbol
	if path, ok := export.ModuleID.AsPathKey(); ok {
		if file := program.GetSourceFileByPath(path); file != nil {
			module = file.Symbol
		}
	} else if specifier, ok := export.ModuleID.AsModuleSpecifier(); ok {
		module = c.TryFindAmbientModule(specifier.AsString())
	}
	if module == nil {
		return false
	}
	symbol := c.TryGetMemberInModuleExportsAndProperties(export.ExportName, module)
	return symbol != nil && len(c.TsPlusCompanionTags(symbol)) != 0
}

// getTsPlusCompletionDetails describes the candidate, not a different operation
// already written at the completion location (which may be a call callee).
func (l *LanguageService) getTsPlusCompletionDetails(c *checker.Checker, symbol *ast.Symbol, location *ast.Node, format lsproto.MarkupKind) (string, string, bool) {
	if symbol.Flags()&ast.SymbolFlagsTransient == 0 {
		return "", "", false
	}
	access := location
	if access.Parent != nil && ast.IsPropertyAccessExpression(access.Parent) && access.Parent.Name() == access {
		access = access.Parent
	}
	if !ast.IsPropertyAccessExpression(access) {
		return "", "", false
	}
	for _, candidate := range c.TsPlusCompletionSymbols(access.Expression()) {
		if candidate.Name() == symbol.Name() && candidate.ValueDeclaration() == symbol.ValueDeclaration() {
			detail := "(property) " + symbol.Name() + ": " + c.TypeToStringEx(c.GetTypeOfSymbolAtLocation(symbol, location), location, typeFormatFlags|checker.TypeFormatFlagsOmitThisParameter, nil)
			documentation := getDocumentationFromDeclaration(l.documentationLocationMapper(spanmap.FeatureCompletion), c, symbol, symbol.ValueDeclaration(), location, format, false /*commentOnly*/)
			return detail, documentation, true
		}
	}
	return "", "", false
}

// getTsPlusQuickInfo formats the selected operation while retaining documentation
// from its backing declaration and the caller's original source-token range.
func (l *LanguageService) getTsPlusQuickInfo(c *checker.Checker, selection checker.TsPlusSelection, node *ast.Node, format lsproto.MarkupKind, vc *checker.VerbosityContext, vsCapability bool) (string, string, string, []*lsproto.VSClassifiedTextRun) {
	signature := selection.Editor
	if signature == nil {
		owner := node
		if owner.Parent != nil && ast.IsPropertyAccessExpression(owner.Parent) && owner.Parent.Name() == owner {
			owner = owner.Parent
		}
		if owner.Parent != nil && ast.IsCallExpression(owner.Parent) && owner.Parent.Expression() == owner {
			signature = c.GetResolvedSignature(owner.Parent)
		}
	}
	writer := newDisplayPartsWriter(vsCapability)
	kind := "method"
	switch selection.Operation.Kind {
	case tsplus.AnnotationGetter:
		kind = "property"
	case tsplus.AnnotationOperator, tsplus.AnnotationPipeableOperator:
		kind = "operator"
	case tsplus.AnnotationIndexer, tsplus.AnnotationPipeableIndexer:
		kind = "index"
	case tsplus.AnnotationStatic:
		if signature == nil {
			kind = "property"
		}
	}
	name := selection.Operation.Name
	if name == "__call" {
		kind = "call"
		if ast.IsIdentifier(node) {
			name = node.Text()
		} else {
			name = selection.Operation.ExportName
		}
	}
	writer.WritePunctuation("(")
	writer.Write(kind)
	writer.WritePunctuation(") ")
	writer.Write(name)
	flags := typeFormatFlags | checker.TypeFormatFlagsOmitThisParameter
	if selection.Operation.Kind == tsplus.AnnotationGetter && signature != nil {
		writer.WritePunctuation(": ")
		writer.Write(c.TypeToStringEx(c.GetReturnTypeOfSignature(signature), node, flags, vc))
	} else if signature != nil {
		signature = c.TsPlusDisplaySignature(signature, true, -1)
		writer.Write(c.SignatureToStringEx(signature, node, flags, vc))
	} else if selection.Symbol != nil {
		writer.WritePunctuation(": ")
		writer.Write(c.TypeToStringEx(c.GetTypeOfSymbolAtLocation(selection.Symbol, node), node, flags, vc))
	}
	mapper := l.documentationLocationMapper(spanmap.FeatureHover)
	documentation := getDocumentationForSymbol(mapper, c, selection.Symbol, node, selection.Operation.Declaration, format, false /*commentOnly*/)
	var vsDocumentation string
	if vsCapability {
		vsDocumentation = getDocumentationForSymbol(mapper, c, selection.Symbol, node, selection.Operation.Declaration, lsproto.MarkupKindPlainText, true /*commentOnly*/)
	}
	return writer.String(), documentation, vsDocumentation, writer.GetRuns()
}

func writeKindConstraint(c *checker.Checker, dpw *displayPartsWriter, writeType func(*checker.Type, *ast.Node, checker.TypeFormatFlags), kps []*checker.Type, flags checker.TypeFormatFlags) {
	if len(kps) == 0 {
		return
	}
	dpw.WriteKeyword(" extends ")
	dpw.Write("Kind")
	dpw.WritePunctuation("<")
	for i, kp := range kps {
		if i != 0 {
			dpw.WritePunctuation(", ")
		}
		variance := c.GetKindSlotVariance(kp)
		switch variance {
		case checker.VarianceFlagsCovariant:
			dpw.Write("Out")
			dpw.WritePunctuation("<")
		case checker.VarianceFlagsContravariant:
			dpw.Write("In")
			dpw.WritePunctuation("<")
		}
		if cons := c.GetConstraintOfTypeParameter(kp); cons != nil {
			writeType(cons, nil, flags)
		} else {
			dpw.Write("_")
		}
		if variance == checker.VarianceFlagsCovariant || variance == checker.VarianceFlagsContravariant {
			dpw.WritePunctuation(">")
		}
	}
	dpw.WritePunctuation(">")
}
