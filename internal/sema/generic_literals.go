package sema

import (
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// Distinct parameters may share an underlying collection shape. For example,
// maps.Equal infers K and V from M2, but still needs an actual M1. Construct
// an unnamed map only when its entire shape is known. The regular call checker
// verifies the resulting type against the full constraint.
func (c *Checker) genericLiteralContext(formal Type, bindings nativeTypeBindings) Type {
	context := c.substituteNativeTypeParameters(formal, bindings)
	if context.Kind != TypeParameter || !containsUnboundCallbackType(context, bindings) {
		return context
	}
	param, ok := context.GoType.(*gotypes.TypeParam)
	if !ok {
		return context
	}
	shape, ok := c.parameterRangeShape(param)
	if ok && (shape.Kind == Map || shape.Kind == Array || shape.Kind == FixedArray) {
		return c.substituteNativeTypeParameters(shape, bindings)
	}
	return context
}

func (c *Checker) checkReadyGenericLiterals(call *ast.CallExpr, callable Type, bindings nativeTypeBindings, actuals []Type, literals []int) []int {
	remaining := literals[:0]
	for _, i := range literals {
		formal := genericArgumentParameter(callable, call, i)
		context := c.genericLiteralContext(formal, bindings)
		if containsUnboundCallbackType(context, bindings) {
			remaining = append(remaining, i)
			continue
		}
		actual := c.checkExpressionExpectedSlot(&call.Arguments[i], context)
		actuals[i] = c.singleValue(actual, call.Arguments[i].GetSpan())
		c.inferGenericArgumentContext(formal, actuals[i], bindings)
	}
	return remaining
}

// Reads, calls and closures need the flow state at their argument position.
// Only literal trees can safely wait for a later argument's type.
func canDeferGenericLiteral(expr ast.Expression) bool {
	switch e := expr.(type) {
	case nil, *ast.LiteralExpr:
		return true
	case *ast.ArrayLiteralExpr:
		for _, element := range e.Elements {
			if !canDeferGenericLiteral(element) {
				return false
			}
		}
	case *ast.ObjectLiteralExpr:
		for _, field := range e.Fields {
			if !canDeferGenericLiteral(field.Key) || !canDeferGenericLiteral(field.Value) {
				return false
			}
		}
	case *ast.UnaryExpr, *ast.BinaryExpr:
		return initializerEmitsConstant(expr)
	default:
		return false
	}
	return true
}

// A standalone array defaults to a slice and a standalone object to a record.
// Neither supplies the shape of a map or fixed array. Prefer a literal with
// an independent element type, e.g. the second argument of same([], [1]).
func (c *Checker) inferStandaloneLiteral(call *ast.CallExpr, callable Type, literals []int, bindings nativeTypeBindings, actuals []Type, goCall bool) ([]int, bool) {
	for index, i := range literals {
		formal := genericArgumentParameter(callable, call, i)
		// A nested map or fixed array would lose its declared shape if
		// checked as a standalone record or slice.
		context := c.genericLiteralContext(formal, bindings)
		for context.Kind == Array && context.Element != nil {
			context = *context.Element
		}
		arg := call.Arguments[i]
		if !hasStandaloneLiteralType(arg) {
			continue
		}
		switch context.Kind {
		case Object:
			// Keep the declared types of sibling fields. Checking the whole
			// record without context would turn maps into anonymous objects.
			if c.inferLiteralShape(arg, formal, bindings, goCall) {
				return literals, true
			}
		case TypeParameter:
			actuals[i] = c.singleValue(c.checkExpression(arg), arg.GetSpan())
			c.inferGenericArgumentContext(formal, actuals[i], bindings)
			return append(literals[:index], literals[index+1:]...), true
		}
	}
	return literals, false
}

func hasStandaloneLiteralType(expr ast.Expression) bool {
	switch e := expr.(type) {
	case *ast.ArrayLiteralExpr:
		return len(e.Elements) != 0 && hasStandaloneLiteralType(e.Elements[0])
	case *ast.ObjectLiteralExpr:
		for _, field := range e.Fields {
			if field.Key != nil || !hasStandaloneLiteralType(field.Value) {
				return false
			}
		}
		return len(e.Fields) != 0
	case *ast.LiteralExpr:
		return e.Kind != ast.NilLiteral && e.Kind != ast.NullLiteral
	}
	return true
}
