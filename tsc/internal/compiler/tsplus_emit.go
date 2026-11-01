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

func tsPlusRuntimeExtension(kind tsplus.AnnotationKind) bool {
	switch kind {
	case tsplus.AnnotationFluent, tsplus.AnnotationPipeable, tsplus.AnnotationGetter, tsplus.AnnotationStatic, tsplus.AnnotationIndexer, tsplus.AnnotationPipeableIndexer, tsplus.AnnotationOperator, tsplus.AnnotationPipeableOperator:
		return true
	}
	return false
}

type tsPlusEmitHost interface {
	TsPlusAnnotations() *tsplus.Index
	TsPlusImportLocation(string) (string, *ast.Diagnostic)
	TsPlusTraceLocation(string) string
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
			for _, op := range entry.Plan.Operations {
				if tsPlusRuntimeExtension(op.Kind) && op.Source != file {
					e.emitterDiagnostics.Add(ast.NewCompilerDiagnostic(diagnostics.Invalid_ts_plus_input_Colon_0, "an extension requiring an import cannot be lowered in a script without changing its global scope; add export {} to make the consumer a module"))
					e.emitResult.EmitSkipped = true
					return file
				}
			}
		}
	}
	locations := map[*ast.SourceFile]string{}
	if host, ok := e.host.(tsPlusEmitHost); ok {
		var nodes []tsplus.PreparedNode
		for entry := range plan.Nodes() {
			for i := range entry.Plan.Traces {
				trace := &entry.Plan.Traces[i]
				if trace.Expression == nil {
					trace.File = host.TsPlusTraceLocation(trace.File)
				}
			}
			nodes = append(nodes, entry)
			for _, op := range entry.Plan.Operations {
				if !tsPlusRuntimeExtension(op.Kind) || op.Source == file || op.Location != "" {
					continue
				}
				if _, found := locations[op.Source]; found {
					continue
				}
				location, diagnostic := host.TsPlusImportLocation(op.Source.FileName().AsString())
				if diagnostic != nil {
					e.emitterDiagnostics.Add(diagnostic)
					e.emitResult.EmitSkipped = true
					return file
				}
				locations[op.Source] = location
			}
		}
		plan = tsplus.NewPreparedFile(file, tsplus.EmitJavaScript, nodes)
	}
	opts := &transformers.TransformOptions{Context: emitResolver.EmitContext(), CompilerOptions: e.host.Options(), EmitResolver: emitResolver}
	return tsplustransforms.NewFluentTransformer(opts, plan, locations).TransformSourceFile(file)
}

func (e *emitter) tsPlusDeclarationMetadata(emitResolver printer.EmitResolver, original, output *ast.SourceFile) *ast.SourceFile {
	host, ok := e.host.(tsPlusEmitHost)
	if !ok {
		return output
	}
	var records []tsplus.Annotation
	locations := map[*ast.Node]string{}
	for record := range host.TsPlusAnnotations().Declarations() {
		if record.ID.File.Source != original || record.Declaration == nil {
			continue
		}
		if !tsPlusRuntimeExtension(record.Kind) && record.Kind != tsplus.AnnotationUnifier && record.Kind != tsplus.AnnotationType && record.Kind != tsplus.AnnotationCompanion && record.Kind != tsplus.AnnotationNoInherit && record.Kind != tsplus.AnnotationLocation {
			continue
		}
		records = append(records, record)
	}
	for _, record := range records {
		if !tsPlusRuntimeExtension(record.Kind) && record.Kind != tsplus.AnnotationUnifier {
			continue
		}
		declaration := record.Declaration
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
				return output
			}
		}
		locations[declaration] = location
	}
	if len(records) == 0 {
		return output
	}
	return tsplustransforms.NewDeclarationMetadataTransformer(emitResolver.EmitContext(), slices.Clone(records), locations, e.host.Options().RemoveComments.IsTrue()).TransformSourceFile(output)
}
