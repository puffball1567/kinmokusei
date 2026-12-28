package sema

import (
	"fmt"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func (c *Checker) checkNonNullAssertion(expr *ast.UnaryExpr) Type {
	if expr.ImplicitNonNull {
		// Flow analysis may check a lowered expression again. Keep the target
		// source contract, rather than replacing it with the operand's Go type.
		target := c.resolveType(expr.AssertionType)
		expr.AssertionType = c.boundaryTypeRef(target, expr.AssertionType.Span)
		actual := c.checkExpression(expr.Operand)
		c.requireAssignable(target, actual, expr.Operand.GetSpan())
		return target
	}
	value := c.checkExpression(expr.Operand)
	if chain, ok := expr.Operand.(*ast.OptionalChainExpr); ok && chain.Checked && value.Kind == MultiValue && len(value.Results) == 2 {
		if !typeNameableForEmission(value.Results[0]) {
			c.report(expr.Span, "postfix ! requires an accessible Go type; use a checked binding")
			return Type{Kind: Invalid}
		}
		expr.AssertionType = typeRefFromType(value.Results[0], expr.Span)
		return value.Results[0]
	}
	value = c.singleValue(value, expr.Operand.GetSpan())
	if value.Kind == Invalid {
		return value
	}
	if value.Kind == Nullable && value.Element != nil {
		value = *value.Element
	}
	if value.Kind == Nil || value.Kind == Null || !isNilable(value) {
		c.report(expr.Span, fmt.Sprintf("postfix ! requires a nullable or nil-capable reference value, got %s", value.String()))
		return Type{Kind: Invalid}
	}
	if !typeNameableForEmission(value) {
		c.report(expr.Span, "postfix ! requires an accessible Go type; use a null check")
		return Type{Kind: Invalid}
	}
	expr.AssertionType = typeRefFromType(value, expr.Span)
	return value
}
