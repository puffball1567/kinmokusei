package sema

import (
	"fmt"
	goast "go/ast"
	"go/constant"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

func (c *Checker) checkGoTypeAssertion(expr *ast.GoTypeAssertionExpr) Type {
	value := c.singleValue(c.checkExpression(expr.Value), expr.Value.GetSpan())
	return c.checkTypeAssertion(expr, value, expr.Value.GetSpan())
}

func (c *Checker) checkTypeAssertion(expr *ast.GoTypeAssertionExpr, value Type, valueSpan source.Span) Type {
	expr.NonNull = false
	expr.ClassDowncast = false
	expr.SourceClass = ""
	expr.NativeContractArguments = nil
	expr.Type.NonNullKinds = 0
	asserted := c.resolveType(expr.Type)
	if value.Kind == Invalid || asserted.Kind == Invalid {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if expr.Checked && !expr.CheckedResultHandled && !c.zeroValueSafe(asserted) {
		c.report(expr.Span, "checked assertion values without a safe zero require destructuring into [value, ok]; verify ok before using value")
	}
	source := baseOfNullable(value)
	if source.Kind == Class {
		if asserted.Kind != Class {
			c.report(expr.Span, fmt.Sprintf("class downcast requires class source and target types, got %s and %s", value.String(), asserted.String()))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if source.Name == asserted.Name {
			c.report(expr.Span, fmt.Sprintf("%s already has class type %s; no downcast is needed", value.String(), asserted.String()))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		ancestor, downcast := c.classAncestorType(asserted, source.Name)
		if !downcast || !exactType(source, ancestor) {
			upcastAncestor, upcast := c.classAncestorType(source, asserted.Name)
			if upcast && exactType(asserted, upcastAncestor) {
				c.report(expr.Span, fmt.Sprintf("%s to %s is an upcast; use ordinary assignment or argument passing", source.String(), asserted.String()))
			} else {
				c.report(expr.Span, fmt.Sprintf("classes %s and %s are not in the same inheritance chain", source.String(), asserted.String()))
			}
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		expr.ClassDowncast = true
		expr.NativeContractArguments = nativeContracts(asserted.TypeArguments)
		expr.SourceClass = source.Name
		if !expr.Checked {
			return asserted
		}
		return Type{Kind: MultiValue, Name: "checked class downcast", Results: []Type{asserted, builtins["boolean"]}}
	}
	contract := goTypeAssertionInterface(source)
	if contract == nil {
		c.report(valueSpan, fmt.Sprintf("type assertion requires a Go interface value, got %s", value.String()))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if c.containsVerifiedText(asserted, nil) {
		c.report(expr.Type.Span, "Go type assertions cannot establish a UTF-8 string contract; assert bstring/raw storage and validate it explicitly")
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	assertedGoType, ok := goTypeOf(asserted)
	assertedInterface := underlyingGoInterface(assertedGoType)
	if !ok || asserted.Kind != TypeParameter && assertedInterface != nil && !assertedInterface.IsMethodSet() {
		c.report(expr.Type.Span, fmt.Sprintf("asserted type %s cannot be represented as a Go type", asserted.String()))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if !gotypes.AssertableTo(contract, assertedGoType) && !c.nativeStructSatisfiesGoInterface(source, asserted) {
		c.report(expr.Span, fmt.Sprintf("Go interface %s cannot contain asserted type %s", value.String(), asserted.String()))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if c.requiresNativeNonNull(asserted, nil) {
		if !isNilable(asserted) {
			c.report(expr.Type.Span, fmt.Sprintf("cannot establish the non-null contract of assertion target %s; use a concrete target instead of a constraint mixing nil-capable and value types", asserted.String()))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		expr.NonNull = true
		expr.Type.NonNullKinds = c.boundaryTypeRef(asserted, expr.Span).NonNullKinds
	}
	if !expr.Checked {
		return asserted
	}
	if expr.CheckedResultHandled {
		return checkedPresenceResult("checked type assertion", asserted)
	}
	return Type{Kind: MultiValue, Name: "checked type assertion", Results: []Type{asserted, builtins["boolean"]}}
}

func goTypeAssertionInterface(value Type) *gotypes.Interface {
	if value.Kind != TypeParameter {
		if contract := underlyingGoInterface(value.GoType); contract != nil && contract.IsMethodSet() {
			return contract
		}
	}
	return nil
}

func (c *Checker) checkGoConversion(expr *ast.CallExpr, target Type) Type {
	if c.rejectGoConstraintValueType(target, expr.Callee.GetSpan()) {
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	converted, err := kinmokuseiTypeFromGo(target.GoType)
	if err != nil {
		c.report(expr.Callee.GetSpan(), fmt.Sprintf("Go type %s cannot be used in a conversion: %v", target.String(), err))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if expr.Expanded {
		c.report(expr.Span, "spread arguments cannot be used in Go type conversions")
	}
	converted.GoQualifier = target.GoQualifier
	if len(expr.Arguments) != 1 {
		c.report(expr.Span, fmt.Sprintf("conversion to %s expects 1 argument, got %d", target.String(), len(expr.Arguments)))
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return converted
	}
	value := c.singleValue(c.checkExpression(expr.Arguments[0]), expr.Arguments[0].GetSpan())
	if result, text := c.checkTextConversion(expr, converted, value); text {
		return result
	}
	if underlyingGoInterface(converted.GoType) != nil && c.textEscapesThroughGoInterface(value) {
		c.report(expr.Span, "Go interface conversion would erase a verified UTF-8 text storage contract; use bstring storage at the Go boundary")
	}
	if c.nativeStructSatisfiesGoInterface(converted, value) {
		return converted
	}
	valueGo, valueOK := goTypeOf(value)
	if isComplexType(converted) || isComplexType(value) || isUntypedGoNumeric(value) || c.hasDeferredShift(expr.Arguments[0]) {
		return c.checkComplexConversion(expr, converted, value)
	}
	if target.GoType == nil || !valueOK || !gotypes.ConvertibleTo(valueGo, target.GoType) || !c.conversionPreservesSourceContract(converted, value) {
		c.report(expr.Arguments[0].GetSpan(), fmt.Sprintf("cannot convert %s to %s", value.String(), target.String()))
	}
	return converted
}

func (c *Checker) checkNativeTypeConversion(expr *ast.CallExpr, target Type) Type {
	if expr.Expanded {
		c.report(expr.Span, "spread arguments cannot be used in type conversions")
	}
	if len(expr.Arguments) != 1 {
		c.report(expr.Span, fmt.Sprintf("conversion to %s expects 1 argument, got %d", target.String(), len(expr.Arguments)))
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return target
	}
	if target.Kind == Invalid || c.rejectGoConstraintValueType(target, expr.Callee.GetSpan()) {
		c.checkExpression(expr.Arguments[0])
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	value := c.singleValue(c.checkExpression(expr.Arguments[0]), expr.Arguments[0].GetSpan())
	if result, text := c.checkTextConversion(expr, target, value); text {
		return result
	}
	if target.Kind != TypeParameter && !isSourceAnonymousInterface(target) && underlyingGoInterface(target.GoType) != nil && c.textEscapesThroughGoInterface(value) {
		c.report(expr.Span, "Go interface conversion would erase a verified UTF-8 text storage contract; use bstring storage at the Go boundary")
	}
	if c.nativeStructSatisfiesGoInterface(target, value) {
		return target
	}
	targetGo, targetOK := goTypeOf(target)
	if isComplexType(target) || isComplexType(value) || isUntypedGoNumeric(value) || c.hasDeferredShift(expr.Arguments[0]) {
		return c.checkComplexConversion(expr, target, value)
	}
	valueGo, valueOK := goTypeOf(value)
	if !valueOK && unnamedStorageCollection(value) && c.nativeDefinedSymbol(target) != nil {
		valueGo, valueOK = c.goTypeForNativeStorage(value)
	}
	if target.Kind == TypeParameter && value.Kind == Nil {
		valueGo, valueOK = gotypes.Typ[gotypes.UntypedNil], true
	}
	convertible := targetOK && valueOK && gotypes.ConvertibleTo(valueGo, targetGo) && c.conversionPreservesSourceContract(target, value)
	mask, ambiguous := c.mixedNonNullKinds(target)
	if convertible && c.requiresNativeNonNull(target, nil) && (isNilable(target) || mask != 0 || ambiguous) {
		expr.NonNullConversion = true
		ref := c.boundaryTypeRef(target, expr.Span)
		expr.ConversionType = &ref
	}
	if !convertible {
		c.report(expr.Arguments[0].GetSpan(), fmt.Sprintf("cannot convert %s to %s", value.String(), target.String()))
	} else if target.IsNumeric() {
		if integer, known := c.resolvedIntegerConstantValue(expr.Arguments[0]); known && !c.integerConstantFitsFixedType(integer, target) {
			c.report(expr.Arguments[0].GetSpan(), fmt.Sprintf("integer constant %s cannot be represented as %s", integer.String(), target.String()))
		}
	}
	if target.Kind == TypeParameter && convertible && value.Kind != TypeParameter {
		if integer, known := c.resolvedIntegerConstantValue(expr.Arguments[0]); known {
			// ConvertibleTo checks type sets, but not the particular constant's
			// representability. Apply Go's constant rules to every possible
			// type argument using the selected target's integer width.
			pkg := gotypes.NewPackage("kinmokusei.synthetic/conversion", "conversion")
			pkg.Scope().Insert(gotypes.NewTypeName(0, pkg, "Target", targetGo))
			pkg.Scope().Insert(gotypes.NewConst(0, pkg, "value", valueGo, constant.Make(integer)))
			pkg.MarkComplete()
			call := &goast.CallExpr{Fun: goast.NewIdent("Target"), Args: []goast.Expr{goast.NewIdent("value")}}
			if _, err := c.evalNumericGo(pkg, call); err != nil {
				c.report(expr.Arguments[0].GetSpan(), fmt.Sprintf("integer constant %s cannot be converted to every type in %s's type set", integer.String(), target.String()))
			}
		}
	}
	return target
}
