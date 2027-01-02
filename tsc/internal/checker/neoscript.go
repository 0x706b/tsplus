package checker

import (
	"context"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// NeoscriptSelection retains inference and editor signatures independently of the
// implementation's original signature. These pointers have checker lifetime.
type NeoscriptSelection struct {
	Operation    neoscript.Operation
	Original     *Signature
	Instantiated *Signature
	Editor       *Signature
	Symbol       *ast.Symbol
	// Backing is an eligible data-first implementation retained for pipe optimization.
	Backing *NeoscriptRegistration
}

type NeoscriptResult struct {
	Selections  []NeoscriptSelection
	Diagnostics []*ast.Diagnostic
	Plan        neoscript.NodePlan
}

func (r NeoscriptResult) clone() NeoscriptResult {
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

type neoscriptDeclaration struct {
	annotation neoscript.Annotation
	// Symbol resolution is lazy; registration order does not depend on when a
	// declaration's type or adapted signature is first requested.
	symbol *ast.Symbol
}

type neoscriptState struct {
	index                  *neoscript.Index
	declarations           []neoscriptDeclaration
	results                map[*ast.Node]NeoscriptResult
	candidate              *neoscriptCandidate
	provenanceIndexEntries int
	registry               neoscriptRegistry
	fluentAdapted          map[neoscriptFluentSignature]*Signature
	fluentSignatures       map[*Signature]neoscriptFluentSignature
	fluentWinners          map[*ast.Node]map[*Signature]struct{}
	resolvingOperators     map[*ast.Node]bool
	operatorOperandContext map[*ast.Node]bool
	registryReady          bool
	unifying               bool
	pipeable               neoscriptPipeableState
	callReceivers          map[*ast.Node]*ast.Node
	callFluent             map[*ast.Node]bool
	signaturePlans         map[*ast.Node]neoscriptSignaturePlans
	operatorPlans          map[*ast.Node]neoscriptOperatorPlans
	expressionPlans        map[*ast.Node]neoscriptExpressionPlans
	annotations            map[*ast.Node][]neoscript.Annotation
	doCalls                map[*ast.Node]bool
	tailRecSafety          *neoscriptTailRecSafety
}

// neoscriptProgram is separate from the ordinary checker host contract so hosts
// without neoscript metadata need not implement an annotation loader.
type neoscriptProgram interface {
	NeoscriptAnnotations() *neoscript.Index
}

func (c *Checker) initializeNeoscript() {
	index := neoscript.NewIndex(nil)
	if program, ok := c.program.(neoscriptProgram); ok {
		index = program.NeoscriptAnnotations()
	}
	c.neoscript.index = index
	c.neoscript.annotations = make(map[*ast.Node][]neoscript.Annotation)
	for annotation := range index.Declarations() {
		c.neoscript.annotations[annotation.Declaration] = append(c.neoscript.annotations[annotation.Declaration], annotation)
		c.neoscript.declarations = append(c.neoscript.declarations, neoscriptDeclaration{annotation: annotation})
	}
	c.initializeNeoscriptRegistry()
	c.neoscript.registryReady = true
}

// NeoscriptResult returns a detached record for services already holding this
// checker. Type/signature pointers must not outlive the checker acquisition.
func (c *Checker) NeoscriptResult(node *ast.Node) (NeoscriptResult, bool) {
	c.checkNotCanceled()
	result, ok := c.neoscript.results[node]
	return result.clone(), ok
}

// GetNeoscriptResultAtLocation is the on-demand service entry point. The caller
// must already hold the checker; it does not acquire a pool reentrantly.
func (c *Checker) GetNeoscriptResultAtLocation(ctx context.Context, node *ast.Node) (NeoscriptResult, bool, error) {
	if err := ctx.Err(); err != nil {
		return NeoscriptResult{}, false, err
	}
	c.checkNotCanceled()
	if !c.neoscript.index.Empty() {
		c.checkSourceFile(ctx, ast.GetSourceFileOfNode(node), false)
		if err := ctx.Err(); err != nil {
			return NeoscriptResult{}, false, err
		}
	}
	result, ok := c.NeoscriptResult(node)
	return result, ok, nil
}

// neoscriptCandidate stages all decisions made by one applicability attempt.
// Nested successful work merges into its parent, never directly into node links.
// A request or containing expression can therefore discard the entire subtree.
type neoscriptCandidate struct {
	checker      *Checker
	parent       *neoscriptCandidate
	ctx          context.Context
	mode         CheckMode
	pending      *neoscriptProvenance
	indexedRoot  *neoscriptProvenance
	declinedRoot *neoscriptProvenance
	index        map[*ast.Node]NeoscriptResult
	closed       bool
}

// Provenance is an immutable, ordered DAG. Joining transactions and retaining
// cache snapshots share their descendants; later writes create new roots.
type neoscriptProvenance struct {
	left, right *neoscriptProvenance
	node        *ast.Node
	result      NeoscriptResult
}

func joinNeoscriptProvenance(left, right *neoscriptProvenance) *neoscriptProvenance {
	if left == nil {
		return right
	}
	if right == nil {
		return left
	}
	return &neoscriptProvenance{left: left, right: right}
}

// visitNeoscriptProvenance visits newest writes first, without recursion on deep chains.
func visitNeoscriptProvenance(root *neoscriptProvenance, visit func(*ast.Node, NeoscriptResult) bool) {
	visitNeoscriptProvenanceWhile(root, nil, visit)
}

func visitNeoscriptProvenanceWhile(root *neoscriptProvenance, active func() bool, visit func(*ast.Node, NeoscriptResult) bool) {
	stack := []*neoscriptProvenance{root}
	steps := 0
	seen := make(map[*neoscriptProvenance]struct{})
	for len(stack) != 0 {
		if steps%256 == 0 && active != nil && !active() {
			return
		}
		steps++
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if p == nil {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		if p.node != nil {
			if !visit(p.node, p.result) {
				return
			}
		} else {
			stack = append(stack, p.left, p.right)
		}
	}
}

// Bound the total number of result entries retained by active candidate indexes.
const neoscriptProvenanceIndexLimit = 8192

func (t *neoscriptCandidate) provenanceActive() bool {
	return t.ctx == nil || t.ctx.Err() == nil
}

func (t *neoscriptCandidate) clearIndex() {
	if t.checker != nil {
		t.checker.neoscript.provenanceIndexEntries -= len(t.index)
	}
	t.index = nil
	t.indexedRoot = nil
}

func (t *neoscriptCandidate) indexProvenance(root *neoscriptProvenance) bool {
	seen := make(map[*ast.Node]struct{})
	complete := true
	visitNeoscriptProvenanceWhile(root, t.provenanceActive, func(node *ast.Node, result NeoscriptResult) bool {
		if _, ok := seen[node]; ok {
			return true
		}
		seen[node] = struct{}{}
		if _, ok := t.index[node]; !ok {
			if t.checker.neoscript.provenanceIndexEntries == neoscriptProvenanceIndexLimit {
				complete = false
				return false
			}
			t.checker.neoscript.provenanceIndexEntries++
		}
		t.index[node] = result
		return true
	})
	return complete && t.provenanceActive()
}

func (t *neoscriptCandidate) get(node *ast.Node) (NeoscriptResult, bool) {
	t.checker.checkNotCanceled()
	if !t.provenanceActive() {
		return NeoscriptResult{}, false
	}
	if t.pending == nil {
		return NeoscriptResult{}, false
	}
	if t.declinedRoot != t.pending && (t.index == nil || t.indexedRoot != t.pending) {
		if t.index == nil {
			t.index = make(map[*ast.Node]NeoscriptResult)
		}
		// Appends retain the previous root on the left spine. Apply the new
		// right subtrees oldest first so each subtree overrides earlier writes.
		var additions []*neoscriptProvenance
		root := t.pending
		for root != nil && root != t.indexedRoot && root.node == nil {
			if len(additions)%256 == 0 && !t.provenanceActive() {
				t.clearIndex()
				return NeoscriptResult{}, false
			}
			additions = append(additions, root.right)
			root = root.left
		}
		if root != t.indexedRoot {
			t.clearIndex()
			t.index = make(map[*ast.Node]NeoscriptResult)
			additions = []*neoscriptProvenance{t.pending}
		}
		complete := true
		for _, addition := range slices.Backward(additions) {
			if !t.indexProvenance(addition) {
				complete = false
				break
			}
		}
		if complete {
			t.indexedRoot = t.pending
			t.declinedRoot = nil
		} else {
			t.clearIndex()
			if !t.provenanceActive() {
				return NeoscriptResult{}, false
			}
			t.declinedRoot = t.pending
		}
	}
	if t.index != nil && t.indexedRoot == t.pending {
		result, found := t.index[node]
		return result, found
	}
	var result NeoscriptResult
	found := false
	visitNeoscriptProvenanceWhile(t.pending, t.provenanceActive, func(n *ast.Node, r NeoscriptResult) bool {
		if n == node {
			result, found = r, true
			return false
		}
		return true
	})
	if !t.provenanceActive() {
		return NeoscriptResult{}, false
	}
	return result, found
}

func collectNeoscriptProvenance(root *neoscriptProvenance, results map[*ast.Node]NeoscriptResult) {
	seen := make(map[*ast.Node]bool)
	visitNeoscriptProvenance(root, func(node *ast.Node, result NeoscriptResult) bool {
		if !seen[node] {
			results[node] = result
			seen[node] = true
		}
		return true
	})
}

func (c *Checker) beginNeoscriptCandidate(ctx context.Context, mode CheckMode) *neoscriptCandidate {
	if ctx == nil {
		ctx = context.Background()
	}
	parent := c.neoscript.candidate
	if parent != nil {
		mode |= parent.mode
	}
	candidate := &neoscriptCandidate{checker: c, parent: parent, ctx: ctx, mode: mode}
	c.neoscript.candidate = candidate
	return candidate
}

// beginNeoscriptRequest makes publication atomic across a containing check. A
// cancellation after a winning overload, but before the check ends, discards
// that overload's staged decisions as well.
func (c *Checker) beginNeoscriptRequest(ctx context.Context, mode CheckMode) func() {
	if c.neoscript.index == nil || c.neoscript.index.Empty() {
		return func() {}
	}
	request := c.beginNeoscriptCandidate(ctx, mode)
	return func() { request.finish(!c.wasCanceled && request.ctx.Err() == nil) }
}

func (t *neoscriptCandidate) set(node *ast.Node, result NeoscriptResult) {
	if t.closed {
		panic("cannot modify a closed neoscript candidate")
	}
	t.pending = joinNeoscriptProvenance(t.pending, &neoscriptProvenance{node: node, result: result.clone()})
}

// finish must receive applicability success, not merely a non-nil signature:
// ordinary overload recovery also returns signatures for unsuccessful calls.
func (t *neoscriptCandidate) finish(success bool) bool {
	if t.closed {
		return false
	}
	if t.checker.neoscript.candidate != t {
		panic("neoscript candidates must finish in stack order")
	}
	t.checker.neoscript.candidate = t.parent
	t.closed = true
	defer func() {
		t.pending = nil
		t.clearIndex()
		t.declinedRoot = nil
	}()
	if !success || t.checker.wasCanceled || t.ctx.Err() != nil || t.mode != CheckModeNormal || t.parent != nil && t.parent.closed {
		return false
	}
	if t.parent != nil {
		t.parent.pending = joinNeoscriptProvenance(t.parent.pending, t.pending)
	} else if t.pending != nil {
		if t.checker.neoscript.results == nil {
			t.checker.neoscript.results = make(map[*ast.Node]NeoscriptResult)
		}
		results := make(map[*ast.Node]NeoscriptResult)
		collectNeoscriptProvenance(t.pending, results)
		for node, result := range results {
			t.checker.neoscript.results[node] = result
			for _, diagnostic := range result.Diagnostics {
				t.checker.addDiagnostic(diagnostic)
			}
		}
	}
	return true
}

// PrepareNeoscriptEmit performs semantic preparation even for direct/noCheck emit.
// JavaScript and declaration preparation are independent entry points; neither
// depends on the other having run. Returned plans contain no checker pointers.
func (c *Checker) PrepareNeoscriptEmit(ctx context.Context, file *ast.SourceFile, kind neoscript.EmitKind) (*neoscript.PreparedFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.neoscript.index.Empty() {
		return neoscript.NewPreparedFile(file, kind, nil), nil
	}
	c.checkNotCanceled()
	c.checkSourceFile(ctx, file, false)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if kind == neoscript.EmitDeclaration {
		return c.prepareNeoscriptDeclarations(file), nil
	}
	localEvidence := map[*ast.Symbol]*ast.Node{}
	var collect func(neoscript.Derivation)
	collect = func(d neoscript.Derivation) {
		if d.Kind == neoscript.DerivationLocal && d.Expression != nil {
			declaration := d.Expression.Parent
			if !neoscript.PreserveEvidenceBinding(declaration) {
				localEvidence[c.getSymbolOfDeclaration(declaration)] = declaration
			}
		}
		for _, input := range d.Inputs {
			collect(input)
		}
	}
	for _, result := range c.neoscript.results {
		for _, trace := range result.Plan.Traces {
			if trace.Expression != nil {
				collect(neoscript.Derivation{Kind: neoscript.DerivationLocal, Expression: trace.Expression})
			}
		}
		for _, d := range result.Plan.Evidence {
			collect(d)
		}
		for _, argument := range result.Plan.Auto {
			collect(argument.Evidence)
		}
	}
	var nodes []neoscript.PreparedNode
	var imports func(*ast.Node) bool
	imports = func(n *ast.Node) bool {
		if binding := c.neoscriptImportBinding(n); binding != nil {
			nodes = append(nodes, neoscript.PreparedNode{Node: n, Plan: neoscript.NodePlan{ImportBinding: binding}})
		}
		n.ForEachChild(imports)
		return false
	}
	imports(file.AsNode())
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		result, selected := c.neoscript.results[node]
		plan := result.Plan.Clone()
		if plan.DataFirst != nil && !c.neoscriptOptimizedPipeStage(node, plan) {
			plan.DataFirst = nil
		}
		if binding := c.neoscriptImportBinding(node); binding != nil {
			plan.ImportBinding = binding
			selected = true
		}
		if len(localEvidence) != 0 && (ast.IsIdentifier(node) || ast.IsShorthandPropertyAssignment(node)) {
			var symbol *ast.Symbol
			if ast.IsShorthandPropertyAssignment(node) {
				symbol = c.GetShorthandAssignmentValueSymbol(node)
			} else {
				symbol = c.neoscriptPreparedIdentifierSymbol(node)
			}
			if declaration := localEvidence[symbol]; declaration != nil {
				plan.LocalAliases = []neoscript.LocalAlias{{Declaration: declaration}}
				selected = true
			}
		}
		global, resolved := c.NeoscriptGlobalAtLocation(node)
		if resolved && kind == neoscript.EmitJavaScript && c.neoscriptErasedGlobalUse(node) {
			resolved = false
			plan.Globals = nil
		}
		if resolved {
			plan.Globals = []neoscript.Global{{Identifier: node, Operation: global.Operation}}
		}
		if selected || resolved {
			c.prepareNeoscriptExportReferences(&plan, file)
			nodes = append(nodes, neoscript.PreparedNode{Node: node, Plan: plan})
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
	return neoscript.NewPreparedFile(file, kind, nodes), nil
}
