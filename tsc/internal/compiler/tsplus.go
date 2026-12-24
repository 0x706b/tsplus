package compiler

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// TsPlusAnnotationHost supplies source records and project-specific overlays
// after file loading. Implementations must use the supplied program's files and
// effective inputs, not retain an index from a different program.
type TsPlusAnnotationHost interface {
	LoadTsPlusAnnotations(program *Program) *tsplus.Index
}

type tsPlusSourceAnnotations struct {
	records     []tsplus.Annotation
	diagnostics []*ast.Diagnostic
}

// getTsPlusSourceAnnotations extracts each file once, independently of external
// inputs. Both syntax diagnostics and the program index reuse these records.
func (p *Program) getTsPlusSourceAnnotations(file *ast.SourceFile) *tsPlusSourceAnnotations {
	entry, ok := p.tsPlusSourceAnnotations.Load(file)
	if !ok {
		entry, _ = p.tsPlusSourceAnnotations.LoadOrStore(file, &lazyValue[tsPlusSourceAnnotations]{})
	}
	return entry.getValue(func() *tsPlusSourceAnnotations {
		records, diagnostics := parser.ExtractTsPlusAnnotations(file, true, p.Options().ExperimentalHigherKindedTypes.IsTrue())
		return &tsPlusSourceAnnotations{records: records, diagnostics: diagnostics}
	})
}

// TsPlusAnnotations returns the program-owned immutable declaration index.
// It is deliberately not reused from another Program: identical parsed files
// can have different effective options and external metadata overlays.
func (p *Program) TsPlusAnnotations() *tsplus.Index {
	p.tsPlusAnnotationsOnce.Do(func() {
		if p.Options().TsPlusEnabled == core.TSFalse {
			p.tsPlusAnnotations = tsplus.NewIndex(nil)
			return
		}
		inputs := newTsPlusInputs(p)
		inputs.loadMaps()
		files := make([]tsplus.FileAnnotations, 0, len(p.GetSourceFiles()))
		for _, file := range p.GetSourceFiles() {
			source := p.getTsPlusSourceAnnotations(file)
			external, version := inputs.external(file)
			files = append(files, tsplus.NewFileAnnotations(tsplus.FileKey{Source: file, Options: inputs.optionsVersion, External: version}, source.records, external))
		}
		version := inputs.version()
		for i, file := range files {
			key := file.Key()
			key.External += ":" + version
			files[i] = tsplus.NewFileAnnotations(key, slices.Collect(file.Source()), slices.Collect(file.External()))
		}
		data := inputs.tsPlusInputData
		p.tsPlusInputs = &data
		if host, ok := p.Host().(TsPlusAnnotationHost); ok {
			p.tsPlusAnnotations = host.LoadTsPlusAnnotations(p)
		}
		if p.tsPlusAnnotations == nil {
			p.tsPlusAnnotations = tsplus.NewIndex(files)
		}
	})
	return p.tsPlusAnnotations
}

func (p *Program) tsPlusSyntacticDiagnostics(file *ast.SourceFile) []*ast.Diagnostic {
	if p.Options().TsPlusEnabled == core.TSFalse {
		return nil
	}
	return p.getTsPlusSourceAnnotations(file).diagnostics
}
