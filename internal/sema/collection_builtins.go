package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

func (c *Checker) checkGoChannelMake(expr *ast.CallExpr) Type {
	expr.Builtin = ast.MakeGoChannelCall
	if expr.Expanded {
		c.report(expr.Span, "goChannel does not accept spread arguments")
	}
	if len(expr.TypeArguments) != 1 {
		c.report(expr.Span, fmt.Sprintf("goChannel expects one type argument, got %d", len(expr.TypeArguments)))
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	element := c.resolveType(expr.TypeArguments[0])
	elementGoType, ok := c.goTypeForNativeStorage(element)
	if !ok {
		c.report(expr.TypeArguments[0].Span, fmt.Sprintf("type %s cannot be used as a Go channel element", element.String()))
	}
	if len(expr.Arguments) > 1 {
		c.report(expr.Span, fmt.Sprintf("goChannel expects zero or one capacity argument, got %d", len(expr.Arguments)))
	}
	for _, argument := range expr.Arguments {
		capacity := c.singleValue(c.checkExpression(argument), argument.GetSpan())
		if capacity.Kind != Invalid && !c.isIntegerContext(argument, capacity) {
			c.report(argument.GetSpan(), fmt.Sprintf("goChannel capacity must be an integer, got %s", capacity.String()))
		}
		if constant, known := c.integerContextValue(argument); known && constant.Sign() < 0 {
			c.report(argument.GetSpan(), "goChannel capacity cannot be negative")
		} else if known && !c.integerConstantFitsFixedType(constant, builtins["int"]) {
			c.report(argument.GetSpan(), "goChannel capacity is out of range")
		}
	}
	if !ok || element.Kind == Invalid {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	return Type{Kind: GoChannel, Name: "GoChannel", Element: &element, GoType: gotypes.NewChan(gotypes.SendRecv, elementGoType), GoQualifier: element.GoQualifier}
}

func (c *Checker) checkCollectionLen(expr *ast.CallExpr) Type {
	expr.Builtin = ast.LenCall
	c.checkBuiltinCallShape(expr, "len", 1, 1, 0)
	for _, argument := range expr.Arguments {
		value := c.singleValue(c.checkExpression(argument), argument.GetSpan())
		if value.Kind != Invalid && !isLenCollection(value) {
			c.report(argument.GetSpan(), fmt.Sprintf("len requires a string, array, array pointer, slice, map, or channel, got %s", value.String()))
		}
		c.checkArrayLengthConstant(expr, value)
	}
	return builtins["int"]
}

func (c *Checker) checkCollectionCap(expr *ast.CallExpr) Type {
	expr.Builtin = ast.CapCall
	c.checkBuiltinCallShape(expr, "cap", 1, 1, 0)
	for _, argument := range expr.Arguments {
		value := c.singleValue(c.checkExpression(argument), argument.GetSpan())
		if value.Kind != Invalid && !isCapCollection(value) {
			c.report(argument.GetSpan(), fmt.Sprintf("cap requires an array, array pointer, slice, or channel, got %s", value.String()))
		}
		c.checkArrayLengthConstant(expr, value)
	}
	return builtins["int"]
}

func (c *Checker) checkCollectionAppend(expr *ast.CallExpr) Type {
	expr.Builtin = ast.AppendCall
	expr.InlineAppendElements = false
	if len(expr.TypeArguments) != 0 {
		c.report(expr.Span, "append does not accept type arguments")
	}
	if len(expr.Arguments) == 0 {
		c.report(expr.Span, "append expects a destination slice")
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	destination := c.checkExpression(expr.Arguments[0])
	if _, call := expr.Arguments[0].(*ast.CallExpr); call && len(expr.Arguments) == 1 && !expr.Expanded && destination.Kind == MultiValue {
		values := destination
		destination = values.Results[0]
		element, ok := c.sliceElementType(destination, expr.Arguments[0].GetSpan())
		if !ok {
			c.report(expr.Arguments[0].GetSpan(), fmt.Sprintf("append requires a slice as its first argument, got %s", destination.String()))
			return Type{Kind: Invalid}
		}
		c.checkMultipleCallArguments(expr, "append", Type{Parameters: []Type{destination, element}, Variadic: true}, values)
		c.recordBuiltinMultipleResult(expr, destination)
		return destination
	}
	destination = c.singleValue(destination, expr.Arguments[0].GetSpan())
	element, ok := c.sliceElementType(destination, expr.Arguments[0].GetSpan())
	if !ok {
		if destination.Kind != Invalid {
			c.report(expr.Arguments[0].GetSpan(), fmt.Sprintf("append requires a slice as its first argument, got %s", destination.String()))
		}
		for _, argument := range expr.Arguments[1:] {
			c.checkExpression(argument)
		}
		return destination
	}
	if expr.Expanded {
		if len(expr.Arguments) == 2 {
			literal, isLiteral := expr.Arguments[1].(*ast.ArrayLiteralExpr)
			if _, goElement := goTypeOf(element); isLiteral && goElement && !typeNameableForEmission(element) {
				// Go can type each appended operand from the destination slice.
				expr.InlineAppendElements = true
				c.checkSliceElements(literal.Elements, element)
				return destination
			}
		}
		if len(expr.Arguments) != 2 {
			c.report(expr.Span, fmt.Sprintf("spread append expects a destination and one expanded source, got %d arguments", len(expr.Arguments)))
		}
		if len(expr.Arguments) >= 2 {
			source := c.checkSliceTransferSource(expr, destination)
			// Untyped nil acquires the variadic slice type, not the element type.
			if source.Kind != Nil && !(isBuiltinByte(element) && isByteTransferSource(source)) {
				sourceElement, sourceOK := c.sliceElementType(source, expr.Arguments[1].GetSpan())
				if !sourceOK {
					if source.Kind != Invalid {
						c.report(expr.Arguments[1].GetSpan(), fmt.Sprintf("expanded append source must be a compatible slice, got %s", source.String()))
					}
				} else if !c.identicalCollectionElement(element, sourceElement) {
					c.report(expr.Arguments[1].GetSpan(), fmt.Sprintf("expanded append source element %s does not match destination element %s", sourceElement.String(), element.String()))
				}
			}
		}
		for index := 2; index < len(expr.Arguments); index++ {
			c.checkExpression(expr.Arguments[index])
		}
		return destination
	}
	c.checkSliceElements(expr.Arguments[1:], element)
	return destination
}

func (c *Checker) checkSliceElements(elements []ast.Expression, element Type) {
	for index := range elements {
		actual := c.checkStorageExpressionExpectedSlot(&elements[index], element)
		c.requireAssignable(element, actual, elements[index].GetSpan())
	}
}

// A fresh literal can use the destination element type before its first
// element defaults (or when empty). Existing slices keep their own type.
func (c *Checker) checkSliceTransferSource(expr *ast.CallExpr, destination Type) Type {
	input := expr.Arguments[1]
	if literal, ok := input.(*ast.ArrayLiteralExpr); ok {
		if element, ok := c.sliceElementType(destination, literal.Span); ok {
			slice := Type{Kind: Array, Name: "array", Element: &element}
			if _, goElement := goTypeOf(element); expr.Builtin == ast.CopyCall && goElement && !typeNameableForEmission(element) {
				expr.PrivateCopyLiteral = true
				c.checkSliceElements(literal.Elements, element)
				return slice
			}
			return c.checkExpressionExpected(literal, slice)
		}
	}
	return c.singleValue(c.checkExpression(input), input.GetSpan())
}

func (c *Checker) checkCollectionCopy(expr *ast.CallExpr) Type {
	expr.Builtin = ast.CopyCall
	expr.PrivateCopyLiteral = false
	values, spans := c.checkBuiltinCallInputs(expr, "copy", 2)
	c.recordBuiltinMultipleResult(expr, builtins["int"])
	if len(values) < 2 {
		return builtins["int"]
	}
	destinationElement, destinationOK := c.sliceElementType(values[0], spans[0])
	if !destinationOK {
		if values[0].Kind != Invalid {
			c.report(spans[0], fmt.Sprintf("copy destination must be a slice, got %s", values[0].String()))
		}
		return builtins["int"]
	}
	if isBuiltinByte(destinationElement) && isByteTransferSource(values[1]) {
		return builtins["int"]
	}
	sourceElement, sourceOK := c.sliceElementType(values[1], spans[1])
	if !sourceOK {
		if values[1].Kind != Invalid {
			c.report(spans[1], fmt.Sprintf("copy source must be a compatible slice or string for byte destinations, got %s", values[1].String()))
		}
	} else if !c.identicalCollectionElement(destinationElement, sourceElement) {
		c.report(spans[1], fmt.Sprintf("copy source element %s does not match destination element %s", sourceElement.String(), destinationElement.String()))
	}
	return builtins["int"]
}

func isByteTransferSource(value Type) bool {
	if value.IsString() {
		return true
	}
	// With a byte-slice destination, Go uses the same string/byte-slice
	// source rule for copy and spread append. Both read only the bytes.
	return value.Kind == TypeParameter && value.GoType != nil &&
		genericCollectionOperation("copy", gotypes.NewSlice(gotypes.Typ[gotypes.Uint8]), value.GoType)
}

func (c *Checker) checkCollectionDelete(expr *ast.CallExpr) Type {
	expr.Builtin = ast.DeleteCall
	if len(expr.Arguments) == 2 {
		c.checkBuiltinCallShape(expr, "delete", 2, 2, 0)
		span := expr.Arguments[0].GetSpan()
		mapping := c.singleValue(c.checkExpression(expr.Arguments[0]), span)
		if key, ok := c.deleteKeyType(mapping, span); ok {
			c.checkMapKey(&expr.Arguments[1], key)
		} else {
			c.singleValue(c.checkExpression(expr.Arguments[1]), expr.Arguments[1].GetSpan())
		}
		return builtins["void"]
	}
	// A forwarded pair already has types for both values. Keep its single
	// producer intact for evaluation and diagnostics.
	values, spans := c.checkBuiltinCallInputs(expr, "delete", 2)
	c.recordBuiltinMultipleResult(expr, builtins["void"])
	if len(values) == 2 {
		if key, ok := c.deleteKeyType(values[0], spans[0]); ok {
			c.checkMultipleCallArguments(expr, "delete", Type{Parameters: []Type{values[0], key}}, Type{Kind: MultiValue, Results: values})
		}
	}
	return builtins["void"]
}

func (c *Checker) deleteKeyType(mapping Type, span source.Span) (Type, bool) {
	if target, hasGoType := goTypeOf(mapping); hasGoType {
		if parameter, generic := gotypes.Unalias(target).(*gotypes.TypeParam); generic {
			key, ok := c.parameterDeleteKey(parameter)
			if !ok {
				c.report(span, "delete requires map types with identical key types and compatible source nullability")
			}
			return key, ok
		}
	}
	key, _, ok := c.mapCollectionTypes(mapping, span)
	if !ok && mapping.Kind != Invalid {
		c.report(span, fmt.Sprintf("delete requires a map as its first argument, got %s", mapping.String()))
	}
	return key, ok
}

func (c *Checker) checkCollectionClear(expr *ast.CallExpr) Type {
	expr.Builtin = ast.ClearCall
	c.checkBuiltinCallShape(expr, "clear", 1, 1, 0)
	for _, argument := range expr.Arguments {
		value := c.singleValue(c.checkExpression(argument), argument.GetSpan())
		if value.Kind != Invalid && !isClearCollection(value) {
			c.report(argument.GetSpan(), fmt.Sprintf("clear requires a slice or map, got %s", value.String()))
		} else if value.Kind != Invalid && !c.clearPreservesZeroSafety(value, argument.GetSpan()) {
			c.report(argument.GetSpan(), "clear cannot replace non-null slice elements with zero values; use nullable elements or shorten the slice instead")
		}
	}
	return builtins["void"]
}

func (c *Checker) checkMakeSlice(expr *ast.CallExpr) Type {
	expr.Builtin = ast.MakeSliceCall
	if expr.Expanded {
		c.report(expr.Span, "makeSlice does not accept spread arguments")
	}
	if len(expr.TypeArguments) != 1 {
		c.report(expr.Span, fmt.Sprintf("makeSlice expects one element type argument, got %d", len(expr.TypeArguments)))
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	element := c.resolveType(expr.TypeArguments[0])
	if !isCollectionElementType(element) {
		c.report(expr.TypeArguments[0].Span, fmt.Sprintf("type %s cannot be used as a slice element", element.String()))
	}
	c.checkMakeSizeArguments(expr, "makeSlice", 1, 2)
	c.checkZeroSliceAllocation("makeSlice", expr, element, c.zeroValueSafe(element))
	if len(expr.Arguments) >= 2 {
		length, lengthOK := c.integerContextValue(expr.Arguments[0])
		capacity, capacityOK := c.integerContextValue(expr.Arguments[1])
		if lengthOK && capacityOK && capacity.Cmp(length) < 0 {
			c.report(expr.Arguments[1].GetSpan(), "makeSlice capacity cannot be smaller than length")
		}
	}
	if element.Kind == Invalid {
		return element
	}
	return Type{Kind: Array, Name: "array", Element: &element}
}

func (c *Checker) checkMakeMap(expr *ast.CallExpr) Type {
	expr.Builtin = ast.MakeMapCall
	if expr.Expanded {
		c.report(expr.Span, "makeMap does not accept spread arguments")
	}
	if len(expr.TypeArguments) != 2 {
		c.report(expr.Span, fmt.Sprintf("makeMap expects key and value type arguments, got %d", len(expr.TypeArguments)))
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	key := c.resolveType(expr.TypeArguments[0])
	value := c.resolveType(expr.TypeArguments[1])
	if key.Kind != Invalid && !key.IsComparable() {
		c.report(expr.TypeArguments[0].Span, fmt.Sprintf("type %s cannot be used as a Map key", key.String()))
	}
	if !isCollectionElementType(value) {
		c.report(expr.TypeArguments[1].Span, fmt.Sprintf("type %s cannot be used as a Map value", value.String()))
	}
	c.checkMakeSizeArguments(expr, "makeMap", 0, 1)
	return Type{Kind: Map, Name: "Map", Key: &key, Element: &value}
}

func (c *Checker) checkSliceToArray(expr *ast.CallExpr, view bool) Type {
	name := "copyArray"
	targetDescription := "a fixed array type"
	expr.Builtin = ast.CopyArrayCall
	expr.ConversionType = nil
	if view {
		name = "viewArray"
		targetDescription += " or a pointer to a fixed array"
		expr.Builtin = ast.ViewArrayCall
	}
	if expr.Expanded {
		c.report(expr.Span, fmt.Sprintf("%s does not accept spread arguments", name))
	}
	if len(expr.TypeArguments) != 1 {
		if view {
			c.report(expr.Span, fmt.Sprintf("%s expects one array or array pointer type argument, got %d", name, len(expr.TypeArguments)))
		} else {
			c.report(expr.Span, fmt.Sprintf("%s expects one fixed array type argument, got %d", name, len(expr.TypeArguments)))
		}
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	target := c.resolveType(expr.TypeArguments[0])
	targetGo, targetOK := goTypeOf(target)
	result := target
	conversionRef := expr.TypeArguments[0]
	span := conversionRef.Span
	var targetElement Type
	if targetOK {
		if parameter, ok := gotypes.Unalias(targetGo).(*gotypes.TypeParam); target.Kind == TypeParameter && ok {
			targetElement, targetOK = c.parameterArrayElement(parameter, view, span)
		} else if array := fixedArrayStorage(targetGo, false); array != nil {
			targetElement = c.fixedArrayElementType(array, target, span)
			if view {
				targetGo = gotypes.NewPointer(targetGo)
				result = Type{Kind: GoPointer, Name: "*" + target.String(), Element: &target, GoType: targetGo, GoQualifier: target.GoQualifier}
				arrayRef := conversionRef
				conversionRef = ast.TypeRef{Pointee: &arrayRef, Span: span}
			}
		} else if array := fixedArrayStorage(targetGo, view); view && array != nil {
			targetElement = c.fixedArrayElementType(array, target, span)
		} else {
			targetOK = false
		}
	}
	if target.Kind != Invalid && !targetOK {
		c.report(span, fmt.Sprintf("%s target must be %s, got %s", name, targetDescription, target.String()))
	}
	if len(expr.Arguments) != 1 {
		c.report(expr.Span, fmt.Sprintf("%s expects one slice argument, got %d", name, len(expr.Arguments)))
	}
	var source Type
	for i, argument := range expr.Arguments {
		value := c.singleValue(c.checkExpression(argument), argument.GetSpan())
		if i == 0 {
			source = value
		}
	}
	if len(expr.Arguments) == 1 && source.Kind != Invalid {
		sourceGo, storageOK := c.goTypeForNativeStorage(source)
		sourceElement, sourceOK := c.sliceElementType(source, expr.Arguments[0].GetSpan())
		if !sourceOK || !storageOK {
			c.report(expr.Arguments[0].GetSpan(), fmt.Sprintf("%s requires a slice source, got %s", name, source.String()))
		} else if targetOK && (!gotypes.ConvertibleTo(sourceGo, targetGo) || !c.identicalCollectionElement(targetElement, sourceElement)) {
			c.report(expr.Arguments[0].GetSpan(), fmt.Sprintf("cannot convert slice %s to %s target %s", source.String(), name, target.String()))
		}
	}
	if !targetOK || target.Kind == Invalid {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	expr.ConversionType = &conversionRef
	return result
}

func (c *Checker) checkBuiltinCallShape(expr *ast.CallExpr, name string, minimum, maximum, typeArguments int) {
	if len(expr.TypeArguments) != typeArguments {
		c.report(expr.Span, fmt.Sprintf("%s expects %d type arguments, got %d", name, typeArguments, len(expr.TypeArguments)))
	}
	if expr.Expanded {
		c.report(expr.Span, fmt.Sprintf("%s does not accept spread arguments", name))
	}
	if len(expr.Arguments) < minimum || len(expr.Arguments) > maximum {
		if minimum == maximum {
			c.report(expr.Span, fmt.Sprintf("%s expects %d arguments, got %d", name, minimum, len(expr.Arguments)))
		} else {
			c.report(expr.Span, fmt.Sprintf("%s expects between %d and %d arguments, got %d", name, minimum, maximum, len(expr.Arguments)))
		}
	}
}

func (c *Checker) checkMakeSizeArguments(expr *ast.CallExpr, name string, minimum, maximum int) {
	if len(expr.Arguments) < minimum || len(expr.Arguments) > maximum {
		c.report(expr.Span, fmt.Sprintf("%s expects between %d and %d size arguments, got %d", name, minimum, maximum, len(expr.Arguments)))
	}
	expr.MultipleArgumentCount = 0
	expr.IntegerSizeArguments = make([]bool, len(expr.Arguments))
	for index, argument := range expr.Arguments {
		value := c.checkExpression(argument)
		_, call := argument.(*ast.CallExpr)
		if call && maximum == 2 && len(expr.Arguments) == 1 && !expr.Expanded && value.Kind == MultiValue {
			c.checkSliceSizeResults(expr, name, value.Results)
			return
		}
		value = c.singleValue(value, argument.GetSpan())
		integer := c.isIntegerContext(argument, value)
		expr.IntegerSizeArguments[index] = integer && !value.IsInteger()
		if value.Kind != Invalid && !integer {
			c.report(argument.GetSpan(), fmt.Sprintf("%s size must be an integer, got %s", name, value.String()))
		}
		if constant, known := c.integerContextValue(argument); known {
			if constant.Sign() < 0 {
				c.report(argument.GetSpan(), fmt.Sprintf("%s size cannot be negative", name))
			} else if !c.integerConstantFitsFixedType(constant, builtins["int"]) {
				c.report(argument.GetSpan(), fmt.Sprintf("%s size is out of range", name))
			}
		}
	}
}

func (c *Checker) checkSliceSizeResults(expr *ast.CallExpr, name string, results []Type) {
	span := expr.Arguments[0].GetSpan()
	if len(results) != 2 {
		c.report(span, fmt.Sprintf("%s expects two results for length and capacity, got %d", name, len(results)))
		return
	}
	expr.MultipleArgumentCount = len(results)
	for i, result := range results {
		if result.Kind != Invalid && !result.IsInteger() {
			c.report(span, fmt.Sprintf("%s size result %d must be an integer, got %s", name, i+1, result.String()))
		}
	}
}

func (c *Checker) sliceElementType(value Type, span source.Span) (Type, bool) {
	if value.Kind == Nullable && value.Element != nil {
		return c.sliceElementType(*value.Element, span)
	}
	shape := c.constraintArgumentShape(value)
	if shape.Kind == Array && shape.Element != nil {
		element := *shape.Element
		inheritGoQualifier(&element, value)
		return element, true
	}
	goType, ok := goTypeOf(value)
	if !ok {
		return Type{}, false
	}
	slice, ok := gotypes.Unalias(goType).Underlying().(*gotypes.Slice)
	if !ok {
		return Type{}, false
	}
	return c.collectionElementType(slice.Elem(), value, span), true
}

func (c *Checker) mapCollectionTypes(value Type, span source.Span) (Type, Type, bool) {
	if value.Kind == Nullable && value.Element != nil {
		return c.mapCollectionTypes(*value.Element, span)
	}
	shape, _ := c.nativeDefinedShape(value)
	if shape.Kind == Map && shape.Key != nil && shape.Element != nil {
		return *shape.Key, *shape.Element, true
	}
	if value.GoType == nil {
		return Type{}, Type{}, false
	}
	mapping, ok := gotypes.Unalias(value.GoType).Underlying().(*gotypes.Map)
	if !ok {
		return Type{}, Type{}, false
	}
	// Prefer source contracts where available: Go storage erases nullability.
	var key, element Type
	if value.Key != nil {
		key = *value.Key
	} else {
		key = c.collectionElementType(mapping.Key(), value, span)
	}
	if value.Element != nil {
		element = *value.Element
	} else {
		element = c.collectionElementType(mapping.Elem(), value, span)
	}
	return key, element, true
}

func isLenCollection(value Type) bool {
	if value.Kind == Nullable && value.Element != nil {
		return isLenCollection(*value.Element)
	}
	if value.Kind == Array || value.Kind == FixedArray || value.Kind == Map || value.IsString() || value.Kind == GoChannel {
		return true
	}
	return goCollectionAcceptsLenOrCap(value, true)
}

func isCapCollection(value Type) bool {
	if value.Kind == Nullable && value.Element != nil {
		return isCapCollection(*value.Element)
	}
	if value.Kind == Array || value.Kind == FixedArray || value.Kind == GoChannel {
		return true
	}
	return goCollectionAcceptsLenOrCap(value, false)
}

func isClearCollection(value Type) bool {
	if value.Kind == Nullable && value.Element != nil {
		return isClearCollection(*value.Element)
	}
	if value.Kind == Array || value.Kind == Map {
		return true
	}
	goType, ok := goTypeOf(value)
	if !ok {
		return false
	}
	if _, parameter := gotypes.Unalias(goType).(*gotypes.TypeParam); parameter {
		return genericCollectionOperation("clear", goType)
	}
	switch gotypes.Unalias(goType).Underlying().(type) {
	case *gotypes.Slice, *gotypes.Map:
		return true
	default:
		return false
	}
}

func goCollectionAcceptsLenOrCap(value Type, allowLenOnly bool) bool {
	if value.Kind == GoPointer && value.Element != nil && value.Element.Kind == FixedArray {
		return true
	}
	goType, ok := goTypeOf(value)
	if !ok {
		return false
	}
	if _, parameter := gotypes.Unalias(goType).(*gotypes.TypeParam); parameter {
		name := "cap"
		if allowLenOnly {
			name = "len"
		}
		return genericCollectionOperation(name, goType)
	}
	underlying := gotypes.Unalias(goType).Underlying()
	switch collection := underlying.(type) {
	case *gotypes.Array, *gotypes.Slice, *gotypes.Chan:
		return true
	case *gotypes.Map:
		return allowLenOnly
	case *gotypes.Basic:
		return allowLenOnly && collection.Info()&gotypes.IsString != 0
	case *gotypes.Pointer:
		_, ok := gotypes.Unalias(collection.Elem()).Underlying().(*gotypes.Array)
		return ok
	default:
		return false
	}
}

func isBuiltinByte(value Type) bool {
	goType, ok := goTypeOf(value)
	return ok && gotypes.Identical(goType, gotypes.Typ[gotypes.Uint8])
}

func (c *Checker) identicalCollectionElement(left, right Type) bool {
	// Slice copying is invariant: Go storage alone erases source nullability,
	// while mutual assignability alone accepts distinct generic instantiations
	// such as Box<int[]> and Box<NamedSlice>. Require both source and Go identity.
	if !identicalMethodSignature(c.constraintArgumentShape(left), c.constraintArgumentShape(right)) {
		return false
	}
	leftGo, leftOK := c.goTypeForNativeStorage(left)
	rightGo, rightOK := c.goTypeForNativeStorage(right)
	if leftOK && rightOK {
		return gotypes.Identical(leftGo, rightGo)
	}
	return exactType(left, right)
}

func isCollectionElementType(value Type) bool {
	switch value.Kind {
	case Invalid, Void, GoPackage, GoTypeName, Nil, Null, MultiValue, Result:
		return false
	default:
		return true
	}
}

func isNullableBaseType(value Type) bool {
	switch value.Kind {
	case Class, Interface, Array, Map, Function, GoChannel, GoPointer:
		return true
	case Invalid, Void, Nil, Null, MultiValue, Result, Nullable, GoPackage, GoTypeName, Object, FixedArray:
		return false
	default:
		return isNilable(value)
	}
}
