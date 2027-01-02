package checker

import (
	"cmp"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// NeoscriptRegistration identifies a declaration without adapting its signatures.
// Symbol and any types obtained from it have this checker's lifetime.
type NeoscriptRegistration struct {
	Annotation neoscript.Annotation
	Operation  neoscript.Operation
	Symbol     *ast.Symbol
}

type neoscriptRegistryKey struct {
	kind         neoscript.AnnotationKind
	target, name string
}

type neoscriptRegistry struct {
	entries      map[neoscriptRegistryKey][]NeoscriptRegistration
	tags         map[*ast.Symbol][]string
	companions   map[*ast.Symbol][]string
	exclusions   map[*ast.Node][]string
	inheritance  map[*ast.Symbol][]*ast.Symbol
	heritageDone map[*ast.Symbol]bool
	primitives   [8]*ast.Symbol
	globals      map[string]NeoscriptRegistration
	globalUses   map[*ast.Node]NeoscriptRegistration
	defining     []NeoscriptRegistration

	pipeablesBySymbol   map[*ast.Symbol][]NeoscriptRegistration
	pipeablesBySource   map[*ast.SourceFile][]NeoscriptRegistration
	gettersBySource     map[*ast.SourceFile][]NeoscriptRegistration
	deriveRulesByTarget map[string][]neoscriptRule
	hasUnifier          bool
}

func appendNeoscriptUnique[T comparable](items []T, item T) []T {
	if !slices.Contains(items, item) {
		return append(items, item)
	}
	return items
}

func neoscriptAliasSymbol(t *Type) *ast.Symbol { return t.Alias().Symbol() }

func (c *Checker) initializeNeoscriptRegistry() {
	r := &c.neoscript.registry
	r.entries = make(map[neoscriptRegistryKey][]NeoscriptRegistration)
	r.tags = make(map[*ast.Symbol][]string)
	r.companions = make(map[*ast.Symbol][]string)
	r.exclusions = make(map[*ast.Node][]string)
	r.inheritance = make(map[*ast.Symbol][]*ast.Symbol)
	r.heritageDone = make(map[*ast.Symbol]bool)
	r.globals = make(map[string]NeoscriptRegistration)
	r.globalUses = make(map[*ast.Node]NeoscriptRegistration)
	if c.neoscript.index.Empty() {
		return
	}
	r.pipeablesBySymbol = make(map[*ast.Symbol][]NeoscriptRegistration)
	r.pipeablesBySource = make(map[*ast.SourceFile][]NeoscriptRegistration)
	r.gettersBySource = make(map[*ast.SourceFile][]NeoscriptRegistration)
	r.deriveRulesByTarget = make(map[string][]neoscriptRule)
	for i := range r.primitives {
		r.primitives[i] = c.newSymbol(ast.SymbolFlagsTransient, "neoscript")
	}
	var types, companions []NeoscriptRegistration
	var staticValues, pipeableOperators []NeoscriptRegistration
	for i := range c.neoscript.declarations {
		entry := &c.neoscript.declarations[i]
		a := entry.annotation
		if a.Declaration == nil {
			continue
		}
		if a.Kind == neoscript.AnnotationNoInherit {
			r.exclusions[a.Declaration] = appendNeoscriptUnique(r.exclusions[a.Declaration], a.Target)
		}
		if !a.InProgramRegistry {
			continue
		}
		if a.Kind == neoscript.AnnotationGlobalImport {
			c.registerNeoscriptGlobal(a)
			continue
		}
		symbol := c.getSymbolOfDeclaration(a.Declaration)
		entry.symbol = symbol
		if symbol == nil {
			continue
		}
		a.Location = c.neoscript.index.DeclarationLocation(a)
		registration := NeoscriptRegistration{Annotation: a, Symbol: symbol, Operation: neoscript.Operation{
			Kind: a.Kind, Name: a.Name, Annotation: a.ID, Declaration: a.Declaration,
			Source: ast.GetSourceFileOfNode(a.Declaration), ExportName: symbol.Name(), Location: a.Location,
		}}
		switch a.Kind {
		case neoscript.AnnotationPipeable, neoscript.AnnotationPipeableOperator, neoscript.AnnotationPipeableIndexer:
			registration.Operation.Pipeable = neoscript.PipeableCurried
			source := registration.Operation.Source
			r.pipeablesBySource[source] = append(r.pipeablesBySource[source], registration)
			if a.Kind == neoscript.AnnotationPipeable {
				r.pipeablesBySymbol[symbol] = append(r.pipeablesBySymbol[symbol], registration)
			}
		case neoscript.AnnotationGetter:
			source := registration.Operation.Source
			r.gettersBySource[source] = append(r.gettersBySource[source], registration)
		case neoscript.AnnotationDerive:
			c.registerNeoscriptDeriveRule(registration)
		case neoscript.AnnotationUnifier:
			r.hasUnifier = true
		}
		r.defining = append(r.defining, registration)
		switch a.Kind {
		case neoscript.AnnotationType:
			types = append(types, registration)
		case neoscript.AnnotationCompanion:
			companions = append(companions, registration)
			// Publish declaration identities before resolving types, whose aliases may
			// themselves need successful companion name resolution.
			r.companions[symbol] = appendNeoscriptUnique(r.companions[symbol], a.Target)
		case neoscript.AnnotationFluent, neoscript.AnnotationPipeable, neoscript.AnnotationOperator:
			key := neoscriptRegistryKey{a.Kind, a.Target, a.Name}
			r.entries[key] = append(r.entries[key], registration)
		case neoscript.AnnotationPipeableOperator:
			pipeableOperators = append(pipeableOperators, registration)
		case neoscript.AnnotationStatic:
			if a.Declaration.Kind == ast.KindFunctionDeclaration {
				c.setNeoscriptRegistration(registration)
			} else {
				staticValues = append(staticValues, registration)
			}
		case neoscript.AnnotationGetter, neoscript.AnnotationUnifier, neoscript.AnnotationIndexer, neoscript.AnnotationPipeableIndexer:
			c.setNeoscriptRegistration(registration)
		}
	}
	for _, registration := range staticValues {
		c.setNeoscriptRegistration(registration)
	}
	// Pipeable operators are flattened after the data-first scan in the source.
	// Keep that tie order even when the pipeable's file precedes other files.
	for _, registration := range pipeableOperators {
		key := neoscriptRegistryKey{neoscript.AnnotationOperator, registration.Annotation.Target, registration.Annotation.Name}
		r.entries[key] = append(r.entries[key], registration)
	}
	for key, entries := range r.entries {
		if key.kind == neoscript.AnnotationFluent || key.kind == neoscript.AnnotationPipeable || key.kind == neoscript.AnnotationOperator {
			slices.SortStableFunc(entries, func(a, b NeoscriptRegistration) int { return cmp.Compare(a.Annotation.Priority, b.Annotation.Priority) })
		}
	}
	for _, registration := range types {
		a := registration.Annotation
		t := c.getDeclaredTypeOfSymbol(registration.Symbol)
		c.addNeoscriptTag(t.symbol, a.Target, false)
		c.addNeoscriptTag(neoscriptAliasSymbol(t), a.Target, false)
		for i, builtin := range []*Type{c.globalStringType, c.globalNumberType, c.globalBooleanType, c.getGlobalType("BigInt", 0, false), c.globalFunctionType, c.globalObjectType, c.globalArrayType, c.globalReadonlyArrayType} {
			if t == builtin {
				c.addNeoscriptTag(r.primitives[i], a.Target, false)
			}
		}
		if t.flags&TypeFlagsUnionOrIntersection != 0 {
			parent := t.symbol
			if parent == nil {
				parent = neoscriptAliasSymbol(t)
			}
			for _, member := range t.Types() {
				c.addNeoscriptTag(member.symbol, a.Target, true)
				c.addNeoscriptTag(neoscriptAliasSymbol(member), a.Target, true)
				if t.flags&TypeFlagsUnion != 0 && parent != nil {
					symbol := member.symbol
					if symbol == nil {
						symbol = neoscriptAliasSymbol(member)
					}
					if symbol != nil {
						r.inheritance[symbol] = appendNeoscriptUnique(r.inheritance[symbol], parent)
					}
				}
			}
		}
	}
	for _, registration := range companions {
		t := c.getDeclaredTypeOfSymbol(registration.Symbol)
		for _, symbol := range []*ast.Symbol{t.symbol, neoscriptAliasSymbol(t)} {
			if symbol != nil {
				r.companions[symbol] = appendNeoscriptUnique(r.companions[symbol], registration.Annotation.Target)
			}
		}
	}
}

func (c *Checker) addNeoscriptTag(symbol *ast.Symbol, tag string, before bool) {
	if symbol == nil {
		return
	}
	tags := c.neoscript.registry.tags[symbol]
	if slices.Contains(tags, tag) {
		return
	}
	if before {
		tags = append([]string{tag}, tags...)
	} else {
		tags = append(tags, tag)
	}
	c.neoscript.registry.tags[symbol] = tags
}

func (c *Checker) setNeoscriptRegistration(registration NeoscriptRegistration) {
	a := registration.Annotation
	kind := a.Kind
	if kind == neoscript.AnnotationPipeableIndexer {
		kind = neoscript.AnnotationIndexer
	}
	c.neoscript.registry.entries[neoscriptRegistryKey{kind, a.Target, a.Name}] = []NeoscriptRegistration{registration}
}

// NeoscriptRegistrations returns a detached family in lookup order. Data-first
// fluents suppress, rather than merge with, their pipeable-derived family.
func (c *Checker) NeoscriptRegistrations(kind neoscript.AnnotationKind, target, name string) []NeoscriptRegistration {
	c.checkNotCanceled()
	entries := c.neoscript.registry.entries[neoscriptRegistryKey{kind, target, name}]
	if kind == neoscript.AnnotationFluent && len(entries) == 0 {
		entries = c.neoscript.registry.entries[neoscriptRegistryKey{neoscript.AnnotationPipeable, target, name}]
	}
	return slices.Clone(entries)
}

// NeoscriptDefiningFiles includes registrations that lost replacement/priority
// selection, so a change to the registry can invalidate previous consumers.
func (c *Checker) NeoscriptDefiningFiles(kind neoscript.AnnotationKind, target string) []*ast.SourceFile {
	var files []*ast.SourceFile
	for _, registration := range c.neoscript.registry.defining {
		if registration.Annotation.Kind == kind && (target == "" || registration.Annotation.Target == target) {
			files = appendNeoscriptUnique(files, registration.Operation.Source)
		}
	}
	return files
}

func (c *Checker) NeoscriptCompanionTags(symbol *ast.Symbol) []string {
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = c.resolveAlias(symbol)
	}
	return slices.Clone(c.neoscript.registry.companions[symbol])
}

// NeoscriptRelevantTags preserves symbol traversal and tag order; it is a lookup
// identity operation, not a structural assignability test.
func (c *Checker) NeoscriptRelevantTags(t *Type) []string {
	c.checkNotCanceled()
	var tags []string
	for _, symbol := range c.collectNeoscriptRelevantSymbols(t) {
		for _, tag := range c.neoscript.registry.tags[symbol] {
			tags = appendNeoscriptUnique(tags, tag)
		}
	}
	return tags
}
