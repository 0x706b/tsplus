package compiler

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
)

// NeoscriptAnnotationHost supplies source records and project-specific overlays
// after file loading. Implementations must use the supplied program's files and
// effective inputs, not retain an index from a different program.
type NeoscriptAnnotationHost interface {
	LoadNeoscriptAnnotations(program *Program) *neoscript.Index
}

type neoscriptSourceAnnotations struct {
	records     []neoscript.Annotation
	diagnostics []*ast.Diagnostic
}

// getNeoscriptSourceAnnotations extracts each file once, independently of external
// inputs. Both syntax diagnostics and the program index reuse these records.
func (p *Program) getNeoscriptSourceAnnotations(file *ast.SourceFile) *neoscriptSourceAnnotations {
	entry, ok := p.neoscriptSourceAnnotations.Load(file)
	if !ok {
		entry, _ = p.neoscriptSourceAnnotations.LoadOrStore(file, &lazyValue[neoscriptSourceAnnotations]{})
	}
	return entry.getValue(func() *neoscriptSourceAnnotations {
		records, diagnostics := parser.ExtractNeoscriptAnnotations(file, true, p.Options().ExperimentalHigherKindedTypes.IsTrue())
		return &neoscriptSourceAnnotations{records: records, diagnostics: diagnostics}
	})
}

// NeoscriptAnnotations returns the program-owned immutable declaration index.
// It is deliberately not reused from another Program: identical parsed files
// can have different effective options and external metadata overlays.
func (p *Program) NeoscriptAnnotations() *neoscript.Index {
	p.neoscriptAnnotationsOnce.Do(func() {
		if p.Options().NeoscriptEnabled == core.TSFalse {
			p.neoscriptAnnotations = neoscript.NewIndex(nil)
			return
		}
		inputs := newNeoscriptInputs(p)
		inputs.loadMaps()
		files := make([]neoscript.FileAnnotations, 0, len(p.GetSourceFiles()))
		for _, file := range p.GetSourceFiles() {
			source := p.getNeoscriptSourceAnnotations(file)
			external, version := inputs.external(file)
			files = append(files, neoscript.NewFileAnnotations(neoscript.FileKey{Source: file, Options: inputs.optionsVersion, External: version}, source.records, external))
		}
		version := inputs.version()
		for i, file := range files {
			key := file.Key()
			key.External += ":" + version
			files[i] = neoscript.NewFileAnnotations(key, slices.Collect(file.Source()), slices.Collect(file.External()))
		}
		data := inputs.neoscriptInputData
		p.neoscriptInputs = &data
		if host, ok := p.Host().(NeoscriptAnnotationHost); ok {
			p.neoscriptAnnotations = host.LoadNeoscriptAnnotations(p)
		}
		if p.neoscriptAnnotations == nil {
			p.neoscriptAnnotations = neoscript.NewIndex(files)
		}
	})
	return p.neoscriptAnnotations
}

func (p *Program) neoscriptSyntacticDiagnostics(file *ast.SourceFile) []*ast.Diagnostic {
	if p.Options().NeoscriptEnabled == core.TSFalse {
		return nil
	}
	return p.getNeoscriptSourceAnnotations(file).diagnostics
}
