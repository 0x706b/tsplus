package checker

import (
	"context"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// TsPlusSelection retains inference and editor signatures independently of the
// implementation's original signature. These pointers have checker lifetime.
type TsPlusSelection struct {
	Operation    tsplus.Operation
	Original     *Signature
	Instantiated *Signature
	Editor       *Signature
	Symbol       *ast.Symbol
	// Backing is an eligible data-first implementation retained for pipe optimization.
	Backing *TsPlusRegistration
}

type TsPlusResult struct {
	Selections  []TsPlusSelection
	Diagnostics []*ast.Diagnostic
	Plan        tsplus.NodePlan
}

func (r TsPlusResult) clone() TsPlusResult {
	r.Selections = slices.Clone(r.Selections)
	r.Diagnostics = slices.Clone(r.Diagnostics)
	for i := range r.Selections {
		if backing := r.Selections[i].Backing; backing != nil {
			cloned := *backing
			r.Selections[i].Backing = &cloned
		}
	}
	r.Plan = r.Plan.Clone()
	return r
}

type tsPlusDeclaration struct {
	annotation tsplus.Annotation
	// Symbol resolution is lazy; registration order does not depend on when a
	// declaration's type or adapted signature is first requested.
	symbol *ast.Symbol
}

type tsPlusState struct {
	index              *tsplus.Index
	declarations       []tsPlusDeclaration
	results            map[*ast.Node]TsPlusResult
	candidate          *tsPlusCandidate
	registry           tsPlusRegistry
	fluentAdapted      map[tsPlusFluentSignature]*Signature
	fluentSignatures   map[*Signature]tsPlusFluentSignature
	fluentWinners      map[*ast.Node]map[*Signature]struct{}
	resolvingOperators map[*ast.Node]bool
	registryReady      bool
	unifying           bool
	pipeable           tsPlusPipeableState
	callReceivers      map[*ast.Node]*ast.Node
	callFluent         map[*ast.Node]bool
	signaturePlans     map[*ast.Node]tsPlusSignaturePlans
	annotations        map[*ast.Node][]tsplus.Annotation
	doCalls            map[*ast.Node]bool
}

// tsPlusProgram is separate from the ordinary checker host contract so hosts
// without ts-plus metadata need not implement an annotation loader.
type tsPlusProgram interface {
	TsPlusAnnotations() *tsplus.Index
}

func (c *Checker) initializeTsPlus() {
	index := tsplus.NewIndex(nil)
	if program, ok := c.program.(tsPlusProgram); ok {
		index = program.TsPlusAnnotations()
	}
	c.tsPlus.index = index
	c.tsPlus.annotations = make(map[*ast.Node][]tsplus.Annotation)
	for annotation := range index.Declarations() {
		c.tsPlus.annotations[annotation.Declaration] = append(c.tsPlus.annotations[annotation.Declaration], annotation)
		c.tsPlus.declarations = append(c.tsPlus.declarations, tsPlusDeclaration{annotation: annotation})
	}
	c.initializeTsPlusRegistry()
	c.tsPlus.registryReady = true
}

// TsPlusResult returns a detached record for services already holding this
// checker. Type/signature pointers must not outlive the checker acquisition.
func (c *Checker) TsPlusResult(node *ast.Node) (TsPlusResult, bool) {
	c.checkNotCanceled()
	result, ok := c.tsPlus.results[node]
	return result.clone(), ok
}

// GetTsPlusResultAtLocation is the on-demand service entry point. The caller
// must already hold the checker; it does not acquire a pool reentrantly.
func (c *Checker) GetTsPlusResultAtLocation(ctx context.Context, node *ast.Node) (TsPlusResult, bool, error) {
	if err := ctx.Err(); err != nil {
		return TsPlusResult{}, false, err
	}
	c.checkNotCanceled()
	if !c.tsPlus.index.Empty() {
		c.checkSourceFile(ctx, ast.GetSourceFileOfNode(node), false)
		if err := ctx.Err(); err != nil {
			return TsPlusResult{}, false, err
		}
	}
	result, ok := c.TsPlusResult(node)
	return result, ok, nil
}

// tsPlusCandidate stages all decisions made by one applicability attempt.
// Nested successful work merges into its parent, never directly into node links.
// A request or containing expression can therefore discard the entire subtree.
type tsPlusCandidate struct {
	checker *Checker
	parent  *tsPlusCandidate
	ctx     context.Context
	mode    CheckMode
	pending map[*ast.Node]TsPlusResult
	closed  bool
}

func (c *Checker) beginTsPlusCandidate(ctx context.Context, mode CheckMode) *tsPlusCandidate {
	if ctx == nil {
		ctx = context.Background()
	}
	parent := c.tsPlus.candidate
	if parent != nil {
		mode |= parent.mode
	}
	candidate := &tsPlusCandidate{checker: c, parent: parent, ctx: ctx, mode: mode}
	c.tsPlus.candidate = candidate
	return candidate
}

// beginTsPlusRequest makes publication atomic across a containing check. A
// cancellation after a winning overload, but before the check ends, discards
// that overload's staged decisions as well.
func (c *Checker) beginTsPlusRequest(ctx context.Context, mode CheckMode) func() {
	if c.tsPlus.index == nil || c.tsPlus.index.Empty() {
		return func() {}
	}
	request := c.beginTsPlusCandidate(ctx, mode)
	return func() { request.finish(!c.wasCanceled && request.ctx.Err() == nil) }
}

func (t *tsPlusCandidate) set(node *ast.Node, result TsPlusResult) {
	if t.closed {
		panic("cannot modify a closed ts-plus candidate")
	}
	if t.pending == nil {
		t.pending = make(map[*ast.Node]TsPlusResult)
	}
	t.pending[node] = result.clone()
}

// finish must receive applicability success, not merely a non-nil signature:
// ordinary overload recovery also returns signatures for unsuccessful calls.
func (t *tsPlusCandidate) finish(success bool) bool {
	if t.closed {
		return false
	}
	if t.checker.tsPlus.candidate != t {
		panic("ts-plus candidates must finish in stack order")
	}
	t.checker.tsPlus.candidate = t.parent
	t.closed = true
	defer func() { t.pending = nil }()
	if !success || t.checker.wasCanceled || t.ctx.Err() != nil || t.mode != CheckModeNormal || t.parent != nil && t.parent.closed {
		return false
	}
	if t.parent != nil {
		for node, result := range t.pending {
			t.parent.set(node, result)
		}
	} else if len(t.pending) != 0 {
		if t.checker.tsPlus.results == nil {
			t.checker.tsPlus.results = make(map[*ast.Node]TsPlusResult)
		}
		for node, result := range t.pending {
			t.checker.tsPlus.results[node] = result
			for _, diagnostic := range result.Diagnostics {
				t.checker.addDiagnostic(diagnostic)
			}
		}
	}
	return true
}

// PrepareTsPlusEmit performs semantic preparation even for direct/noCheck emit.
// JavaScript and declaration preparation are independent entry points; neither
// depends on the other having run. Returned plans contain no checker pointers.
func (c *Checker) PrepareTsPlusEmit(ctx context.Context, file *ast.SourceFile, kind tsplus.EmitKind) (*tsplus.PreparedFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.tsPlus.index.Empty() {
		return tsplus.NewPreparedFile(file, kind, nil), nil
	}
	c.checkNotCanceled()
	c.checkSourceFile(ctx, file, false)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if kind == tsplus.EmitDeclaration {
		return c.prepareTsPlusDeclarations(file), nil
	}
	localEvidence := map[*ast.Symbol]*ast.Node{}
	var collect func(tsplus.Derivation)
	collect = func(d tsplus.Derivation) {
		if d.Kind == tsplus.DerivationLocal && d.Expression != nil {
			declaration := d.Expression.Parent
			if !tsplus.PreserveEvidenceBinding(declaration) {
				localEvidence[c.getSymbolOfDeclaration(declaration)] = declaration
			}
		}
		for _, input := range d.Inputs {
			collect(input)
		}
	}
	for _, result := range c.tsPlus.results {
		for _, trace := range result.Plan.Traces {
			if trace.Expression != nil {
				collect(tsplus.Derivation{Kind: tsplus.DerivationLocal, Expression: trace.Expression})
			}
		}
		for _, d := range result.Plan.Evidence {
			collect(d)
		}
		for _, argument := range result.Plan.Auto {
			collect(argument.Evidence)
		}
	}
	var nodes []tsplus.PreparedNode
	var imports func(*ast.Node) bool
	imports = func(n *ast.Node) bool {
		if binding := c.tsPlusImportBinding(n); binding != nil {
			nodes = append(nodes, tsplus.PreparedNode{Node: n, Plan: tsplus.NodePlan{ImportBinding: binding}})
		}
		n.ForEachChild(imports)
		return false
	}
	imports(file.AsNode())
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		result, selected := c.tsPlus.results[node]
		plan := result.Plan.Clone()
		if plan.DataFirst != nil && !c.tsPlusOptimizedPipeStage(node, plan) {
			plan.DataFirst = nil
		}
		if binding := c.tsPlusImportBinding(node); binding != nil {
			plan.ImportBinding = binding
			selected = true
		}
		if len(localEvidence) != 0 && (ast.IsIdentifier(node) || ast.IsShorthandPropertyAssignment(node)) {
			var symbol *ast.Symbol
			if ast.IsShorthandPropertyAssignment(node) {
				symbol = c.GetShorthandAssignmentValueSymbol(node)
			} else {
				symbol = c.tsPlusPreparedIdentifierSymbol(node)
			}
			if declaration := localEvidence[symbol]; declaration != nil {
				plan.LocalAliases = []tsplus.LocalAlias{{Declaration: declaration}}
				selected = true
			}
		}
		global, resolved := c.TsPlusGlobalAtLocation(node)
		if resolved && kind == tsplus.EmitJavaScript && c.tsPlusErasedGlobalUse(node) {
			resolved = false
			plan.Globals = nil
		}
		if resolved {
			plan.Globals = []tsplus.Global{{Identifier: node, Operation: global.Operation}}
		}
		if selected || resolved {
			c.prepareTsPlusExportReferences(&plan, file)
			nodes = append(nodes, tsplus.PreparedNode{Node: node, Plan: plan})
		}
		if plan.Macro == "remove" || plan.Macro == "invalid" || len(plan.Evidence) != 0 {
			return false
		}
		if plan.Pipeable != nil {
			visit(plan.Pipeable.DataFirst)
			return false
		}
		if len(plan.Do) != 0 {
			for _, arg := range node.Arguments() {
				visit(arg)
			}
			return false
		}
		if plan.Macro != "" && ast.IsCallExpression(node) {
			for _, op := range plan.Operations {
				if op.Receiver != nil {
					visit(op.Receiver)
				}
			}
			for _, arg := range node.Arguments() {
				visit(arg)
			}
			return false
		}
		node.ForEachChild(visit)
		return false
	}
	visit(file.AsNode())
	return tsplus.NewPreparedFile(file, kind, nodes), nil
}
