package sema

import "github.com/puffball1567/kinmokusei/internal/ast"

// Indexing and slicing a constrained operand use its common collection shape,
// while slicing a string/slice retains the original parameter type. Reuse the
// source-aware bound metadata: Go storage alone erases native OOP/nullability.
// Mixed underlying shapes remain unsupported here, even where Go indexing can
// accept a common element type without a common underlying collection type.
func (c *Checker) collectionOperandShape(value Type) Type {
	shape, native := c.nativeDefinedShape(value)
	if value.Kind == TypeParameter {
		shape = c.constraintArgumentShape(value)
	} else if !native {
		return value
	}
	switch shape.Kind {
	case Array, FixedArray, Map, String, BString, GoPointer:
		return shape
	default:
		return value
	}
}

// Key expressions have the same context for reads, writes and delete.
// Materialize fresh arrays before their elements default to slice storage.
func (c *Checker) checkMapKey(slot *ast.Expression, key Type) {
	if literal, ok := (*slot).(*ast.ArrayLiteralExpr); ok {
		shape, _ := c.nativeDefinedShape(key)
		if shape.Kind == FixedArray && shape.Element != nil {
			actual := c.checkArrayLiteralExpected(literal, shape)
			c.requireAssignable(key, actual, literal.Span)
			return
		}
	}
	actual := c.singleValue(c.checkExpression(*slot), (*slot).GetSpan())
	c.applyClassUpcast(slot, key, actual)
	c.requireAssignable(key, actual, (*slot).GetSpan())
	if !c.checkNumericMaterialization(*slot, key) || !key.IsNumeric() {
		return
	}
	if info, known := c.checkedNumericConstant(*slot, actual); known {
		if target, ok := goTypeOf(key); ok {
			if err := c.checkNumericConstantAssignment(info, target); err != nil {
				c.report((*slot).GetSpan(), err.Error())
			}
		}
	}
}
