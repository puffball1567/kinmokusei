package codegen

import (
	goast "go/ast"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

const copySliceTargetName = "__kinmokuseiCopySliceTarget"

// The destination supplies the element type before the source is evaluated.
// Calling the saved method later also gives go and defer eager operands.
func generatePrivateCopyLiteral(expr *ast.CallExpr) (goast.Expr, error) {
	target, err := generateExpression(expr.Arguments[0])
	if err != nil {
		return nil, err
	}
	literal := expr.Arguments[1].(*ast.ArrayLiteralExpr)
	values := make([]goast.Expr, len(literal.Elements))
	for index, element := range literal.Elements {
		value, err := generateExpression(element)
		if err != nil {
			return nil, err
		}
		values[index] = value
	}
	orderExpressionList(literal.Elements, values)
	bind := &goast.CallExpr{Fun: goast.NewIdent(copySliceTargetName), Args: []goast.Expr{target}}
	inputs := &goast.CallExpr{Fun: bind, Args: values}
	return &goast.CallExpr{Fun: &goast.SelectorExpr{X: inputs, Sel: goast.NewIdent("run")}}, nil
}

const copySliceLiteralRuntime = `
type __kinmokuseiCopySliceInputs[S ~[]E, E any] struct {
	target S
	source []E
}

func (inputs __kinmokuseiCopySliceInputs[S, E]) run() int {
	return copy(inputs.target, inputs.source)
}

func ` + copySliceTargetName + `[S ~[]E, E any](target S) func(...E) __kinmokuseiCopySliceInputs[S, E] {
	return func(source ...E) __kinmokuseiCopySliceInputs[S, E] {
		return __kinmokuseiCopySliceInputs[S, E]{target: target, source: source}
	}
}
`
