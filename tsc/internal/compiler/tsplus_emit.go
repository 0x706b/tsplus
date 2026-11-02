package compiler

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/transformers"
	"github.com/microsoft/TypeScript/tsc/internal/transformers/tsplustransforms"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func tsPlusRuntimeReference(kind tsplus.AnnotationKind) bool {
	return tsPlusRuntimeExtension(kind) || kind == tsplus.AnnotationImplicit || kind == tsplus.AnnotationDerive
}

func tsPlusRuntimeExtension(kind tsplus.AnnotationKind) bool {
	switch kind {
	case tsplus.AnnotationFluent, tsplus.AnnotationPipeable, tsplus.AnnotationGetter, tsplus.AnnotationStatic, tsplus.AnnotationIndexer, tsplus.AnnotationPipeableIndexer, tsplus.AnnotationOperator, tsplus.AnnotationPipeableOperator:
		return true
	}
	return false
}

type tsPlusEmitHost interface {
	TsPlusAnnotations() *tsplus.Index
	TsPlusImportLocation(path string) (string, *ast.Diagnostic)
	TsPlusTraceLocation(path string) string
}

// TsPlusResolveEmitModule resolves an emit location without adding source files
// to the program. Only existing program members can supply export identities.
func (p *Program) TsPlusResolveEmitModule(file *ast.SourceFile, location string) *ast.SourceFile {
	resolved, _, err := p.newResolver().ResolveModuleName(location, file.FileName(), p.GetDefaultResolutionModeForFile(file), nil)
	if err != nil || !resolved.IsResolved() {
		return nil
	}
	return p.GetSourceFileForResolvedModule(resolved)
}

func (host *emitHost) TsPlusAnnotations() *tsplus.Index { return host.program.TsPlusAnnotations() }
func (host *emitHost) TsPlusImportLocation(path string) (string, *ast.Diagnostic) {
	return host.program.TsPlusImportLocation(path)
}

func (host *emitHost) TsPlusTraceLocation(path string) string {
	return host.program.TsPlusTraceLocation(path)
}

func (e *emitter) lowerTsPlus(emitResolver printer.EmitResolver, file *ast.SourceFile) *ast.SourceFile {
	plan := emitResolver.TsPlusEmitPlan(file, tsplus.EmitJavaScript)
	if plan == nil {
		return file
	}
	if !ast.IsEffectiveExternalModule(file, e.host.Options()) {
		for entry := range plan.Nodes() {
			for op := range entry.Plan.ReferencedOperations() {
				if (tsPlusRuntimeReference(op.Kind) || op.Kind == tsplus.AnnotationGlobalImport) && op.Source != file {
					e.emitterDiagnostics.Add(ast.NewCompilerDiagnostic(diagnostics.Invalid_ts_plus_input_Colon_0, "an extension requiring an import cannot be lowered in a script without changing its global scope; add export {} to make the consumer a module"))
					e.emitResult.EmitSkipped = true
					return nil
				}
			}
		}
	}
	locations := map[*ast.SourceFile]string{}
	if host, ok := e.host.(tsPlusEmitHost); ok {
		var nodes []tsplus.PreparedNode
		for entry := range plan.Nodes() {
			for step := range entry.Plan.Do {
				for i := range entry.Plan.Do[step].Traces {
					trace := &entry.Plan.Do[step].Traces[i]
					if trace.Expression == nil {
						trace.File = host.TsPlusTraceLocation(trace.File)
					}
				}
			}
			for i := range entry.Plan.Traces {
				trace := &entry.Plan.Traces[i]
				if trace.Expression == nil {
					trace.File = host.TsPlusTraceLocation(trace.File)
				}
			}
			nodes = append(nodes, entry)
			for op := range entry.Plan.ReferencedOperations() {
				if !tsPlusRuntimeReference(op.Kind) || op.Source == file || op.Location != "" {
					continue
				}
				if _, found := locations[op.Source]; found {
					continue
				}
				location, diagnostic := host.TsPlusImportLocation(op.Source.FileName().AsString())
				if diagnostic != nil {
					e.emitterDiagnostics.Add(diagnostic)
					e.emitResult.EmitSkipped = true
					return nil
				}
				locations[op.Source] = location
			}
		}
		plan = tsplus.NewPreparedFile(file, tsplus.EmitJavaScript, nodes)
	}
	opts := &transformers.TransformOptions{Context: emitResolver.EmitContext(), CompilerOptions: e.host.Options(), EmitResolver: emitResolver}
	file = tsplustransforms.NewFluentTransformer(opts, plan, locations).TransformSourceFile(file)
	return tsplustransforms.NewTailRecTransformer(opts, plan).TransformSourceFile(file)
}

// The success flag is local to this file; an earlier skipped output must not
// prevent otherwise valid declarations from being emitted.
func (e *emitter) prepareTsPlusDeclarations(emitResolver printer.EmitResolver, original *ast.SourceFile) (*tsplustransforms.DeclarationMetadataTransformer, bool) {
	host, ok := e.host.(tsPlusEmitHost)
	if !ok {
		return nil, true
	}
	var records []tsplus.Annotation
	var globals []tsplus.Global
	locations := map[*ast.Node]string{}
	for record := range host.TsPlusAnnotations().Declarations() {
		if record.Declaration == nil || record.ID.File.Source != original && record.Kind != tsplus.AnnotationAuto && record.Kind != tsplus.AnnotationMacro {
			continue
		}
		if !tsPlusRuntimeReference(record.Kind) && record.Kind != tsplus.AnnotationAuto && record.Kind != tsplus.AnnotationMacro && record.Kind != tsplus.AnnotationUnifier && record.Kind != tsplus.AnnotationType && record.Kind != tsplus.AnnotationCompanion && record.Kind != tsplus.AnnotationNoInherit && record.Kind != tsplus.AnnotationLocation && record.Kind != tsplus.AnnotationGlobalImport {
			continue
		}
		records = append(records, record)
	}
	if plan := emitResolver.TsPlusEmitPlan(original, tsplus.EmitDeclaration); plan != nil {
		for entry := range plan.Nodes() {
			globals = append(globals, entry.Plan.Globals...)
			if entry.Plan.Pipeable != nil {
				records = append(records, entry.Plan.Pipeable.Annotations...)
			}
		}
	}
	for _, record := range records {
		if !tsPlusRuntimeReference(record.Kind) && record.Kind != tsplus.AnnotationUnifier {
			continue
		}
		declaration := record.Declaration
		if record.Kind == tsplus.AnnotationDerive && (ast.IsClassDeclaration(declaration) || ast.IsInterfaceDeclaration(declaration)) {
			continue
		}
		if ast.IsVariableDeclaration(declaration) {
			declaration = declaration.Parent.Parent
		}
		if _, found := locations[declaration]; found {
			continue
		}
		location := record.Location
		if location == "" {
			for _, r := range records {
				if r.Kind == tsplus.AnnotationLocation && r.Declaration == record.Declaration {
					location = r.Target
					if location == "" {
						location = r.Location
					}
					break
				}
			}
		}
		if location == "" {
			var diagnostic *ast.Diagnostic
			location, diagnostic = host.TsPlusImportLocation(original.FileName().AsString())
			if diagnostic != nil {
				e.emitterDiagnostics.Add(diagnostic)
				e.emitResult.EmitSkipped = true
				return nil, false
			}
		}
		locations[declaration] = location
	}
	if len(records) == 0 && len(globals) == 0 {
		return nil, true
	}
	return tsplustransforms.NewDeclarationMetadataTransformer(emitResolver.EmitContext(), original, slices.Clone(records), locations, globals, ast.IsEffectiveExternalModule(original, e.host.Options()), e.host.Options().RemoveComments.IsTrue()), true
}
