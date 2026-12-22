package sema

import (
	"fmt"
	gotoken "go/token"
	gotypes "go/types"
	"sort"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func (c *Checker) declareStruct(decl *ast.StructDecl) {
	symbol := c.structs[decl.Name]
	if symbol == nil {
		fields := map[string]Type{}
		fieldNames := map[string]string{}
		symbol = &structSymbol{
			fields: map[string]fieldSymbol{}, methods: map[string]methodSymbol{}, declarationSpan: decl.NameSpan,
			typeInfo: Type{Kind: Struct, Name: decl.Name, Fields: fields, FieldNames: fieldNames},
		}
		c.structs[decl.Name] = symbol
	}
	symbol.declaration = decl
	if len(decl.Variants) > 0 {
		symbol.variantIndices = make(map[string]int, len(decl.Variants))
		for i, v := range decl.Variants {
			symbol.variantIndices[v.Name] = i
		}
	}
	c.pushTypeParameterScope(symbol.typeParamScope)
	defer c.popTypeParameterScope()
	for i := range decl.Fields {
		field := &decl.Fields[i]
		if _, exists := symbol.fields[field.Name]; exists {
			c.report(field.Span, fmt.Sprintf("duplicate struct field %q", field.Name))
			continue
		}
		var fieldType Type
		if field.Embedded {
			fieldType = c.resolveTypeRef(field.Type, false)
		} else {
			fieldType = c.resolveType(field.Type)
		}
		if fieldType.Kind == Void {
			c.report(field.Type.Span, fmt.Sprintf("struct field %q cannot have type void", field.Name))
		}
		c.rejectResultValueType(fieldType, field.Type.Span, "struct fields")
		c.rejectTaskAPIType(fieldType, field.Type.Span, "struct fields")
		goName := memberGoName(field.Name, field.Visibility)
		if len(decl.Variants) > 0 {
			goName = fmt.Sprintf("__kinmokusei%sField%d", decl.Name, i)
		}
		declarationSpan := field.NameSpan
		if field.Embedded {
			if fieldType.Kind == Invalid || !c.checkStructEmbeddingType(fieldType, field.Type.Span) {
				continue
			}
			goName = c.embeddedStructGoName(field.Type)
			if goName == "" {
				c.report(field.Type.Span, "embedded field must have a named Go storage type")
				continue
			}
			if gotoken.IsExported(goName) {
				field.Visibility = ast.Public
			}
			ref := field.Type
			if ref.Pointee != nil {
				ref = *ref.Pointee
			}
			// The selector's source name follows the written type or alias.
			// Treat that name as one symbol for definition and rename requests.
			if alias := c.nativeTypes[ref.Name]; alias != nil {
				declarationSpan = alias.declaration.NameSpan
			} else if declared := c.structs[ref.Name]; declared != nil {
				declarationSpan = declared.declarationSpan
			} else if contract := c.interfaces[ref.Name]; contract != nil {
				declarationSpan = contract.declarationSpan
			}
			symbol.embedded = append(symbol.embedded, field.Name)
		}
		field.GoName = goName
		symbol.fields[field.Name] = fieldSymbol{
			typeInfo: fieldType, visibility: field.Visibility, goName: goName, declarationSpan: declarationSpan,
		}
		symbol.typeInfo.Fields[field.Name] = fieldType
		symbol.typeInfo.FieldNames[field.Name] = goName
	}
	for _, method := range decl.Methods {
		c.declareStructMethod(symbol, method)
	}
}

func (c *Checker) declareStructs(program *ast.Program) {
	for _, declaration := range program.Declarations {
		if structure, ok := declaration.(*ast.StructDecl); ok {
			c.declareStruct(structure)
		}
	}
}

func (c *Checker) finalizeNativeStructGoTypes(program *ast.Program) {
	for _, declaration := range program.Declarations {
		decl, ok := declaration.(*ast.StructDecl)
		if !ok {
			continue
		}
		symbol := c.structs[decl.Name]
		if symbol == nil || symbol.goNamed == nil {
			continue
		}
		fields := make([]*gotypes.Var, 0, len(decl.Fields))
		tags := make([]string, 0, len(decl.Fields))
		valid := true
		seen := map[string]bool{}
		goNames := map[string]bool{}
		for _, field := range decl.Fields {
			if seen[field.Name] {
				valid = false
				continue
			}
			seen[field.Name] = true
			stored, exists := symbol.fields[field.Name]
			if !exists {
				valid = false
				continue
			}
			fieldType, ok := c.goTypeForNativeStorage(stored.typeInfo)
			if !ok {
				valid = false
				continue
			}
			goName := generatedIdentifier(stored.goName)
			if goNames[goName] {
				c.report(field.NameSpan, fmt.Sprintf("struct fields share the generated Go name %q", goName))
				valid = false
				continue
			}
			goNames[goName] = true
			fields = append(fields, gotypes.NewField(gotoken.NoPos, nil, goName, fieldType, field.Embedded))
			tag := ""
			if field.Visibility == ast.Public && !field.Embedded {
				tag = `json:"` + field.Name + `"`
			}
			tags = append(tags, tag)
		}
		if !valid {
			continue
		}
		symbol.goNamed.SetUnderlying(gotypes.NewStruct(fields, tags))
		symbol.typeInfo.GoType = symbol.goNamed
	}
}

func (c *Checker) goTypeForNativeStorage(value Type) (gotypes.Type, bool) {
	switch value.Kind {
	case GoInterface:
		return c.anonymousInterfaceStorage(value)
	case Struct:
		symbol := c.structs[value.Name]
		if symbol == nil || symbol.goNamed == nil {
			return nil, false
		}
		return c.instantiateNativeStorageType(symbol.goNamed, value.TypeArguments)
	case Class:
		symbol := c.classes[value.Name]
		if symbol == nil || symbol.goNamed == nil {
			return nil, false
		}
		instantiated, ok := c.instantiateNativeStorageType(symbol.goNamed, value.TypeArguments)
		if !ok {
			return nil, false
		}
		return gotypes.NewPointer(instantiated), true
	case Interface:
		symbol := c.interfaces[value.Name]
		if symbol == nil || symbol.goNamed == nil {
			return nil, false
		}
		return c.instantiateNativeStorageType(symbol.goNamed, value.TypeArguments)
	case Nullable:
		if value.Element == nil {
			return nil, false
		}
		return c.goTypeForNativeStorage(*value.Element)
	case GoPointer:
		if value.Element == nil {
			return nil, false
		}
		element, ok := c.goTypeForNativeStorage(*value.Element)
		if !ok {
			return nil, false
		}
		return gotypes.NewPointer(element), true
	case Array:
		if value.Element == nil {
			return nil, false
		}
		element, ok := c.goTypeForNativeStorage(*value.Element)
		if !ok {
			return nil, false
		}
		return gotypes.NewSlice(element), true
	case FixedArray:
		if value.Element == nil {
			return nil, false
		}
		element, ok := c.goTypeForNativeStorage(*value.Element)
		if !ok {
			return nil, false
		}
		return gotypes.NewArray(element, value.Length), true
	case Map:
		if value.Key == nil || value.Element == nil {
			return nil, false
		}
		key, keyOK := c.goTypeForNativeStorage(*value.Key)
		element, elementOK := c.goTypeForNativeStorage(*value.Element)
		if !keyOK || !elementOK {
			return nil, false
		}
		return gotypes.NewMap(key, element), true
	case Object:
		names := make([]string, 0, len(value.Fields))
		for name := range value.Fields {
			names = append(names, name)
		}
		sort.Strings(names)
		fields := make([]*gotypes.Var, len(names))
		tags := make([]string, len(names))
		for index, name := range names {
			fieldType, ok := c.goTypeForNativeStorage(value.Fields[name])
			if !ok {
				return nil, false
			}
			goName := value.FieldNames[name]
			if goName == "" {
				goName = name
			}
			fields[index] = gotypes.NewField(gotoken.NoPos, nil, goName, fieldType, false)
			tags[index] = `json:"` + name + `"`
		}
		return gotypes.NewStruct(fields, tags), true
	case Function:
		if goTypeNameObject(value.GoType) != nil {
			return value.GoType, true
		}
		parameters := make([]*gotypes.Var, len(value.Parameters))
		for index, parameter := range value.Parameters {
			parameterType, ok := c.goTypeForNativeStorage(parameter)
			if !ok {
				return nil, false
			}
			if value.Variadic && index == len(value.Parameters)-1 {
				parameterType = gotypes.NewSlice(parameterType)
			}
			parameters[index] = gotypes.NewVar(gotoken.NoPos, nil, "", parameterType)
		}
		if value.Result == nil {
			return nil, false
		}
		var results []*gotypes.Var
		switch value.Result.Kind {
		case Void:
		case Result:
			if value.Result.Element == nil {
				return nil, false
			}
			if value.Result.Element.Kind != Void {
				resultType, ok := c.goTypeForNativeStorage(*value.Result.Element)
				if !ok {
					return nil, false
				}
				results = append(results, gotypes.NewVar(gotoken.NoPos, nil, "", resultType))
			}
			results = append(results, gotypes.NewVar(gotoken.NoPos, nil, "", gotypes.Universe.Lookup("error").Type()))
		case MultiValue:
			results = make([]*gotypes.Var, len(value.Result.Results))
			for index, result := range value.Result.Results {
				resultType, ok := c.goTypeForNativeStorage(result)
				if !ok {
					return nil, false
				}
				results[index] = gotypes.NewVar(gotoken.NoPos, nil, "", resultType)
			}
		default:
			resultType, ok := c.goTypeForNativeStorage(*value.Result)
			if !ok {
				return nil, false
			}
			results = []*gotypes.Var{gotypes.NewVar(gotoken.NoPos, nil, "", resultType)}
		}
		return gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(parameters...), gotypes.NewTuple(results...), value.Variadic), true
	case GoChannel:
		if value.Element == nil {
			return nil, false
		}
		element, ok := c.goTypeForNativeStorage(*value.Element)
		if !ok {
			return nil, false
		}
		direction := gotypes.SendRecv
		switch value.Name {
		case "GoSendChannel":
			direction = gotypes.SendOnly
		case "GoReceiveChannel":
			direction = gotypes.RecvOnly
		}
		return gotypes.NewChan(direction, element), true
	default:
		return goTypeOf(value)
	}
}

func (c *Checker) instantiateNativeStorageType(named *gotypes.Named, arguments []Type) (gotypes.Type, bool) {
	if len(arguments) == 0 {
		return named, true
	}
	goArguments := make([]gotypes.Type, len(arguments))
	ready := true
	for index, argument := range arguments {
		resolved, ok := c.goTypeForNativeStorage(argument)
		if !ok {
			return nil, false
		}
		goArguments[index] = resolved
		ready = ready && comparableStorageReady(resolved, map[gotypes.Type]bool{})
	}
	validate := c.nativeInterfaceArgumentsReady && ready && named.Origin().Underlying() != nil
	for i := 0; i < named.TypeParams().Len(); i++ {
		parameter := named.TypeParams().At(i)
		if _, source := c.nativeInterfaceBounds[parameter]; source || c.deferredParameterBounds[parameter] {
			// Source applications are checked against complete source method
			// contracts, not against these provisional Go storage method sets.
			validate = false
			break
		}
	}
	instantiated, err := gotypes.Instantiate(nil, named, goArguments, validate)
	return instantiated, err == nil
}

func (c *Checker) declareStructMethod(symbol *structSymbol, method *ast.MethodDecl) {
	if _, exists := symbol.fields[method.Name]; exists {
		c.report(method.Span, fmt.Sprintf("struct member %q conflicts with a field", method.Name))
		return
	}
	if _, exists := symbol.methods[method.Name]; exists {
		c.report(method.Span, fmt.Sprintf("duplicate struct method %q", method.Name))
		return
	}
	var methodTypeParameters []Type
	if !method.External {
		for _, parameter := range method.TypeParameters {
			if _, exists := symbol.typeParamScope[parameter.Name]; exists {
				c.report(parameter.Span, fmt.Sprintf("generic struct method type parameter %q conflicts with a struct type parameter", parameter.Name))
			}
		}
		var methodScope map[string]Type
		methodTypeParameters, methodScope = c.declareTypeParameters(method.TypeParameters, "generic struct method")
		c.methodTypeParameters[method] = methodScope
		c.pushTypeParameterScope(methodScope)
		defer c.popTypeParameterScope()
	}
	parameters := make([]Type, len(method.Parameters))
	for i, parameter := range method.Parameters {
		resolved := c.resolveType(parameter.Type)
		if resolved.Kind == Void {
			c.report(parameter.Type.Span, "parameters cannot have type void")
		}
		c.rejectResultValueType(resolved, parameter.Type.Span, "parameters")
		c.rejectTaskAPIType(resolved, parameter.Type.Span, "method parameters")
		parameters[i] = c.callableParameterType(parameter, resolved)
	}
	result := c.resolveType(method.ReturnType)
	c.rejectTaskAPIType(result, method.ReturnType.Span, "method return types")
	method.GoName = memberGoName(method.Name, method.Visibility)
	if len(methodTypeParameters) == 0 {
		for _, fieldName := range symbol.embedded {
			if generatedIdentifier(symbol.fields[fieldName].goName) == generatedIdentifier(method.GoName) {
				c.report(method.NameSpan, fmt.Sprintf("struct method %q conflicts with embedded field %q in Go", method.Name, fieldName))
				return
			}
		}
	}
	methodType := Type{Kind: Function, Name: "function", Parameters: parameters, Variadic: hasVariadicParameter(method.Parameters), Result: &result}
	if len(methodTypeParameters) != 0 {
		methodType.TypeParameters = methodTypeParameters
		methodType.Generic = true
	}
	symbol.methods[method.Name] = methodSymbol{
		typeInfo:   methodType,
		visibility: method.Visibility, pointerReceiver: method.PointerReceiver,
		goName: method.GoName, declarationSpan: method.NameSpan,
	}
}

func (c *Checker) declareReceiverMethods(program *ast.Program) {
	for _, declaration := range program.Declarations {
		method, ok := declaration.(*ast.MethodDecl)
		if !ok {
			continue
		}
		receiverRef := method.ReceiverType
		nullableReceiver := receiverRef.Nullable
		method.PointerReceiver = receiverRef.IsPointer()
		if method.PointerReceiver && receiverRef.Pointee != nil {
			receiverRef = *receiverRef.Pointee
		}
		if nullableReceiver || receiverRef.Nullable || receiverRef.Qualifier != "" || receiverRef.Name == "" || receiverRef.IsArray() || receiverRef.IsPointer() || receiverRef.IsFunction() || receiverRef.IsObject() {
			c.report(method.ReceiverType.Span, "external method receiver must be a native struct value or pointer, or a defined type value or pointer")
			continue
		}
		structure := c.structs[receiverRef.Name]
		if structure != nil {
			if structure.declarationSpan.Path != method.Span.Path {
				c.report(method.ReceiverType.Span, fmt.Sprintf("external method receiver %s must be declared in the same module", receiverRef.Name))
				continue
			}
			typeParameterScope, valid := c.prepareReceiverTypeParameters(method, structure.typeParameters, receiverRef.GenericArguments, "generic struct")
			if !valid {
				continue
			}
			c.receiverTypeParameters[method] = typeParameterScope
			c.pushTypeParameterScope(typeParameterScope)
			c.declareStructMethod(structure, method)
			c.popTypeParameterScope()
			continue
		}
		named := c.nativeTypes[receiverRef.Name]
		if named == nil {
			c.report(method.ReceiverType.Span, fmt.Sprintf("external method receiver %s is not a native struct or defined type", formatTypeRefForDiagnostic(method.ReceiverType)))
			continue
		}
		if named.declaration.NameSpan.Path != method.Span.Path {
			c.report(method.ReceiverType.Span, fmt.Sprintf("external method receiver %s must be declared in the same module", receiverRef.Name))
			continue
		}
		if named.declaration.Alias {
			c.report(method.ReceiverType.Span, fmt.Sprintf("external method receiver %s is an alias; methods require a distinct defined type", receiverRef.Name))
			continue
		}
		typeParameterScope, valid := c.prepareReceiverTypeParameters(method, named.typeParameters, receiverRef.GenericArguments, "generic defined type")
		if !valid {
			continue
		}
		c.receiverTypeParameters[method] = typeParameterScope
		c.pushTypeParameterScope(typeParameterScope)
		resolved := c.resolveNativeType(named)
		if resolved.Kind == Invalid {
			c.popTypeParameterScope()
			continue
		}
		if base, ok := resolved.GoType.(*gotypes.Named); ok {
			switch base.Underlying().(type) {
			case *gotypes.Pointer, *gotypes.Interface:
				c.report(method.ReceiverType.Span, fmt.Sprintf("defined type %s has a pointer or interface underlying type and cannot declare Go receiver methods", receiverRef.Name))
				c.popTypeParameterScope()
				continue
			}
		}
		c.declareNativeTypeMethod(named, method)
		c.popTypeParameterScope()
	}
}

func (c *Checker) prepareReceiverTypeParameters(method *ast.MethodDecl, targetParameters []Type, receiverArguments []ast.TypeRef, targetKind string) (map[string]Type, bool) {
	if len(targetParameters) == 0 {
		if len(method.TypeParameters) != 0 || len(receiverArguments) != 0 {
			c.report(method.ReceiverType.Span, fmt.Sprintf("non-generic receiver type %s cannot declare receiver type parameters", formatTypeRefForDiagnostic(method.ReceiverType)))
			return nil, false
		}
		return nil, true
	}
	valid := true
	if len(method.TypeParameters) != len(targetParameters) {
		c.report(method.NameSpan, fmt.Sprintf("external method on %s %s requires %d receiver type parameters, got %d", targetKind, formatTypeRefForDiagnostic(method.ReceiverType), len(targetParameters), len(method.TypeParameters)))
		valid = false
	}
	if len(receiverArguments) != len(targetParameters) {
		c.report(method.ReceiverType.Span, fmt.Sprintf("external method receiver %s requires %d type arguments, got %d", formatTypeRefForDiagnostic(method.ReceiverType), len(targetParameters), len(receiverArguments)))
		valid = false
	}
	_, declared := c.declareTypeParameters(method.TypeParameters, "generic receiver method")
	scope := make(map[string]Type, len(declared))
	for index, parameter := range method.TypeParameters {
		if _, exists := declared[parameter.Name]; !exists || index >= len(targetParameters) {
			continue
		}
		// Semantically use the declaration's parameter identity so existing
		// generic member substitution remains positional. The source binder may
		// use a different name; code generation retains that spelling from its
		// TypeRef while checking uses the target parameter and its constraint.
		scope[parameter.Name] = targetParameters[index]
	}
	for index, argument := range receiverArguments {
		if index >= len(method.TypeParameters) {
			break
		}
		parameter := method.TypeParameters[index]
		if argument.Name != parameter.Name || argument.Qualifier != "" || argument.Nullable || argument.IsArray() || argument.IsPointer() || argument.IsFunction() || argument.IsObject() || len(argument.GenericArguments) != 0 {
			c.report(argument.Span, fmt.Sprintf("receiver type argument %d must be receiver type parameter %s", index+1, parameter.Name))
			valid = false
		}
	}
	return scope, valid
}

func (c *Checker) declareNativeTypeMethod(symbol *nativeTypeSymbol, method *ast.MethodDecl) {
	if symbol == nil || c.resolveNativeType(symbol).Kind == Invalid {
		return
	}
	method.GoName = memberGoName(method.Name, method.Visibility)
	methodUnderlying := c.nativeDefinedUnderlying(symbol, symbol.typeInfo)
	if methodUnderlying.Kind == Struct {
		if structure := c.structs[methodUnderlying.Name]; structure != nil {
			for fieldName, field := range structure.fields {
				if field.goName == method.GoName {
					c.report(method.Span, fmt.Sprintf("defined type method %q conflicts with underlying struct field %q", method.Name, fieldName))
					return
				}
			}
		}
	}
	if _, exists := symbol.methods[method.Name]; exists {
		c.report(method.Span, fmt.Sprintf("duplicate defined type method %q", method.Name))
		return
	}
	parameters := make([]Type, len(method.Parameters))
	for index, parameter := range method.Parameters {
		resolved := c.resolveType(parameter.Type)
		if resolved.Kind == Void {
			c.report(parameter.Type.Span, "parameters cannot have type void")
		}
		c.rejectResultValueType(resolved, parameter.Type.Span, "parameters")
		c.rejectTaskAPIType(resolved, parameter.Type.Span, "method parameters")
		parameters[index] = c.callableParameterType(parameter, resolved)
	}
	result := c.resolveType(method.ReturnType)
	c.rejectTaskAPIType(result, method.ReturnType.Span, "method return types")
	methodType := Type{Kind: Function, Name: "function", Parameters: parameters, Variadic: hasVariadicParameter(method.Parameters), Result: &result}
	symbol.methods[method.Name] = methodSymbol{
		typeInfo: methodType, visibility: method.Visibility, pointerReceiver: method.PointerReceiver,
		goName: method.GoName, declarationSpan: method.NameSpan,
	}

	named, namedOK := symbol.typeInfo.GoType.(*gotypes.Named)
	signature, signatureOK := goTypeOf(methodType)
	if !namedOK || !signatureOK {
		return
	}
	callable, ok := signature.(*gotypes.Signature)
	if !ok {
		return
	}
	receiverType := gotypes.Type(named)
	if method.PointerReceiver {
		receiverType = gotypes.NewPointer(named)
	}
	receiver := gotypes.NewVar(gotoken.NoPos, nil, method.ReceiverName, receiverType)
	methodSignature := gotypes.NewSignatureType(receiver, nil, nil, callable.Params(), callable.Results(), callable.Variadic())
	named.AddMethod(gotypes.NewFunc(gotoken.NoPos, nil, method.GoName, methodSignature))
}

func (c *Checker) validateStructValueCycles(program *ast.Program) {
	for _, declaration := range program.Declarations {
		decl, ok := declaration.(*ast.StructDecl)
		if !ok {
			continue
		}
		for _, field := range decl.Fields {
			symbol := c.structs[decl.Name]
			if symbol == nil {
				continue
			}
			fieldSymbol, exists := symbol.fields[field.Name]
			if exists && c.typeContainsStructByValue(fieldSymbol.typeInfo, decl.Name, map[string]bool{}) {
				c.report(field.Type.Span, fmt.Sprintf("struct %s recursively contains itself by value through field %q; use an explicit pointer, slice, or map indirection", decl.Name, field.Name))
			}
		}
	}
}

func (c *Checker) typeContainsStructByValue(value Type, target string, visiting map[string]bool) bool {
	switch value.Kind {
	case Struct:
		if value.Name == target {
			return true
		}
		if visiting[value.Name] {
			return false
		}
		visiting[value.Name] = true
		defer delete(visiting, value.Name)
		if symbol := c.structs[value.Name]; symbol != nil {
			bindings := nativeStructBindings(symbol, value)
			for _, field := range symbol.fields {
				if c.typeContainsStructByValue(c.substituteNativeTypeParameters(field.typeInfo, bindings), target, visiting) {
					return true
				}
			}
		}
	case GoNamed:
		if symbol := c.nativeDefinedSymbol(value); symbol != nil {
			name := symbol.declaration.Name
			if visiting[name] {
				return false
			}
			visiting[name] = true
			defer delete(visiting, name)
			return c.typeContainsStructByValue(c.nativeDefinedUnderlying(symbol, value), target, visiting)
		}
	case FixedArray:
		return value.Element != nil && c.typeContainsStructByValue(*value.Element, target, visiting)
	case Object:
		for _, field := range value.Fields {
			if c.typeContainsStructByValue(field, target, visiting) {
				return true
			}
		}
	}
	return false
}

func (c *Checker) checkStruct(decl *ast.StructDecl) {
	symbol := c.structs[decl.Name]
	if symbol != nil && symbol.declaration == decl {
		for _, v := range decl.Variants {
			for i := range v.Parameters {
				c.checkParameterBoundary(&v.Parameters[i], symbol.fields[decl.Fields[v.FirstField+i].Name].typeInfo)
			}
		}
	}
	if symbol != nil {
		c.pushTypeParameterScope(symbol.typeParamScope)
		defer c.popTypeParameterScope()
	}
	for _, method := range decl.Methods {
		c.pushTypeParameterScope(c.methodTypeParameters[method])
		c.checkStructMethod(method, "this", decl.Name)
		c.popTypeParameterScope()
	}
}

func (c *Checker) checkStructMethod(method *ast.MethodDecl, receiverName, structName string) {
	previousDependency := c.globalDependencyOwner
	c.globalDependencyOwner = nativeMethodDependency(method.NameSpan)
	defer func() { c.globalDependencyOwner = previousDependency }()
	previousFlow := c.enterCallableFlow()
	defer c.leaveCallableFlow(previousFlow)
	c.validateLabels(method.Body)
	valueReceiver := Type{Kind: Struct, Name: structName}
	if method.External {
		receiverRef := method.ReceiverType
		if receiverRef.IsPointer() && receiverRef.Pointee != nil {
			receiverRef = *receiverRef.Pointee
		}
		valueReceiver = c.resolveType(receiverRef)
	} else if symbol := c.structs[structName]; symbol != nil {
		valueReceiver = symbol.typeInfo
		if len(symbol.typeParameters) != 0 {
			valueReceiver.TypeArguments = append([]Type(nil), symbol.typeParameters...)
			valueReceiver.TypeParameters = nil
			valueReceiver.Generic = false
		}
	}
	receiver := valueReceiver
	method.ReceiverContractParameters = receiverContractParameters(valueReceiver.TypeArguments)
	if method.External {
		if symbol := c.structs[structName]; symbol != nil {
			method.ReceiverTypeParameters = receiverTypeParameters(method.TypeParameters, symbol.declaration.TypeParameters, valueReceiver.TypeArguments)
		}
	}
	if method.PointerReceiver {
		receiver = Type{Kind: GoPointer, Name: "*" + structName, Element: &valueReceiver}
	}
	c.pushScope()
	c.declareLocal(receiverName, receiver, true, nil, method.ReceiverNameSpan)
	if method.External {
		scope := c.scopes[len(c.scopes)-1]
		symbol := scope[receiverName]
		symbol.declarationSpan = method.ReceiverNameSpan
		scope[receiverName] = symbol
	}
	for i := range method.Parameters {
		parameter := &method.Parameters[i]
		t := c.resolveType(parameter.Type)
		c.checkParameterBoundary(parameter, t)
		c.rejectResultValueType(t, parameter.Type.Span, "parameters")
		c.declareLocal(parameter.Name, t, false, nil, parameter.Span)
	}
	previousControl := c.enterCallableControl()
	c.result = c.resolveType(method.ReturnType)
	c.declareNamedResults(&method.ReturnType)
	c.checkBlock(method.Body, false)
	if c.result.Kind != Void && !blockTerminates(method.Body) {
		c.report(method.Span, fmt.Sprintf("method %q may complete without returning %s", method.Name, c.result.String()))
	}
	c.callableControlState = previousControl
	c.popScope()
}

func (c *Checker) checkNativeTypeMethod(method *ast.MethodDecl, receiverName, typeName string) {
	previousDependency := c.globalDependencyOwner
	c.globalDependencyOwner = nativeMethodDependency(method.NameSpan)
	defer func() { c.globalDependencyOwner = previousDependency }()
	previousFlow := c.enterCallableFlow()
	defer c.leaveCallableFlow(previousFlow)
	c.validateLabels(method.Body)
	symbol := c.nativeTypes[typeName]
	if symbol == nil {
		return
	}
	receiverRef := method.ReceiverType
	if receiverRef.IsPointer() && receiverRef.Pointee != nil {
		receiverRef = *receiverRef.Pointee
	}
	valueReceiver := c.resolveType(receiverRef)
	if valueReceiver.Kind == Invalid || symbol.declaration.Alias {
		return
	}
	receiver := valueReceiver
	method.ReceiverContractParameters = receiverContractParameters(valueReceiver.TypeArguments)
	method.ReceiverTypeParameters = receiverTypeParameters(method.TypeParameters, symbol.declaration.TypeParameters, valueReceiver.TypeArguments)
	if method.PointerReceiver {
		pointerType := gotypes.NewPointer(valueReceiver.GoType)
		receiver = Type{Kind: GoPointer, Name: "*" + typeName, Element: &valueReceiver, GoType: pointerType}
	}
	c.pushScope()
	c.declareLocal(receiverName, receiver, true, nil, method.ReceiverNameSpan)
	scope := c.scopes[len(c.scopes)-1]
	receiverSymbol := scope[receiverName]
	receiverSymbol.declarationSpan = method.ReceiverNameSpan
	scope[receiverName] = receiverSymbol
	for i := range method.Parameters {
		parameter := &method.Parameters[i]
		parameterType := c.resolveType(parameter.Type)
		c.checkParameterBoundary(parameter, parameterType)
		c.rejectResultValueType(parameterType, parameter.Type.Span, "parameters")
		c.declareLocal(parameter.Name, parameterType, false, nil, parameter.Span)
	}
	previousControl := c.enterCallableControl()
	c.result = c.resolveType(method.ReturnType)
	c.declareNamedResults(&method.ReturnType)
	c.checkBlock(method.Body, false)
	if c.result.Kind != Void && !blockTerminates(method.Body) {
		c.report(method.Span, fmt.Sprintf("method %q may complete without returning %s", method.Name, c.result.String()))
	}
	c.callableControlState = previousControl
	c.popScope()
}
