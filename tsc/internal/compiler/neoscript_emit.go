package compiler

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/neoscripttransforms"
)

func neoscriptRuntimeReference(kind neoscript.AnnotationKind) bool {
	return neoscriptRuntimeExtension(kind) || kind == neoscript.AnnotationImplicit || kind == neoscript.AnnotationDerive
}

func neoscriptRuntimeExtension(kind neoscript.AnnotationKind) bool {
	switch kind {
	case neoscript.AnnotationFluent, neoscript.AnnotationPipeable, neoscript.AnnotationGetter, neoscript.AnnotationStatic, neoscript.AnnotationIndexer, neoscript.AnnotationPipeableIndexer, neoscript.AnnotationOperator, neoscript.AnnotationPipeableOperator:
		return true
	}
	return false
}

type neoscriptEmitHost interface {
	NeoscriptAnnotations() *neoscript.Index
	NeoscriptImportLocation(path string) (string, *ast.Diagnostic)
	NeoscriptTraceLocation(path string) string
}

// NeoscriptResolveEmitModule resolves an emit location without adding source files
// to the program. Only existing program members can supply export identities.
func (p *Program) NeoscriptResolveEmitModule(file *ast.SourceFile, location string) *ast.SourceFile {
	resolved, _, err := p.newResolver().ResolveModuleName(location, file.FileName(), p.GetDefaultResolutionModeForFile(file), nil)
	if err != nil || !resolved.IsResolved() {
		return nil
	}
	return p.GetSourceFileForResolvedModule(resolved)
}

func (host *emitHost) NeoscriptAnnotations() *neoscript.Index {
	return host.program.NeoscriptAnnotations()
}

func (host *emitHost) NeoscriptImportLocation(path string) (string, *ast.Diagnostic) {
	return host.program.NeoscriptImportLocation(path)
}

func (host *emitHost) NeoscriptTraceLocation(path string) string {
	return host.program.NeoscriptTraceLocation(path)
}

func (e *emitter) lowerNeoscript(emitResolver printer.EmitResolver, file *ast.SourceFile) *ast.SourceFile {
	plan := emitResolver.NeoscriptEmitPlan(file, neoscript.EmitJavaScript)
	if plan == nil {
		return file
	}
	if !ast.IsEffectiveExternalModule(file, e.host.Options()) {
		for entry := range plan.Nodes() {
			for op := range entry.Plan.ReferencedOperations() {
				if (neoscriptRuntimeReference(op.Kind) || op.Kind == neoscript.AnnotationGlobalImport) && op.Source != file {
					e.emitterDiagnostics.Add(ast.NewCompilerDiagnostic(diagnostics.An_extension_requiring_an_import_cannot_be_lowered_in_a_script_without_changing_its_global_scope_add_export_to_make_the_consumer_a_module))
					e.emitResult.EmitSkipped = true
					return nil
				}
			}
		}
	}
	locations := map[*ast.SourceFile]string{}
	if host, ok := e.host.(neoscriptEmitHost); ok {
		var nodes []neoscript.PreparedNode
		for entry := range plan.Nodes() {
			for step := range entry.Plan.Do {
				for i := range entry.Plan.Do[step].Traces {
					trace := &entry.Plan.Do[step].Traces[i]
					if trace.Expression == nil {
						trace.File = host.NeoscriptTraceLocation(trace.File)
					}
				}
			}
			for i := range entry.Plan.Traces {
				trace := &entry.Plan.Traces[i]
				if trace.Expression == nil {
					trace.File = host.NeoscriptTraceLocation(trace.File)
				}
			}
			nodes = append(nodes, entry)
			for op := range entry.Plan.ReferencedOperations() {
				if !neoscriptRuntimeReference(op.Kind) || op.Source == file || op.Location != "" {
					continue
				}
				if _, found := locations[op.Source]; found {
					continue
				}
				location, diagnostic := host.NeoscriptImportLocation(op.Source.FileName().AsString())
				if diagnostic != nil {
					e.emitterDiagnostics.Add(diagnostic)
					e.emitResult.EmitSkipped = true
					return nil
				}
				locations[op.Source] = location
			}
		}
		plan = neoscript.NewPreparedFile(file, neoscript.EmitJavaScript, nodes)
	}
	opts := &transformers.TransformOptions{Context: emitResolver.EmitContext(), CompilerOptions: e.host.Options(), EmitResolver: emitResolver}
	file = neoscripttransforms.NewFluentTransformer(opts, plan, locations).TransformSourceFile(file)
	return neoscripttransforms.NewTailRecTransformer(opts, plan).TransformSourceFile(file)
}

// The success flag is local to this file; an earlier skipped output must not
// prevent otherwise valid declarations from being emitted.
func (e *emitter) prepareNeoscriptDeclarations(emitResolver printer.EmitResolver, original *ast.SourceFile) (*neoscripttransforms.DeclarationMetadataTransformer, bool) {
	host, ok := e.host.(neoscriptEmitHost)
	if !ok {
		return nil, true
	}
	index := host.NeoscriptAnnotations()
	var records, additional []neoscript.Annotation
	var globals []neoscript.Global
	locations := map[*ast.Node]string{}
	for record := range index.SourceAnnotations(original) {
		if record.Kind.IsDeclarationMetadata() {
			records = append(records, record)
		}
	}
	if plan := emitResolver.NeoscriptEmitPlan(original, neoscript.EmitDeclaration); plan != nil {
		for entry := range plan.Nodes() {
			globals = append(globals, entry.Plan.Globals...)
			if entry.Plan.Pipeable != nil {
				for _, record := range entry.Plan.Pipeable.Annotations {
					// Unlike parsed records, generated records have a bound declaration.
					if list := record.Declaration.Parent; list != nil && list.Parent != nil && ast.IsVariableStatement(list.Parent) {
						record.VariableStatement = list.Parent
					}
					additional = append(additional, record)
				}
			}
		}
	}
	records = append(records, additional...)
	for _, record := range records {
		if !neoscriptRuntimeReference(record.Kind) && record.Kind != neoscript.AnnotationUnifier {
			continue
		}
		declaration := record.Declaration
		if record.Kind == neoscript.AnnotationDerive && (ast.IsClassDeclaration(declaration) || ast.IsInterfaceDeclaration(declaration)) {
			continue
		}
		if record.Kind == neoscript.AnnotationImplicit && ast.IsFunctionDeclaration(declaration) && !emitResolver.NeoscriptReturnsConstructorArgument(declaration) {
			continue
		}
		declaration = record.DeclarationOwner()
		if _, found := locations[declaration]; found {
			continue
		}
		location := index.DeclarationLocation(record)
		if location == "" {
			var diagnostic *ast.Diagnostic
			location, diagnostic = host.NeoscriptImportLocation(original.FileName().AsString())
			if diagnostic != nil {
				e.emitterDiagnostics.Add(diagnostic)
				e.emitResult.EmitSkipped = true
				return nil, false
			}
		}
		locations[declaration] = location
	}
	context := emitResolver.EmitContext()
	externalModule := ast.IsEffectiveExternalModule(original, e.host.Options())
	if len(records) == 0 && len(globals) == 0 && !index.HasSignatureMetadata() && !(externalModule && context.HasNeoscriptDeclarationGlobals()) {
		return nil, true
	}
	return neoscripttransforms.NewDeclarationMetadataTransformer(context, original, index, additional, locations, globals, externalModule, e.host.Options().RemoveComments.IsTrue()), true
}
