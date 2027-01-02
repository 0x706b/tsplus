package ls

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/ls/autoimport"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/spanmap"
)

// neoscriptCompanionAutoImport only inspects symbols owned by the acquired
// checker; exports from an auxiliary auto-import program remain ordinary types.
func neoscriptCompanionAutoImport(c *checker.Checker, program *compiler.Program, export *autoimport.Export) bool {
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
	return symbol != nil && len(c.NeoscriptCompanionTags(symbol)) != 0
}

// getNeoscriptCompletionDetails describes the candidate, not a different operation
// already written at the completion location (which may be a call callee).
func (l *LanguageService) getNeoscriptCompletionDetails(c *checker.Checker, symbol *ast.Symbol, location *ast.Node, format lsproto.MarkupKind) (string, string, bool) {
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
	for _, candidate := range c.NeoscriptCompletionSymbols(access.Expression()) {
		if candidate.Name() == symbol.Name() && candidate.ValueDeclaration() == symbol.ValueDeclaration() {
			detail := "(property) " + symbol.Name() + ": " + c.TypeToStringEx(c.GetTypeOfSymbolAtLocation(symbol, location), location, typeFormatFlags|checker.TypeFormatFlagsOmitThisParameter, nil)
			documentation := getDocumentationFromDeclaration(l.documentationLocationMapper(spanmap.FeatureCompletion), c, symbol, symbol.ValueDeclaration(), location, format, false /*commentOnly*/)
			return detail, documentation, true
		}
	}
	return "", "", false
}

// getNeoscriptQuickInfo formats the selected operation while retaining documentation
// from its backing declaration and the caller's original source-token range.
func (l *LanguageService) getNeoscriptQuickInfo(c *checker.Checker, selection checker.NeoscriptSelection, node *ast.Node, format lsproto.MarkupKind, vc *checker.VerbosityContext, vsCapability bool) (string, string, string, []*lsproto.VSClassifiedTextRun) {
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
	case neoscript.AnnotationGetter:
		kind = "property"
	case neoscript.AnnotationOperator, neoscript.AnnotationPipeableOperator:
		kind = "operator"
	case neoscript.AnnotationIndexer, neoscript.AnnotationPipeableIndexer:
		kind = "index"
	case neoscript.AnnotationStatic:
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
	if selection.Operation.Kind == neoscript.AnnotationGetter && signature != nil {
		writer.WritePunctuation(": ")
		writer.Write(c.TypeToStringEx(c.GetReturnTypeOfSignature(signature), node, flags, vc))
	} else if signature != nil {
		signature = c.NeoscriptDisplaySignature(signature, true, -1)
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

func writeHKTMarkerQuickInfo(dpw *displayPartsWriter, marker checker.HKTMarkerKind) bool {
	var description, name string
	classification := lsproto.ClassificationTypeNameKeyword
	switch marker {
	case checker.HKTMarkerKindConstraint:
		description, name = "type constructor kind", "Kind"
		classification = lsproto.ClassificationTypeNameInterfaceName
	case checker.HKTMarkerOut:
		description, name = "kind variance", "Out"
	case checker.HKTMarkerIn:
		description, name = "kind variance", "In"
	case checker.HKTMarkerInOut:
		description, name = "kind variance", "InOut"
	case checker.HKTMarkerForall:
		description, name = "quantified type parameter", "Forall"
	case checker.HKTMarkerPlaceholder:
		description, name = "type placeholder", "_"
		classification = lsproto.ClassificationTypeNameTypeParameterName
	default:
		return false
	}
	dpw.WritePunctuation("(")
	dpw.Write(description)
	dpw.WritePunctuation(") ")
	dpw.WriteClassified(name, classification)
	return true
}

func getHKTCompletionItems(c *checker.Checker, contextToken *ast.Node) []*CompletionItem {
	var items []*CompletionItem
	for _, marker := range c.GetHKTCompletionMarkers(contextToken) {
		var name string
		kind := lsproto.CompletionItemKindKeyword
		switch marker {
		case checker.HKTMarkerKindConstraint:
			name, kind = "Kind", lsproto.CompletionItemKindTypeParameter
		case checker.HKTMarkerOut:
			name = "Out"
		case checker.HKTMarkerIn:
			name = "In"
		case checker.HKTMarkerInOut:
			name = "InOut"
		case checker.HKTMarkerForall:
			name = "Forall"
		case checker.HKTMarkerPlaceholder:
			name, kind = "_", lsproto.CompletionItemKindTypeParameter
		default:
			continue
		}
		items = append(items, &CompletionItem{CompletionItem: &lsproto.CompletionItem{
			Label: name, Kind: new(kind), SortText: new(string(SortTextLocationPriority)),
		}})
	}
	return items
}

func writeKindConstraint(c *checker.Checker, dpw *displayPartsWriter, writeType func(*checker.Type, *ast.Node, checker.TypeFormatFlags), kps []*checker.Type, flags checker.TypeFormatFlags) {
	if len(kps) == 0 {
		return
	}
	dpw.WriteKeyword(" extends ")
	dpw.WriteClassified("Kind", lsproto.ClassificationTypeNameInterfaceName)
	dpw.WritePunctuation("<")
	for i, kp := range kps {
		if i != 0 {
			dpw.WritePunctuation(", ")
		}
		variance := c.GetKindSlotVariance(kp)
		switch variance {
		case checker.VarianceFlagsCovariant:
			dpw.WriteClassified("Out", lsproto.ClassificationTypeNameKeyword)
			dpw.WritePunctuation("<")
		case checker.VarianceFlagsContravariant:
			dpw.WriteClassified("In", lsproto.ClassificationTypeNameKeyword)
			dpw.WritePunctuation("<")
		}
		if cons := c.GetConstraintOfTypeParameter(kp); cons != nil {
			writeType(cons, nil, flags)
		} else {
			dpw.WriteClassified("_", lsproto.ClassificationTypeNameTypeParameterName)
		}
		if variance == checker.VarianceFlagsCovariant || variance == checker.VarianceFlagsContravariant {
			dpw.WritePunctuation(">")
		}
	}
	dpw.WritePunctuation(">")
}
