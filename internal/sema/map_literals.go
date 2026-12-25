package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

// Only a map context changes identifier fields into string keys. Other
// brace literals keep their structural or nominal field semantics.
func (c *Checker) checkMapLiteral(fields []ast.ObjectField, expected Type, span source.Span, resolved **ast.MapLiteralType) (Type, bool) {
	*resolved = nil
	target := baseOfNullable(expected)
	shape := target
	if target.Kind == GoNamed || target.Kind == TypeParameter {
		shape = c.constraintArgumentShape(target)
	}
	if shape.Kind != Map || shape.Key == nil || shape.Element == nil {
		for _, field := range fields {
			if field.Key != nil {
				c.report(field.NameSpan, "literal keys require a map type")
				return Type{Kind: Invalid}, true
			}
		}
		return Type{}, false
	}
	if !c.mapConstraintContractsAgree(target) {
		c.report(span, "map literal requires consistent key and value types across the type set")
		return Type{Kind: Invalid}, true
	}
	if !c.canNameCollectionLiteral(target) {
		target = shape
	}
	inferTypes := !typeNameableForEmission(target)
	if inferTypes && (target.Kind != Map || len(fields) == 0) {
		c.report(span, "map literal with inaccessible Go types requires a first entry that supplies the key and value types")
		return Type{Kind: Invalid}, true
	}
	seen := make(map[literalMapKey]bool, len(fields))
	for i := range fields {
		field := &fields[i]
		key := field.MapKey()
		keyType := c.checkMapKey(&key, *shape.Key)
		if field.Key != nil {
			// Keep any class upcast inserted by the shared map key checker.
			field.Key = key
		}
		if id, ok := c.literalMapKey(key, *shape.Key); ok {
			if seen[id] {
				c.report(field.NameSpan, "duplicate map key "+id.value)
			}
			seen[id] = true
		}
		actual := c.checkStorageExpressionExpectedSlot(&field.Value, *shape.Element)
		c.requireAssignable(*shape.Element, actual, field.Value.GetSpan())
		if inferTypes && i == 0 {
			keyOK := c.checkInferredMapType(keyType, *shape.Key, key.GetSpan(), "key")
			valueOK := c.checkInferredMapType(actual, *shape.Element, field.Value.GetSpan(), "value")
			if !keyOK || !valueOK {
				return Type{Kind: Invalid}, true
			}
		}
	}
	if !inferTypes {
		c.prepareGoTypeForEmission(&target, span)
	}
	*resolved = &ast.MapLiteralType{Type: typeRefFromType(target, span), InferFromFirst: inferTypes}
	return target, true
}

func (c *Checker) checkInferredMapType(actual, expected Type, span source.Span, part string) bool {
	// The helper's Go arguments have no destination context until inference.
	actualGo, actualOK := goTypeOf(defaultLiteralType(actual))
	expectedGo, expectedOK := goTypeOf(expected)
	if actualOK && expectedOK && gotypes.Identical(actualGo, expectedGo) {
		return true
	}
	if actual.Kind != Invalid && c.isAssignable(expected, actual) {
		c.report(span, fmt.Sprintf("the first %s must supply the map's Go %s type %s", part, part, expected.String()))
	}
	return false
}

type literalMapKey struct {
	value   string
	dynamic gotypes.Type
}

// Compare the stored constants. A concrete floating key can round two
// literals to the same number. Interface keys also retain their dynamic type.
func (c *Checker) literalMapKey(key ast.Expression, target Type) (literalMapKey, bool) {
	if !initializerEmitsConstant(key) {
		return literalMapKey{}, false
	}
	info, known := c.scalarConstant(key)
	if !known {
		return literalMapKey{}, false
	}
	var id literalMapKey
	if gt, ok := goTypeOf(target); ok && target.Kind != TypeParameter {
		if underlyingGoInterface(gt) != nil {
			id.dynamic = gotypes.Default(info.Type)
			gt = id.dynamic
		}
		if basic, ok := gt.Underlying().(*gotypes.Basic); ok && basic.Info()&gotypes.IsNumeric != 0 {
			converted, err := c.convertNumericConstant(info, gt)
			if err != nil || converted.Value == nil {
				return literalMapKey{}, false
			}
			info = converted
		}
	}
	id.value = info.Value.ExactString()
	return id, true
}
