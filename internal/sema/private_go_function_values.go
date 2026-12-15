package sema

import (
	goast "go/ast"
	gotoken "go/token"
	gotypes "go/types"
	"reflect"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// A Go function's underlying signature supplies the callback slot even when
// the function value has a defined type or is produced by another call.
type goCallbackContext struct {
	signature *gotypes.Signature
	index     int
	probes    *goCallbackProbes
}

// Keep the declaration and explicit prefix as written. Passing the already
// instantiated callback to go/types would hide conflicts when Go infers
// both the receiving function and its arguments in one call.
type goCallbackProbes map[int]goCallbackProbe
type goCallbackProbe struct {
	signature *gotypes.Signature
	prefix    int
	want      gotypes.Instance
}

func (c *Checker) inferPrivateFunctionValue(expr *ast.IndexExpr, callable, expected Type, arguments []Type, bindings nativeTypeBindings, call *goCallbackContext) (Type, bool) {
	signature, _ := callable.GoType.(*gotypes.Signature)
	var declaration *ast.FunctionDecl
	var binding ast.CallbackBinding
	if len(callable.TypeParameters) != 0 {
		binding, declaration = c.nativeCallbackTarget(expr.Object)
		if binding.Target == "" {
			return Type{}, false
		}
		if !c.validateNativeTypeArguments(callable.TypeParameters, arguments, expr.TypeArguments, expr.Span, "generic function value") {
			return Type{Kind: Invalid, Name: "<invalid>"}, true
		}
		signature = c.nativeCallbackSignature(callable)
	}
	destination, ok := c.goTypeForNativeStorage(expected)
	if !ok || signature == nil {
		return Type{}, false
	}
	instance, ok := c.probeContextualGoFunction(signature, destination, expr, arguments)
	if !ok {
		return Type{}, false
	}
	applied := instance.Type.(*gotypes.Signature)
	var actual Type
	if len(callable.TypeParameters) == 0 {
		var err error
		actual, err = kinmokuseiFunctionFromGo(applied)
		if err != nil || c.containsVerifiedText(actual, nil) {
			return Type{}, false
		}
	} else {
		actual = c.substituteNativeTypeParameters(callable, bindings)
		storage, ok := c.goTypeForNativeStorage(actual)
		if !ok || !gotypes.Identical(storage, applied) {
			return Type{}, false
		}
	}
	if c.functionValueBoundary(actual, expr.Span) != nil {
		return Type{}, false
	}
	if binding.Target != "" && !c.bindNativeCallback(expr, call, binding, declaration, nativeContracts(arguments)) {
		return Type{}, false
	}
	if call.probes != nil {
		if *call.probes == nil {
			*call.probes = make(goCallbackProbes)
		}
		(*call.probes)[call.index] = goCallbackProbe{signature: signature, prefix: len(expr.TypeArguments), want: instance}
	}
	expr.Instantiated = true
	expr.InferGoTypeArguments = true
	expr.FunctionBoundary = nil
	expr.ResolvedType = typeRefFromType(actual, expr.Span)
	return actual, true
}

func (c *Checker) nativeCallbackTarget(operand ast.Expression) (ast.CallbackBinding, *ast.FunctionDecl) {
	switch value := operand.(type) {
	case *ast.IdentifierExpr:
		decl := c.functions[value.Name].declaration
		if decl != nil && decl.NameSpan == value.ResolvedDeclaration {
			return ast.CallbackBinding{Target: decl.Name}, decl
		}
	case *ast.MemberExpr:
		target := ast.CallbackBinding{Target: value.ResolvedName}
		switch {
		case value.GenericMethod && value.MethodExpressionReceiver != nil:
			switch {
			case value.MethodExpressionTarget != nil:
				target.Receiver = ast.CallbackProjectedReceiver
			case value.GenericReceiverUpcast != "":
				return ast.CallbackBinding{}, nil
			case value.ReceiverContractDereference:
				target.Receiver = ast.CallbackIndirectReceiver
			default:
				target.Receiver = ast.CallbackExplicitReceiver
			}
		case value.GenericMethod:
			target.Receiver = ast.CallbackBoundReceiver
		case value.Static && value.BoundMethod:
			target.Receiver = ast.CallbackNoReceiver
		default:
			return ast.CallbackBinding{}, nil
		}
		return target, nil
	}
	return ast.CallbackBinding{}, nil
}

func (c *Checker) bindNativeCallback(expr *ast.IndexExpr, call *goCallbackContext, binding ast.CallbackBinding, declaration *ast.FunctionDecl, contracts []ast.NativeContract) bool {
	if declaration != nil && fixedCallbackContracts(contracts) {
		// A closed contract can live in a reusable package-level wrapper.
		// Keep this path even when the receiving call has a private result.
		index := 0
		for index < len(declaration.InferredCallbacks) && !reflect.DeepEqual(declaration.InferredCallbacks[index], contracts) {
			index++
		}
		if index == len(declaration.InferredCallbacks) {
			declaration.InferredCallbacks = append(declaration.InferredCallbacks, contracts)
		}
		expr.InferredNativeCallback = index + 1
		return true
	}
	// Capture caller-dependent contracts at the use site, just like a
	// bound receiver. A package-level wrapper cannot refer to them.
	sig := call.signature
	if sig == nil || sig.Params().Len() == 0 {
		return false
	}
	binding.Parameters = sig.Params().Len()
	binding.Results = sig.Results().Len()
	binding.Index = min(call.index, binding.Parameters-1)
	binding.Variadic = sig.Variadic()
	if binding.Receiver == ast.CallbackProjectedReceiver {
		member := expr.Object.(*ast.MemberExpr)
		c.checkMethodExpressionTypeShadowing(*member.MethodExpressionReceiver, expr.Span)
		c.checkMethodExpressionTypeShadowing(*member.MethodExpressionTarget, expr.Span)
	}
	expr.CallbackBinding = &binding
	expr.NativeContractArguments = contracts
	return true
}

// With private results there is no source-level return type for an
// immediately invoked closure. Bind through each callback in order. Each
// step sees just the remaining parameters, including a reusable variadic slot.
func (c *Checker) registerCallbackBindings(expr *ast.CallExpr, partial bool) {
	start := 0
	for i, arg := range expr.Arguments {
		index, ok := arg.(*ast.IndexExpr)
		if !ok || index.CallbackBinding == nil {
			continue
		}
		binding := index.CallbackBinding
		if partial {
			drop := min(start, binding.Index)
			binding.Parameters -= drop
			binding.Index -= drop
			binding.Consumed = i - start + 1
			start = i + 1
		}
		c.callbackBindings[*binding] = true
	}
}

func fixedCallbackContracts(contracts []ast.NativeContract) bool {
	for _, contract := range contracts {
		if contract.Parameter != "" || contract.Tag == "" || !fixedCallbackContracts(contract.Parts) {
			return false
		}
	}
	return true
}

func (c *Checker) nativeCallbackSignature(callable Type) *gotypes.Signature {
	storage, ok := c.goTypeForNativeStorage(callable)
	shape, signature := storage.(*gotypes.Signature)
	if !ok || !signature {
		return nil
	}
	// go/types binds signature parameters to one declaration. Clone identities
	// and substitute all bounds together before probing the generated wrapper.
	parameters := make([]*gotypes.TypeParam, len(callable.TypeParameters))
	replacements := make(map[gotypes.Type]gotypes.Type, len(parameters))
	for i, value := range callable.TypeParameters {
		parameter := value.GoType.(*gotypes.TypeParam)
		parameters[i] = gotypes.NewTypeParam(gotypes.NewTypeName(gotoken.NoPos, nil, value.Name, nil), parameter.Constraint())
		replacements[parameter] = parameters[i]
	}
	for i, value := range callable.TypeParameters {
		parameters[i].SetConstraint(substituteConstraintType(value.GoType.(*gotypes.TypeParam).Constraint(), replacements))
	}
	shape = substituteConstraintType(shape, replacements).(*gotypes.Signature)
	return gotypes.NewSignatureType(nil, nil, parameters, shape.Params(), shape.Results(), shape.Variadic())
}

// The receiving Go call provides the function type without spelling any
// private types. Verify that Go selects the same instantiation as source
// checking, even when the callback has an explicit type argument prefix.
func (c *Checker) probeContextualGoFunction(signature *gotypes.Signature, destination gotypes.Type, expr *ast.IndexExpr, arguments []Type) (gotypes.Instance, bool) {
	pkg := gotypes.NewPackage("kinmokusei.synthetic/functionvalue", "functionvalue")
	candidate := goast.NewIdent("candidate")
	parameter := gotypes.NewVar(gotoken.NoPos, pkg, "callback", destination)
	accept := gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(parameter), nil, false)
	pkg.Scope().Insert(gotypes.NewFunc(gotoken.NoPos, pkg, "accept", accept))
	explicit := make([]gotypes.Type, len(expr.TypeArguments))
	for i := range explicit {
		storage, ok := c.goTypeForNativeStorage(arguments[i])
		if !ok {
			return gotypes.Instance{}, false
		}
		explicit[i] = storage
	}
	value := probeFunctionReference(pkg, candidate, signature, explicit)
	pkg.MarkComplete()
	call := &goast.CallExpr{Fun: goast.NewIdent("accept"), Args: []goast.Expr{value}}
	info := &gotypes.Info{Instances: map[*goast.Ident]gotypes.Instance{}}
	if err := gotypes.CheckExpr(gotoken.NewFileSet(), pkg, gotoken.NoPos, call, info); err != nil {
		return gotypes.Instance{}, false
	}
	instance, ok := info.Instances[candidate]
	if !ok || instance.TypeArgs.Len() != len(arguments) {
		return gotypes.Instance{}, false
	}
	for i, argument := range arguments {
		storage, ok := c.goTypeForNativeStorage(argument)
		if !ok || !gotypes.Identical(storage, instance.TypeArgs.At(i)) {
			return gotypes.Instance{}, false
		}
	}
	_, ok = instance.Type.(*gotypes.Signature)
	return instance, ok
}
