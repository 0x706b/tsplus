package binder

import "github.com/microsoft/TypeScript/tsc/internal/ast"

// A fluent __call predicate can narrow the callable itself. Binding precedes
// semantic extension lookup and is shared across checkers/options, so retain
// this conservative flow edge unconditionally. The checker only interprets a
// callee as a predicate argument after selecting a fluent __call operation.
func hasNeoscriptNarrowableCallee(call *ast.CallExpression) bool {
	return containsNarrowableReference(call.Expression)
}
