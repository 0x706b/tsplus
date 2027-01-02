package neoscript

import "github.com/microsoft/TypeScript/tsc/internal/ast"

// TailRecFunction is the common declaration-shape recognizer used during
// validation and lowering. Annotation identity and semantic safety are checked
// before a TailRecursion plan is published.
func TailRecFunction(declaration *ast.Node) *ast.Node {
	if declaration == nil || declaration.Name() == nil || !ast.IsIdentifier(declaration.Name()) {
		return nil
	}
	if ast.IsFunctionDeclaration(declaration) && declaration.Body() != nil {
		return declaration
	}
	if ast.IsVariableDeclaration(declaration) && ast.IsVarConst(declaration) {
		if initializer := declaration.Initializer(); initializer != nil && ast.IsArrowFunction(initializer) {
			return initializer
		}
	}
	return nil
}

// TailReference records resolved binding identity without retaining a checker.
// Shorthand properties address the entire property, not its property-name token.
type TailReference struct {
	Node      *ast.Node
	Parameter int
}

type TailRecursion struct {
	Declaration *ast.Node
	Parameters  []*ast.Node
	References  []TailReference
}

func (t *TailRecursion) Clone() *TailRecursion {
	if t == nil {
		return nil
	}
	cloned := *t
	cloned.Parameters = append([]*ast.Node(nil), t.Parameters...)
	cloned.References = append([]TailReference(nil), t.References...)
	return &cloned
}
