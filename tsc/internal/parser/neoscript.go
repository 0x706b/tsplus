package parser

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
)

// ExtractNeoscriptAnnotations performs an explicit pass over a finalized source
// file. It uses the parser's concurrency-safe lazy JSDoc cache and reports
// neoscript validation diagnostics itself: lazy JSDoc parsing does not return them.
// Neither the source's parse diagnostics nor its declarations are modified.
func ExtractNeoscriptAnnotations(file *ast.SourceFile, enabled bool, hkt bool) ([]neoscript.Annotation, []*ast.Diagnostic) {
	if !enabled || file.ScriptKind == core.ScriptKindJSON {
		return nil, nil
	}
	if !strings.Contains(file.Text(), "@@") {
		return nil, nil
	}
	e := neoscriptExtractor{file: file, hkt: hkt, registry: make(map[*ast.Node]bool)}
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

type neoscriptExtractor struct {
	file        *ast.SourceFile
	hkt         bool
	registry    map[*ast.Node]bool
	records     []neoscript.Annotation
	diagnostics []*ast.Diagnostic
	external    []neoscript.ExternalTag
}

func (e *neoscriptExtractor) tags(node *ast.Node, visit func(*ast.Node, string)) {
	if e.external != nil {
		for _, tag := range e.external {
			visit(&ast.Node{Loc: tag.Span}, tag.Payload)
		}
		return
	}
	for _, doc := range node.JSDoc(e.file) {
		if doc.AsJSDoc().Tags == nil {
			continue
		}
		for _, tag := range doc.AsJSDoc().Tags.Nodes {
			comments := tag.CommentList()
			// Link-bearing comments are arrays rather than strings in the source
			// compiler, and are not part of its annotation grammar.
			if tag.TagName().Text() == "@" && comments != nil && len(comments.Nodes) == 1 && comments.Nodes[0].Kind == ast.KindJSDocText {
				visit(tag, comments.Nodes[0].Text())
			}
		}
	}
}

func (e *neoscriptExtractor) report(node *ast.Node, message *diagnostics.Message) {
	e.diagnostics = append(e.diagnostics, ast.NewDiagnostic(e.file, node.Loc, message))
}

func (e *neoscriptExtractor) add(declaration, tag *ast.Node, kind neoscript.AnnotationKind, payload, target, name string, priority float64) {
	registered := e.registry[declaration]
	switch kind {
	case neoscript.AnnotationMacro, neoscript.AnnotationLocation, neoscript.AnnotationTailRec, neoscript.AnnotationAuto, neoscript.AnnotationImplicitLocal:
		registered = false
	case neoscript.AnnotationStatic:
		if declaration.Kind == ast.KindClassDeclaration {
			registered = registered && declaration.Name() != nil
		}
	case neoscript.AnnotationUnifier:
		registered = registered && declaration.Kind == ast.KindFunctionDeclaration
	case neoscript.AnnotationGlobalImport:
		registered = true
	}
	e.records = append(e.records, neoscript.Annotation{
		Kind: kind, Declaration: declaration, Payload: payload, Target: target, Name: name,
		Priority: priority, Span: tag.Loc, InProgramRegistry: registered,
	})
}

var neoscriptExportPrefixes = []string{"fluent", "getter", "static", "operator", "index", "unify", "pipeable", "type", "companion"}

// collect mirrors the source parser's statement-only collection. In particular,
// function bodies and dotted namespace bodies are not export-collection scopes.
func (e *neoscriptExtractor) collect(statements []*ast.Node, nestedTypes bool) {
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
			for _, prefix := range neoscriptExportPrefixes {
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

func (e *neoscriptExtractor) extract(node *ast.Node) {
	if ast.IsFunctionLike(node) {
		autoSeen := false
		parameters := node.Parameters()
		for i, parameter := range parameters {
			isAuto := false
			if parameter.Name() == nil || parameter.Name().Kind != ast.KindIdentifier || parameter.Name().Text() != "this" {
				e.tags(parameter, func(tag *ast.Node, payload string) {
					if payload == "auto" {
						isAuto = true
						e.add(parameter, tag, neoscript.AnnotationAuto, payload, "", "", 0)
					}
				})
			}
			if autoSeen && !isAuto {
				isTrace := i == len(parameters)-1 && parameter.AsParameterDeclaration().DotDotDotToken == nil &&
					parameter.Name() != nil && ast.IsIdentifier(parameter.Name()) && parameter.Name().Text() == "__neoscriptTrace"
				if !isTrace {
					e.report(parameter, diagnostics.A_non_derived_parameter_cannot_follow_a_derived_parameter)
				}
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
					e.report(tag, diagnostics.Annotation_of_a_macro_must_have_the_form_macro_name)
				} else {
					e.add(node, tag, neoscript.AnnotationMacro, payload, "", parts[1], 0)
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
				e.add(node, tag, neoscript.AnnotationGlobalImport, payload, importDeclaration.ModuleSpecifier.Text(), "", 0)
			}
		})
	}
}

func (e *neoscriptExtractor) valueTags(declaration, owner *ast.Node) {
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
		var kind neoscript.AnnotationKind
		var message *diagnostics.Message
		priority := 0.0
		switch command {
		case "fluent":
			kind, message = neoscript.AnnotationFluent, diagnostics.Annotation_of_a_fluent_extension_must_have_the_form_fluent_typename_name_priority
		case "pipeable":
			kind, message = neoscript.AnnotationPipeable, diagnostics.Annotation_of_a_pipeable_extension_must_have_the_form_pipeable_typename_name
		case "operator":
			kind, message = neoscript.AnnotationOperator, diagnostics.Annotation_of_an_operator_extension_must_have_the_form_operator_typename_symbol_priority
		case "pipeable-operator":
			kind, message = neoscript.AnnotationPipeableOperator, diagnostics.Annotation_of_an_operator_extension_must_have_the_form_operator_typename_symbol_priority
		case "static":
			kind, message = neoscript.AnnotationStatic, diagnostics.Annotation_of_a_static_extension_must_have_the_form_static_typename_name
		case "getter":
			kind, message = neoscript.AnnotationGetter, diagnostics.Annotation_of_a_getter_extension_must_have_the_form_getter_typename_name
		case "unify":
			kind, message = neoscript.AnnotationUnifier, diagnostics.Annotation_of_a_unify_extension_must_have_the_form_unify_typename
		case "index", "pipeable-index":
			kind, message = neoscript.AnnotationIndexer, diagnostics.Annotation_of_an_index_extension_must_have_the_form_index_typename
			if command == "pipeable-index" {
				kind = neoscript.AnnotationPipeableIndexer
			}
		case "macro":
			kind, message = neoscript.AnnotationMacro, diagnostics.Annotation_of_a_macro_must_have_the_form_macro_name
			name = target
		case "derive":
			e.add(declaration, tag, neoscript.AnnotationDerive, payload, target, name, 0)
			return
		case "implicit":
			if e.hkt && ast.IsFunctionDeclaration(declaration) && declaration.Parent.Kind == ast.KindSourceFile && len(declaration.TypeParameters()) != 0 && payload == "implicit" {
				e.add(declaration, tag, neoscript.AnnotationImplicit, payload, "", "", 0)
			}
			if declaration.Kind == ast.KindVariableDeclaration {
				kind = neoscript.AnnotationImplicit
				if strings.Contains(payload, "local") {
					if payload != "implicit local" {
						return
					}
					kind = neoscript.AnnotationImplicitLocal
				}
				e.add(declaration, tag, kind, payload, "", "", 0)
			}
			return
		case "tailRec":
			if payload == "tailRec" {
				e.add(declaration, tag, neoscript.AnnotationTailRec, payload, "", "", 0)
			}
			return
		default:
			return
		}
		valid := target != ""
		switch kind {
		case neoscript.AnnotationFluent, neoscript.AnnotationPipeable, neoscript.AnnotationOperator, neoscript.AnnotationPipeableOperator:
			var ok bool
			priority, ok = neoscriptPriority(field(3))
			valid = valid && name != "" && ok
		case neoscript.AnnotationStatic, neoscript.AnnotationGetter:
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

func (e *neoscriptExtractor) typeTags(node *ast.Node) {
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
		var kind neoscript.AnnotationKind
		var message *diagnostics.Message
		valid := target != ""
		switch command {
		case "type":
			kind, message = neoscript.AnnotationType, diagnostics.Annotation_of_a_type_extension_must_have_the_form_type_typename
		case "companion":
			kind, message = neoscript.AnnotationCompanion, diagnostics.Annotation_of_a_companion_extension_must_have_the_form_companion_typename
		case "no-inherit":
			kind, message = neoscript.AnnotationNoInherit, diagnostics.Annotation_of_a_no_inherit_extension_must_have_the_form_no_inherit_typename
		case "static":
			if node.Kind != ast.KindClassDeclaration {
				return
			}
			kind, message = neoscript.AnnotationStatic, diagnostics.Annotation_of_a_static_extension_must_have_the_form_static_typename_name
			valid = valid && name != ""
		case "derive":
			kind, message = neoscript.AnnotationDerive, diagnostics.Annotation_of_a_derive_extension_on_a_type_must_have_the_form_derive_nominal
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

var neoscriptLocation = regexp.MustCompile(`^location "([^\r\n\x{2028}\x{2029}]*)"`)

func (e *neoscriptExtractor) location(declaration, tag *ast.Node, payload string) {
	// Keep malformed/empty first matches too: they mask later location tags.
	e.add(declaration, tag, neoscript.AnnotationLocation, payload, "", "", 0)
	if match := neoscriptLocation.FindStringSubmatch(payload); match != nil {
		e.records[len(e.records)-1].Location = match[1]
	}
}

// JavaScript parseFloat consumes the longest numeric prefix, unlike ParseFloat.
// Token separation above deliberately uses literal spaces, not Fields.
var neoscriptFloatPrefix = regexp.MustCompile(`^[+-]?(?:Infinity|(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?)`)

func neoscriptPriority(text string) (float64, bool) {
	if text == "" {
		return 0, true
	}
	prefix := neoscriptFloatPrefix.FindString(strings.TrimLeftFunc(text, func(r rune) bool {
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
