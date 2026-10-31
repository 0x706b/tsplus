package tsplus

import (
	"iter"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

type PipeableForm uint8

const (
	PipeableNone PipeableForm = iota
	PipeableCurried
	PipeableDataFirst
)

// Operation identifies the implementation chosen on the original source node.
// ExportName is the actual export, not the user-facing annotation name.
type Operation struct {
	Kind        AnnotationKind
	Name        string
	Annotation  AnnotationID
	Declaration *ast.Node
	Source      *ast.SourceFile
	ExportName  string
	Location    string
	Receiver    *ast.Node
	Pipeable    PipeableForm
}

type DerivationKind uint8

const (
	DerivationInvalid DerivationKind = iota
	DerivationEmptyObject
	DerivationLocal
	DerivationExported
	DerivationLiteral
	DerivationTuple
	DerivationObject
	DerivationIntersection
	DerivationRule
	DerivationReference
)

// Derivation is an ordered evidence plan. Recursive edges use Reference rather
// than pointer cycles, so a plan can be copied without sharing mutable trees.
type Derivation struct {
	Kind       DerivationKind
	Operation  Operation
	Expression *ast.Node
	Name       string
	Reference  int
	Lazy       bool
	Inputs     []Derivation
}

func (d Derivation) Clone() Derivation {
	d.Inputs = slices.Clone(d.Inputs)
	for i := range d.Inputs {
		d.Inputs[i] = d.Inputs[i].Clone()
	}
	return d
}

type AutoArgument struct {
	Position int
	Evidence Derivation
}

type LazyConversion struct {
	Expression *ast.Node
}

type DoStep struct {
	Statement *ast.Node
	Binding   *ast.Node
	Operation Operation
}

type Trace struct {
	Position   int
	Expression *ast.Node
	File       string
	Line       int
	Column     int
}

type Global struct {
	Identifier *ast.Node
	Operation  Operation
}

// TailCall is published only after the complete containing function has passed
// validation. Arguments remain in source order for parallel parameter updates.
type TailCall struct {
	Call      *ast.Node
	Function  *ast.Node
	Arguments []*ast.Node
}

// NodePlan contains no checker-owned types or signatures. All nodes are either
// immutable original nodes or emit-local nodes, never mutated parsed nodes.
type NodePlan struct {
	Operations []Operation
	Evidence   []Derivation
	Auto       []AutoArgument
	Lazy       []LazyConversion
	Do         []DoStep
	Traces     []Trace
	Globals    []Global
	TailCalls  []TailCall
}

func (p NodePlan) Clone() NodePlan {
	p.Operations = slices.Clone(p.Operations)
	p.Evidence = slices.Clone(p.Evidence)
	for i := range p.Evidence {
		p.Evidence[i] = p.Evidence[i].Clone()
	}
	p.Auto = slices.Clone(p.Auto)
	for i := range p.Auto {
		p.Auto[i].Evidence = p.Auto[i].Evidence.Clone()
	}
	p.Lazy = slices.Clone(p.Lazy)
	p.Do = slices.Clone(p.Do)
	p.Traces = slices.Clone(p.Traces)
	p.Globals = slices.Clone(p.Globals)
	p.TailCalls = slices.Clone(p.TailCalls)
	for i := range p.TailCalls {
		p.TailCalls[i].Arguments = slices.Clone(p.TailCalls[i].Arguments)
	}
	return p
}

type EmitKind uint8

const (
	EmitJavaScript EmitKind = iota
	EmitDeclaration
)

type PreparedNode struct {
	Node *ast.Node
	Plan NodePlan
}

// PreparedFile is a detached, checker-free snapshot for transform-time use.
// Transformers must materialize names/imports/comments before deferred printing.
type PreparedFile struct {
	source *ast.SourceFile
	kind   EmitKind
	nodes  []PreparedNode
}

func NewPreparedFile(source *ast.SourceFile, kind EmitKind, nodes []PreparedNode) *PreparedFile {
	result := &PreparedFile{source: source, kind: kind, nodes: slices.Clone(nodes)}
	for i := range result.nodes {
		result.nodes[i].Plan = result.nodes[i].Plan.Clone()
	}
	return result
}

func (f *PreparedFile) Source() *ast.SourceFile { return f.source }
func (f *PreparedFile) Kind() EmitKind          { return f.kind }
func (f *PreparedFile) Nodes() iter.Seq[PreparedNode] {
	return func(yield func(PreparedNode) bool) {
		for _, node := range f.nodes {
			node.Plan = node.Plan.Clone()
			if !yield(node) {
				return
			}
		}
	}
}
