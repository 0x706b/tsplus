package tsplus

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func TestAnnotationOwnershipAndOrder(t *testing.T) {
	t.Parallel()

	first, second := &ast.SourceFile{}, &ast.SourceFile{}
	source := []Annotation{
		{Kind: AnnotationFluent, Name: "first", Priority: 1},
		{Kind: AnnotationType, Target: "Box"},
		{Kind: AnnotationFluent, Name: "second", Priority: 100},
	}
	external := []Annotation{{Kind: AnnotationFluent, Name: "external", Location: "pkg"}}
	key := FileKey{Source: first, Options: "enabled", External: "v1"}
	file := NewFileAnnotations(key, source, external)
	files := []FileAnnotations{file, NewFileAnnotations(FileKey{Source: second}, []Annotation{{Kind: AnnotationType, Target: "Other"}}, nil)}
	index := NewIndex(files)
	source[0].Name = "mutated"
	external[0].Location = "mutated"
	files[0] = FileAnnotations{}

	records := slices.Collect(index.Declarations())
	if len(records) != 5 || records[0].Target != "Box" || records[1].Name != "first" || records[2].Name != "second" || records[3].Name != "external" || records[4].Target != "Other" {
		t.Fatalf("wrong registration order: %+v", records)
	}
	for i, record := range records {
		if record.Order != i {
			t.Fatalf("order %d: %+v", i, record)
		}
	}
	if records[1].ID != (AnnotationID{File: key, Origin: OriginSource, Ordinal: 0}) || records[3].ID.Origin != OriginExternal || records[3].Location != "pkg" {
		t.Fatalf("lost annotation identity/overlay: %+v", records)
	}
	records[1].Name = "mutated result"
	if got := slices.Collect(index.Declarations())[1].Name; got != "first" {
		t.Fatalf("index was mutated: %s", got)
	}
	if len(slices.Collect(file.Source())) != 3 || len(slices.Collect(file.External())) != 1 {
		t.Fatal("source records and external overlay were not kept separate")
	}
}

func TestAnnotationOverlayDeclarationOrder(t *testing.T) {
	t.Parallel()

	first := &ast.Node{Loc: core.NewTextRange(1, 10)}
	second := &ast.Node{Loc: core.NewTextRange(11, 20)}
	third := &ast.Node{Loc: core.NewTextRange(21, 30)}
	index := NewIndex([]FileAnnotations{NewFileAnnotations(FileKey{}, []Annotation{
		{Kind: AnnotationFluent, Declaration: second, Name: "source"},
	}, []Annotation{
		{Kind: AnnotationFluent, Declaration: first, Name: "external-first"},
		{Kind: AnnotationFluent, Declaration: third, Name: "external-last"},
	})})
	var names []string
	for record := range index.Declarations() {
		names = append(names, record.Name)
	}
	if !slices.Equal(names, []string{"external-first", "source", "external-last"}) {
		t.Fatalf("overlay reordered declarations: %v", names)
	}
}

func TestOperatorPresence(t *testing.T) {
	t.Parallel()
	source := []Annotation{{Kind: AnnotationOperator, Name: "+"}, {Kind: AnnotationFluent, Name: "-"}}
	external := []Annotation{{Kind: AnnotationPipeableOperator, Name: "*"}}
	index := NewIndex([]FileAnnotations{NewFileAnnotations(FileKey{}, source, external)})
	source[0].Name = "changed"
	external[0].Name = "changed"
	for _, name := range []string{"+", "*"} {
		if !index.HasOperator(name) {
			t.Errorf("missing operator %s", name)
		}
	}
	for _, name := range []string{"-", "changed", "||"} {
		if index.HasOperator(name) || NewIndex(nil).HasOperator(name) {
			t.Errorf("unexpected operator %s", name)
		}
	}
}

func TestAnnotationInputIdentity(t *testing.T) {
	t.Parallel()

	file := &ast.SourceFile{}
	keys := []FileKey{
		{Source: file, Options: "enabled", External: "v1"},
		{Source: file, Options: "disabled", External: "v1"},
		{Source: file, Options: "enabled", External: "v2"},
		{Source: &ast.SourceFile{}, Options: "enabled", External: "v1"},
	}
	ids := map[AnnotationID]bool{}
	for _, key := range keys {
		records := NewFileAnnotations(key, []Annotation{{Kind: AnnotationType}}, nil)
		id := slices.Collect(records.Source())[0].ID
		if ids[id] {
			t.Fatalf("distinct inputs share identity: %+v", id)
		}
		ids[id] = true
	}
}

func TestPreparedFileOwnsPlans(t *testing.T) {
	t.Parallel()

	argument := &ast.Node{}
	plan := NodePlan{
		Operations:    []Operation{{ExportName: "map"}},
		Evidence:      []Derivation{{Kind: DerivationRule, Inputs: []Derivation{{Name: "evidence"}}}},
		Auto:          []AutoArgument{{Position: 2, Evidence: Derivation{Inputs: []Derivation{{Name: "auto"}}}}},
		Lazy:          []LazyConversion{{Expression: argument}},
		Do:            []DoStep{{Operation: Operation{ExportName: "flatMap"}}},
		Traces:        []Trace{{File: "original.ts"}},
		Globals:       []Global{{Operation: Operation{ExportName: "global"}}},
		TailCalls:     []TailCall{{Arguments: []*ast.Node{argument}}},
		TailRecursion: &TailRecursion{Declaration: argument, Parameters: []*ast.Node{argument}, References: []TailReference{{Node: argument}}},
	}
	prepared := NewPreparedFile(nil, EmitDeclaration, []PreparedNode{{Node: argument, Plan: plan}})
	mutate := func(p NodePlan) {
		p.Operations[0].ExportName = "changed"
		p.Evidence[0].Inputs[0].Name = "changed"
		p.Auto[0].Evidence.Inputs[0].Name = "changed"
		p.Lazy[0].Expression = nil
		p.Do[0].Operation.ExportName = "changed"
		p.Traces[0].File = "changed"
		p.Globals[0].Operation.ExportName = "changed"
		p.TailCalls[0].Arguments[0] = nil
		p.TailRecursion.Parameters[0] = nil
		p.TailRecursion.References[0].Node = nil
		p.TailRecursion.Declaration = nil
	}
	mutate(plan)
	mutate(slices.Collect(prepared.Nodes())[0].Plan)
	got := slices.Collect(prepared.Nodes())[0].Plan
	if got.Operations[0].ExportName != "map" || got.Evidence[0].Inputs[0].Name != "evidence" || got.Auto[0].Evidence.Inputs[0].Name != "auto" || got.Lazy[0].Expression != argument || got.Do[0].Operation.ExportName != "flatMap" || got.Traces[0].File != "original.ts" || got.Globals[0].Operation.ExportName != "global" || got.TailCalls[0].Arguments[0] != argument {
		t.Fatalf("prepared plan shares mutable storage: %+v", got)
	}
	if got.TailRecursion.Declaration != argument || got.TailRecursion.Parameters[0] != argument || got.TailRecursion.References[0].Node != argument {
		t.Fatalf("prepared tail-recursion plan shares mutable storage: %+v", got.TailRecursion)
	}
	if prepared.Kind() != EmitDeclaration {
		t.Fatal("lost declaration preparation kind")
	}
}
