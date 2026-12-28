package sema

import (
	"fmt"
	"go/constant"
	gotypes "go/types"
	"math/big"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

func (c *Checker) checkExpressionExpected(expr ast.Expression, expected Type) Type {
	if match, ok := expr.(*ast.MatchExpr); ok {
		return c.checkMatch(match, &expected, false)
	}
	if chain, ok := expr.(*ast.OptionalChainExpr); ok {
		return c.checkOptionalChain(chain, &expected)
	}
	if binary, ok := expr.(*ast.BinaryExpr); ok && binary.Operator == "??" {
		return c.checkCoalesce(binary, &expected)
	}
	if arrow, ok := expr.(*ast.ArrowExpr); ok {
		return c.checkArrowExpected(arrow, expected)
	}
	if array, ok := expr.(*ast.ArrayLiteralExpr); ok {
		return c.checkArrayLiteralExpected(array, expected, false)
	}
	if object, ok := expr.(*ast.ObjectLiteralExpr); ok {
		if result, handled := c.checkMapLiteral(object.Fields, expected, object.Span, &object.ResolvedMapType); handled {
			return result
		}
		if expected.Kind != Object {
			return c.checkObjectLiteral(object)
		}
		if ast.IsDecoratorBuiltinObjectTypeName(expected.Name) {
			c.checkObjectLiteral(object)
			c.report(object.Span, fmt.Sprintf("%s is compiler-owned and cannot be constructed with an object literal", expected.Name))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		return c.checkObjectLiteralExpected(object, expected)
	}
	actual := c.checkExpression(expr)
	if actual.Kind == UntypedInt {
		if value, known := c.resolvedIntegerConstantValue(expr); known {
			if expected.Kind == TypeParameter && expected.IsInteger() {
				if target, ok := goTypeOf(expected); ok {
					info := gotypes.TypeAndValue{Type: gotypes.Typ[gotypes.UntypedInt], Value: constant.Make(value)}
					if err := c.checkNumericConstantAssignment(info, target); err != nil {
						c.report(expr.GetSpan(), fmt.Sprintf("integer constant %s cannot be represented by every type in %s's type set", value.String(), expected.String()))
						return Type{Kind: Invalid, Name: "<invalid>"}
					}
				}
			} else if expected.IsInteger() && !c.integerConstantFitsFixedType(value, expected) {
				c.report(expr.GetSpan(), fmt.Sprintf("integer constant %s cannot be represented as %s", value.String(), expected.String()))
				return Type{Kind: Invalid, Name: "<invalid>"}
			}
		}
	}
	if !c.checkNumericMaterialization(expr, expected) {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	return actual
}

func (c *Checker) checkExpressionExpectedSlot(slot *ast.Expression, expected Type) Type {
	return c.checkExpectedSlot(slot, expected, nil)
}

func (c *Checker) checkExpectedSlot(slot *ast.Expression, expected Type, call *goCallbackContext) Type {
	if actual, handled := c.checkContextualFunctionValue(slot, expected, call); handled {
		return actual
	}
	actual := c.checkExpressionExpected(*slot, expected)
	c.applyClassUpcast(slot, expected, actual)
	return actual
}

func (c *Checker) checkCallArgumentExpected(call *ast.CallExpr, index int, expected Type, context *goCallbackContext) Type {
	slot := &call.Arguments[index]
	if call.Expanded && index == len(call.Arguments)-1 {
		if array, ok := (*slot).(*ast.ArrayLiteralExpr); ok {
			return c.checkArrayLiteralExpected(array, expected, true)
		}
	}
	return c.checkExpectedSlot(slot, expected, context)
}

func (c *Checker) checkArrayLiteral(expr *ast.ArrayLiteralExpr) Type {
	if len(expr.Elements) == 0 {
		c.report(expr.Span, "cannot infer the element type of an empty array")
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	element := defaultLiteralType(c.singleValue(c.checkExpression(expr.Elements[0]), expr.Elements[0].GetSpan()))
	c.checkNumericMaterialization(expr.Elements[0], element)
	if element.Kind == Nil || element.Kind == Null {
		c.report(expr.Elements[0].GetSpan(), "cannot infer an array element type from nil or null")
		element = Type{Kind: Invalid, Name: "<invalid>"}
	}
	for i := 1; i < len(expr.Elements); i++ {
		item := expr.Elements[i]
		actual := c.checkExpressionExpectedSlot(&expr.Elements[i], element)
		c.requireAssignable(element, actual, item.GetSpan())
	}
	// The first value already has this type. Go can use it to construct a
	// slice even when the element type cannot be written in this package.
	_, goElement := goTypeOf(element)
	expr.InferredGoElement = goElement && !typeNameableForEmission(element)
	if !expr.InferredGoElement {
		c.prepareGoTypeForEmission(&element, expr.Span)
	}
	result := Type{Kind: Array, Name: "array", Element: &element}
	expr.ResolvedType = typeRefFromType(result, expr.Span)
	return result
}

func (c *Checker) checkArrayLiteralExpected(expr *ast.ArrayLiteralExpr, expected Type, variadicSpread bool) Type {
	expr.InferredGoElement = false
	// The underlying shape checks the elements. Keep the destination name
	// on the literal itself so generic inference and captures see the same
	// type in the checker and in Go.
	target := baseOfNullable(expected)
	shape := target
	if target.Kind == GoNamed || target.Kind == TypeParameter {
		shape = c.constraintArgumentShape(target)
	}
	if (shape.Kind != Array && shape.Kind != FixedArray) || shape.Element == nil {
		return c.checkArrayLiteral(expr)
	}
	if target.Kind == TypeParameter && !c.sourceStorageContractsMatch(target, shape) {
		c.report(expr.Span, "array literal requires a consistent element contract across the type set")
		return Type{Kind: Invalid}
	}
	// An anonymous literal remains assignable when a local shadows the
	// type or an imported API accepts an unexported collection.
	if !c.canNameCollectionLiteral(target) {
		target = shape
	}
	element := *shape.Element
	// The variadic call lowering can get the private type from the callee.
	// Other collection literals need a value that carries the type itself.
	inferElement := !variadicSpread && !typeNameableForEmission(target)
	if inferElement && (len(expr.Elements) == 0 || target.Kind != Array && target.Kind != FixedArray) {
		c.report(expr.Span, "array literal requires an accessible Go type or a first element that supplies its type")
		return Type{Kind: Invalid}
	}
	if shape.Kind == FixedArray && int64(len(expr.Elements)) != shape.Length {
		c.report(expr.Span, fmt.Sprintf("fixed array literal has %d elements, expected %d", len(expr.Elements), shape.Length))
	}
	for index := range expr.Elements {
		actual := c.checkStorageExpressionExpectedSlot(&expr.Elements[index], element)
		c.requireAssignable(element, actual, expr.Elements[index].GetSpan())
		if inferElement && index == 0 {
			actualGo, actualOK := goTypeOf(actual)
			expectedGo, expectedOK := goTypeOf(element)
			if !actualOK || !expectedOK || !gotypes.Identical(actualGo, expectedGo) {
				if actual.Kind != Invalid && c.isAssignable(element, actual) {
					c.report(expr.Elements[index].GetSpan(), fmt.Sprintf("the first element must already have the private Go element type %s", element.String()))
				}
				return Type{Kind: Invalid}
			}
		}
	}
	if target.Kind == Array || target.Kind == FixedArray {
		target.Element = &element
	}
	expr.InferredGoElement = inferElement
	if !inferElement {
		c.prepareGoTypeForEmission(&target, expr.Span)
	}
	expr.ResolvedType = typeRefFromType(target, expr.Span)
	return target
}

func (c *Checker) checkObjectLiteral(expr *ast.ObjectLiteralExpr) Type {
	expr.ResolvedMapType = nil
	fields := map[string]Type{}
	goNames := map[string]string{}
	fieldNames := map[string]string{}
	expr.ResolvedFieldTypes = make([]ast.TypeRef, len(expr.Fields))
	expr.ResolvedFieldNames = make([]string, len(expr.Fields))
	for i, field := range expr.Fields {
		if field.Key != nil {
			c.report(field.NameSpan, "literal keys require a map type")
			continue
		}
		if !c.recordObjectFieldName(goNames, field.Name, field.NameSpan) {
			continue
		}
		if _, exists := fields[field.Name]; exists {
			c.report(field.Span, fmt.Sprintf("duplicate object field %q", field.Name))
		}
		fieldType := defaultLiteralType(c.singleValue(c.checkExpression(field.Value), field.Value.GetSpan()))
		c.checkNumericMaterialization(field.Value, fieldType)
		if fieldType.Kind == Nil || fieldType.Kind == Null {
			c.report(field.Value.GetSpan(), fmt.Sprintf("cannot infer object field %q from nil or null", field.Name))
			fieldType = Type{Kind: Invalid, Name: "<invalid>"}
		}
		c.prepareGoTypeForEmission(&fieldType, field.Span)
		fields[field.Name] = fieldType
		fieldNames[field.Name] = memberGoName(field.Name, ast.Public)
		expr.ResolvedFieldTypes[i] = typeRefFromType(fieldType, field.Span)
		expr.ResolvedFieldNames[i] = fieldNames[field.Name]
	}
	return Type{Kind: Object, Name: "object", Fields: fields, FieldNames: fieldNames}
}

func (c *Checker) checkObjectLiteralExpected(expr *ast.ObjectLiteralExpr, expected Type) Type {
	expr.ResolvedFieldTypes = make([]ast.TypeRef, len(expr.Fields))
	expr.ResolvedFieldNames = make([]string, len(expr.Fields))
	seen := map[string]bool{}
	for index, field := range expr.Fields {
		if seen[field.Name] {
			c.report(field.Span, fmt.Sprintf("duplicate object field %q", field.Name))
		}
		seen[field.Name] = true
		fieldType, exists := expected.Fields[field.Name]
		if !exists {
			c.report(field.Span, fmt.Sprintf("object type has no field %q", field.Name))
			c.checkExpression(field.Value)
			continue
		}
		actual := c.checkStorageExpressionExpectedSlot(&expr.Fields[index].Value, fieldType)
		c.requireAssignable(fieldType, actual, field.Value.GetSpan())
		c.prepareGoTypeForEmission(&fieldType, field.Span)
		expr.ResolvedFieldTypes[index] = typeRefFromType(fieldType, field.Span)
		expr.ResolvedFieldNames[index] = expected.FieldNames[field.Name]
	}
	for name := range expected.Fields {
		if !seen[name] {
			c.report(expr.Span, fmt.Sprintf("object literal is missing field %q", name))
		}
	}
	return expected
}

func (c *Checker) checkUnary(expr *ast.UnaryExpr) Type {
	if expr.Operator == ast.NonNullOperator {
		return c.checkNonNullAssertion(expr)
	}
	if _, _, found := c.nativeMethodExpressionReceiver(expr); found {
		c.report(expr.Span, "a native pointer type cannot be used as a value")
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if expr.Operator == "<-" {
		return c.checkChannelReceive(expr, false)
	}
	operand := c.singleValue(c.checkExpression(expr.Operand), expr.Operand.GetSpan())
	return c.checkUnaryOperand(expr, operand)
}

func (c *Checker) checkUnaryOperand(expr *ast.UnaryExpr, operand Type) Type {
	if expr.Operator == "&" {
		clearReferenceRead(expr.Operand)
		if operand.Kind == Invalid {
			return operand
		}
		if operand.Kind == GoTypeName || !c.isAddressableExpression(expr.Operand) {
			c.report(expr.Span, "operator & requires an addressable operand")
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		pointee := operand
		var addressedIdentifier *ast.IdentifierExpr
		if identifier, ok := expr.Operand.(*ast.IdentifierExpr); ok {
			addressedIdentifier = identifier
			if symbol, exists := c.lookupSymbol(identifier.Name, identifier.Span); exists {
				pointee = symbol.declaredType
			}
		}
		var pointerGoType gotypes.Type
		if goType, ok := goTypeOf(pointee); ok {
			pointerGoType = gotypes.NewPointer(goType)
		}
		if addressedIdentifier != nil {
			c.markIdentifierEscaped(addressedIdentifier.Name, expr.Span, "taking its address")
		} else if _, ok := expr.Operand.(*ast.MemberExpr); ok {
			c.recordMemberWrite(expr.Span)
			c.invalidateAllMemberFacts(expr.Span, "taking the address of possibly aliased member storage")
		}
		return Type{Kind: GoPointer, Name: "*" + pointee.String(), Element: &pointee, GoType: pointerGoType, GoQualifier: pointee.GoQualifier}
	}
	if operand.Kind == Nullable {
		c.report(expr.Operand.GetSpan(), fmt.Sprintf("nullable value %s must be checked against null before using operator %s", operand.String(), expr.Operator))
		if operand.Element == nil {
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		operand = *operand.Element
	}
	switch expr.Operator {
	case "!":
		if operand.Kind != Invalid && !operand.IsBoolean() {
			c.report(expr.Span, "operator ! requires a boolean operand")
		}
		if operand.IsBoolean() {
			return c.checkGoUnary(expr, operand)
		}
		return builtins["boolean"]
	case "*":
		if operand.Kind == Invalid {
			return operand
		}
		if operand.Kind == GoTypeName && operand.GoType != nil {
			result := Type{Kind: GoTypeName, Name: "*" + operand.String(), GoType: gotypes.NewPointer(operand.GoType), GoQualifier: operand.GoQualifier}
			c.recordGoTypeExpression(expr, result)
			return result
		}
		return c.checkPointerIndirection(operand, expr.Span)
	case "^":
		if operand.Kind != Invalid && !operand.IsInteger() {
			c.report(expr.Span, "operator ^ requires an integer operand")
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		return operand
	default:
		if !operand.IsNumeric() && operand.Kind != Invalid {
			c.report(expr.Span, fmt.Sprintf("operator %s requires a numeric operand", expr.Operator))
		}
		if isComplexType(operand) || isUntypedGoNumeric(operand) {
			return c.checkGoUnary(expr, operand)
		}
		return operand
	}
}

func (c *Checker) checkPointerIndirection(operand Type, span source.Span) Type {
	terms := []Type{operand}
	if parameter, ok := operand.GoType.(*gotypes.TypeParam); operand.Kind == TypeParameter && ok {
		terms = c.collectionTerms(parameter)
	}
	var element Type
	for i, term := range terms {
		shape := c.constraintArgumentShape(term)
		if shape.Kind != GoPointer || shape.Element == nil {
			element = Type{Kind: Invalid}
			break
		}
		if i > 0 && (!c.identicalCollectionElement(element, *shape.Element) || !sameComposedResultEffects(element, *shape.Element)) {
			c.report(span, fmt.Sprintf("operator * requires the same pointee type in every alternative of %s", operand.String()))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		element = *shape.Element
	}
	if element.Kind == Invalid {
		c.report(span, fmt.Sprintf("operator * requires a pointer operand, got %s", operand.String()))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	inheritGoQualifier(&element, operand)
	return element
}

func (c *Checker) isAddressableExpression(expression ast.Expression) bool {
	switch expression := expression.(type) {
	case *ast.IdentifierExpr:
		if expression.GoMember != nil {
			return expression.GoMember.Addressable
		}
		symbol, ok := c.lookupSymbol(expression.Name, expression.Span)
		if ok {
			expression.ResolvedDeclaration = symbol.declarationSpan
			if symbol.declaration != nil && (symbol.declaration.FunctionBinding || symbol.declaration.GoConstant) {
				return false
			}
		}
		return ok
	case *ast.MemberExpr:
		return expression.Addressable
	case *ast.IndexExpr:
		return expression.Addressable
	case *ast.UnaryExpr:
		return expression.Operator == "*"
	default:
		return false
	}
}

func (c *Checker) checkGoCompositeLiteral(expr *ast.GoCompositeLiteralExpr) Type {
	result := c.resolveType(expr.Type)
	if result.Kind == Invalid {
		for _, field := range expr.Fields {
			c.checkExpression(field.Value)
		}
		return result
	}
	if mapped, handled := c.checkMapLiteral(expr.Fields, result, expr.Span, &expr.ResolvedMapType); handled {
		return mapped
	}
	literalStructure := result
	if result.Kind == GoNamed && result.GoQualifier == "" {
		if object := goTypeNameObject(result.GoType); object != nil {
			if named := c.nativeTypes[object.Name()]; named != nil && !named.declaration.Alias {
				underlying := c.nativeDefinedUnderlying(named, result)
				if underlying.Kind == Struct {
					literalStructure = underlying
				}
			}
		}
	}
	if literalStructure.Kind == Struct {
		symbol := c.structs[literalStructure.Name]
		if symbol == nil {
			c.report(expr.Type.Span, fmt.Sprintf("unknown struct type %s", literalStructure.String()))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if symbol.declaration != nil && len(symbol.declaration.Variants) != 0 {
			c.report(expr.Span, "data enum values must be constructed through a variant")
			return result
		}
		expr.ResolvedFieldNames = make([]string, len(expr.Fields))
		bindings := nativeStructBindings(symbol, literalStructure)
		seen := map[string]bool{}
		for index, field := range expr.Fields {
			if seen[field.Name] {
				c.report(field.Span, fmt.Sprintf("duplicate struct field %q", field.Name))
			}
			seen[field.Name] = true
			selected, exists := symbol.fields[field.Name]
			if !exists {
				c.report(field.Span, fmt.Sprintf("struct %s has no field %q", literalStructure.Name, field.Name))
				c.checkExpression(field.Value)
				continue
			}
			expr.ResolvedFieldNames[index] = selected.goName
			expr.Fields[index].ResolvedDeclaration = selected.declarationSpan
			expected := c.substituteNativeTypeParameters(selected.typeInfo, bindings)
			actual := c.checkStorageExpressionExpectedSlot(&expr.Fields[index].Value, expected)
			c.requireAssignable(expected, actual, field.Value.GetSpan())
		}
		for name := range symbol.fields {
			if !seen[name] {
				c.report(expr.Span, fmt.Sprintf("struct literal %s is missing field %q", literalStructure.Name, name))
			}
		}
		return result
	}
	goType, ok := goTypeOf(result)
	if !ok {
		c.report(expr.Type.Span, fmt.Sprintf("type %s is not a Go struct type", result.String()))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	structure, ok := gotypes.Unalias(goType).Underlying().(*gotypes.Struct)
	if !ok {
		c.report(expr.Type.Span, fmt.Sprintf("Go type %s is not a struct", result.String()))
		for _, field := range expr.Fields {
			c.checkExpression(field.Value)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	seen := map[string]bool{}
	for index, field := range expr.Fields {
		if seen[field.Name] {
			c.report(field.Span, fmt.Sprintf("duplicate Go struct field %q", field.Name))
		}
		seen[field.Name] = true
		var selected *gotypes.Var
		for i := 0; i < structure.NumFields(); i++ {
			candidate := structure.Field(i)
			if candidate.Name() == field.Name {
				selected = candidate
				break
			}
		}
		if selected == nil {
			c.report(field.Span, fmt.Sprintf("Go struct %s has no field %q", result.String(), field.Name))
			c.checkExpression(field.Value)
			continue
		}
		if !selected.Exported() {
			c.report(field.Span, fmt.Sprintf("Go struct field %q is not exported", field.Name))
			c.checkExpression(field.Value)
			continue
		}
		expected, err := kinmokuseiTypeFromGo(selected.Type())
		if err != nil {
			c.report(field.Span, fmt.Sprintf("Go struct field %s.%s is not supported: %v", result.String(), field.Name, err))
			c.checkExpression(field.Value)
			continue
		}
		inheritGoQualifier(&expected, result)
		actual := c.checkStorageExpressionExpectedSlot(&expr.Fields[index].Value, expected)
		c.requireAssignable(expected, actual, field.Value.GetSpan())
	}
	return result
}

func (c *Checker) checkSlice(expr *ast.SliceExpr) Type {
	expr.InitializedOnly = false
	object := c.singleValue(c.checkExpression(expr.Object), expr.Object.GetSpan())
	if object.Kind == Nullable {
		c.report(expr.Object.GetSpan(), fmt.Sprintf("nullable value %s must be checked against null before slicing", object.String()))
		if object.Element == nil {
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		object = *object.Element
	}
	resultType := object
	object = c.collectionOperandShape(object, true)
	for _, bound := range []struct {
		name       string
		expression ast.Expression
	}{{"low", expr.Low}, {"high", expr.High}, {"max", expr.Max}} {
		if bound.expression == nil {
			continue
		}
		value := c.singleValue(c.checkExpression(bound.expression), bound.expression.GetSpan())
		if value.Kind != Invalid && !c.isIntegerContext(bound.expression, value) {
			c.report(bound.expression.GetSpan(), fmt.Sprintf("slice %s bound must be an integer, got %s", bound.name, value.String()))
		}
		if constant, known := c.integerContextValue(bound.expression); known {
			if constant.Sign() < 0 {
				c.report(bound.expression.GetSpan(), fmt.Sprintf("slice %s bound cannot be negative", bound.name))
			} else if !c.integerConstantFitsFixedType(constant, builtins["int"]) {
				c.report(bound.expression.GetSpan(), fmt.Sprintf("slice %s bound is out of range", bound.name))
			}
		}
	}
	if object.Kind == Invalid {
		return object
	}
	if c.checkMixedTextSlice(expr, object) {
		return resultType
	}
	if object.Kind == Array {
		expr.InitializedOnly = !c.sliceElementsZeroSafe(resultType, expr.Span)
		c.checkSliceConstantBounds(expr, -1, "fixed array")
		return resultType
	}
	if object.Kind == String || object.Kind == BString {
		if expr.Full {
			c.report(expr.Span, "3-index slice cannot be used with string")
		}
		c.checkSliceConstantBounds(expr, c.constantStringLength(expr.Object), "string")
		if object.Kind == String {
			expr.UTF8 = true
			c.usesUTF8 = true
		}
		// Slicing an untyped string produces a typed, nonconstant string value.
		return defaultLiteralType(resultType)
	}
	goType, ok := goTypeOf(object)
	if !ok {
		goType, ok = c.goTypeForNativeStorage(object)
	}
	if !ok {
		c.report(expr.Object.GetSpan(), fmt.Sprintf("type %s cannot be sliced", object.String()))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	underlying := gotypes.Unalias(goType).Underlying()
	var fixedLength int64 = -1
	if pointer, pointerOK := underlying.(*gotypes.Pointer); pointerOK {
		array, arrayOK := gotypes.Unalias(pointer.Elem()).Underlying().(*gotypes.Array)
		if !arrayOK {
			c.report(expr.Object.GetSpan(), fmt.Sprintf("type %s cannot be sliced", object.String()))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		fixedLength = array.Len()
		element := c.fixedArrayElementType(array, object, expr.Span)
		c.checkSliceConstantBounds(expr, fixedLength, "fixed array")
		return Type{Kind: Array, Name: "array", Element: &element}
	}
	switch collection := underlying.(type) {
	case *gotypes.Array:
		if !c.isAddressableExpression(expr.Object) {
			c.report(expr.Object.GetSpan(), fmt.Sprintf("slicing fixed array %s requires an addressable operand", object.String()))
		}
		expr.FixedArrayStorage = true
		fixedLength = collection.Len()
		element := c.fixedArrayElementType(collection, object, expr.Span)
		c.checkSliceConstantBounds(expr, fixedLength, "fixed array")
		return Type{Kind: Array, Name: "array", Element: &element}
	case *gotypes.Slice:
		c.checkSliceConstantBounds(expr, fixedLength, "fixed array")
		expr.InitializedOnly = !c.sliceElementsZeroSafe(resultType, expr.Span)
		return object
	case *gotypes.Basic:
		if collection.Info()&gotypes.IsString != 0 {
			if expr.Full {
				c.report(expr.Span, "3-index slice cannot be used with string")
			}
			c.checkSliceConstantBounds(expr, c.constantStringLength(expr.Object), "string")
			return object
		}
	}
	c.report(expr.Object.GetSpan(), fmt.Sprintf("type %s cannot be sliced", object.String()))
	return Type{Kind: Invalid, Name: "<invalid>"}
}

func (c *Checker) collectionElementType(goType gotypes.Type, owner Type, span source.Span) Type {
	element, err := kinmokuseiTypeFromGo(goType)
	if err != nil {
		c.report(span, fmt.Sprintf("collection element type is not supported: %v", err))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	inheritGoQualifier(&element, owner)
	return element
}

func (c *Checker) checkSliceConstantBounds(expr *ast.SliceExpr, fixedLength int64, collection string) {
	constant := func(expression ast.Expression) (*big.Int, bool) {
		if expression == nil {
			return nil, false
		}
		value, ok := c.integerContextValue(expression)
		return value, ok && value.Sign() >= 0
	}
	low, lowOK := constant(expr.Low)
	high, highOK := constant(expr.High)
	max, maxOK := constant(expr.Max)
	if lowOK && highOK && low.Cmp(high) > 0 {
		c.report(expr.Span, "slice bounds are out of order: low exceeds high")
	}
	if highOK && maxOK && high.Cmp(max) > 0 {
		c.report(expr.Span, "slice bounds are out of order: high exceeds max")
	}
	if fixedLength < 0 {
		return
	}
	limit := big.NewInt(fixedLength)
	for _, bound := range []struct {
		name  string
		value *big.Int
		known bool
	}{{"low", low, lowOK}, {"high", high, highOK}, {"max", max, maxOK}} {
		if bound.known && bound.value.Cmp(limit) > 0 {
			c.report(expr.Span, fmt.Sprintf("slice %s bound %s exceeds %s length %d", bound.name, bound.value.String(), collection, fixedLength))
		}
	}
}

func (c *Checker) checkBinary(expr *ast.BinaryExpr) Type {
	var left, right Type
	_, leftIsArrayLiteral := expr.Left.(*ast.ArrayLiteralExpr)
	_, rightIsArrayLiteral := expr.Right.(*ast.ArrayLiteralExpr)
	comparison := expr.Operator == "==" || expr.Operator == "===" || expr.Operator == "!=" || expr.Operator == "!=="
	if comparison && leftIsArrayLiteral && !rightIsArrayLiteral {
		right = c.singleValue(c.checkExpression(expr.Right), expr.Right.GetSpan())
		left = c.singleValue(c.checkExpressionExpected(expr.Left, right), expr.Left.GetSpan())
	} else {
		left = c.singleValue(c.checkExpression(expr.Left), expr.Left.GetSpan())
		if comparison && rightIsArrayLiteral {
			right = c.singleValue(c.checkExpressionExpected(expr.Right, left), expr.Right.GetSpan())
		} else {
			right = c.singleValue(c.checkExpression(expr.Right), expr.Right.GetSpan())
		}
	}
	return c.checkBinaryOperands(expr, left, right)
}

func (c *Checker) checkBinaryOperands(expr *ast.BinaryExpr, left, right Type) Type {
	if c.hasDeferredShift(expr.Left) || c.hasDeferredShift(expr.Right) {
		return c.checkGoBinary(expr, left, right)
	}
	if scalarBinaryOperation(expr.Operator, left, right) {
		return c.checkGoBinary(expr, left, right)
	}
	if isComplexType(left) || isComplexType(right) || isUntypedGoNumeric(left) || isUntypedGoNumeric(right) {
		return c.checkGoBinary(expr, left, right)
	}
	switch expr.Operator {
	case "+", "-", "*", "/", "%":
		if expr.Operator == "+" && left.IsAddable() && right.IsAddable() && sameType(left, right) && (!left.IsNumeric() || !right.IsNumeric()) {
			return left
		}
		if !left.IsNumeric() || !right.IsNumeric() {
			if left.Kind != Invalid && right.Kind != Invalid {
				c.report(expr.Span, fmt.Sprintf("operator %s requires numeric operands", expr.Operator))
			}
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if expr.Operator == "%" && (!left.IsInteger() || !right.IsInteger()) {
			c.report(expr.Span, "operator % requires integer operands")
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if (expr.Operator == "/" || expr.Operator == "%") && left.IsInteger() && right.IsInteger() {
			if divisor, known := c.declarationIntegerConstant(expr.Right); known && divisor.Sign() == 0 {
				c.report(expr.Right.GetSpan(), fmt.Sprintf("operator %s integer divisor cannot be zero", expr.Operator))
				return Type{Kind: Invalid, Name: "<invalid>"}
			}
		}
		if !sameType(left, right) {
			c.report(expr.Span, fmt.Sprintf("operator %s cannot mix %s and %s without an explicit conversion", expr.Operator, left.Name, right.Name))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if !c.checkBinaryUntypedIntegerOperand(expr, left, right) {
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if left.Kind == UntypedInt {
			return right
		}
		return left
	case "&", "|", "^", "&^":
		if !left.IsInteger() || !right.IsInteger() {
			if left.Kind != Invalid && right.Kind != Invalid {
				c.report(expr.Span, fmt.Sprintf("operator %s requires integer operands", expr.Operator))
			}
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if !sameType(left, right) {
			c.report(expr.Span, fmt.Sprintf("operator %s cannot mix %s and %s without an explicit conversion", expr.Operator, left.Name, right.Name))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if !c.checkBinaryUntypedIntegerOperand(expr, left, right) {
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if left.Kind == UntypedInt {
			return right
		}
		return left
	case "<<", ">>":
		if !left.IsInteger() || !right.IsInteger() {
			if left.Kind != Invalid && right.Kind != Invalid {
				c.report(expr.Span, fmt.Sprintf("operator %s requires integer operands", expr.Operator))
			}
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if amount, known := c.declarationIntegerConstant(expr.Right); known && amount.Sign() < 0 {
			c.report(expr.Right.GetSpan(), fmt.Sprintf("operator %s shift amount cannot be negative", expr.Operator))
			return Type{Kind: Invalid, Name: "<invalid>"}
		} else if known && initializerEmitsConstant(expr.Left) && (!amount.IsUint64() || amount.Uint64() > maximumGoConstantShift) {
			c.report(expr.Right.GetSpan(), fmt.Sprintf("operator %s constant shift amount exceeds the Go implementation limit of %d", expr.Operator, maximumGoConstantShift))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		return left
	case "<", "<=", ">", ">=":
		if !left.IsOrdered() || !right.IsOrdered() || !sameType(left, right) {
			if left.Kind != Invalid && right.Kind != Invalid {
				c.report(expr.Span, fmt.Sprintf("operator %s requires operands of the same ordered type", expr.Operator))
			}
		} else {
			c.checkComparisonIntegerConstants(expr, left, right)
		}
		return untypedBoolean()
	case "==", "===", "!=", "!==":
		if left.Kind == Nil && right.Kind == Nil {
			c.report(expr.Span, "cannot compare nil with nil without a concrete nilable type")
		} else if left.Kind == Null && right.Kind == Null {
			c.report(expr.Span, "cannot compare null with null without a concrete nullable type")
		} else if !sameType(left, right) && left.Kind != Invalid && right.Kind != Invalid {
			c.report(expr.Span, fmt.Sprintf("cannot compare %s and %s", left.String(), right.String()))
		} else if left.Kind != Nil && right.Kind != Nil && left.Kind != Null && right.Kind != Null && (!left.IsComparable() || !right.IsComparable()) {
			c.report(expr.Span, fmt.Sprintf("type %s is not comparable", left.String()))
		} else {
			c.checkComparisonIntegerConstants(expr, left, right)
		}
		return untypedBoolean()
	case "&&", "||":
		if (!left.IsBoolean() || !right.IsBoolean()) && left.Kind != Invalid && right.Kind != Invalid {
			c.report(expr.Span, fmt.Sprintf("operator %s requires boolean operands", expr.Operator))
		}
		return builtins["boolean"]
	}
	return Type{Kind: Invalid, Name: "<invalid>"}
}

func (c *Checker) checkBinaryUntypedIntegerOperand(expr *ast.BinaryExpr, left, right Type) bool {
	if (left.Kind == UntypedInt) == (right.Kind == UntypedInt) {
		return true
	}
	if left.Kind == UntypedInt {
		return c.checkUntypedIntegerOperand(expr.Left, right)
	}
	return c.checkUntypedIntegerOperand(expr.Right, left)
}

func (c *Checker) checkUntypedIntegerOperand(expr ast.Expression, target Type) bool {
	if target.Kind != TypeParameter && target.IsInteger() {
		if value, known := c.declarationIntegerConstant(expr); known && !c.integerConstantFitsFixedType(value, target) {
			c.report(expr.GetSpan(), fmt.Sprintf("integer constant %s cannot be represented as %s", value.String(), target.String()))
			return false
		}
		return true
	}
	return c.checkNumericMaterialization(expr, target)
}

// Assignability of the operand types does not prove that the particular
// untyped constant fits. A comparison uses the peer's type as its context.
// Two untyped operands can be compared at constant precision.
func (c *Checker) checkComparisonIntegerConstants(expr *ast.BinaryExpr, left, right Type) {
	if left.Kind == UntypedInt && right.Kind != UntypedInt {
		c.checkNumericMaterialization(expr.Left, right)
	}
	if right.Kind == UntypedInt && left.Kind != UntypedInt {
		c.checkNumericMaterialization(expr.Right, left)
	}
}
