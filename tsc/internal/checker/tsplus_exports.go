package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

type tsPlusImportLocationProgram interface {
	TsPlusImportLocation(path string) (string, *ast.Diagnostic)
	TsPlusResolveEmitModule(file *ast.SourceFile, location string) *ast.SourceFile
}

// A location may name a public barrel rather than the defining module. Prefer
// the recorded spelling when exported there, otherwise follow export aliases
// by symbol identity. Unresolved locations retain their declared import ABI.
func (c *Checker) tsPlusExportReference(op tsplus.Operation, file *ast.SourceFile) tsplus.Operation {
	return c.tsPlusExportReferenceWithMode(op, file, false)
}

func (c *Checker) tsPlusExportReferenceWithMode(op tsplus.Operation, file *ast.SourceFile, runtimeOnly bool) tsplus.Operation {
	if op.Declaration == nil || op.Source == nil || op.Source == file || op.Kind == tsplus.AnnotationGlobalImport {
		return op
	}
	location := op.Location
	if location == "" && !runtimeOnly {
		if host, ok := c.program.(tsPlusImportLocationProgram); ok {
			location, _ = host.TsPlusImportLocation(op.Source.FileName().AsString())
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
		if host, ok := c.program.(tsPlusImportLocationProgram); ok {
			if source := host.TsPlusResolveEmitModule(file, location); source != nil {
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
			return c.tsPlusIsRuntimeExport(module, name, exported, symbol)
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

func (c *Checker) prepareTsPlusExportReferences(plan *tsplus.NodePlan, file *ast.SourceFile) {
	for i := range plan.Operations {
		plan.Operations[i] = c.tsPlusExportReference(plan.Operations[i], file)
	}
	if plan.DataFirst != nil {
		*plan.DataFirst = c.tsPlusExportReference(*plan.DataFirst, file)
	}
	for i := range plan.Do {
		plan.Do[i].Operation = c.tsPlusExportReference(plan.Do[i].Operation, file)
	}
	var evidence func(*tsplus.Derivation)
	evidence = func(d *tsplus.Derivation) {
		if d.PropertyKey != nil && d.PropertyKey.Kind == tsplus.PropertyKeyExported {
			d.PropertyKey.Operation = c.tsPlusExportReferenceWithMode(d.PropertyKey.Operation, file, true)
		}
		if d.Kind == tsplus.DerivationExported || d.Kind == tsplus.DerivationRule {
			d.Operation = c.tsPlusExportReference(d.Operation, file)
		}
		if d.LazyRule != nil {
			*d.LazyRule = c.tsPlusExportReference(*d.LazyRule, file)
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
