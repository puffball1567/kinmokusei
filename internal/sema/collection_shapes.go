package sema

import "github.com/puffball1567/kinmokusei/internal/ast"

func unnamedStorageCollection(value Type) bool {
	return value.Kind == Array || value.Kind == FixedArray || value.Kind == Map || value.Kind == GoChannel
}

// Indexing and slicing a constrained operand use its common collection shape,
// while slicing a string/slice retains the original parameter type. Reuse the
// source-aware bound metadata: Go storage alone erases native OOP/nullability.
// Mixed underlying shapes remain unsupported here, even where Go indexing can
// accept a common element type without a common underlying collection type.
func (c *Checker) collectionOperandShape(value Type, slicing bool) Type {
	shape, native := c.nativeDefinedShape(value)
	if value.Kind == TypeParameter {
		shape = c.constraintArgumentShape(value)
		// Reslicing a slice preserves T and its initialization guard. Indexing
		// and slicing an array expose an element type, so every term must agree.
		exposesElement := shape.Kind == Array && !slicing || shape.Kind == FixedArray || shape.Kind == GoPointer
		if exposesElement && !c.sourceStorageContractsMatch(value, shape) {
			return value
		}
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

// Check visibility without treating the type spelling as a value read.
func (c *Checker) canNameCollectionLiteral(target Type) bool {
	if target.Kind != GoNamed && target.Kind != TypeParameter {
		return true
	}
	name := target.Name
	if target.Kind == GoNamed {
		if goTypePackagePath(target.GoType) != "" {
			if target.GoQualifier == "" || !typeNameableForEmission(target) {
				return false
			}
			name = target.GoQualifier
		} else if obj := goTypeNameObject(target.GoType); obj != nil {
			name = obj.Name()
		}
	}
	for _, scope := range c.scopes {
		if _, found := scope[name]; found {
			return false
		}
	}
	return true
}

// Key expressions have the same context for reads, writes and delete.
// Materialize fresh arrays before their elements default to slice storage.
func (c *Checker) checkMapKey(slot *ast.Expression, key Type) Type {
	if literal, ok := (*slot).(*ast.ArrayLiteralExpr); ok {
		actual := c.checkArrayLiteralExpected(literal, key, false)
		c.requireAssignable(key, actual, literal.Span)
		return actual
	}
	actual := c.singleValue(c.checkExpression(*slot), (*slot).GetSpan())
	c.applyClassUpcast(slot, key, actual)
	c.requireAssignable(key, actual, (*slot).GetSpan())
	if !c.checkNumericMaterialization(*slot, key) || !key.IsNumeric() {
		return actual
	}
	if info, known := c.checkedNumericConstant(*slot, actual); known {
		if target, ok := goTypeOf(key); ok {
			if err := c.checkNumericConstantAssignment(info, target); err != nil {
				c.report((*slot).GetSpan(), err.Error())
			}
		}
	}
	return actual
}
