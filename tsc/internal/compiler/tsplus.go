package compiler

import "github.com/microsoft/TypeScript/tsc/internal/tsplus"

// TsPlusAnnotationHost supplies source records and project-specific overlays
// after file loading. Implementations must use the supplied program's files and
// effective inputs, not retain an index from a different program.
type TsPlusAnnotationHost interface {
	LoadTsPlusAnnotations(program *Program) *tsplus.Index
}

// TsPlusAnnotations returns the program-owned immutable declaration index.
// It is deliberately not reused from another Program: identical parsed files
// can have different effective options and external metadata overlays.
func (p *Program) TsPlusAnnotations() *tsplus.Index {
	p.tsPlusAnnotationsOnce.Do(func() {
		if host, ok := p.Host().(TsPlusAnnotationHost); ok {
			p.tsPlusAnnotations = host.LoadTsPlusAnnotations(p)
		}
		if p.tsPlusAnnotations == nil {
			p.tsPlusAnnotations = tsplus.NewIndex(nil)
		}
	})
	return p.tsPlusAnnotations
}
