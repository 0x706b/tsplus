package neoscript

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

type DerivationLiteralKind uint8

const (
	DerivationLiteralString DerivationLiteralKind = iota
	DerivationLiteralNumber
	DerivationLiteralBigInt
	DerivationLiteralBoolean
	DerivationLiteralNull
)

type PropertyKeyKind uint8

const (
	PropertyKeyWellKnown PropertyKeyKind = iota
	PropertyKeyLocal
	PropertyKeyExported
)

type DerivationPropertyKey struct {
	Kind       PropertyKeyKind
	Name       string
	Expression *ast.Node
	Operation  Operation
	Members    []string
}

func (k *DerivationPropertyKey) Clone() *DerivationPropertyKey {
	if k == nil {
		return nil
	}
	clone := *k
	clone.Members = slices.Clone(k.Members)
	return &clone
}

// Derivation is an ordered evidence plan. Recursive edges use Reference rather
// than pointer cycles, so a plan can be copied without sharing mutable trees.
type Derivation struct {
	Kind        DerivationKind
	Operation   Operation
	Expression  *ast.Node
	HasMember   bool
	Member      string
	Name        string
	Property    string
	PropertyKey *DerivationPropertyKey
	Reference   int
	Lazy        bool
	LazyRule    *Operation
	LiteralKind DerivationLiteralKind
	Inputs      []Derivation
}

func (d Derivation) Clone() Derivation {
	d.PropertyKey = d.PropertyKey.Clone()
	if d.LazyRule != nil {
		rule := *d.LazyRule
		d.LazyRule = &rule
	}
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

// LocalAlias redirects a selected local evidence binding and its references.
// Renaming by resolved binding identity avoids capture in nested scopes.
type LocalAlias struct {
	Declaration *ast.Node
}

// PreserveEvidenceBinding keeps observable parameter-property and export names.
func PreserveEvidenceBinding(declaration *ast.Node) bool {
	if ast.IsParameterPropertyDeclaration(declaration, declaration.Parent) {
		return true
	}
	return ast.IsVariableDeclaration(declaration) && declaration.Parent.Parent.Parent.Kind == ast.KindSourceFile
}

// PipeableGeneration retains the original callable expression and validated arity.
type PipeableGeneration struct {
	DataFirst   *ast.Node
	Parameters  []*ast.Node
	Annotations []Annotation
}

type DoStep struct {
	Statement   *ast.Node
	Binding     *ast.Node
	Call        *ast.Node
	Effect      *ast.Node
	ReturnBound bool
	Operation   Operation
	Traces      []Trace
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
	Macro             string
	ImportBinding     *ast.Node
	Operations        []Operation
	Pipeable          *PipeableGeneration
	DataFirst         *Operation
	Evidence          []Derivation
	Auto              []AutoArgument
	SuppliedArguments int
	Lazy              []LazyConversion
	LocalAliases      []LocalAlias
	Do                []DoStep
	Traces            []Trace
	Globals           []Global
	TailCalls         []TailCall
	TailRecursion     *TailRecursion
}

func (p NodePlan) Clone() NodePlan {
	p.TailRecursion = p.TailRecursion.Clone()
	p.Operations = slices.Clone(p.Operations)
	if p.Pipeable != nil {
		generation := *p.Pipeable
		generation.Parameters = slices.Clone(generation.Parameters)
		generation.Annotations = slices.Clone(generation.Annotations)
		p.Pipeable = &generation
	}
	if p.DataFirst != nil {
		operation := *p.DataFirst
		p.DataFirst = &operation
	}
	p.Evidence = slices.Clone(p.Evidence)
	for i := range p.Evidence {
		p.Evidence[i] = p.Evidence[i].Clone()
	}
	p.Auto = slices.Clone(p.Auto)
	for i := range p.Auto {
		p.Auto[i].Evidence = p.Auto[i].Evidence.Clone()
	}
	p.Lazy = slices.Clone(p.Lazy)
	p.LocalAliases = slices.Clone(p.LocalAliases)
	p.Do = slices.Clone(p.Do)
	for i := range p.Do {
		p.Do[i].Traces = slices.Clone(p.Do[i].Traces)
	}
	p.Traces = slices.Clone(p.Traces)
	p.Globals = slices.Clone(p.Globals)
	p.TailCalls = slices.Clone(p.TailCalls)
	for i := range p.TailCalls {
		p.TailCalls[i].Arguments = slices.Clone(p.TailCalls[i].Arguments)
	}
	return p
}

// ReferencedOperations includes evidence dependencies as well as extension calls.
func (p NodePlan) ReferencedOperations() iter.Seq[Operation] {
	return func(yield func(Operation) bool) {
		var visit func(Derivation) bool
		visit = func(d Derivation) bool {
			if d.PropertyKey != nil && d.PropertyKey.Kind == PropertyKeyExported {
				if !yield(d.PropertyKey.Operation) {
					return false
				}
			}
			if d.Kind == DerivationExported || d.Kind == DerivationRule {
				if !yield(d.Operation) {
					return false
				}
			}
			if d.Lazy && d.LazyRule != nil && !yield(*d.LazyRule) {
				return false
			}
			for _, input := range d.Inputs {
				if !visit(input) {
					return false
				}
			}
			return true
		}
		for _, global := range p.Globals {
			if !yield(global.Operation) {
				return
			}
		}
		if p.DataFirst != nil && !yield(*p.DataFirst) {
			return
		}
		for _, step := range p.Do {
			if !step.ReturnBound && !yield(step.Operation) {
				return
			}
		}
		if p.Macro == "" {
			for _, op := range p.Operations {
				if !yield(op) {
					return
				}
			}
			for _, arg := range p.Auto {
				if !visit(arg.Evidence) {
					return
				}
			}
		}
		for _, d := range p.Evidence {
			if !visit(d) {
				return
			}
		}
	}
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
