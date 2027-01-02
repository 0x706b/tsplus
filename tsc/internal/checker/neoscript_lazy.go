package checker

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
)

// Lazy adaptation is a call-site protocol, not an assignability relation.
func (c *Checker) neoscriptLazyValue(t *Type) *Type {
	if t == nil || t.ObjectFlags()&ObjectFlagsReference == 0 || t.symbol == nil || len(t.symbol.Declarations()) == 0 {
		return nil
	}
	for _, annotation := range c.neoscript.annotations[t.symbol.Declarations()[0]] {
		if annotation.Kind == neoscript.AnnotationType {
			if annotation.Target != "neoscript/LazyArgument" {
				return nil
			}
			args := c.getTypeArguments(t)
			if len(args) == 1 {
				return args[0]
			}
			return nil
		}
	}
	return nil
}

func (c *Checker) neoscriptLazyReceiverContext(signature *Signature, t *Type) *Type {
	if info, ok := c.neoscriptFluentSignature(signature); ok && (info.registration.Annotation.Kind == neoscript.AnnotationFluent || info.registration.Annotation.Kind == neoscript.AnnotationPipeable) {
		return c.neoscriptLazyContext(t)
	}
	return t
}

func (c *Checker) neoscriptLazyReceiverTarget(signature *Signature, expression *ast.Node, argument, parameter *Type, mode CheckMode, report bool, output *[]*ast.Diagnostic, lazy *[]neoscript.LazyConversion) (*Type, bool) {
	if info, ok := c.neoscriptFluentSignature(signature); ok && (info.registration.Annotation.Kind == neoscript.AnnotationFluent || info.registration.Annotation.Kind == neoscript.AnnotationPipeable) {
		return c.neoscriptLazyTarget(expression, argument, parameter, mode, report, output, lazy)
	}
	return parameter, true
}

func (c *Checker) neoscriptLazyContext(t *Type) *Type {
	if value := c.neoscriptLazyValue(t); value != nil {
		return c.getUnionTypeEx([]*Type{t, value}, UnionReductionNone, nil, nil)
	}
	return t
}

func (c *Checker) neoscriptLazyTarget(expression *ast.Node, argument, parameter *Type, mode CheckMode, report bool, output *[]*ast.Diagnostic, lazy *[]neoscript.LazyConversion) (*Type, bool) {
	value := c.neoscriptLazyValue(parameter)
	if value == nil {
		return parameter, true
	}
	if argument.flags&(TypeFlagsAny|TypeFlagsNever) != 0 {
		if mode&CheckModeSkipGenericFunctions != 0 && argument.flags&TypeFlagsNever != 0 {
			return value, true
		}
		if report {
			diagnostic := NewDiagnosticForNode(expression, diagnostics.Values_of_type_any_or_never_are_not_allowed_in_lazy_function_arguments_if_the_behaviour_is_intended_use_an_arrow_function)
			if output != nil {
				*output = append(*output, diagnostic)
			} else {
				c.addDiagnostic(diagnostic)
			}
		}
		return value, false
	}
	thunk := c.createTypeReference(parameter.Target(), []*Type{c.anyType})
	if c.isTypeAssignableTo(argument, thunk) {
		return parameter, true
	}
	if expression != nil && c.isTypeAssignableTo(argument, value) {
		var unsupported *diagnostics.Message
		if ast.IsSyntheticExpression(expression) || ast.IsSpreadElement(expression) {
			unsupported = diagnostics.Lazy_conversion_of_spread_elements_is_not_supported_pass_explicit_thunks_in_the_iterable
		} else {
			var visit func(*ast.Node) bool
			visit = func(node *ast.Node) bool {
				if ast.IsFunctionLike(node) {
					return false
				}
				if node.Kind == ast.KindAwaitExpression || node.Kind == ast.KindYieldExpression {
					unsupported = diagnostics.Lazy_conversion_cannot_capture_await_or_yield_pass_an_explicit_thunk
					return true
				}
				return node.ForEachChild(visit)
			}
			visit(expression)
		}
		if unsupported != nil {
			if report {
				diagnostic := NewDiagnosticForNode(expression, unsupported)
				if output != nil {
					*output = append(*output, diagnostic)
				} else {
					c.addDiagnostic(diagnostic)
				}
			}
			return value, false
		}
		for _, conversion := range *lazy {
			if conversion.Expression == expression {
				return value, true
			}
		}
		*lazy = append(*lazy, neoscript.LazyConversion{Expression: expression})
	}
	return value, true
}

// Each successful applicability pass replaces the consumer's entire list.
func (c *Checker) stageNeoscriptLazy(node *ast.Node, lazy []neoscript.LazyConversion) {
	if c.neoscript.index == nil || c.neoscript.index.Empty() || c.isInferencePartiallyBlocked {
		return
	}
	if len(lazy) == 0 && len(c.currentNeoscriptResult(node).Plan.Lazy) == 0 {
		return
	}
	c.stageNeoscriptPlan(node, func(plan *neoscript.NodePlan) { plan.Lazy = lazy })
}
