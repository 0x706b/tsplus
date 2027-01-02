package neoscripttransforms

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
)

func (tx *FluentTransformer) arrow(parameters []*ast.Node, body *ast.Node) *ast.Node {
	return tx.Factory().NewArrowFunction(nil, nil, tx.Factory().NewNodeList(parameters), nil, nil, tx.Factory().NewToken(ast.KindEqualsGreaterThanToken), body)
}

func (tx *FluentTransformer) wrapLazy(original, expression *ast.Node) *ast.Node {
	if tx.lazy[original] {
		wrapped := tx.arrow(nil, expression)
		tx.EmitContext().AssignSourceMapRange(wrapped, original)
		return wrapped
	}
	return expression
}

func (tx *FluentTransformer) localEvidenceName(declaration *ast.Node) *ast.Node {
	if name := tx.aliases[declaration]; name != nil {
		return name
	}
	name := tx.Factory().NewUniqueName("implicit_" + declaration.Name().Text())
	tx.aliases[declaration] = name
	return name
}

// DerivationLocal.Expression is the binding name selected by the checker.
// Index its declaration and parameter-property ownership before visiting any
// expressions, so references preceding their binding's visit work as well.
func (tx *FluentTransformer) collectEvidenceBindings(source *ast.Node) {
	tx.evidenceDeclarations = map[*ast.Node]*ast.Node{}
	tx.parameterProperties = map[*ast.Node]bool{}
	var collect func(*ast.Node, *ast.Node)
	collect = func(node, owner *ast.Node) {
		if ast.IsVariableDeclaration(node) || ast.IsParameterDeclaration(node) {
			tx.evidenceDeclarations[node.Name()] = node
			if ast.IsParameterPropertyDeclaration(node, owner) {
				tx.parameterProperties[node] = true
			}
		}
		node.ForEachChild(func(child *ast.Node) bool {
			collect(child, node)
			return false
		})
	}
	collect(source, nil)
}

func (tx *FluentTransformer) propertyKeyName(d neoscript.Derivation) *ast.Node {
	if d.PropertyKey == nil {
		if d.Property == "__proto__" {
			// A computed name creates an own data property instead of changing the prototype.
			return tx.Factory().NewComputedPropertyName(tx.Factory().NewStringLiteral(d.Property, ast.TokenFlagsNone))
		}
		return tx.Factory().NewStringLiteral(d.Property, ast.TokenFlagsNone)
	}
	var expr *ast.Node
	switch d.PropertyKey.Kind {
	case neoscript.PropertyKeyWellKnown:
		expr = tx.memberAccess(tx.Factory().NewIdentifier("Symbol"), d.PropertyKey.Name)
	case neoscript.PropertyKeyLocal:
		expr = tx.Visitor().VisitNode(d.PropertyKey.Expression)
		for _, member := range d.PropertyKey.Members {
			expr = tx.memberAccess(expr, member)
		}
	case neoscript.PropertyKeyExported:
		expr = tx.memberAccess(tx.namespace(d.PropertyKey.Operation.Location), d.PropertyKey.Operation.ExportName)
		for _, member := range d.PropertyKey.Members {
			expr = tx.memberAccess(expr, member)
		}
	}
	return tx.Factory().NewComputedPropertyName(expr)
}

func (tx *FluentTransformer) derivation(d neoscript.Derivation) *ast.Node {
	switch d.Kind {
	case neoscript.DerivationEmptyObject:
		return tx.Factory().NewObjectLiteralExpression(tx.Factory().NewNodeList(nil), false)
	case neoscript.DerivationLocal:
		declaration := tx.evidenceDeclarations[d.Expression]
		if ast.IsVariableDeclaration(declaration) && neoscript.PreserveEvidenceBinding(declaration) {
			return tx.implementation(neoscript.Operation{Declaration: declaration, Source: tx.source})
		}
		expr := tx.localEvidenceName(declaration).AsIdentifier().Clone(tx.Factory())
		if tx.parameterProperties[declaration] {
			expr = tx.call(expr, nil)
		}
		if d.HasMember {
			return tx.memberAccess(expr, d.Member)
		}
		return expr
	case neoscript.DerivationExported:
		return tx.implementation(d.Operation)
	case neoscript.DerivationLiteral:
		switch d.LiteralKind {
		case neoscript.DerivationLiteralNumber:
			if rest, negative := strings.CutPrefix(d.Name, "-"); negative {
				return tx.Factory().NewPrefixUnaryExpression(ast.KindMinusToken, tx.Factory().NewNumericLiteral(rest, ast.TokenFlagsNone))
			}
			return tx.Factory().NewNumericLiteral(d.Name, ast.TokenFlagsNone)
		case neoscript.DerivationLiteralBigInt:
			if rest, negative := strings.CutPrefix(d.Name, "-"); negative {
				return tx.Factory().NewPrefixUnaryExpression(ast.KindMinusToken, tx.Factory().NewBigIntLiteral(rest, ast.TokenFlagsNone))
			}
			return tx.Factory().NewBigIntLiteral(d.Name, ast.TokenFlagsNone)
		case neoscript.DerivationLiteralBoolean:
			if d.Name == "true" {
				return tx.Factory().NewToken(ast.KindTrueKeyword)
			}
			return tx.Factory().NewToken(ast.KindFalseKeyword)
		case neoscript.DerivationLiteralNull:
			return tx.Factory().NewToken(ast.KindNullKeyword)
		default:
			return tx.Factory().NewStringLiteral(d.Name, ast.TokenFlagsNone)
		}
	case neoscript.DerivationTuple:
		var elements []*ast.Node
		for _, input := range d.Inputs {
			elements = append(elements, tx.derivation(input))
		}
		return tx.Factory().NewArrayLiteralExpression(tx.Factory().NewNodeList(elements), false)
	case neoscript.DerivationObject, neoscript.DerivationIntersection:
		var fields []*ast.Node
		for _, input := range d.Inputs {
			value := tx.derivation(input)
			if d.Kind == neoscript.DerivationIntersection {
				fields = append(fields, tx.Factory().NewSpreadAssignment(value))
			} else {
				fields = append(fields, tx.Factory().NewPropertyAssignment(nil, tx.propertyKeyName(input), nil, nil, value))
			}
		}
		return tx.Factory().NewObjectLiteralExpression(tx.Factory().NewNodeList(fields), false)
	case neoscript.DerivationReference:
		if name := tx.evidenceNames[d.Reference]; name != nil {
			return name.AsIdentifier().Clone(tx.Factory())
		}
	case neoscript.DerivationRule:
		if d.Lazy {
			if d.LazyRule == nil {
				break
			}
			name := tx.Factory().NewUniqueName("derive")
			previous := tx.evidenceNames[d.Reference]
			tx.evidenceNames[d.Reference] = name
			var arguments []*ast.Node
			for _, input := range d.Inputs {
				arguments = append(arguments, tx.derivation(input))
			}
			body := tx.call(tx.implementation(d.Operation), arguments)
			parameter := tx.Factory().NewParameterDeclaration(nil, nil, name, nil, nil, nil)
			callback := tx.arrow([]*ast.Node{parameter}, body)
			tx.evidenceNames[d.Reference] = previous
			return tx.call(tx.implementation(*d.LazyRule), []*ast.Node{callback})
		}
		var arguments []*ast.Node
		for _, input := range d.Inputs {
			arguments = append(arguments, tx.derivation(input))
		}
		return tx.call(tx.implementation(d.Operation), arguments)
	}
	message := tx.Factory().NewStringLiteral("Cannot derive neoscript evidence", ast.TokenFlagsNone)
	errorValue := tx.Factory().NewNewExpression(tx.Factory().NewIdentifier("Error"), nil, tx.Factory().NewNodeList([]*ast.Node{message}))
	body := tx.Factory().NewBlock(tx.Factory().NewNodeList([]*ast.Node{tx.Factory().NewThrowStatement(errorValue)}), true)
	return tx.call(tx.arrow(nil, body), nil)
}

// Parameter-property names are observable. A body-local accessor captures the
// lexical parameter without changing either its public name or ordinary uses.
func (tx *FluentTransformer) evidenceConstructor(original, visited *ast.Node) *ast.Node {
	if visited.Body() == nil {
		return visited
	}
	var aliases []*ast.Node
	for _, parameter := range original.Parameters() {
		name := tx.aliases[parameter]
		if name == nil || !ast.IsParameterPropertyDeclaration(parameter, original) {
			continue
		}
		reference := tx.Factory().NewIdentifier(parameter.Name().Text())
		body := tx.Factory().NewBlock(tx.Factory().NewNodeList([]*ast.Node{tx.Factory().NewReturnStatement(reference)}), true)
		alias := tx.Factory().NewFunctionDeclaration(nil, nil, name, nil, tx.Factory().NewNodeList(nil), nil, nil, body)
		tx.EmitContext().AddEmitFlags(alias, printer.EFNoNestedSourceMaps)
		aliases = append(aliases, alias)
	}
	if len(aliases) == 0 {
		return visited
	}
	body := visited.Body().AsBlock()
	prologue, rest := tx.Factory().SplitStandardPrologue(body.Statements.Nodes)
	statements := append(slices.Clone(prologue), aliases...)
	statements = append(statements, rest...)
	updated := tx.Factory().UpdateBlock(body, newNodeListWithLoc(tx.Factory(), statements, body.Statements), true)
	ctor := visited.AsConstructorDeclaration()
	return tx.Factory().UpdateConstructorDeclaration(ctor, ctor.Modifiers(), ctor.TypeParameters, ctor.Parameters, ctor.Type, ctor.FullSignature, updated)
}

func (tx *FluentTransformer) autoArguments(node *ast.Node, supplied []*ast.Node, offset int) []*ast.Node {
	arguments := slices.Clone(supplied)
	count := tx.plans[node].SuppliedArguments - offset
	for _, arg := range tx.plans[node].Auto {
		position := arg.Position - offset
		if position < 0 || position < count {
			continue
		}
		for count < position {
			arguments = append(arguments, tx.Factory().NewVoidZeroExpression())
			count++
		}
		tx.evidenceNames = map[int]*ast.Node{}
		arguments = append(arguments, tx.derivation(arg.Evidence))
		count++
	}
	return arguments
}
