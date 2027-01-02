// Package neoscript defines syntax metadata and checker-free emit contracts.
// Semantic types, signatures, and lookup caches belong to individual checkers.
package neoscript

import (
	"cmp"
	"iter"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

type AnnotationKind uint8

const (
	AnnotationType AnnotationKind = iota
	AnnotationCompanion
	AnnotationFluent
	AnnotationPipeable
	AnnotationOperator
	AnnotationPipeableOperator
	AnnotationStatic
	AnnotationGetter
	AnnotationUnifier
	AnnotationIndexer
	AnnotationPipeableIndexer
	AnnotationNoInherit
	AnnotationMacro
	AnnotationDerive
	AnnotationImplicit
	AnnotationImplicitLocal
	AnnotationAuto
	AnnotationGlobalImport
	AnnotationLocation
	AnnotationTailRec
)

type Origin uint8

const (
	OriginSource Origin = iota
	OriginExternal
)

// FileKey identifies all inputs to an annotation overlay. Source is the finalized,
// immutable parse tree; changing its text requires a different SourceFile.
// Options and External must change when their effective inputs change.
type FileKey struct {
	Source   *ast.SourceFile
	Options  string
	External string
}

type AnnotationID struct {
	File    FileKey
	Origin  Origin
	Ordinal int
}

// Annotation contains only syntax and provenance, never checker-owned symbols.
// Span addresses the annotation text in Source, or in ExternalFile for external
// metadata. Declaration always addresses the original parsed declaration.
// VariableStatement is the statement that carries a variable's metadata.
type Annotation struct {
	Kind              AnnotationKind
	Declaration       *ast.Node
	VariableStatement *ast.Node
	Target            string
	Name              string
	Payload           string
	Priority          float64
	Span              core.TextRange
	ExternalFile      string
	Location          string
	ID                AnnotationID
	Order             int
	// InProgramRegistry distinguishes the source parser's exported/namespace
	// collection from metadata used directly on declarations and parameters.
	InProgramRegistry bool
}

// DeclarationOwner is the declaration identity used in serialized output.
func (a Annotation) DeclarationOwner() *ast.Node {
	if a.VariableStatement != nil {
		return a.VariableStatement
	}
	return a.Declaration
}

// FileAnnotations owns copies of both input slices. External records are an
// overlay, not modifications to the reusable parsed source or source records.
type FileAnnotations struct {
	key      FileKey
	source   []Annotation
	external []Annotation
}

func NewFileAnnotations(key FileKey, source, external []Annotation) FileAnnotations {
	copyRecords := func(records []Annotation, origin Origin) []Annotation {
		result := slices.Clone(records)
		for i := range result {
			result[i].ID = AnnotationID{File: key, Origin: origin, Ordinal: i}
			result[i].Order = 0
		}
		return result
	}
	return FileAnnotations{key: key, source: copyRecords(source, OriginSource), external: copyRecords(external, OriginExternal)}
}

func (f FileAnnotations) Key() FileKey { return f.key }

func (f FileAnnotations) Source() iter.Seq[Annotation] {
	return slices.Values(f.source)
}

func (f FileAnnotations) External() iter.Seq[Annotation] {
	return slices.Values(f.external)
}

// Index is immutable after construction. Files retain program order, and the
// declaration index uses file-outer/category-inner order with stable ties.
// Priority ordering and category-specific replacement belong to the checker.
type Index struct {
	files             []FileAnnotations
	declarations      []Annotation
	operators         map[string]struct{}
	bySource          map[*ast.SourceFile][]int
	byDeclaration     map[*ast.Node][]int
	signatureMetadata bool
}

func NewIndex(files []FileAnnotations) *Index {
	index := &Index{
		files:         slices.Clone(files),
		bySource:      make(map[*ast.SourceFile][]int),
		byDeclaration: make(map[*ast.Node][]int),
	}
	for _, file := range files {
		records := slices.Concat(file.source, file.external)
		slices.SortStableFunc(records, func(a, b Annotation) int {
			if order := cmp.Compare(a.Kind, b.Kind); order != 0 {
				return order
			}
			if a.Declaration == nil {
				if b.Declaration != nil {
					return -1
				}
				return 0
			}
			if b.Declaration == nil {
				return 1
			}
			return cmp.Compare(a.Declaration.Pos(), b.Declaration.Pos())
		})
		for _, record := range records {
			if record.Kind == AnnotationOperator || record.Kind == AnnotationPipeableOperator {
				if index.operators == nil {
					index.operators = make(map[string]struct{})
				}
				index.operators[record.Name] = struct{}{}
			}
			record.Order = len(index.declarations)
			index.declarations = append(index.declarations, record)
			if record.Declaration != nil {
				if record.Kind == AnnotationAuto || record.Kind == AnnotationMacro {
					index.signatureMetadata = true
				}
				index.bySource[record.ID.File.Source] = append(index.bySource[record.ID.File.Source], record.Order)
				owner := record.DeclarationOwner()
				index.byDeclaration[owner] = append(index.byDeclaration[owner], record.Order)
			}
		}
	}
	return index
}

func (i *Index) Files() iter.Seq[FileAnnotations]   { return slices.Values(i.files) }
func (i *Index) Declarations() iter.Seq[Annotation] { return slices.Values(i.declarations) }
func (i *Index) Empty() bool                        { return len(i.declarations) == 0 }

// HasSignatureMetadata reports whether inferred signatures can carry auto/macro
// metadata, including when the emitted source has no annotations of its own.
func (i *Index) HasSignatureMetadata() bool { return i.signatureMetadata }

// SourceAnnotations visits annotations on declarations in one source, in index order.
func (i *Index) SourceAnnotations(source *ast.SourceFile) iter.Seq[Annotation] {
	return i.annotations(i.bySource[source])
}

// DeclarationAnnotations visits annotations attached to a serialized declaration
// identity, including annotations on variables owned by a variable statement.
func (i *Index) DeclarationAnnotations(declaration *ast.Node) iter.Seq[Annotation] {
	return i.annotations(i.byDeclaration[declaration])
}

// DeclarationLocation uses the first location tag for the same declaration.
func (i *Index) DeclarationLocation(annotation Annotation) string {
	for record := range i.DeclarationAnnotations(annotation.DeclarationOwner()) {
		if record.Kind == AnnotationLocation && record.Declaration == annotation.Declaration {
			if record.Target != "" {
				return record.Target
			}
			if record.Location != "" {
				return record.Location
			}
			break
		}
	}
	return annotation.Location
}

func (i *Index) annotations(ordinals []int) iter.Seq[Annotation] {
	return func(yield func(Annotation) bool) {
		for _, ordinal := range ordinals {
			if !yield(i.declarations[ordinal]) {
				return
			}
		}
	}
}

// IsDeclarationMetadata reports whether an annotation survives declaration emit.
func (kind AnnotationKind) IsDeclarationMetadata() bool {
	switch kind {
	case AnnotationType, AnnotationCompanion, AnnotationFluent, AnnotationPipeable,
		AnnotationOperator, AnnotationPipeableOperator, AnnotationStatic, AnnotationGetter,
		AnnotationUnifier, AnnotationIndexer, AnnotationPipeableIndexer, AnnotationNoInherit,
		AnnotationMacro, AnnotationDerive, AnnotationImplicit, AnnotationAuto,
		AnnotationGlobalImport, AnnotationLocation:
		return true
	}
	return false
}

// HasOperator excludes unrelated binary expressions before semantic discovery.
func (i *Index) HasOperator(name string) bool {
	_, ok := i.operators[name]
	return ok
}
