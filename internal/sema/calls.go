package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func (c *Checker) checkCall(expr *ast.CallExpr) Type {
	expr.StaticCallee = false
	expr.CallbackResult = nil
	expr.GoEmptyCollections = nil
	expr.NonNullConversion = false
	// Re-resolve direct callee identity on each flow-analysis pass. Contracts
	// are not callable types and never follow mutable/unknown function values.
	delete(c.callArgumentBorrows, expr.Callee)
	defer func() {
		if !expr.Conversion && expr.Builtin == ast.NotBuiltinCall {
			c.recordMemberWrite(expr.Span)
			c.invalidateAllMemberFacts(expr.Span, "a call with unknown mutation effects")
		}
	}()
	name, ok := expr.Callee.(*ast.IdentifierExpr)
	if ok {
		if name.Name == "new" {
			return c.checkNewValue(expr)
		}
		if _, shadowed := c.lookupValue(name.Name, name.Span); !shadowed {
			if parameter, exists := c.lookupTypeParameter(name.Name); exists {
				expr.Conversion = true
				ref := ast.TypeRef{Name: name.Name, NameSpan: name.Span, Span: name.Span, TypeParameter: true}
				expr.ConversionType = &ref
				if len(expr.TypeArguments) != 0 {
					c.report(expr.Span, "type parameter conversions do not accept type arguments")
				}
				return c.checkNativeTypeConversion(expr, parameter)
			}
		}
		if name.Name == "super" {
			return c.checkSuperConstructorCall(expr)
		}
		switch name.Name {
		case "goChannel":
			return c.checkGoChannelMake(expr)
		case "closeGoChannel":
			return c.checkGoChannelClose(expr)
		}
		if !c.hasCallBinding(name.Name, name.Span) {
			for _, definition := range ast.ObservationBuiltins() {
				if name.Name == definition.Name {
					return c.checkObservationBuiltin(expr, definition)
				}
			}
			switch name.Name {
			case "jsonSnapshot":
				return c.checkJSONSnapshotBuiltin(expr)
			case "decoratorValue":
				return c.checkDecoratorValueBuiltin(expr, false)
			case "decoratorValueAs":
				return c.checkDecoratorValueBuiltin(expr, true)
			case "ok":
				return c.checkResultConstructor(expr, true)
			case "fail":
				return c.checkResultConstructor(expr, false)
			case "len":
				return c.checkCollectionLen(expr)
			case "cap":
				return c.checkCollectionCap(expr)
			case "append":
				return c.checkCollectionAppend(expr)
			case "copy":
				return c.checkCollectionCopy(expr)
			case "delete":
				return c.checkCollectionDelete(expr)
			case "clear":
				return c.checkCollectionClear(expr)
			case "min", "max":
				return c.checkOrderedBuiltin(expr, name.Name)
			case "complex", "real", "imag":
				return c.checkComplexBuiltin(expr, name.Name)
			case "makeSlice":
				return c.checkMakeSlice(expr)
			case "make":
				return c.checkMakeCollection(expr)
			case "makeMap":
				return c.checkMakeMap(expr)
			case "copyArray":
				return c.checkSliceToArray(expr, false)
			case "viewArray":
				return c.checkSliceToArray(expr, true)
			}
		}
	}
	if result, unsafeBuiltin := c.checkUnsafeBuiltinCall(expr); unsafeBuiltin {
		return result
	}
	if ok {
		if _, shadowed := c.lookupValue(name.Name, name.Span); !shadowed {
			if named, exists := c.nativeTypes[name.Name]; exists && c.isTopLevelAllowed(name.Span, name.Name) {
				name.ResolvedDeclaration = named.declaration.NameSpan
				expr.Conversion = true
				targetRef := ast.TypeRef{Name: name.Name, NameSpan: name.Span, GenericArguments: expr.TypeArguments, Span: expr.Span}
				if named.declaration.Alias && len(named.typeParameters) != 0 && len(expr.TypeArguments) == len(named.typeParameters) {
					expanded := instantiateGenericAliasTypeRef(targetRef, named.declaration)
					expr.ConversionType = &expanded
				}
				return c.checkNativeTypeConversion(expr, c.resolveNativeDefinedType(targetRef, named, false))
			}
			if structure, exists := c.structs[name.Name]; exists && c.isTopLevelAllowed(name.Span, name.Name) {
				name.ResolvedDeclaration = structure.declarationSpan
				expr.Conversion = true
				targetRef := ast.TypeRef{Name: name.Name, NameSpan: name.Span, GenericArguments: expr.TypeArguments, Span: expr.Span}
				return c.checkNativeTypeConversion(expr, c.resolveNativeStructType(targetRef, structure))
			}
		}
		if target, isConversion := LookupType(name.Name); isConversion && target.Kind != Void {
			expr.Conversion = true
			if expr.Expanded {
				c.report(expr.Span, "spread arguments cannot be used in type conversions")
			}
			if len(expr.Arguments) != 1 {
				c.report(expr.Span, fmt.Sprintf("conversion to %s expects 1 argument, got %d", name.Name, len(expr.Arguments)))
				return target
			}
			value := c.checkExpression(expr.Arguments[0])
			if result, text := c.checkTextConversion(expr, target, value); text {
				return result
			}
			if isComplexType(target) || isComplexType(value) || isUntypedGoNumeric(value) || c.hasDeferredShift(expr.Arguments[0]) {
				return c.checkComplexConversion(expr, target, value)
			}
			targetGo, targetRepresentable := goTypeOf(target)
			valueGo, valueRepresentable := goTypeOf(value)
			convertible := targetRepresentable && valueRepresentable && value.Kind != Nullable && gotypes.ConvertibleTo(valueGo, targetGo)
			if !convertible {
				c.report(expr.Span, fmt.Sprintf("cannot convert %s to %s", value.String(), target.String()))
			} else if target.IsNumeric() {
				integer, known := c.resolvedIntegerConstantValue(expr.Arguments[0])
				if known && !c.integerConstantFitsFixedType(integer, target) {
					c.report(expr.Arguments[0].GetSpan(), fmt.Sprintf("integer constant %s cannot be represented as %s", integer.String(), target.String()))
				}
			}
			return target
		}
	}
	var callable Type
	var callableName string
	if ok {
		// Use the same lexical binding precedence as an ordinary identifier.
		// A bound method or callback may shadow a top-level function.
		if symbol, exists := c.lookupSymbol(name.Name, name.Span); exists {
			name.ResolvedDeclaration = symbol.declarationSpan
			callable = symbol.typeInfo
			c.checkReferenceRead(name, callable)
			callableName = fmt.Sprintf("value %q", name.Name)
		} else if fn, exists := c.functions[name.Name]; exists && c.isTopLevelAllowed(name.Span, name.Name) {
			expr.StaticCallee = true
			c.recordGlobalDependency(name.Name)
			name.ResolvedDeclaration = fn.declarationSpan
			callable = callableTypeForFunction(fn)
			if fn.borrowsArguments {
				c.recordEmbeddedCallBorrow(name, callable)
			}
			callableName = fmt.Sprintf("function %q", name.Name)
		} else if imported, exists := c.lookupNamedGoImport(name.Name, name.Span); exists {
			_, expr.StaticCallee = imported.pack.packageInfo.Scope().Lookup(imported.name).(*gotypes.Func)
			callable = c.checkNamedGoIdentifier(name, imported)
			callableName = fmt.Sprintf("Go member %q", name.Name)
		} else {
			c.report(name.Span, fmt.Sprintf("undefined function %q", name.Name))
		}
	} else {
		previousCallee := c.directCallCallee
		c.directCallCallee = expr.Callee
		callable = c.checkExpression(expr.Callee)
		if member, ok := expr.Callee.(*ast.MemberExpr); ok && member.Go {
			if object, ok := member.Object.(*ast.IdentifierExpr); ok {
				if pack := c.lookupGoPackage(member.Span.Path, object.Name); pack != nil {
					_, expr.StaticCallee = pack.packageInfo.Scope().Lookup(member.Name).(*gotypes.Func)
				}
			}
		}
		c.directCallCallee = previousCallee
		callableName = "expression"
	}
	if callable.Kind == Invalid {
		for _, arg := range expr.Arguments {
			c.checkExpression(arg)
		}
		return callable
	}
	if callable.Kind == GoTypeName {
		expr.Conversion = true
		return c.checkGoConversion(expr, callable)
	}
	if callable.Kind == Nullable {
		c.report(expr.Callee.GetSpan(), fmt.Sprintf("nullable callable %s must be checked against null before calling", callable.String()))
		if callable.Element == nil {
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		callable = *callable.Element
	}
	callable = c.callableType(callable)
	if callable.Kind == TypeParameter {
		if signature, valid := c.constrainedCallableType(callable); valid {
			callable = signature
		} else {
			c.report(expr.Callee.GetSpan(), "calling a type parameter requires a common function signature and matching source contracts")
			for _, argument := range expr.Arguments {
				c.checkExpression(argument)
			}
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
	}
	if callable.Kind != Function || callable.Result == nil {
		c.report(expr.Callee.GetSpan(), fmt.Sprintf("%s is not callable", callableName))
		for _, arg := range expr.Arguments {
			c.checkExpression(arg)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if callable.Generic {
		c.recordCallSignature(expr, callable)
		if len(callable.TypeParameters) != 0 {
			return c.checkNativeGenericCall(expr, callableName, callable)
		}
		return c.checkImportedGenericCall(expr, callableName, callable)
	}
	if len(expr.TypeArguments) != 0 {
		c.report(expr.Callee.GetSpan(), fmt.Sprintf("%s is not a generic Go function and cannot receive explicit type arguments", callableName))
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	// Capture metadata depends on which callback arguments keep the call's
	// type context. Record it after the non-generic call's arguments check.
	defer c.recordCallSignature(expr, callable)
	var signature *gotypes.Signature
	if callable.GoType != nil {
		signature, _ = callable.GoType.Underlying().(*gotypes.Signature)
	}
	checkArgument := func(i int, expected Type) Type {
		if actual, ok := inferEmptyGoCollectionArgument(expr, signature, i, expected); ok {
			return actual
		}
		context := goCallbackContext{index: i, signature: signature}
		return c.checkCallArgumentExpected(expr, i, expected, &context)
	}
	// Go permits a multi-result call as the sole, unspread argument. Check
	// that expression once, then reuse its type on the ordinary scalar path.
	var checkedArgument *Type
	if !expr.Expanded && len(expr.Arguments) == 1 {
		if _, call := expr.Arguments[0].(*ast.CallExpr); call {
			actual := c.checkExpression(expr.Arguments[0])
			if actual.Kind == MultiValue {
				c.checkMultipleCallArguments(expr, callableName, callable, actual)
				return *callable.Result
			}
			checkedArgument = &actual
		}
	}
	if expr.Expanded {
		if !callable.Variadic || len(callable.Parameters) == 0 {
			c.report(expr.Span, fmt.Sprintf("%s is not variadic and cannot receive a spread argument", callableName))
			for _, argument := range expr.Arguments {
				c.checkExpression(argument)
			}
			return *callable.Result
		}
		expectedArguments := len(callable.Parameters)
		if len(expr.Arguments) != expectedArguments {
			c.report(expr.Span, fmt.Sprintf("spread call to %s expects %d arguments (%d fixed and one slice), got %d", callableName, expectedArguments, expectedArguments-1, len(expr.Arguments)))
		}
		fixedArguments := len(callable.Parameters) - 1
		for i, argument := range expr.Arguments {
			if i == len(expr.Arguments)-1 {
				element := callable.Parameters[len(callable.Parameters)-1]
				expected := Type{Kind: Array, Name: "array", Element: &element}
				actual := checkArgument(i, expected)
				c.requireAssignable(expected, actual, argument.GetSpan())
				continue
			}
			if i < fixedArguments {
				expected := callable.Parameters[i]
				actual := checkArgument(i, expected)
				c.requireAssignable(expected, actual, argument.GetSpan())
			} else {
				expected := callable.Parameters[len(callable.Parameters)-1]
				actual := checkArgument(i, expected)
				c.requireAssignable(expected, actual, argument.GetSpan())
			}
		}
		return *callable.Result
	}
	minimumArguments := len(callable.Parameters)
	if callable.Variadic {
		minimumArguments--
	}
	if len(expr.Arguments) < minimumArguments || (!callable.Variadic && len(expr.Arguments) != len(callable.Parameters)) {
		if callable.Variadic {
			c.report(expr.Span, fmt.Sprintf("%s expects at least %d arguments, got %d", callableName, minimumArguments, len(expr.Arguments)))
		} else {
			c.report(expr.Span, fmt.Sprintf("%s expects %d arguments, got %d", callableName, len(callable.Parameters), len(expr.Arguments)))
		}
	}
	for i, arg := range expr.Arguments {
		parameterIndex := i
		if callable.Variadic && parameterIndex >= len(callable.Parameters)-1 {
			parameterIndex = len(callable.Parameters) - 1
		}
		if parameterIndex >= 0 && parameterIndex < len(callable.Parameters) {
			expected := callable.Parameters[parameterIndex]
			var actual Type
			if checkedArgument != nil {
				actual = *checkedArgument
				if actual.Kind == UntypedInt && expected.IsInteger() {
					if value, known := c.resolvedIntegerConstantValue(arg); known && !c.integerConstantFitsFixedType(value, expected) {
						c.report(arg.GetSpan(), fmt.Sprintf("integer constant %s cannot be represented as %s", value.String(), expected.String()))
					}
				}
				c.checkNumericMaterialization(arg, expected)
				c.applyClassUpcast(&expr.Arguments[i], expected, actual)
			} else {
				actual = checkArgument(i, expected)
			}
			if !c.borrowedCallArgumentAssignable(expr, i, expected, actual) {
				c.requireAssignable(expected, actual, arg.GetSpan())
			}
		} else if checkedArgument == nil {
			c.checkExpression(arg)
		}
	}
	return *callable.Result
}

func (c *Checker) checkSuperConstructorCall(expr *ast.CallExpr) Type {
	class := c.classes[c.currentClass]
	if !c.inConstructor || class == nil || class.base == "" {
		c.report(expr.Span, "super(...) may only be called from a derived-class constructor")
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	base := c.classes[class.base]
	if base == nil {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	bindings := nativeClassBindings(base, class.baseType)
	parameters := make([]Type, len(base.constructor))
	for index, parameter := range base.constructor {
		parameters[index] = c.substituteNativeTypeParameters(parameter, bindings)
	}
	c.checkConstructorArguments(expr.Arguments, expr.Expanded, parameters, base.constructorVariadic, fmt.Sprintf("base constructor %q", class.base), expr.Span)
	expr.SuperConstructor = true
	expr.NativeContractArguments = nativeContracts(class.baseType.TypeArguments)
	expr.SuperBase = class.base
	return builtins["void"]
}

func (c *Checker) recordCallSignature(expr *ast.CallExpr, callable Type) {
	if callable.Kind != Function || callable.Result == nil {
		return
	}
	expr.GenericCall = expr.GenericCall || callable.Generic
	controlled := c.callControl != nil && c.callControl.Value == expr
	var literal ast.VariadicLiteral
	inferTaskCapture := false
	inferSpread := false
	if c.isTaskLaunch(expr) && c.taskLaunch.Inferred == nil && !expr.GenericCall &&
		callable.Result.Kind != Result && callable.Result.Kind != MultiValue {
		literal = privateGoVariadicLiteral(expr, callable)
		inferTaskCapture = literal != ast.NoVariadicLiteral || c.needsPrivateTaskShiftContext(expr, callable)
	} else if !expr.GenericCall && !c.isTaskLaunch(expr) && callable.Result.Kind != Result {
		literal = privateGoVariadicLiteral(expr, callable)
		inferSpread = literal != ast.NoVariadicLiteral
	}
	partial := inferTaskCapture || inferSpread
	if !controlled && !partial && expr.CapturesCallbackCallee() {
		result := *callable.Result
		if !typeNameableForEmission(result) {
			partial = true
		} else if !c.isTaskLaunch(expr) {
			c.prepareGoTypeForEmission(&result, expr.Span)
			ref := typeRefFromType(result, expr.Span)
			expr.CallbackResult = &ref
		}
	}
	if !callable.Generic {
		c.registerCallbackBindings(expr, partial)
	}
	if inferSpread {
		c.recordGoSpreadCall(expr, callable, literal, 0)
	}
	if inferTaskCapture {
		// Infer the callable first so the launch arguments retain its
		// private parameter types during eager evaluation.
		shape := taskCallShape(expr, len(callable.Parameters), callable.Variadic, callable.Result.Kind == Void)
		shape.VariadicLiteral = literal
		c.taskLaunch.Inferred = &shape
	}
	if c.isDeferredCall(expr) && expr.GoSpread == nil && !callable.Generic && !expr.DeferCaptureArguments {
		ref := typeRefFromType(callable, expr.Span)
		expr.DeferSignature = &ref
		for i, argument := range expr.Arguments {
			if !c.hasDeferredShift(argument) {
				continue
			}
			if expr.CaptureArgumentTypes == nil {
				expr.CaptureArgumentTypes = make([]ast.TypeRef, len(expr.Arguments))
			}
			parameter := genericArgumentParameter(callable, expr, i)
			expr.CaptureArgumentTypes[i] = typeRefFromType(parameter, expr.Span)
		}
	}
	if c.isTaskLaunch(expr) && !callable.Generic && c.taskLaunch.Inferred == nil {
		expr.CaptureArgumentTypes = make([]ast.TypeRef, len(expr.Arguments))
		for i, argument := range expr.Arguments {
			if index, ok := argument.(*ast.IndexExpr); ok && index.InferGoTypeArguments {
				continue
			}
			parameter := genericArgumentParameter(callable, expr, i)
			// Preserve a private argument through an inferred local. A typed
			// capture would have to spell a name outside its Go package.
			if parameter.Kind != Invalid && typeNameableForEmission(parameter) {
				c.prepareGoTypeForEmission(&parameter, expr.Span)
				expr.CaptureArgumentTypes[i] = typeRefFromType(parameter, expr.Span)
			}
		}
	}
	signature := &ast.CallableSignature{
		ParameterNames: make([]string, len(callable.Parameters)),
		ParameterTypes: make([]string, len(callable.Parameters)),
		Result:         callable.Result.String(),
		Variadic:       callable.Variadic,
	}
	for index, parameter := range callable.Parameters {
		signature.ParameterTypes[index] = parameter.String()
		if index < len(callable.ParameterNames) {
			signature.ParameterNames[index] = callable.ParameterNames[index]
		}
	}
	if goSignature, ok := callable.GoType.(*gotypes.Signature); ok {
		for index := 0; index < goSignature.Params().Len() && index < len(signature.ParameterNames); index++ {
			signature.ParameterNames[index] = goSignature.Params().At(index).Name()
		}
	}
	expr.Signature = signature
}
