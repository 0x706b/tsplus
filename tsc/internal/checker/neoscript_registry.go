package checker

import (
	"cmp"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// TsPlusRegistration identifies a declaration without adapting its signatures.
// Symbol and any types obtained from it have this checker's lifetime.
type TsPlusRegistration struct {
	Annotation tsplus.Annotation
	Operation  tsplus.Operation
	Symbol     *ast.Symbol
}

type tsPlusRegistryKey struct {
	kind         tsplus.AnnotationKind
	target, name string
}

type tsPlusRegistry struct {
	entries      map[tsPlusRegistryKey][]TsPlusRegistration
	tags         map[*ast.Symbol][]string
	companions   map[*ast.Symbol][]string
	exclusions   map[*ast.Node][]string
	inheritance  map[*ast.Symbol][]*ast.Symbol
	heritageDone map[*ast.Symbol]bool
	primitives   [8]*ast.Symbol
	globals      map[string]TsPlusRegistration
	globalUses   map[*ast.Node]TsPlusRegistration
	defining     []TsPlusRegistration

	pipeablesBySymbol   map[*ast.Symbol][]TsPlusRegistration
	pipeablesBySource   map[*ast.SourceFile][]TsPlusRegistration
	gettersBySource     map[*ast.SourceFile][]TsPlusRegistration
	deriveRulesByTarget map[string][]tsPlusRule
	hasUnifier          bool
}

func appendTsPlusUnique[T comparable](items []T, item T) []T {
	if !slices.Contains(items, item) {
		return append(items, item)
	}
	return items
}

func tsPlusAliasSymbol(t *Type) *ast.Symbol { return t.Alias().Symbol() }

func (c *Checker) initializeTsPlusRegistry() {
	r := &c.tsPlus.registry
	r.entries = make(map[tsPlusRegistryKey][]TsPlusRegistration)
	r.tags = make(map[*ast.Symbol][]string)
	r.companions = make(map[*ast.Symbol][]string)
	r.exclusions = make(map[*ast.Node][]string)
	r.inheritance = make(map[*ast.Symbol][]*ast.Symbol)
	r.heritageDone = make(map[*ast.Symbol]bool)
	r.globals = make(map[string]TsPlusRegistration)
	r.globalUses = make(map[*ast.Node]TsPlusRegistration)
	if c.tsPlus.index.Empty() {
		return
	}
	r.pipeablesBySymbol = make(map[*ast.Symbol][]TsPlusRegistration)
	r.pipeablesBySource = make(map[*ast.SourceFile][]TsPlusRegistration)
	r.gettersBySource = make(map[*ast.SourceFile][]TsPlusRegistration)
	r.deriveRulesByTarget = make(map[string][]tsPlusRule)
	for i := range r.primitives {
		r.primitives[i] = c.newSymbol(ast.SymbolFlagsTransient, "tsplus")
	}
	var types, companions []TsPlusRegistration
	var staticValues, pipeableOperators []TsPlusRegistration
	for i := range c.tsPlus.declarations {
		entry := &c.tsPlus.declarations[i]
		a := entry.annotation
		if a.Declaration == nil {
			continue
		}
		if a.Kind == tsplus.AnnotationNoInherit {
			r.exclusions[a.Declaration] = appendTsPlusUnique(r.exclusions[a.Declaration], a.Target)
		}
		if !a.InProgramRegistry {
			continue
		}
		if a.Kind == tsplus.AnnotationGlobalImport {
			c.registerTsPlusGlobal(a)
			continue
		}
		symbol := c.getSymbolOfDeclaration(a.Declaration)
		entry.symbol = symbol
		if symbol == nil {
			continue
		}
		a.Location = c.tsPlus.index.DeclarationLocation(a)
		registration := TsPlusRegistration{Annotation: a, Symbol: symbol, Operation: tsplus.Operation{
			Kind: a.Kind, Name: a.Name, Annotation: a.ID, Declaration: a.Declaration,
			Source: ast.GetSourceFileOfNode(a.Declaration), ExportName: symbol.Name(), Location: a.Location,
		}}
		switch a.Kind {
		case tsplus.AnnotationPipeable, tsplus.AnnotationPipeableOperator, tsplus.AnnotationPipeableIndexer:
			registration.Operation.Pipeable = tsplus.PipeableCurried
			source := registration.Operation.Source
			r.pipeablesBySource[source] = append(r.pipeablesBySource[source], registration)
			if a.Kind == tsplus.AnnotationPipeable {
				r.pipeablesBySymbol[symbol] = append(r.pipeablesBySymbol[symbol], registration)
			}
		case tsplus.AnnotationGetter:
			source := registration.Operation.Source
			r.gettersBySource[source] = append(r.gettersBySource[source], registration)
		case tsplus.AnnotationDerive:
			c.registerTsPlusDeriveRule(registration)
		case tsplus.AnnotationUnifier:
			r.hasUnifier = true
		}
		r.defining = append(r.defining, registration)
		switch a.Kind {
		case tsplus.AnnotationType:
			types = append(types, registration)
		case tsplus.AnnotationCompanion:
			companions = append(companions, registration)
			// Publish declaration identities before resolving types, whose aliases may
			// themselves need successful companion name resolution.
			r.companions[symbol] = appendTsPlusUnique(r.companions[symbol], a.Target)
		case tsplus.AnnotationFluent, tsplus.AnnotationPipeable, tsplus.AnnotationOperator:
			key := tsPlusRegistryKey{a.Kind, a.Target, a.Name}
			r.entries[key] = append(r.entries[key], registration)
		case tsplus.AnnotationPipeableOperator:
			pipeableOperators = append(pipeableOperators, registration)
		case tsplus.AnnotationStatic:
			if a.Declaration.Kind == ast.KindFunctionDeclaration {
				c.setTsPlusRegistration(registration)
			} else {
				staticValues = append(staticValues, registration)
			}
		case tsplus.AnnotationGetter, tsplus.AnnotationUnifier, tsplus.AnnotationIndexer, tsplus.AnnotationPipeableIndexer:
			c.setTsPlusRegistration(registration)
		}
	}
	for _, registration := range staticValues {
		c.setTsPlusRegistration(registration)
	}
	// Pipeable operators are flattened after the data-first scan in the source.
	// Keep that tie order even when the pipeable's file precedes other files.
	for _, registration := range pipeableOperators {
		key := tsPlusRegistryKey{tsplus.AnnotationOperator, registration.Annotation.Target, registration.Annotation.Name}
		r.entries[key] = append(r.entries[key], registration)
	}
	for key, entries := range r.entries {
		if key.kind == tsplus.AnnotationFluent || key.kind == tsplus.AnnotationPipeable || key.kind == tsplus.AnnotationOperator {
			slices.SortStableFunc(entries, func(a, b TsPlusRegistration) int { return cmp.Compare(a.Annotation.Priority, b.Annotation.Priority) })
		}
	}
	for _, registration := range types {
		a := registration.Annotation
		t := c.getDeclaredTypeOfSymbol(registration.Symbol)
		c.addTsPlusTag(t.symbol, a.Target, false)
		c.addTsPlusTag(tsPlusAliasSymbol(t), a.Target, false)
		for i, builtin := range []*Type{c.globalStringType, c.globalNumberType, c.globalBooleanType, c.getGlobalType("BigInt", 0, false), c.globalFunctionType, c.globalObjectType, c.globalArrayType, c.globalReadonlyArrayType} {
			if t == builtin {
				c.addTsPlusTag(r.primitives[i], a.Target, false)
			}
		}
		if t.flags&TypeFlagsUnionOrIntersection != 0 {
			parent := t.symbol
			if parent == nil {
				parent = tsPlusAliasSymbol(t)
			}
			for _, member := range t.Types() {
				c.addTsPlusTag(member.symbol, a.Target, true)
				c.addTsPlusTag(tsPlusAliasSymbol(member), a.Target, true)
				if t.flags&TypeFlagsUnion != 0 && parent != nil {
					symbol := member.symbol
					if symbol == nil {
						symbol = tsPlusAliasSymbol(member)
					}
					if symbol != nil {
						r.inheritance[symbol] = appendTsPlusUnique(r.inheritance[symbol], parent)
					}
				}
			}
		}
	}
	for _, registration := range companions {
		t := c.getDeclaredTypeOfSymbol(registration.Symbol)
		for _, symbol := range []*ast.Symbol{t.symbol, tsPlusAliasSymbol(t)} {
			if symbol != nil {
				r.companions[symbol] = appendTsPlusUnique(r.companions[symbol], registration.Annotation.Target)
			}
		}
	}
}

func (c *Checker) addTsPlusTag(symbol *ast.Symbol, tag string, before bool) {
	if symbol == nil {
		return
	}
	tags := c.tsPlus.registry.tags[symbol]
	if slices.Contains(tags, tag) {
		return
	}
	if before {
		tags = append([]string{tag}, tags...)
	} else {
		tags = append(tags, tag)
	}
	c.tsPlus.registry.tags[symbol] = tags
}

func (c *Checker) setTsPlusRegistration(registration TsPlusRegistration) {
	a := registration.Annotation
	kind := a.Kind
	if kind == tsplus.AnnotationPipeableIndexer {
		kind = tsplus.AnnotationIndexer
	}
	c.tsPlus.registry.entries[tsPlusRegistryKey{kind, a.Target, a.Name}] = []TsPlusRegistration{registration}
}

// TsPlusRegistrations returns a detached family in lookup order. Data-first
// fluents suppress, rather than merge with, their pipeable-derived family.
func (c *Checker) TsPlusRegistrations(kind tsplus.AnnotationKind, target, name string) []TsPlusRegistration {
	c.checkNotCanceled()
	entries := c.tsPlus.registry.entries[tsPlusRegistryKey{kind, target, name}]
	if kind == tsplus.AnnotationFluent && len(entries) == 0 {
		entries = c.tsPlus.registry.entries[tsPlusRegistryKey{tsplus.AnnotationPipeable, target, name}]
	}
	return slices.Clone(entries)
}

// TsPlusDefiningFiles includes registrations that lost replacement/priority
// selection, so a change to the registry can invalidate previous consumers.
func (c *Checker) TsPlusDefiningFiles(kind tsplus.AnnotationKind, target string) []*ast.SourceFile {
	var files []*ast.SourceFile
	for _, registration := range c.tsPlus.registry.defining {
		if registration.Annotation.Kind == kind && (target == "" || registration.Annotation.Target == target) {
			files = appendTsPlusUnique(files, registration.Operation.Source)
		}
	}
	return files
}

func (c *Checker) TsPlusCompanionTags(symbol *ast.Symbol) []string {
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = c.resolveAlias(symbol)
	}
	return slices.Clone(c.tsPlus.registry.companions[symbol])
}

// TsPlusRelevantTags preserves symbol traversal and tag order; it is a lookup
// identity operation, not a structural assignability test.
func (c *Checker) TsPlusRelevantTags(t *Type) []string {
	c.checkNotCanceled()
	var tags []string
	for _, symbol := range c.collectTsPlusRelevantSymbols(t) {
		for _, tag := range c.tsPlus.registry.tags[symbol] {
			tags = appendTsPlusUnique(tags, tag)
		}
	}
	return tags
}
