package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

type neoscriptImportLocationProgram interface {
	NeoscriptImportLocation(path string) (string, *ast.Diagnostic)
	NeoscriptResolveEmitModule(file *ast.SourceFile, location string) *ast.SourceFile
}

// A location may name a public barrel rather than the defining module. Prefer
// the recorded spelling when exported there, otherwise follow export aliases
// by symbol identity. Unresolved locations retain their declared import ABI.
func (c *Checker) neoscriptExportReference(op neoscript.Operation, file *ast.SourceFile) neoscript.Operation {
	return c.neoscriptExportReferenceWithMode(op, file, false)
}

func (c *Checker) neoscriptExportReferenceWithMode(op neoscript.Operation, file *ast.SourceFile, runtimeOnly bool) neoscript.Operation {
	if op.Declaration == nil || op.Source == nil || op.Source == file || op.Kind == neoscript.AnnotationGlobalImport {
		return op
	}
	location := op.Location
	if location == "" && !runtimeOnly {
		if host, ok := c.program.(neoscriptImportLocationProgram); ok {
			location, _ = host.NeoscriptImportLocation(op.Source.FileName().AsString())
		}
	}
	if location == "" {
		return op
	}
	var module *ast.Symbol
	for _, specifier := range file.Imports() {
		if specifier.Text() == location {
			module = c.resolveExternalModuleName(specifier, specifier, true, nil)
			break
		}
	}
	if module == nil {
		module = c.resolveExternalModule(file.AsNode(), location, nil, nil, false, nil)
	}
	if module == nil {
		if host, ok := c.program.(neoscriptImportLocationProgram); ok {
			if source := host.NeoscriptResolveEmitModule(file, location); source != nil {
				module = c.getSymbolOfDeclaration(source.AsNode())
			}
		}
	}
	if module == nil {
		return op
	}
	symbol := c.getExportSymbolOfValueSymbolIfExported(c.getSymbolOfDeclaration(op.Declaration))
	if symbol == nil {
		return op
	}
	exports := c.getExportsOfModule(module)
	matches := func(name string, exported *ast.Symbol) bool {
		if runtimeOnly {
			return c.neoscriptIsRuntimeExport(module, name, exported, symbol)
		}
		return c.getSymbolIfSameReference(exported, symbol) != nil
	}
	if exported := exports.Get(op.ExportName); exported != nil && matches(op.ExportName, exported) {
		return op
	}
	for name, exported := range exports.All() {
		if matches(name, exported) {
			op.ExportName = name
			return op
		}
	}
	return op
}

func (c *Checker) prepareNeoscriptExportReferences(plan *neoscript.NodePlan, file *ast.SourceFile) {
	for i := range plan.Operations {
		plan.Operations[i] = c.neoscriptExportReference(plan.Operations[i], file)
	}
	if plan.DataFirst != nil {
		*plan.DataFirst = c.neoscriptExportReference(*plan.DataFirst, file)
	}
	for i := range plan.Do {
		plan.Do[i].Operation = c.neoscriptExportReference(plan.Do[i].Operation, file)
	}
	var evidence func(*neoscript.Derivation)
	evidence = func(d *neoscript.Derivation) {
		if d.PropertyKey != nil && d.PropertyKey.Kind == neoscript.PropertyKeyExported {
			d.PropertyKey.Operation = c.neoscriptExportReferenceWithMode(d.PropertyKey.Operation, file, true)
		}
		if d.Kind == neoscript.DerivationExported || d.Kind == neoscript.DerivationRule {
			d.Operation = c.neoscriptExportReference(d.Operation, file)
		}
		if d.LazyRule != nil {
			*d.LazyRule = c.neoscriptExportReference(*d.LazyRule, file)
		}
		for i := range d.Inputs {
			evidence(&d.Inputs[i])
		}
	}
	for i := range plan.Evidence {
		evidence(&plan.Evidence[i])
	}
	for i := range plan.Auto {
		evidence(&plan.Auto[i].Evidence)
	}
}
