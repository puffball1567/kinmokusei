package sema

import (
	"fmt"
	gotoken "go/token"
	gotypes "go/types"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func (c *Checker) checkNativeGenericCall(expr *ast.CallExpr, callableName string, callable Type) Type {
	if expr.Expanded && !callable.Variadic {
		c.report(expr.Span, fmt.Sprintf("%s is not variadic and cannot receive a spread argument", callableName))
	}
	if len(expr.TypeArguments) > len(callable.TypeParameters) {
		c.report(expr.Span, fmt.Sprintf("%s has %d type parameters, got %d explicit type arguments", callableName, len(callable.TypeParameters), len(expr.TypeArguments)))
	}
	// Only the callee's own parameters are inference variables; captured
	// receiver/caller parameters remain fixed.
	bindings := c.nativeFunctionTypeBindings(callable, expr.TypeArguments)
	actualTypes := c.checkGenericCallbackArguments(expr, callable, bindings, nil)
	if len(actualTypes) == 1 && actualTypes[0].Kind == MultiValue {
		return c.checkNativeGenericMultipleCall(expr, callableName, callable, bindings, actualTypes[0])
	}
	numericArguments := c.genericNumericArguments(expr.Arguments, actualTypes)
	deferredNumeric := map[gotypes.Type]int{}
	minimumArguments := len(callable.Parameters)
	if callable.Variadic {
		minimumArguments--
	}
	if expr.Expanded && callable.Variadic && len(expr.Arguments) != len(callable.Parameters) {
		c.report(expr.Span, fmt.Sprintf("spread call to %s expects %d arguments (%d fixed and one slice), got %d", callableName, len(callable.Parameters), minimumArguments, len(expr.Arguments)))
	} else if !expr.Expanded && (len(expr.Arguments) < minimumArguments || (!callable.Variadic && len(expr.Arguments) != len(callable.Parameters))) {
		if callable.Variadic {
			c.report(expr.Span, fmt.Sprintf("%s expects at least %d arguments, got %d", callableName, minimumArguments, len(expr.Arguments)))
		} else {
			c.report(expr.Span, fmt.Sprintf("%s expects %d arguments, got %d", callableName, len(callable.Parameters), len(expr.Arguments)))
		}
	}
	for index := range actualTypes {
		parameterIndex := index
		if callable.Variadic && parameterIndex >= len(callable.Parameters)-1 {
			parameterIndex = len(callable.Parameters) - 1
		}
		if parameterIndex < 0 || parameterIndex >= len(callable.Parameters) {
			continue
		}
		expected := callable.Parameters[parameterIndex]
		if expr.Expanded && callable.Variadic && index == len(actualTypes)-1 {
			element := expected
			expected = Type{Kind: Array, Name: "array", Element: &element}
		}
		if rank := untypedNumericRank(numericArguments[index]); rank != 0 && expected.Kind == TypeParameter {
			if _, inferable := bindings[expected.GoType]; inferable {
				previous, exists := deferredNumeric[expected.GoType]
				if !exists || rank > untypedNumericRank(numericArguments[previous]) {
					deferredNumeric[expected.GoType] = index
				}
				continue
			}
		}
		if err := c.inferNativeTypeArguments(expected, actualTypes[index], bindings); err != nil {
			c.report(expr.Arguments[index].GetSpan(), fmt.Sprintf("cannot infer type arguments for %s from argument %d: %v", callableName, index+1, err))
		}
	}
	c.inferNativeConstraintArguments(callable.TypeParameters, bindings)
	// Typed arguments and their constraints take precedence over constants,
	// regardless of source argument order. Only then choose a default kind.
	for parameter, index := range deferredNumeric {
		if bindings[parameter].Kind == Invalid {
			bindings[parameter] = defaultLiteralType(actualTypes[index])
		}
	}
	c.inferNativeConstraintArguments(callable.TypeParameters, bindings)
	missing := make([]string, 0, len(callable.TypeParameters))
	for _, parameter := range callable.TypeParameters {
		if bindings[parameter.GoType].Kind == Invalid {
			missing = append(missing, parameter.Name)
		}
	}
	if len(missing) != 0 {
		c.report(expr.Span, fmt.Sprintf("cannot infer type argument%s %s for %s; provide explicit type arguments", pluralSuffix(len(missing)), strings.Join(missing, ", "), callableName))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	arguments := make([]Type, len(callable.TypeParameters))
	for index, parameter := range callable.TypeParameters {
		arguments[index] = bindings[parameter.GoType]
	}
	if !c.validateNativeTypeArguments(callable.TypeParameters, arguments, expr.TypeArguments, expr.Span, callableName) {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	expr.NativeContractArguments = nativeContracts(arguments)
	if len(expr.TypeArguments) < len(arguments) {
		dependentIntersection := c.hasDeferredIntersection(callable.TypeParameters)
		needsTypeArguments := dependentIntersection
		for _, parameter := range callable.Parameters {
			needsTypeArguments = needsTypeArguments || containsNativeInterface(parameter)
		}
		if needsTypeArguments && !c.recordNativeCallTypeArguments(expr, arguments, dependentIntersection) {
			return Type{Kind: Invalid}
		}
	}
	parameters := make([]Type, len(callable.Parameters))
	for index, parameter := range callable.Parameters {
		parameters[index] = c.substituteNativeTypeParameters(parameter, bindings)
	}
	result := c.substituteNativeTypeParameters(*callable.Result, bindings)
	instantiated := Type{Kind: Function, Name: "function", Parameters: parameters, Variadic: callable.Variadic, Result: &result}
	c.prepareGenericMethodExpressionCall(expr, instantiated, arguments)
	c.recordCallSignature(expr, instantiated)
	for index := range actualTypes {
		parameterIndex := index
		if instantiated.Variadic && parameterIndex >= len(parameters)-1 {
			parameterIndex = len(parameters) - 1
		}
		if parameterIndex < 0 || parameterIndex >= len(parameters) {
			continue
		}
		expected := parameters[parameterIndex]
		if expr.Expanded && instantiated.Variadic && index == len(actualTypes)-1 {
			element := expected
			expected = Type{Kind: Array, Name: "array", Element: &element}
		}
		if info := numericArguments[index]; info.Value != nil {
			if target, ok := goTypeOf(expected); ok {
				if err := c.checkNumericConstantAssignment(info, target); err != nil {
					c.report(expr.Arguments[index].GetSpan(), err.Error())
				}
			}
		}
		c.requireAssignable(expected, actualTypes[index], expr.Arguments[index].GetSpan())
		if c.hasDeferredShift(expr.Arguments[index]) {
			c.checkNumericMaterialization(expr.Arguments[index], expected)
		}
		c.applyClassUpcast(&expr.Arguments[index], expected, actualTypes[index])
	}
	return result
}

func (c *Checker) recordNativeCallTypeArguments(call *ast.CallExpr, arguments []Type, dependentIntersection bool) bool {
	refs := make([]ast.TypeRef, len(arguments))
	for i, argument := range arguments {
		if dependentIntersection {
			if !typeNameableForEmission(argument) {
				c.report(call.Span, "type inferred through a dependent intersection is private to a Go package; use an accessible type or Go wrapper")
				return false
			}
			c.prepareGoTypeForEmission(&argument, call.Span)
		}
		refs[i] = typeRefFromType(argument, call.Span)
	}
	call.ResolvedTypeArguments = refs
	return true
}

func (c *Checker) prepareGenericMethodExpressionCall(call *ast.CallExpr, callable Type, arguments []Type) {
	member, ok := call.Callee.(*ast.MemberExpr)
	if !ok || !member.GenericMethod || member.MethodExpressionReceiver == nil {
		return
	}
	signature, boundary := c.genericMethodExpressionSignature(member, callable, call.Span)
	member.MethodExpressionSignature, member.MethodExpressionBoundary = &signature, boundary
	call.ResolvedTypeArguments = make([]ast.TypeRef, len(arguments))
	for i, argument := range arguments {
		if i < len(call.TypeArguments) {
			call.ResolvedTypeArguments[i] = call.TypeArguments[i]
			continue
		}
		c.prepareGoTypeForEmission(&argument, call.Span)
		call.ResolvedTypeArguments[i] = typeRefFromType(argument, call.Span)
	}
}

func validNativeTypeArgument(value Type) bool {
	switch value.Kind {
	case Invalid, Void, MultiValue, Result, Task, GoPackage, GoTypeName, Nil, Null:
		return false
	default:
		return true
	}
}

func containsNativeInterface(value Type) bool {
	if value.Kind == Interface {
		return true
	}
	switch value.Kind {
	case Nullable, Array, FixedArray, GoPointer, Result, Task, GoChannel, Map, Function:
		for _, nested := range []*Type{value.Element, value.Key, value.Result} {
			if nested != nil && containsNativeInterface(*nested) {
				return true
			}
		}
	}
	for _, group := range [][]Type{value.TypeArguments, value.Parameters, value.Results} {
		for _, nested := range group {
			if containsNativeInterface(nested) {
				return true
			}
		}
	}
	// Named structs may contain recursive fields, but generic inference only
	// descends their type arguments. Anonymous object fields are structural.
	if value.Kind == Object {
		for _, field := range value.Fields {
			if containsNativeInterface(field) {
				return true
			}
		}
	}
	return false
}

// nativeTypeBindings keys substitutions by declaration identity. Names can be
// reused by inherited methods, generic receivers, and enclosing callables.
type nativeTypeBindings map[gotypes.Type]Type

func (c *Checker) inferNativeTypeArguments(formal, actual Type, bindings nativeTypeBindings) error {
	if formal.Kind == TypeParameter {
		existing, inferable := bindings[formal.GoType]
		if !inferable {
			return nil
		}
		actual = defaultLiteralType(actual)
		if existing.Kind != Invalid {
			if !sameType(existing, actual) {
				return fmt.Errorf("%s was already inferred as %s, not %s", formal.Name, existing.String(), actual.String())
			}
			return nil
		}
		if !validNativeTypeArgument(actual) {
			return fmt.Errorf("%s cannot be inferred from %s", formal.Name, actual.String())
		}
		bindings[formal.GoType] = actual
		return nil
	}
	if formal.Kind == Interface && (actual.Kind == Interface || actual.Kind == Class) && formal.Name != actual.Name {
		candidates := []Type{actual}
		if actual.Kind == Class {
			candidates = nil
			if class := c.classes[actual.Name]; class != nil {
				classBindings := nativeClassBindings(class, actual)
				for _, implemented := range class.implementedTypes {
					candidates = append(candidates, c.substituteNativeTypeParameters(implemented, classBindings))
				}
			}
		}
		var inferred nativeTypeBindings
		var firstError error
		for _, candidate := range candidates {
			for _, ancestor := range c.interfaceAncestors(candidate) {
				if ancestor.Name == formal.Name {
					trial := make(nativeTypeBindings, len(bindings))
					for parameter, value := range bindings {
						trial[parameter] = value
					}
					if err := c.inferNativeTypeArguments(formal, ancestor, trial); err != nil {
						if firstError == nil {
							firstError = err
						}
						continue
					}
					if !exactType(c.substituteNativeTypeParameters(formal, trial), ancestor) {
						continue
					}
					if inferred != nil {
						for parameter, value := range trial {
							if !exactType(value, inferred[parameter]) {
								return fmt.Errorf("ambiguous %s interface ancestors; provide explicit type arguments", formal.Name)
							}
						}
					}
					inferred = trial
				}
			}
		}
		if inferred == nil {
			return firstError
		}
		for parameter, value := range inferred {
			bindings[parameter] = value
		}
		return nil
	}
	// An unnamed function signature can match a defined function type in
	// either direction. Infer from its source signature without erasing the
	// nominal identity of two named types or the source Result/nullability
	// contracts. Final argument checking still decides assignability.
	if formal.Kind == Function && actual.Kind == GoNamed {
		actual = c.callableType(actual)
	} else if formal.Kind == GoNamed && actual.Kind == Function {
		formal = c.callableType(formal)
	}
	// A named collection is assignable to an unnamed collection with the same
	// underlying type. Preserve source element contracts while exposing that
	// shape for inference; do not unwrap two distinct named types.
	// A caller's type parameter can likewise expose a common collection shape
	// through its constraint. It remains fixed, not a new inference variable.
	if (actual.Kind == GoNamed || actual.Kind == TypeParameter) && unnamedInferenceCollection(formal) {
		actual = c.constraintArgumentShape(actual)
	} else if formal.Kind == GoNamed && unnamedInferenceCollection(actual) {
		formal = c.constraintArgumentShape(formal)
	}
	if formal.Kind != actual.Kind {
		return nil
	}
	if formal.Kind == Class && formal.Name != actual.Name {
		ancestor, ok := c.classAncestorType(actual, formal.Name)
		if !ok {
			return nil
		}
		actual = ancestor
	}
	switch formal.Kind {
	case MultiValue:
		if len(formal.Results) != len(actual.Results) {
			return fmt.Errorf("multiple result count mismatch: got %d results, expected %d", len(actual.Results), len(formal.Results))
		}
		for i := range formal.Results {
			if err := c.inferNativeTypeArguments(formal.Results[i], actual.Results[i], bindings); err != nil {
				return fmt.Errorf("result %d: %w", i+1, err)
			}
		}
	case Nullable, Array, FixedArray, GoPointer, Result, Task, GoChannel:
		if formal.Element != nil && actual.Element != nil {
			return c.inferNativeTypeArguments(*formal.Element, *actual.Element, bindings)
		}
	case Map:
		if formal.Key != nil && actual.Key != nil {
			if err := c.inferNativeTypeArguments(*formal.Key, *actual.Key, bindings); err != nil {
				return err
			}
		}
		if formal.Element != nil && actual.Element != nil {
			return c.inferNativeTypeArguments(*formal.Element, *actual.Element, bindings)
		}
	case Function:
		if len(formal.Parameters) == len(actual.Parameters) {
			for index := range formal.Parameters {
				if err := c.inferNativeTypeArguments(formal.Parameters[index], actual.Parameters[index], bindings); err != nil {
					return err
				}
			}
		}
		if formal.Result != nil && actual.Result != nil {
			return c.inferNativeTypeArguments(*formal.Result, *actual.Result, bindings)
		}
	case Object:
		for name, formalField := range formal.Fields {
			if actualField, ok := actual.Fields[name]; ok {
				if err := c.inferNativeTypeArguments(formalField, actualField, bindings); err != nil {
					return err
				}
			}
		}
	case Class, Struct, Interface:
		if formal.Name != actual.Name {
			return nil
		}
		fallthrough
	case GoNamed:
		if len(formal.TypeArguments) == len(actual.TypeArguments) {
			for index := range formal.TypeArguments {
				if err := c.inferNativeTypeArguments(formal.TypeArguments[index], actual.TypeArguments[index], bindings); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func unnamedInferenceCollection(value Type) bool {
	return unnamedStorageCollection(value) || value.Kind == GoPointer
}

func (c *Checker) substituteNativeTypeParameters(value Type, bindings nativeTypeBindings) Type {
	if len(bindings) == 0 {
		return value
	}
	return c.substituteNativeTypeParametersSeen(value, bindings, map[string]bool{})
}

// substituteNativeMethodOwnerTypeParameters instantiates the generic owner of
// a method while retaining type parameters declared by the method itself.
// Go cannot encode those parameters in a method set, but Kinmokusei lowers the
// callable to a top-level helper after semantic checking.
func (c *Checker) substituteNativeMethodOwnerTypeParameters(value Type, bindings nativeTypeBindings) Type {
	methodParameters := append([]Type(nil), value.TypeParameters...)
	if len(methodParameters) != 0 && len(bindings) != 0 {
		// Each receiver instantiation owns fresh method parameters. Otherwise a
		// bound such as Slice<E> would still refer to the generic owner's E, or
		// changing it would corrupt other instantiations of the same method.
		native := make(nativeTypeBindings, len(bindings)+len(methodParameters))
		goBindings := make(map[gotypes.Type]gotypes.Type, len(native))
		for identity, argument := range bindings {
			native[identity] = argument
			if storage, ok := c.goTypeForNativeStorage(argument); ok {
				goBindings[identity] = storage
			}
		}
		for i, parameter := range methodParameters {
			clone := gotypes.NewTypeParam(gotypes.NewTypeName(gotoken.NoPos, nil, parameter.Name, nil), parameter.GoType.(*gotypes.TypeParam).Constraint())
			methodParameters[i].GoType = clone
			native[parameter.GoType] = methodParameters[i]
			goBindings[parameter.GoType] = clone
		}
		for i, parameter := range value.TypeParameters {
			bound := parameter.GoType.(*gotypes.TypeParam).Constraint()
			methodParameters[i].GoType.(*gotypes.TypeParam).SetConstraint(substituteConstraintType(bound, goBindings))
			if sourceBound, source := c.nativeInterfaceBounds[parameter.GoType.(*gotypes.TypeParam)]; source {
				c.nativeInterfaceBounds[methodParameters[i].GoType.(*gotypes.TypeParam)] = c.substituteNativeTypeParameters(sourceBound, native)
			}
			if arguments := c.nativeRawConstraintArguments[parameter.GoType.(*gotypes.TypeParam)]; len(arguments) != 0 {
				instantiated := make([]Type, len(arguments))
				for j, argument := range arguments {
					instantiated[j] = c.substituteNativeTypeParameters(argument, native)
				}
				c.nativeRawConstraintArguments[methodParameters[i].GoType.(*gotypes.TypeParam)] = instantiated
			}
			if shape, ok := c.parameterRangeShape(parameter.GoType.(*gotypes.TypeParam)); ok {
				c.setParameterRangeShape(methodParameters[i].GoType.(*gotypes.TypeParam), c.substituteNativeTypeParameters(shape, native))
			}
			var terms []Type
			for _, term := range c.collectionTerms(parameter.GoType.(*gotypes.TypeParam)) {
				terms = append(terms, c.substituteNativeTypeParameters(term, native))
			}
			c.setParameterCollectionTerms(methodParameters[i].GoType.(*gotypes.TypeParam), terms)
			if deferred := c.deferredIntersectionTerms[parameter.GoType.(*gotypes.TypeParam)]; len(deferred.groups) != 0 {
				c.deferredIntersectionTerms[methodParameters[i].GoType.(*gotypes.TypeParam)] = c.specializeDeferredIntersection(deferred, native)
			}
		}
		bindings = native
	}
	result := c.substituteNativeTypeParameters(value, bindings)
	if len(methodParameters) != 0 {
		result.TypeParameters = methodParameters
		result.Generic = true
	}
	return result
}

func (c *Checker) substituteNativeTypeParametersSeen(value Type, bindings nativeTypeBindings, visiting map[string]bool) Type {
	if value.Kind == TypeParameter {
		if replacement, ok := bindings[value.GoType]; ok && replacement.Kind != Invalid {
			return replacement
		}
		return value
	}
	if value.Kind == Struct {
		if visiting[value.Name] {
			result := value
			result.Fields = nil
			result.TypeArguments = append([]Type(nil), value.TypeArguments...)
			for index := range result.TypeArguments {
				result.TypeArguments[index] = c.substituteNativeTypeParametersSeen(result.TypeArguments[index], bindings, visiting)
			}
			result.TypeParameters = nil
			result.Generic = false
			return c.instantiateSubstitutedNamedType(result)
		}
		visiting[value.Name] = true
		defer delete(visiting, value.Name)
	}
	result := value
	result.Parameters = append([]Type(nil), value.Parameters...)
	result.GoMethods = append([]GoInterfaceMethod(nil), value.GoMethods...)
	for i := range result.GoMethods {
		result.GoMethods[i].Type = c.substituteNativeTypeParametersSeen(result.GoMethods[i].Type, bindings, visiting)
	}
	for index := range result.Parameters {
		result.Parameters[index] = c.substituteNativeTypeParametersSeen(result.Parameters[index], bindings, visiting)
	}
	result.TypeParameters = nil
	if value.Result != nil {
		item := c.substituteNativeTypeParametersSeen(*value.Result, bindings, visiting)
		result.Result = &item
	}
	if value.Element != nil {
		item := c.substituteNativeTypeParametersSeen(*value.Element, bindings, visiting)
		result.Element = &item
	}
	if value.Key != nil {
		item := c.substituteNativeTypeParametersSeen(*value.Key, bindings, visiting)
		result.Key = &item
	}
	if value.Fields != nil {
		result.Fields = make(map[string]Type, len(value.Fields))
		for name, field := range value.Fields {
			result.Fields[name] = c.substituteNativeTypeParametersSeen(field, bindings, visiting)
		}
	}
	result.Results = append([]Type(nil), value.Results...)
	for index := range result.Results {
		result.Results[index] = c.substituteNativeTypeParametersSeen(result.Results[index], bindings, visiting)
	}
	result.TypeArguments = append([]Type(nil), value.TypeArguments...)
	for index := range result.TypeArguments {
		result.TypeArguments[index] = c.substituteNativeTypeParametersSeen(result.TypeArguments[index], bindings, visiting)
	}
	result.Generic = false
	result = c.instantiateSubstitutedNamedType(result)
	if value.Kind == GoInterface {
		result.GoType = nil
		if converted, ok := goTypeOf(result); ok {
			result.GoType = converted
			result.Name = goTypeDisplayName(converted)
		}
	}
	if value.Kind == Array || value.Kind == FixedArray || value.Kind == Map || value.Kind == Function && goTypeNameObject(value.GoType) == nil || value.Kind == Object || value.Kind == Nullable || value.Kind == Result || value.Kind == Task {
		result.GoType = nil
	}
	if value.Kind == GoPointer && result.Element != nil {
		result.Name = "*" + result.Element.String()
		result.GoType = nil
		if element, ok := goTypeOf(*result.Element); ok {
			result.GoType = gotypes.NewPointer(element)
		}
	}
	if value.Kind == GoChannel && result.Element != nil {
		direction := gotypes.SendRecv
		switch value.Name {
		case "GoSendChannel":
			direction = gotypes.SendOnly
		case "GoReceiveChannel":
			direction = gotypes.RecvOnly
		}
		if value.GoType != nil {
			if channel, ok := gotypes.Unalias(value.GoType).Underlying().(*gotypes.Chan); ok {
				direction = channel.Dir()
			}
		}
		result.GoType = nil
		if element, ok := goTypeOf(*result.Element); ok {
			result.GoType = gotypes.NewChan(direction, element)
		}
	}
	return result
}

// Keep the Go storage type in sync with substituted source arguments, also for
// native structs nested in invariant collection types or recursive pointers.
func (c *Checker) instantiateSubstitutedNamedType(value Type) Type {
	if len(value.TypeArguments) == 0 || (value.Kind != GoNamed && value.Kind != Struct && value.Kind != Function) {
		return value
	}
	var origin gotypes.Type
	switch named := value.GoType.(type) {
	case *gotypes.Named:
		origin = named.Origin()
	case *gotypes.Alias:
		origin = named.Origin()
	default:
		return value
	}
	arguments := make([]gotypes.Type, len(value.TypeArguments))
	for index, argument := range value.TypeArguments {
		converted, ok := c.nativeTypeArgumentStorage(argument)
		if !ok {
			return value
		}
		arguments[index] = converted
	}
	instantiated, err := gotypes.Instantiate(nil, origin, arguments, true)
	if err != nil {
		return value
	}
	value.GoType = instantiated
	if value.Kind == GoNamed {
		names := make([]string, len(value.TypeArguments))
		for index, argument := range value.TypeArguments {
			names[index] = argument.String()
		}
		value.Name = goTypeNameObject(origin).Name() + "<" + strings.Join(names, ", ") + ">"
	}
	return value
}

func pluralSuffix(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

func (c *Checker) checkImportedGenericCall(expr *ast.CallExpr, callableName string, callable Type) Type {
	signature, ok := callable.GoType.(*gotypes.Signature)
	if !ok || signature.TypeParams() == nil || signature.TypeParams().Len() == 0 {
		c.report(expr.Callee.GetSpan(), fmt.Sprintf("%s has invalid generic Go type information", callableName))
		if len(expr.TypeArguments) == 0 {
			for _, argument := range expr.Arguments {
				c.checkExpression(argument)
			}
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if len(expr.TypeArguments) > signature.TypeParams().Len() {
		c.report(expr.Span, fmt.Sprintf("%s has %d Go type parameters, got %d explicit type arguments", callableName, signature.TypeParams().Len(), len(expr.TypeArguments)))
		for _, argument := range expr.Arguments {
			c.checkExpression(argument)
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	typeArguments, sourceArguments, valid := c.explicitGoFunctionTypeArguments(expr.TypeArguments)
	if !valid {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	actualTypes, callbacks := c.checkGoGenericCallbackArguments(expr, signature, typeArguments)
	actualTypes, numericArguments, multiple := c.genericCallInputs(expr, actualTypes)
	instance, err := c.inferImportedGoGenericCall(signature, actualTypes, typeArguments, sourceArguments, expr.Expanded, numericArguments)
	if err != nil {
		if len(typeArguments) == 0 {
			c.report(expr.Span, fmt.Sprintf("cannot infer Go type arguments for %s: %v", callableName, err))
		} else {
			c.report(expr.Span, fmt.Sprintf("cannot apply explicit Go type arguments to %s: %v", callableName, err))
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	probe := goGenericCallProbe{
		signature: signature, actuals: actualTypes, explicit: typeArguments,
		expanded: expr.Expanded, numeric: numericArguments, callbacks: callbacks,
	}
	converted, err := kinmokuseiFunctionFromGo(instance.Type.(*gotypes.Signature))
	if err != nil {
		kind := "instantiated"
		if len(typeArguments) == 0 {
			kind = "inferred"
		}
		c.report(expr.Span, fmt.Sprintf("%s Go call to %s is not supported: %v", kind, callableName, err))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	converted = c.restoreNativeRangeType(converted)
	if c.containsVerifiedText(converted, nil) {
		c.report(expr.Span, "Go generic calls cannot preserve a verified native text contract; use bstring/raw storage")
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	literal := privateGoVariadicLiteral(expr, converted)
	ordinaryDefer := c.isDeferredCall(expr) && literal == ast.NoVariadicLiteral
	if (ordinaryDefer && !multiple || len(callbacks) != 0) && !probe.matches(instance, ordinaryDefer) {
		// Unlike the original Go call, the registration helper infers each
		// parameter from the callee and the corresponding argument.
		preserved := ordinaryDefer && !multiple && c.prepareGenericGoDefer(expr, probe, instance)
		if len(callbacks) != 0 && !preserved {
			c.report(expr.Span, "cannot preserve private callback inference in this generic Go call; use a non-generic Go wrapper")
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
	}
	if c.isTaskLaunch(expr) {
		if converted.Result.Kind != MultiValue && (literal != ast.NoVariadicLiteral ||
			!typeNameableForEmission(*converted.Result) || c.needsPrivateTaskShiftContext(expr, converted)) {
			c.prepareGenericGoTask(expr, probe, instance, multiple, literal)
		}
	} else if literal != ast.NoVariadicLiteral {
		c.prepareGenericGoSpread(expr, converted, probe, instance, literal)
	}
	c.recordCallSignature(expr, converted)
	if multiple {
		c.checkMultipleCallArguments(expr, callableName, converted, Type{Kind: MultiValue, Results: actualTypes})
	}
	c.checkGenericNumericArguments(expr, converted, actualTypes, multiple)
	return *converted.Result
}

// Resolve a generic function value without spelling private type arguments.
// Register imports only after every inferred argument can be emitted.
func (c *Checker) explicitGoCaptureTypeArguments(call *ast.CallExpr, typeArgs *gotypes.TypeList) ([]ast.TypeRef, error) {
	inferred := make([]Type, typeArgs.Len()-len(call.TypeArguments))
	for i := range inferred {
		index := len(call.TypeArguments) + i
		value, err := kinmokuseiTypeFromGo(typeArgs.At(index))
		if err != nil {
			return nil, fmt.Errorf("cannot represent type argument %d: %w", index+1, err)
		}
		value = c.restoreNativeRangeType(value)
		if !typeNameableForEmission(value) {
			return nil, nil
		}
		inferred[i] = value
	}
	refs := make([]ast.TypeRef, typeArgs.Len())
	copy(refs, call.TypeArguments)
	for i, value := range inferred {
		c.prepareGoTypeForEmission(&value, call.Span)
		refs[len(call.TypeArguments)+i] = typeRefFromType(value, call.Span)
	}
	return refs, nil
}

func (c *Checker) prepareGenericGoDefer(call *ast.CallExpr, probe goGenericCallProbe, instance gotypes.Instance) bool {
	if targets := probe.assignmentInputs(instance); targets != nil {
		c.recordDeferInputTypes(call, targets)
		return true
	}
	// Once the callee is explicitly instantiated, bind it separately and let
	// the resulting function supply the parameter context, even for a private
	// Go interface or numeric type. Verify contextual callbacks still match.
	specialized := probe
	specialized.explicit = make([]gotypes.Type, instance.TypeArgs.Len())
	for i := range specialized.explicit {
		specialized.explicit[i] = instance.TypeArgs.At(i)
	}
	if specialized.matches(instance, false) {
		refs, err := c.explicitGoCaptureTypeArguments(call, instance.TypeArgs)
		if err == nil && refs != nil {
			call.ResolvedTypeArguments = refs
			call.DeferContextFromCallee = true
			return true
		}
	}

	// A package function can remain in the deferred invocation. Capturing
	// typed inputs and preserving untyped constants, comparisons, and bare
	// callback declarations lets Go infer the original call when it runs.
	if !call.StaticCallee || !c.prepareDeferredShiftCaptures(call, probe, instance) {
		return false
	}
	call.DeferCaptureArguments = true
	return true
}

func (c *Checker) recordDeferInputTypes(call *ast.CallExpr, targets []Type) {
	call.DeferInputTypes = make([]ast.TypeRef, len(targets))
	for i, target := range targets {
		if target.Kind != Invalid {
			span := call.Arguments[i].GetSpan()
			c.prepareGoTypeForEmission(&target, span)
			call.DeferInputTypes[i] = typeRefFromType(target, span)
		}
	}
}

func (c *Checker) checkGenericNumericArguments(expr *ast.CallExpr, callable Type, actualTypes []Type, multiple bool) {
	for index, argument := range expr.Arguments {
		expected := genericArgumentParameter(callable, expr, index)
		// Go inference validates storage types, but cannot validate source text
		// contracts erased to Go string (notably writable []string callbacks).
		if !multiple && index < len(actualTypes) {
			c.requireAssignable(expected, actualTypes[index], argument.GetSpan())
		}
		c.checkNumericMaterialization(argument, expected)
	}
}
