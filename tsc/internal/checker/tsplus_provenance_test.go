package checker

import (
	"context"
	"math/rand"
	"slices"
	"strconv"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

func TestTsPlusCollectLazyConversion(t *testing.T) {
	t.Parallel()
	node, eager := &ast.Node{}, &ast.Node{}
	candidate := &tsPlusCandidate{checker: &Checker{}, ctx: t.Context()}
	older := TsPlusResult{
		Plan:        tsplus.NodePlan{Lazy: []tsplus.LazyConversion{{Expression: node}}, Operations: []tsplus.Operation{{ExportName: "old"}}},
		Selections:  []TsPlusSelection{{Original: &Signature{}}},
		Diagnostics: []*ast.Diagnostic{{}},
	}
	candidate.set(node, older)
	candidate.set(node, older)
	candidate.set(eager, TsPlusResult{})
	signature, diagnostic := &Signature{}, &ast.Diagnostic{}
	candidate.set(node, TsPlusResult{
		Plan:        tsplus.NodePlan{Operations: []tsplus.Operation{{ExportName: "new"}}},
		Selections:  []TsPlusSelection{{Original: signature}},
		Diagnostics: []*ast.Diagnostic{diagnostic},
	})

	results := map[*ast.Node]TsPlusResult{eager: {Plan: tsplus.NodePlan{Lazy: []tsplus.LazyConversion{{Expression: eager}}}}}
	collectTsPlusProvenance(candidate.pending, results)
	got := results[node]
	if len(got.Plan.Lazy) != 0 {
		t.Error("newest result inherited an older conversion")
	}
	if len(got.Plan.Operations) != 1 || got.Plan.Operations[0].ExportName != "new" ||
		len(got.Selections) != 1 || got.Selections[0].Original != signature ||
		len(got.Diagnostics) != 1 || got.Diagnostics[0] != diagnostic {
		t.Error("collection did not keep the newest operation, selection and diagnostic")
	}
	if len(results[eager].Plan.Lazy) != 0 {
		t.Error("eager argument inherited a conversion")
	}
}

func TestTsPlusProvenanceIndex(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewSource(42))
	nodes := make([]*ast.Node, 24)
	for i := range nodes {
		nodes[i] = &ast.Node{}
	}
	candidate := &tsPlusCandidate{checker: &Checker{}, ctx: context.Background()}
	var snapshots []*tsPlusProvenance
	for i := range 500 {
		switch rng.Intn(5) {
		case 0:
			// Replacing a root is not an append and must rebuild the index.
			if len(snapshots) != 0 {
				candidate.pending = snapshots[rng.Intn(len(snapshots))]
			}
		case 1:
			if len(snapshots) != 0 {
				candidate.pending = joinTsPlusProvenance(candidate.pending, snapshots[rng.Intn(len(snapshots))])
			}
		default:
			candidate.set(nodes[rng.Intn(len(nodes)-1)], TsPlusResult{Plan: tsplus.NodePlan{Macro: strconv.Itoa(i)}})
		}
		if i%7 == 0 {
			snapshots = append(snapshots, candidate.pending)
		}
		want := make(map[*ast.Node]TsPlusResult)
		collectTsPlusProvenance(candidate.pending, want)
		for _, node := range nodes {
			got, ok := candidate.get(node)
			expected, exists := want[node]
			if ok != exists || ok && got.Plan.Macro != expected.Plan.Macro {
				t.Fatalf("iteration %d: got (%q, %v), want (%q, %v)", i, got.Plan.Macro, ok, expected.Plan.Macro, exists)
			}
		}
	}
}

func TestTsPlusProvenanceIndexCandidateLifetime(t *testing.T) {
	t.Parallel()
	c := &Checker{}
	node := &ast.Node{}
	parent := c.beginTsPlusCandidate(context.Background(), CheckModeNormal)
	parent.set(node, TsPlusResult{Plan: tsplus.NodePlan{Macro: "parent"}})
	parent.get(node)
	child := c.beginTsPlusCandidate(context.Background(), CheckModeNormal)
	child.set(node, TsPlusResult{Plan: tsplus.NodePlan{Macro: "child"}})
	child.get(node)
	if !child.finish(true) || child.index != nil || child.indexedRoot != nil {
		t.Fatal("successful child did not release its index")
	}
	if got, ok := parent.get(node); !ok || got.Plan.Macro != "child" {
		t.Fatal("child merge did not override indexed parent")
	}
	ctx, cancel := context.WithCancel(context.Background())
	rejected := c.beginTsPlusCandidate(ctx, CheckModeNormal)
	rejected.set(node, TsPlusResult{Plan: tsplus.NodePlan{Macro: "canceled"}})
	rejected.get(node)
	cancel()
	if rejected.finish(true) || rejected.index != nil || rejected.indexedRoot != nil {
		t.Fatal("canceled child retained its index or succeeded")
	}
	if got, ok := parent.get(node); !ok || got.Plan.Macro != "child" {
		t.Fatal("canceled child changed parent")
	}
	parent.finish(false)
	if parent.index != nil || parent.indexedRoot != nil {
		t.Fatal("rejected parent retained its index")
	}
}

func TestTsPlusProvenanceIndexBudget(t *testing.T) {
	t.Parallel()
	c := &Checker{}
	var root *tsPlusProvenance
	nodes := make([]*ast.Node, 128)
	for i := range nodes {
		nodes[i] = &ast.Node{}
		root = joinTsPlusProvenance(root, &tsPlusProvenance{node: nodes[i], result: TsPlusResult{Plan: tsplus.NodePlan{Macro: strconv.Itoa(i)}}})
	}
	candidates := make([]*tsPlusCandidate, 80)
	for i := range candidates {
		candidate := c.beginTsPlusCandidate(context.Background(), CheckModeNormal)
		candidate.pending = root
		candidates[i] = candidate
		if got, ok := candidate.get(nodes[0]); !ok || got.Plan.Macro != "0" {
			t.Fatalf("candidate %d: replay lookup failed", i)
		}
		entries := 0
		for _, active := range candidates[:i+1] {
			entries += len(active.index)
		}
		if entries != c.tsPlus.provenanceIndexEntries || entries > tsPlusProvenanceIndexLimit {
			t.Fatalf("index accounting: %d actual, %d accounted", entries, c.tsPlus.provenanceIndexEntries)
		}
	}
	last := candidates[len(candidates)-1]
	if last.index != nil || last.declinedRoot != root {
		t.Fatal("expected index to be declined")
	}
	last.set(nodes[0], TsPlusResult{Plan: tsplus.NodePlan{Macro: "fallback"}})
	if got, ok := last.get(nodes[0]); !ok || got.Plan.Macro != "fallback" || last.index != nil {
		t.Fatal("direct lookup did not respect the latest write")
	}
	declined := last.pending
	// Reclaim an earlier index; the unchanged declined root must not rebuild.
	candidates[0].clearIndex()
	last.get(nodes[1])
	if last.index != nil || last.declinedRoot != declined {
		t.Fatal("unchanged declined root was rebuilt")
	}
	last.set(nodes[0], TsPlusResult{Plan: tsplus.NodePlan{Macro: "new"}})
	if got, ok := last.get(nodes[0]); !ok || got.Plan.Macro != "new" {
		t.Fatal("new write did not override replayed root")
	}
	if last.index == nil || last.declinedRoot != nil {
		t.Fatal("changed root was not indexed after budget was reclaimed")
	}
	for _, candidate := range slices.Backward(candidates) {
		candidate.finish(false)
	}
	if c.tsPlus.provenanceIndexEntries != 0 {
		t.Fatalf("retained %d index entries after finish", c.tsPlus.provenanceIndexEntries)
	}
}

type tsPlusCancelAfterChecks struct {
	context.Context
	checks int
	limit  int
}

func (c *tsPlusCancelAfterChecks) Err() error {
	c.checks++
	if c.checks >= c.limit {
		return context.Canceled
	}
	return nil
}

func TestTsPlusProvenanceIndexCancellation(t *testing.T) {
	t.Parallel()
	c := &Checker{}
	candidate := c.beginTsPlusCandidate(context.Background(), CheckModeNormal)
	for range 600 {
		candidate.set(&ast.Node{}, TsPlusResult{})
	}
	ctx := &tsPlusCancelAfterChecks{Context: context.Background(), limit: 4}
	candidate.ctx = ctx
	if _, ok := candidate.get(&ast.Node{}); ok || candidate.index != nil || c.tsPlus.provenanceIndexEntries != 0 {
		t.Fatal("canceled indexing retained an index or returned a result")
	}
	// A short append spine reaches the subtree collector before cancellation.
	candidate.pending = &tsPlusProvenance{right: candidate.pending}
	candidate.ctx = &tsPlusCancelAfterChecks{Context: context.Background(), limit: 4}
	if _, ok := candidate.get(&ast.Node{}); ok || candidate.index != nil || c.tsPlus.provenanceIndexEntries != 0 {
		t.Fatal("canceled subtree collection retained an index or returned a result")
	}
	candidate.declinedRoot = candidate.pending
	candidate.ctx = &tsPlusCancelAfterChecks{Context: context.Background(), limit: 3}
	if _, ok := candidate.get(&ast.Node{}); ok {
		t.Fatal("canceled direct lookup returned a result")
	}
	candidate.finish(false)
}

func TestTsPlusNestedProvenanceSharing(t *testing.T) {
	t.Parallel()
	for _, depth := range []int{16, 64, 256} {
		t.Run(strconv.Itoa(depth), func(t *testing.T) {
			t.Parallel()
			index := tsplus.NewIndex([]tsplus.FileAnnotations{tsplus.NewFileAnnotations(tsplus.FileKey{}, []tsplus.Annotation{{Kind: tsplus.AnnotationType}}, nil)})
			c := &Checker{ctx: t.Context(), tsPlus: tsPlusState{index: index}}
			outer := c.beginTsPlusCandidate(t.Context(), CheckModeNormal)
			nodes := make([]*ast.Node, depth)
			finishes := make([]func(), depth)
			for i := range depth {
				nodes[i] = &ast.Node{}
				finishes[i] = c.beginTsPlusSignatureRequest(nodes[i], CheckModeNormal)
				c.signatureLinks.Get(nodes[i]).resolvedSignature = &Signature{}
				c.tsPlus.candidate.set(nodes[i], TsPlusResult{Plan: tsplus.NodePlan{Macro: strconv.Itoa(i)}})
			}
			for i := depth - 1; i >= 0; i-- {
				finishes[i]()
			}
			outer.finish(false)
			seen := map[*tsPlusProvenance]bool{}
			stack := []*tsPlusProvenance{}
			for _, p := range c.tsPlus.signaturePlans {
				stack = append(stack, p.results)
			}
			leaves := 0
			for len(stack) > 0 {
				p := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if p == nil || seen[p] {
					continue
				}
				seen[p] = true
				if p.node != nil {
					leaves++
				} else {
					stack = append(stack, p.left, p.right)
				}
			}
			if leaves != depth || len(seen) > 2*depth {
				t.Fatalf("depth %d retained %d results and %d DAG nodes", depth, leaves, len(seen))
			}
			replay := c.beginTsPlusSignatureRequest(nodes[0], CheckModeNormal)
			c.replayTsPlusSignature(nodes[0], c.signatureLinks.Get(nodes[0]).resolvedSignature)
			replay()
			for i, node := range nodes {
				r, ok := c.TsPlusResult(node)
				if !ok || r.Plan.Macro != strconv.Itoa(i) {
					t.Fatalf("missing replay result %d", i)
				}
			}
		})
	}
}
