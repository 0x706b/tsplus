package parser

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
)

// ExtractTsPlusAnnotations performs an explicit pass over a finalized source
// file. It uses the parser's concurrency-safe lazy JSDoc cache (or a detached
// JSDoc parse for escaped tag starts) and reports ts-plus validation diagnostics
// itself: lazy JSDoc parsing does not return them.
// Neither the source's parse diagnostics nor its declarations are modified.
func ExtractTsPlusAnnotations(file *ast.SourceFile, enabled bool) ([]tsplus.Annotation, []*ast.Diagnostic) {
	if !enabled || file.ScriptKind == core.ScriptKindJSON {
		return nil, nil
	}
	// JSDoc identifiers are cooked by the scanner, so Unicode-escaped tag
	// names must reach JSDoc parsing even without a literal @tsplus spelling.
	if !strings.Contains(file.Text(), "@tsplus") && !strings.Contains(file.Text(), `\u`) {
		return nil, nil
	}
	e := tsPlusExtractor{file: file, registry: make(map[*ast.Node]bool)}
	if strings.Contains(file.Text(), `@\u`) {
		e.jsdoc = make(map[*ast.Node][]*ast.Node)
	}
	e.collect(file.Statements.Nodes, false)
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		e.extract(node)
		node.ForEachChild(visit)
		return false
	}
	file.ForEachChild(visit)
	return e.records, e.diagnostics
}

type tsPlusExtractor struct {
	file        *ast.SourceFile
	registry    map[*ast.Node]bool
	jsdoc       map[*ast.Node][]*ast.Node
	records     []tsplus.Annotation
	diagnostics []*ast.Diagnostic
	external    []tsplus.ExternalTag
}

func (e *tsPlusExtractor) tags(node *ast.Node, visit func(*ast.Node, string)) {
	if e.external != nil {
		for _, tag := range e.external {
			visit(&ast.Node{Loc: tag.Span}, tag.Payload)
		}
		return
	}
	var docs []*ast.Node
	if e.jsdoc != nil && node.Flags&ast.NodeFlagsHasJSDoc != 0 {
		var cached bool
		docs, cached = e.jsdoc[node]
		if !cached {
			docs = parseJSDocForNodeWorker(e.file, node, true)
			e.jsdoc[node] = docs
		}
	} else {
		docs = node.JSDoc(e.file)
	}
	for _, doc := range docs {
		if doc.AsJSDoc().Tags == nil {
			continue
		}
		for _, tag := range doc.AsJSDoc().Tags.Nodes {
			comments := tag.CommentList()
			// Link-bearing comments are arrays rather than strings in the source
			// compiler, and are not part of its annotation grammar.
			if tag.TagName().Text() == "tsplus" && comments != nil && len(comments.Nodes) == 1 && comments.Nodes[0].Kind == ast.KindJSDocText {
				visit(tag, comments.Nodes[0].Text())
			}
		}
	}
}

func (e *tsPlusExtractor) report(node *ast.Node, message *diagnostics.Message) {
	e.diagnostics = append(e.diagnostics, ast.NewDiagnostic(e.file, node.Loc, message))
}

func (e *tsPlusExtractor) add(declaration, tag *ast.Node, kind tsplus.AnnotationKind, payload, target, name string, priority float64) {
	registered := e.registry[declaration]
	switch kind {
	case tsplus.AnnotationMacro, tsplus.AnnotationLocation, tsplus.AnnotationTailRec, tsplus.AnnotationAuto, tsplus.AnnotationImplicitLocal:
		registered = false
	case tsplus.AnnotationStatic:
		if declaration.Kind == ast.KindClassDeclaration {
			registered = registered && declaration.Name() != nil
		}
	case tsplus.AnnotationUnifier:
		registered = registered && declaration.Kind == ast.KindFunctionDeclaration
	case tsplus.AnnotationGlobalImport:
		registered = true
	}
	e.records = append(e.records, tsplus.Annotation{
		Kind: kind, Declaration: declaration, Payload: payload, Target: target, Name: name,
		Priority: priority, Span: tag.Loc, InProgramRegistry: registered,
	})
}

// The ordinary JSDoc tag-start prefilter rejects a leading escape even though
// ScanJSDocToken can cook it. Enable that spelling only in the detached ts-plus
// JSDoc pass, leaving ordinary parsing and its shared cache unchanged.
func (p *Parser) canFollowTsPlusJSDocAt() bool {
	return p.scanner.CanFollowJSDocAt() || p.tsPlusJSDoc && strings.HasPrefix(p.sourceText[p.scanner.TokenEnd():], `\u`)
}

var tsPlusExportPrefixes = []string{"fluent", "getter", "static", "operator", "index", "unify", "pipeable", "type", "companion"}

// collect mirrors the source parser's statement-only collection. In particular,
// function bodies and dotted namespace bodies are not export-collection scopes.
func (e *tsPlusExtractor) collect(statements []*ast.Node, nestedTypes bool) {
	for _, statement := range statements {
		exported := ast.HasSyntacticModifier(statement, ast.ModifierFlagsExport)
		if statement.Kind == ast.KindModuleDeclaration {
			module := statement.AsModuleDeclaration()
			if module.Body != nil && module.Body.Kind == ast.KindModuleBlock {
				global := module.Name().Kind == ast.KindIdentifier && module.Name().Text() == "global"
				e.collect(module.Body.AsModuleBlock().Statements.Nodes, nestedTypes || global || exported)
			}
		}
		owner, declaration := statement, statement
		typeDeclaration := false
		switch statement.Kind {
		case ast.KindClassDeclaration, ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration:
			typeDeclaration = true
		case ast.KindFunctionDeclaration:
			// Functions are collected directly, without a separate declaration node.
		case ast.KindVariableStatement:
			declarations := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes
			if len(declarations) != 1 {
				continue
			}
			declaration = declarations[0]
		default:
			continue
		}
		e.registry[declaration] = typeDeclaration && (exported || nestedTypes) || exported && declaration.Name() != nil && declaration.Name().Kind == ast.KindIdentifier
		if exported || typeDeclaration && nestedTypes {
			continue
		}
		needsExport := false
		e.tags(owner, func(_ *ast.Node, payload string) {
			for _, prefix := range tsPlusExportPrefixes {
				needsExport = needsExport || strings.HasPrefix(payload, prefix)
			}
		})
		if needsExport {
			name := declaration.Name()
			if name == nil {
				name = declaration
			}
			span := core.NewTextRange(scanner.GetTokenPosOfNode(name, e.file, false), name.End())
			e.diagnostics = append(e.diagnostics, ast.NewDiagnostic(e.file, span, diagnostics.Declaration_of_an_extension_must_be_exported))
		}
	}
}

func (e *tsPlusExtractor) extract(node *ast.Node) {
	if ast.IsFunctionLike(node) {
		autoSeen := false
		for _, parameter := range node.Parameters() {
			isAuto := false
			if parameter.Name() == nil || parameter.Name().Kind != ast.KindIdentifier || parameter.Name().Text() != "this" {
				e.tags(parameter, func(tag *ast.Node, payload string) {
					if payload == "auto" {
						isAuto = true
						e.add(parameter, tag, tsplus.AnnotationAuto, payload, "", "", 0)
					}
				})
			}
			if autoSeen && !isAuto {
				e.report(parameter, diagnostics.A_non_derived_parameter_cannot_follow_a_derived_parameter)
			}
			autoSeen = autoSeen || isAuto
		}
	}

	switch node.Kind {
	case ast.KindFunctionDeclaration:
		e.valueTags(node, node)
	case ast.KindVariableStatement:
		declarations := node.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes
		if len(declarations) == 1 {
			e.valueTags(declarations[0], node)
		}
	case ast.KindClassDeclaration, ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration:
		e.typeTags(node)
	case ast.KindCallSignature:
		e.tags(node, func(tag *ast.Node, payload string) {
			if strings.HasPrefix(payload, "macro") {
				parts := strings.Split(payload, " ")
				if len(parts) < 2 || parts[1] == "" {
					e.report(tag, diagnostics.Annotation_of_a_macro_must_have_the_form_tsplus_macro_name)
				} else {
					e.add(node, tag, tsplus.AnnotationMacro, payload, "", parts[1], 0)
				}
			}
		})
	case ast.KindImportDeclaration:
		importDeclaration := node.AsImportDeclaration()
		if importDeclaration.ImportClause == nil || importDeclaration.ModuleSpecifier.Kind != ast.KindStringLiteral {
			return
		}
		bindings := importDeclaration.ImportClause.AsImportClause().NamedBindings
		if bindings == nil || bindings.Kind != ast.KindNamedImports {
			return
		}
		e.tags(node, func(tag *ast.Node, payload string) {
			if strings.HasPrefix(payload, "global") {
				e.add(node, tag, tsplus.AnnotationGlobalImport, payload, importDeclaration.ModuleSpecifier.Text(), "", 0)
			}
		})
	}
}

func (e *tsPlusExtractor) valueTags(declaration, owner *ast.Node) {
	first := len(e.records)
	e.tags(owner, func(tag *ast.Node, payload string) {
		if strings.HasPrefix(payload, "location") {
			e.location(declaration, tag, payload)
			return
		}
		parts := strings.Split(payload, " ")
		field := func(i int) string {
			if i < len(parts) {
				return parts[i]
			}
			return ""
		}
		command, target, name := field(0), field(1), field(2)
		var kind tsplus.AnnotationKind
		var message *diagnostics.Message
		priority := 0.0
		switch command {
		case "fluent":
			kind, message = tsplus.AnnotationFluent, diagnostics.Annotation_of_a_fluent_extension_must_have_the_form_tsplus_fluent_typename_name_priority
		case "pipeable":
			kind, message = tsplus.AnnotationPipeable, diagnostics.Annotation_of_a_pipeable_extension_must_have_the_form_tsplus_pipeable_typename_name
		case "operator":
			kind, message = tsplus.AnnotationOperator, diagnostics.Annotation_of_an_operator_extension_must_have_the_form_tsplus_operator_typename_symbol_priority
		case "pipeable-operator":
			kind, message = tsplus.AnnotationPipeableOperator, diagnostics.Annotation_of_an_operator_extension_must_have_the_form_tsplus_operator_typename_symbol_priority
		case "static":
			kind, message = tsplus.AnnotationStatic, diagnostics.Annotation_of_a_static_extension_must_have_the_form_tsplus_static_typename_name
		case "getter":
			kind, message = tsplus.AnnotationGetter, diagnostics.Annotation_of_a_getter_extension_must_have_the_form_tsplus_getter_typename_name
		case "unify":
			kind, message = tsplus.AnnotationUnifier, diagnostics.Annotation_of_a_unify_extension_must_have_the_form_tsplus_unify_typename
		case "index", "pipeable-index":
			kind, message = tsplus.AnnotationIndexer, diagnostics.Annotation_of_an_index_extension_must_have_the_form_tsplus_index_typename
			if command == "pipeable-index" {
				kind = tsplus.AnnotationPipeableIndexer
			}
		case "macro":
			kind, message = tsplus.AnnotationMacro, diagnostics.Annotation_of_a_macro_must_have_the_form_tsplus_macro_name
			name = target
		case "derive":
			e.add(declaration, tag, tsplus.AnnotationDerive, payload, target, name, 0)
			return
		case "implicit":
			if declaration.Kind == ast.KindVariableDeclaration {
				kind = tsplus.AnnotationImplicit
				if strings.Contains(payload, "local") {
					if payload != "implicit local" {
						return
					}
					kind = tsplus.AnnotationImplicitLocal
				}
				e.add(declaration, tag, kind, payload, "", "", 0)
			}
			return
		case "tailRec":
			if payload == "tailRec" {
				e.add(declaration, tag, tsplus.AnnotationTailRec, payload, "", "", 0)
			}
			return
		default:
			return
		}
		valid := target != ""
		switch kind {
		case tsplus.AnnotationFluent, tsplus.AnnotationPipeable, tsplus.AnnotationOperator, tsplus.AnnotationPipeableOperator:
			var ok bool
			priority, ok = tsPlusPriority(field(3))
			valid = valid && name != "" && ok
		case tsplus.AnnotationStatic, tsplus.AnnotationGetter:
			valid = valid && name != ""
		}
		if !valid {
			e.report(tag, message)
			return
		}
		e.add(declaration, tag, kind, payload, target, name, priority)
	})
	if ast.IsVariableStatement(owner) {
		for i := first; i < len(e.records); i++ {
			e.records[i].VariableStatement = owner
		}
	}
}

func (e *tsPlusExtractor) typeTags(node *ast.Node) {
	e.tags(node, func(tag *ast.Node, payload string) {
		if strings.HasPrefix(payload, "location") {
			e.location(node, tag, payload)
			return
		}
		parts := strings.Split(payload, " ")
		command, target, name := parts[0], "", ""
		if len(parts) > 1 {
			target = parts[1]
		}
		if len(parts) > 2 {
			name = parts[2]
		}
		var kind tsplus.AnnotationKind
		var message *diagnostics.Message
		valid := target != ""
		switch command {
		case "type":
			kind, message = tsplus.AnnotationType, diagnostics.Annotation_of_a_type_extension_must_have_the_form_tsplus_type_typename
		case "companion":
			kind, message = tsplus.AnnotationCompanion, diagnostics.Annotation_of_a_companion_extension_must_have_the_form_tsplus_companion_typename
		case "no-inherit":
			kind, message = tsplus.AnnotationNoInherit, diagnostics.Annotation_of_a_no_inherit_extension_must_have_the_form_tsplus_no_inherit_typename
		case "static":
			if node.Kind != ast.KindClassDeclaration {
				return
			}
			kind, message = tsplus.AnnotationStatic, diagnostics.Annotation_of_a_static_extension_must_have_the_form_tsplus_static_typename_name
			valid = valid && name != ""
		case "derive":
			if node.Kind == ast.KindTypeAliasDeclaration {
				return
			}
			kind, message = tsplus.AnnotationDerive, diagnostics.Annotation_of_a_derive_extension_on_a_type_must_have_the_form_tsplus_derive_nominal
			valid = target == "nominal"
		default:
			return
		}
		if !valid {
			e.report(tag, message)
			return
		}
		e.add(node, tag, kind, payload, target, name, 0)
	})
}

var tsPlusLocation = regexp.MustCompile(`^location "([^\r\n\x{2028}\x{2029}]*)"`)

func (e *tsPlusExtractor) location(declaration, tag *ast.Node, payload string) {
	// Keep malformed/empty first matches too: they mask later location tags.
	e.add(declaration, tag, tsplus.AnnotationLocation, payload, "", "", 0)
	if match := tsPlusLocation.FindStringSubmatch(payload); match != nil {
		e.records[len(e.records)-1].Location = match[1]
	}
}

// JavaScript parseFloat consumes the longest numeric prefix, unlike ParseFloat.
// Token separation above deliberately uses literal spaces, not Fields.
var tsPlusFloatPrefix = regexp.MustCompile(`^[+-]?(?:Infinity|(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?)`)

func tsPlusPriority(text string) (float64, bool) {
	if text == "" {
		return 0, true
	}
	prefix := tsPlusFloatPrefix.FindString(strings.TrimLeftFunc(text, func(r rune) bool {
		return strings.ContainsRune("\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff", r)
	}))
	if prefix == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(prefix, 64)
	if err != nil && !math.IsInf(value, 0) {
		return 0, false
	}
	if value <= 0 {
		value = 0
	}
	return value, true
}
