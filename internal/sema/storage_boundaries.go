package sema

import "github.com/puffball1567/kinmokusei/internal/ast"

// Storage and result publication establish a source contract. Ordinary call
// arguments use checkExpressionExpectedSlot instead: callable entry guards run
// after all arguments have been evaluated, preserving call/defer/go ordering.
func (c *Checker) checkStorageExpressionExpectedSlot(slot *ast.Expression, expected Type) Type {
	actual := c.checkExpressionExpectedSlot(slot, expected)
	return c.applyStorageBoundary(slot, expected, actual)
}

func (c *Checker) applyStorageBoundary(slot *ast.Expression, expected, actual Type) Type {
	if expected.Kind == MultiValue && actual.Kind == MultiValue {
		return c.checkMultipleStorageSlot(slot, expected, actual)
	}
	if !c.needsStorageBoundary(expected, actual, *slot) {
		return actual
	}
	span := (*slot).GetSpan()
	*slot = &ast.UnaryExpr{
		Operator: ast.NonNullOperator, Operand: *slot,
		AssertionType: c.boundaryTypeRef(expected, span), AssertionSpan: span,
		ImplicitNonNull: true, Span: span,
	}
	return expected
}

func (c *Checker) needsStorageBoundary(expected, actual Type, expression ast.Expression) bool {
	if c.compilerOwnedReferenceCall(expression) && c.requiresUniformNativeNonNull(expected, nil) && c.isAssignable(expected, actual) {
		return false
	}
	if slot := ast.ReferenceReadSlot(expression); slot != nil && *slot != nil && c.requiresUniformNativeNonNull(expected, nil) && c.isAssignable(expected, actual) {
		return false
	}
	// Extracted results can come from Go collections or callbacks. Validate
	// their runtime references even when their declared types are native.
	mask, ambiguous := c.mixedNonNullKinds(expected)
	if mask != 0 {
		var checked *ast.TypeRef
		switch value := expression.(type) {
		case *ast.UnaryExpr:
			if value.ImplicitNonNull && len(value.NonNullResults) == 0 {
				checked = &value.AssertionType
			}
		case *ast.CallExpr:
			if value.NonNullConversion {
				checked = value.ConversionType
			}
		case *ast.GoTypeAssertionExpr:
			if value.NonNull && !value.Checked {
				checked = &value.Type
			}
		}
		if checked != nil && checked.NonNullKinds == mask && exactType(expected, c.resolveType(*checked)) {
			return false
		}
	}
	// A method-bound parameter may carry an interface with a nil value even
	// when the entire type set does not support a direct comparison to nil.
	boxedParameter := actual.Kind == TypeParameter && expected.Kind == Interface
	return actual.Kind != Invalid && (c.requiresUniformNativeNonNull(expected, nil) || mask != 0 || ambiguous) &&
		(isNilable(actual) || boxedParameter || mask != 0 || ambiguous) && c.isAssignable(expected, actual) &&
		(expression == nil || !c.assignmentProvesNonNull(actual, expression))
}

func (c *Checker) checkMultipleStorageSlot(slot *ast.Expression, expected, actual Type) Type {
	if len(expected.Results) != len(actual.Results) {
		return actual
	}
	if checked, ok := (*slot).(*ast.UnaryExpr); ok && checked.ImplicitNonNull && len(checked.NonNullResults) != 0 {
		return actual
	}
	checks := make([]bool, len(expected.Results))
	needed := false
	for i, target := range expected.Results {
		// Do not let the helper's typed results hide an invalid transfer in a
		// different slot, including a class upcast that Go cannot forward.
		if !c.isDirectlyAssignable(target, actual.Results[i]) {
			return actual
		}
		checks[i] = c.needsStorageBoundary(target, actual.Results[i], nil)
		needed = needed || checks[i]
	}
	if !needed {
		return actual
	}
	span := (*slot).GetSpan()
	*slot = &ast.UnaryExpr{
		Operator: ast.NonNullOperator, Operand: *slot, ImplicitNonNull: true,
		AssertionType: c.boundaryTypeRef(expected, span), AssertionSpan: span,
		NonNullResults: checks, Span: span,
	}
	return expected
}
