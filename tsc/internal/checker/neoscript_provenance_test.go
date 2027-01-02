package checker

import (
	"context"
	"math/rand"
	"slices"
	"strconv"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

func TestNeoscriptCollectLazyConversion(t *testing.T) {
	t.Parallel()
	node, eager := &ast.Node{}, &ast.Node{}
	candidate := &neoscriptCandidate{checker: &Checker{}, ctx: t.Context()}
	older := NeoscriptResult{
		Plan:        neoscript.NodePlan{Lazy: []neoscript.LazyConversion{{Expression: node}}, Operations: []neoscript.Operation{{ExportName: "old"}}},
		Selections:  []NeoscriptSelection{{Original: &Signature{}}},
		Diagnostics: []*ast.Diagnostic{{}},
	}
	candidate.set(node, older)
	candidate.set(node, older)
	candidate.set(eager, NeoscriptResult{})
	signature, diagnostic := &Signature{}, &ast.Diagnostic{}
	candidate.set(node, NeoscriptResult{
		Plan:        neoscript.NodePlan{Operations: []neoscript.Operation{{ExportName: "new"}}},
		Selections:  []NeoscriptSelection{{Original: signature}},
		Diagnostics: []*ast.Diagnostic{diagnostic},
	})

	results := map[*ast.Node]NeoscriptResult{eager: {Plan: neoscript.NodePlan{Lazy: []neoscript.LazyConversion{{Expression: eager}}}}}
	collectNeoscriptProvenance(candidate.pending, results)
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

func TestNeoscriptProvenanceIndex(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewSource(42))
	nodes := make([]*ast.Node, 24)
	for i := range nodes {
		nodes[i] = &ast.Node{}
	}
	candidate := &neoscriptCandidate{checker: &Checker{}, ctx: context.Background()}
	var snapshots []*neoscriptProvenance
	for i := range 500 {
		switch rng.Intn(5) {
		case 0:
			// Replacing a root is not an append and must rebuild the index.
			if len(snapshots) != 0 {
				candidate.pending = snapshots[rng.Intn(len(snapshots))]
			}
		case 1:
			if len(snapshots) != 0 {
				candidate.pending = joinNeoscriptProvenance(candidate.pending, snapshots[rng.Intn(len(snapshots))])
			}
		default:
			candidate.set(nodes[rng.Intn(len(nodes)-1)], NeoscriptResult{Plan: neoscript.NodePlan{Macro: strconv.Itoa(i)}})
		}
		if i%7 == 0 {
			snapshots = append(snapshots, candidate.pending)
		}
		want := make(map[*ast.Node]NeoscriptResult)
		collectNeoscriptProvenance(candidate.pending, want)
		for _, node := range nodes {
			got, ok := candidate.get(node)
			expected, exists := want[node]
			if ok != exists || ok && got.Plan.Macro != expected.Plan.Macro {
				t.Fatalf("iteration %d: got (%q, %v), want (%q, %v)", i, got.Plan.Macro, ok, expected.Plan.Macro, exists)
			}
		}
	}
}

func TestNeoscriptProvenanceIndexCandidateLifetime(t *testing.T) {
	t.Parallel()
	c := &Checker{}
	node := &ast.Node{}
	parent := c.beginNeoscriptCandidate(context.Background(), CheckModeNormal)
	parent.set(node, NeoscriptResult{Plan: neoscript.NodePlan{Macro: "parent"}})
	parent.get(node)
	child := c.beginNeoscriptCandidate(context.Background(), CheckModeNormal)
	child.set(node, NeoscriptResult{Plan: neoscript.NodePlan{Macro: "child"}})
	child.get(node)
	if !child.finish(true) || child.index != nil || child.indexedRoot != nil {
		t.Fatal("successful child did not release its index")
	}
	if got, ok := parent.get(node); !ok || got.Plan.Macro != "child" {
		t.Fatal("child merge did not override indexed parent")
	}
	ctx, cancel := context.WithCancel(context.Background())
	rejected := c.beginNeoscriptCandidate(ctx, CheckModeNormal)
	rejected.set(node, NeoscriptResult{Plan: neoscript.NodePlan{Macro: "canceled"}})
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

func TestNeoscriptProvenanceIndexBudget(t *testing.T) {
	t.Parallel()
	c := &Checker{}
	var root *neoscriptProvenance
	nodes := make([]*ast.Node, 128)
	for i := range nodes {
		nodes[i] = &ast.Node{}
		root = joinNeoscriptProvenance(root, &neoscriptProvenance{node: nodes[i], result: NeoscriptResult{Plan: neoscript.NodePlan{Macro: strconv.Itoa(i)}}})
	}
	candidates := make([]*neoscriptCandidate, 80)
	for i := range candidates {
		candidate := c.beginNeoscriptCandidate(context.Background(), CheckModeNormal)
		candidate.pending = root
		candidates[i] = candidate
		if got, ok := candidate.get(nodes[0]); !ok || got.Plan.Macro != "0" {
			t.Fatalf("candidate %d: replay lookup failed", i)
		}
		entries := 0
		for _, active := range candidates[:i+1] {
			entries += len(active.index)
		}
		if entries != c.neoscript.provenanceIndexEntries || entries > neoscriptProvenanceIndexLimit {
			t.Fatalf("index accounting: %d actual, %d accounted", entries, c.neoscript.provenanceIndexEntries)
		}
	}
	last := candidates[len(candidates)-1]
	if last.index != nil || last.declinedRoot != root {
		t.Fatal("expected index to be declined")
	}
	last.set(nodes[0], NeoscriptResult{Plan: neoscript.NodePlan{Macro: "fallback"}})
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
	last.set(nodes[0], NeoscriptResult{Plan: neoscript.NodePlan{Macro: "new"}})
	if got, ok := last.get(nodes[0]); !ok || got.Plan.Macro != "new" {
		t.Fatal("new write did not override replayed root")
	}
	if last.index == nil || last.declinedRoot != nil {
		t.Fatal("changed root was not indexed after budget was reclaimed")
	}
	for _, candidate := range slices.Backward(candidates) {
		candidate.finish(false)
	}
	if c.neoscript.provenanceIndexEntries != 0 {
		t.Fatalf("retained %d index entries after finish", c.neoscript.provenanceIndexEntries)
	}
}

type neoscriptCancelAfterChecks struct {
	context.Context
	checks int
	limit  int
}

func (c *neoscriptCancelAfterChecks) Err() error {
	c.checks++
	if c.checks >= c.limit {
		return context.Canceled
	}
	return nil
}

func TestNeoscriptProvenanceIndexCancellation(t *testing.T) {
	t.Parallel()
	c := &Checker{}
	candidate := c.beginNeoscriptCandidate(context.Background(), CheckModeNormal)
	for range 600 {
		candidate.set(&ast.Node{}, NeoscriptResult{})
	}
	ctx := &neoscriptCancelAfterChecks{Context: context.Background(), limit: 4}
	candidate.ctx = ctx
	if _, ok := candidate.get(&ast.Node{}); ok || candidate.index != nil || c.neoscript.provenanceIndexEntries != 0 {
		t.Fatal("canceled indexing retained an index or returned a result")
	}
	// A short append spine reaches the subtree collector before cancellation.
	candidate.pending = &neoscriptProvenance{right: candidate.pending}
	candidate.ctx = &neoscriptCancelAfterChecks{Context: context.Background(), limit: 4}
	if _, ok := candidate.get(&ast.Node{}); ok || candidate.index != nil || c.neoscript.provenanceIndexEntries != 0 {
		t.Fatal("canceled subtree collection retained an index or returned a result")
	}
	candidate.declinedRoot = candidate.pending
	candidate.ctx = &neoscriptCancelAfterChecks{Context: context.Background(), limit: 3}
	if _, ok := candidate.get(&ast.Node{}); ok {
		t.Fatal("canceled direct lookup returned a result")
	}
	candidate.finish(false)
}

func TestNeoscriptNestedProvenanceSharing(t *testing.T) {
	t.Parallel()
	for _, depth := range []int{16, 64, 256} {
		t.Run(strconv.Itoa(depth), func(t *testing.T) {
			t.Parallel()
			index := neoscript.NewIndex([]neoscript.FileAnnotations{neoscript.NewFileAnnotations(neoscript.FileKey{}, []neoscript.Annotation{{Kind: neoscript.AnnotationType}}, nil)})
			c := &Checker{ctx: t.Context(), neoscript: neoscriptState{index: index}}
			outer := c.beginNeoscriptCandidate(t.Context(), CheckModeNormal)
			nodes := make([]*ast.Node, depth)
			finishes := make([]func(), depth)
			for i := range depth {
				nodes[i] = &ast.Node{}
				finishes[i] = c.beginNeoscriptSignatureRequest(nodes[i], CheckModeNormal)
				c.signatureLinks.Get(nodes[i]).resolvedSignature = &Signature{}
				c.neoscript.candidate.set(nodes[i], NeoscriptResult{Plan: neoscript.NodePlan{Macro: strconv.Itoa(i)}})
			}
			for i := depth - 1; i >= 0; i-- {
				finishes[i]()
			}
			outer.finish(false)
			seen := map[*neoscriptProvenance]bool{}
			stack := []*neoscriptProvenance{}
			for _, p := range c.neoscript.signaturePlans {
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
			replay := c.beginNeoscriptSignatureRequest(nodes[0], CheckModeNormal)
			c.replayNeoscriptSignature(nodes[0], c.signatureLinks.Get(nodes[0]).resolvedSignature)
			replay()
			for i, node := range nodes {
				r, ok := c.NeoscriptResult(node)
				if !ok || r.Plan.Macro != strconv.Itoa(i) {
					t.Fatalf("missing replay result %d", i)
				}
			}
		})
	}
}
