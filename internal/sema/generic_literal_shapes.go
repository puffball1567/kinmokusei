package sema

import (
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// Only deferred literal trees reach this fallback. Probe constants without
// checking an expression twice or committing a storage type to the AST.
// As soon as one argument supplies a binding, retry ordinary inference so
// constraints, callbacks and other typed inputs take priority.
func (c *Checker) inferLiteralShapes(call *ast.CallExpr, callable Type, literals []int, bindings nativeTypeBindings, goCall bool) bool {
	for _, i := range literals {
		formal := genericArgumentParameter(callable, call, i)
		if c.inferLiteralShape(call.Arguments[i], formal, bindings, goCall) {
			return true
		}
	}
	return false
}

func (c *Checker) inferLiteralShape(expr ast.Expression, formal Type, bindings nativeTypeBindings, goCall bool) bool {
	if !containsUnboundCallbackType(formal, bindings) {
		return false
	}
	shape := c.genericLiteralContext(formal, bindings)
	if shape.Kind == GoNamed {
		shape = c.constraintArgumentShape(shape)
	}
	if shape.Kind == TypeParameter && containsUnboundCallbackType(shape, bindings) {
		value := c.literalShapeDefault(expr, goCall)
		return value.Kind != Invalid && c.inferNativeTypeArguments(shape, value, bindings) == nil
	}
	switch e := expr.(type) {
	case *ast.ArrayLiteralExpr:
		if (shape.Kind == Array || shape.Kind == FixedArray) && shape.Element != nil {
			for _, item := range e.Elements {
				if c.inferLiteralShape(item, *shape.Element, bindings, goCall) {
					return true
				}
			}
		}
	case *ast.ObjectLiteralExpr:
		// Match records by field name in source order. The contextual
		// checker validates missing, extra and duplicate fields afterwards.
		if shape.Kind == Object {
			for _, field := range e.Fields {
				if target, ok := shape.Fields[field.Name]; field.Key == nil && ok && c.inferLiteralShape(field.Value, target, bindings, goCall) {
					return true
				}
			}
		}
		if shape.Kind == Map && shape.Key != nil && shape.Element != nil {
			for _, field := range e.Fields {
				if c.inferLiteralShape(field.MapKey(), *shape.Key, bindings, goCall) ||
					c.inferLiteralShape(field.Value, *shape.Element, bindings, goCall) {
					return true
				}
			}
		}
	}
	return false
}

// An unconstrained element may itself be a slice. Empty literals supply no
// evidence, so a later element or sibling can still determine their type.
func (c *Checker) literalShapeDefault(expr ast.Expression, goCall bool) Type {
	if array, ok := expr.(*ast.ArrayLiteralExpr); ok {
		for _, item := range array.Elements {
			if element := c.literalShapeDefault(item, goCall); element.Kind != Invalid {
				return Type{Kind: Array, Name: "array", Element: &element}
			}
		}
		return Type{}
	}
	if record, ok := expr.(*ast.ObjectLiteralExpr); ok {
		return c.literalRecordDefault(record, goCall)
	}
	info, ok := c.scalarConstant(expr)
	if !ok {
		return Type{}
	}
	value, err := kinmokuseiTypeFromGo(gotypes.Default(info.Type))
	if err != nil {
		return Type{}
	}
	// Go string storage is raw. Preserve native verified text for source
	// functions, including concatenations of verified string literals.
	if value.Kind == BString && !goCall && verifiedLiteralText(expr) {
		return builtins["string"]
	}
	return value
}

// A bare object in a type-parameter slot supplies a structural type only
// when every field has a default. Leave keyed maps and incomplete records
// for another argument to contextualize.
func (c *Checker) literalRecordDefault(record *ast.ObjectLiteralExpr, goCall bool) Type {
	if len(record.Fields) == 0 {
		return Type{}
	}
	fields := make(map[string]Type, len(record.Fields))
	names := make(map[string]string, len(record.Fields))
	seen := make(map[string]bool, len(record.Fields))
	for _, field := range record.Fields {
		name := memberGoName(field.Name, ast.Public)
		if field.Key != nil || seen[name] {
			return Type{}
		}
		value := c.literalShapeDefault(field.Value, goCall)
		if value.Kind == Invalid {
			return Type{}
		}
		fields[field.Name] = value
		names[field.Name] = name
		seen[name] = true
	}
	return Type{Kind: Object, Name: "object", Fields: fields, FieldNames: names}
}

func verifiedLiteralText(expr ast.Expression) bool {
	switch e := expr.(type) {
	case *ast.LiteralExpr:
		return e.Kind == ast.StringLiteral
	case *ast.BinaryExpr:
		return e.Operator == "+" && verifiedLiteralText(e.Left) && verifiedLiteralText(e.Right)
	}
	return false
}
