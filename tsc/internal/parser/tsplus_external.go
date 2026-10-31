package parser

import (
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// ExtractTsPlusExternalAnnotations validates an external overlay with the same
// payload grammar and collection boundaries as source annotations. Parsed nodes
// and their JSDoc caches are never changed.
func ExtractTsPlusExternalAnnotations(file, metadata *ast.SourceFile, location string, span core.TextRange, definitions []tsplus.ExternalDefinition) ([]tsplus.Annotation, []*ast.Diagnostic) {
	e := tsPlusExtractor{file: file, registry: make(map[*ast.Node]bool)}
	e.collect(file.Statements.Nodes, false)
	e.diagnostics = nil
	e.file = metadata
	escapedTags := strings.Contains(file.Text(), `@\u`)
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		owner, declaration, kind := node, node, ""
		switch node.Kind {
		case ast.KindFunctionDeclaration:
			kind = "function"
		case ast.KindVariableStatement:
			ds := node.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes
			if len(ds) == 1 {
				declaration, kind = ds[0], "const"
			}
		case ast.KindInterfaceDeclaration:
			kind = "interface"
		case ast.KindClassDeclaration:
			kind = "class"
		case ast.KindTypeAliasDeclaration:
			kind = "type"
		}
		if kind != "" && declaration.Name() != nil && declaration.Name().Kind == ast.KindIdentifier {
			blocked := false
			docs := owner.JSDoc(file)
			if escapedTags && owner.Flags&ast.NodeFlagsHasJSDoc != 0 {
				docs = parseJSDocForNodeWorker(file, owner, true)
			}
			if len(docs) > 0 && docs[0].AsJSDoc().Tags != nil {
				for _, tag := range docs[0].AsJSDoc().Tags.Nodes {
					blocked = blocked || tag.TagName().Text() == "tsplus"
				}
			}
			if !blocked {
				tags := []tsplus.ExternalTag{}
				for _, definition := range definitions {
					if definition.Kind == kind && definition.Name == declaration.Name().Text() {
						tags = append(tags, definition.Tags...)
					}
				}
				tags = append(tags, tsplus.ExternalTag{Payload: "location " + strconv.Quote(location), Span: span})
				e.external = tags
				if registered, collected := e.registry[declaration]; collected && !registered {
					for _, tag := range tags {
						for _, prefix := range tsPlusExportPrefixes {
							if strings.HasPrefix(tag.Payload, prefix) {
								e.diagnostics = append(e.diagnostics, ast.NewDiagnostic(metadata, tag.Span, diagnostics.Declaration_of_an_extension_must_be_exported))
								break
							}
						}
					}
				}
				if kind == "const" || kind == "function" {
					e.valueTags(declaration, owner)
				} else {
					e.typeTags(declaration)
				}
				e.external = nil
			}
		}
		node.ForEachChild(visit)
		return false
	}
	file.ForEachChild(visit)
	for i := range e.records {
		e.records[i].ExternalFile = metadata.FileName().AsString()
		if e.records[i].Kind != tsplus.AnnotationLocation {
			e.records[i].Location = location
		}
	}
	return e.records, e.diagnostics
}
