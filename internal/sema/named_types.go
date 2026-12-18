package sema

import (
	"fmt"
	gotoken "go/token"
	gotypes "go/types"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

func (c *Checker) predeclareNamedTypes(program *ast.Program) {
	for _, declaration := range program.Declarations {
		switch declaration := declaration.(type) {
		case *ast.ClassDecl:
			class := declaration
			if _, exists := c.classes[class.Name]; !exists {
				typeParameters, typeParamScope := c.declareTypeParameters(class.TypeParameters, "generic class")
				goNamed := newNativeGoNamed(class.Name, typeParameters, gotypes.NewStruct(nil, nil))
				c.classes[class.Name] = &classSymbol{
					declarationSpan: class.NameSpan, typeParameters: typeParameters, typeParamScope: typeParamScope, goNamed: goNamed,
				}
			}
		case *ast.InterfaceDecl:
			if _, exists := c.interfaces[declaration.Name]; !exists {
				typeParameters, typeParamScope := c.declareTypeParameters(declaration.TypeParameters, "generic interface")
				goNamed := newNativeGoNamed(declaration.Name, typeParameters, gotypes.NewInterfaceType(nil, nil).Complete())
				c.interfaces[declaration.Name] = &interfaceSymbol{
					methods: map[string]methodSymbol{}, typeParameters: typeParameters, typeParamScope: typeParamScope,
					declarationSpan: declaration.NameSpan, goNamed: goNamed,
				}
			}
		case *ast.StructDecl:
			if _, exists := c.structs[declaration.Name]; !exists {
				typeParameters, typeParamScope := c.declareTypeParameters(declaration.TypeParameters, "generic struct")
				fields := map[string]Type{}
				fieldNames := map[string]string{}
				goNamed := newNativeGoNamed(declaration.Name, typeParameters, nil)
				c.structs[declaration.Name] = &structSymbol{
					fields: map[string]fieldSymbol{}, methods: map[string]methodSymbol{}, declarationSpan: declaration.NameSpan,
					typeParameters: typeParameters, typeParamScope: typeParamScope, goNamed: goNamed,
					typeInfo: Type{Kind: Struct, Name: declaration.Name, Fields: fields, FieldNames: fieldNames, TypeParameters: typeParameters, Generic: len(typeParameters) != 0},
				}
			}
		case *ast.TypeDecl:
			if _, exists := c.nativeTypes[declaration.Name]; !exists {
				typeParameters, typeParamScope := c.declareDefinedTypeParameters(declaration)
				symbol := &nativeTypeSymbol{
					declaration: declaration, typeInfo: Type{Kind: Invalid, Name: declaration.Name}, methods: map[string]methodSymbol{},
					typeParameters: typeParameters, typeParamScope: typeParamScope,
				}
				if !declaration.Alias {
					object := gotypes.NewTypeName(gotoken.NoPos, nil, declaration.Name, nil)
					symbol.goNamed = gotypes.NewNamed(object, nil, nil)
					parameters := make([]*gotypes.TypeParam, 0, len(typeParameters))
					for _, parameter := range typeParameters {
						if goParameter, ok := parameter.GoType.(*gotypes.TypeParam); ok {
							parameters = append(parameters, goParameter)
						}
					}
					if len(parameters) == len(typeParameters) && len(parameters) != 0 {
						symbol.goNamed.SetTypeParams(parameters)
					}
					symbol.typeInfo = Type{
						Kind: GoNamed, Name: declaration.Name, GoType: symbol.goNamed,
						TypeParameters: typeParameters, Generic: len(typeParameters) != 0,
					}
				}
				c.nativeTypes[declaration.Name] = symbol
			}
		case *ast.EnumDecl:
			if _, exists := c.nativeTypes[declaration.Name]; !exists {
				typeDeclaration := &ast.TypeDecl{
					Name: declaration.Name, NameSpan: declaration.NameSpan, Underlying: declaration.Underlying, Span: declaration.Span,
				}
				c.nativeTypes[declaration.Name] = &nativeTypeSymbol{
					declaration: typeDeclaration, typeInfo: Type{Kind: Invalid, Name: declaration.Name}, methods: map[string]methodSymbol{},
				}
			}
			members := make(map[string]*ast.EnumMember, len(declaration.Members))
			for index := range declaration.Members {
				member := &declaration.Members[index]
				if _, duplicate := members[member.Name]; duplicate {
					c.report(member.Span, fmt.Sprintf("duplicate enum member %q", member.Name))
				} else {
					members[member.Name] = member
				}
			}
			c.enums[declaration.Name] = &enumSymbol{declaration: declaration, members: members}
		}
	}
}

func (c *Checker) predeclareInterfaceNames(program *ast.Program) {
	for _, declaration := range program.Declarations {
		if alias, ok := declaration.(*ast.TypeDecl); ok && alias.Alias {
			c.nativeInterfaceAliases[alias.Name] = alias.Underlying
		}
		decl, ok := declaration.(*ast.InterfaceDecl)
		if !ok {
			continue
		}
		if !decl.Constraint {
			c.nativeInterfaceDeclarations[decl.Name] = decl
			continue
		}
		if _, exists := c.interfaces[decl.Name]; exists {
			continue
		}
		object := gotypes.NewTypeName(gotoken.NoPos, nil, decl.Name, nil)
		c.interfaces[decl.Name] = &interfaceSymbol{
			methods: map[string]methodSymbol{}, declarationSpan: decl.NameSpan,
			goNamed: gotypes.NewNamed(object, nil, nil), constraint: true,
			constraintDeclaration: decl,
		}
	}
	// Bind all constraint parameters while every constraint name already has
	// a stable identity. Bounds referencing source constraints finish later.
	for _, declaration := range program.Declarations {
		decl, ok := declaration.(*ast.InterfaceDecl)
		if !ok || !decl.Constraint {
			continue
		}
		symbol := c.interfaces[decl.Name]
		if symbol.constraintDeclaration != decl {
			continue
		}
		identities := append([]ast.TypeParameter(nil), decl.TypeParameters...)
		for i := range identities {
			identities[i].Constraint = nil
		}
		symbol.typeParameters, symbol.typeParamScope = c.declareTypeParameters(identities, "generic constraint")
		for _, parameter := range decl.TypeParameters {
			if identity, ok := symbol.typeParamScope[parameter.Name].GoType.(*gotypes.TypeParam); ok && parameter.Constraint != nil {
				c.deferredParameterBounds[identity] = true
			}
		}
		parameters := make([]*gotypes.TypeParam, len(symbol.typeParameters))
		for i, parameter := range symbol.typeParameters {
			parameters[i] = parameter.GoType.(*gotypes.TypeParam)
		}
		symbol.goNamed.SetTypeParams(parameters)
	}
}

func (c *Checker) declareNativeConstraints(program *ast.Program) {
	c.nativeConstraintsReady = true
	for _, declaration := range program.Declarations {
		decl, ok := declaration.(*ast.InterfaceDecl)
		if !ok || !decl.Constraint {
			continue
		}
		c.completeNativeConstraint(c.interfaces[decl.Name])
	}
}

func (c *Checker) completeNativeConstraint(symbol *interfaceSymbol) {
	if symbol == nil || symbol.goNamed == nil || symbol.goNamed.Underlying() != nil {
		return
	}
	if c.sourceConstraintCompletionDeferred(symbol) {
		return
	}
	decl := symbol.constraintDeclaration
	if decl == nil {
		return
	}
	if symbol.constraintResolving {
		c.report(decl.NameSpan, fmt.Sprintf("constraint declaration cycle involving %s", decl.Name))
		return
	}
	symbol.constraintResolving = true
	defer func() { symbol.constraintResolving = false }()
	// A dependency must resolve in its own declaration scope, never in the
	// scope of the class/function/constraint that happened to reference it.
	previousScopes := c.typeParameterScopes
	c.typeParameterScopes = nil
	defer func() { c.typeParameterScopes = previousScopes }()
	c.completeNativeTypeParameterBounds(decl.TypeParameters, symbol.typeParamScope, nil, true)
	c.pushTypeParameterScope(symbol.typeParamScope)
	defer c.popTypeParameterScope()
	storageParameters := map[*gotypes.TypeParam]bool{}
	storageBoundReady := func(parameter *gotypes.TypeParam) bool {
		// Go installs all declaration bounds before reading its interface body.
		if symbol.typeParamScope[parameter.Obj().Name()].GoType != parameter || c.deferredParameterBounds[parameter] {
			return false
		}
		storageParameters[parameter] = true
		return true
	}
	var terms []*gotypes.Term
	var methods []*gotypes.Func
	var operands []constraintOperand
	hasSourceMethods := false
	restricted := false
	deferred := false
	valid := true
	if !decl.Intersection && len(decl.Terms) > 100 {
		c.report(decl.Span, "constraint declarations cannot contain more than 100 terms because the Go toolchain cannot compile larger unions")
		valid = false
	}
	for _, term := range decl.Terms {
		operand := c.resolveConstraintOperand(term, storageBoundReady)
		if !operand.valid {
			valid = false
			continue
		}
		operands = append(operands, operand)
		hasSourceMethods = hasSourceMethods || operand.sourceMethods != nil
		if !decl.Intersection && len(decl.Terms) > 1 && (!operand.restricted || len(operand.methods) != 0 || operand.comparable) {
			c.report(term.Span, "constraint union operands must be type sets without method or comparable requirements; use '&' to compose interfaces")
			valid = false
			continue
		}
		var compatible bool
		methods, compatible = c.mergeConstraintMethods(methods, operand.methods, term.Span)
		valid = valid && compatible
		symbol.constraintComparable = symbol.constraintComparable || operand.comparable
		if !operand.restricted {
			continue
		}
		candidates, shapes := operand.terms, operand.shapes
		if len(candidates) == 0 {
			c.report(term.Span, "constraint intersection has no common types")
			valid = false
			continue
		}
		if deferred {
			continue
		}
		if decl.Intersection && restricted {
			var problem string
			terms, symbol.constraintTermTypes, problem = c.intersectConstraintTerms(terms, symbol.constraintTermTypes, candidates, shapes)
			if problem == unresolvedConstraintIntersection && len(symbol.typeParameters) != 0 {
				deferred = true
			} else if problem != "" {
				c.report(term.Span, problem)
				valid = false
			}
			continue
		}
		restricted = true
		for i, candidate := range candidates {
			for _, existing := range terms {
				if typeSetTermsOverlap(existing, candidate) {
					c.report(term.Span, fmt.Sprintf("constraint term %s overlaps an earlier term", formatTypeSetTermForDiagnostic(term)))
					valid = false
					break
				}
			}
			terms = append(terms, candidate)
			symbol.constraintTermTypes = append(symbol.constraintTermTypes, shapes[i])
		}
	}
	if valid && len(storageParameters) != 0 {
		// An unconstrained parameter could gain comparability at a later
		// instantiation, changing the type set we are about to normalize.
		for _, parameter := range decl.TypeParameters {
			if identity, ok := symbol.typeParamScope[parameter.Name].GoType.(*gotypes.TypeParam); ok &&
				storageParameters[identity] && !gotypes.Comparable(identity) {
				c.report(parameter.NameSpan, fmt.Sprintf("comparable constraint operand requires a comparable bound for %s", parameter.Name))
				valid = false
			}
		}
	}
	if symbol.constraintComparable && !deferred {
		terms, symbol.constraintTermTypes = comparableConstraintTerms(terms, symbol.constraintTermTypes, constraintTypeHasParameters)
	}
	if valid && restricted && !deferred && len(terms) == 0 {
		c.report(decl.Span, "constraint intersection has no common types")
		valid = false
	}
	if len(terms) > 100 && (decl.Intersection || len(decl.Terms) <= 100) {
		c.report(decl.Span, "expanded constraint declarations cannot contain more than 100 terms because the Go toolchain cannot compile larger unions")
		valid = false
	}
	var embedded []gotypes.Type
	if valid && deferred {
		// Preserve the Go embeddings and the corresponding source shapes so
		// references can resolve the overlap after substituting arguments.
		symbol.constraintTermTypes = nil
		for _, operand := range operands {
			if operand.restricted {
				if len(operand.terms) > 100 {
					c.report(decl.Span, "expanded constraint declarations cannot contain more than 100 terms because the Go toolchain cannot compile larger unions")
					valid = false
					break
				}
				embedded = append(embedded, gotypes.NewUnion(operand.terms))
				symbol.constraintTermGroups = append(symbol.constraintTermGroups, operand.shapes)
			}
		}
	} else if valid && restricted {
		embedded = []gotypes.Type{gotypes.NewUnion(terms)}
	}
	if valid && symbol.constraintComparable {
		embedded = append(embedded, gotypes.Universe.Lookup("comparable").Type())
	}
	if valid && hasSourceMethods {
		var compatible bool
		symbol.constraintSourceMethods, compatible = c.composeSourceConstraintMethods(decl, operands)
		valid = valid && compatible
		for _, operand := range operands {
			symbol.constraintRawMethods = append(symbol.constraintRawMethods, operand.rawMethodContracts()...)
		}
	}
	if !valid {
		embedded = nil
		methods = nil
		symbol.constraintTermGroups = nil
		symbol.constraintSourceMethods = nil
	}
	constraint := gotypes.NewInterfaceType(methods, embedded)
	constraint.Complete()
	symbol.goNamed.SetUnderlying(constraint)
	symbol.constraintValid = valid
	if valid && symbol.constraintComparable {
		symbol.constraintComparableParameters, symbol.constraintUntrackedComparable = comparableOperandParameters(operands)
	}
	if valid && len(storageParameters) != 0 {
		symbol.constraintStorageParameters = storageParameters
	}
}

func typeSetTermsOverlap(left, right *gotypes.Term) bool {
	if left == nil || right == nil {
		return false
	}
	leftType, rightType := left.Type(), right.Type()
	if left.Tilde() && right.Tilde() {
		return gotypes.Identical(leftType, rightType)
	}
	if left.Tilde() {
		return gotypes.Identical(leftType, rightType.Underlying())
	}
	if right.Tilde() {
		return gotypes.Identical(rightType, leftType.Underlying())
	}
	return gotypes.Identical(leftType, rightType)
}

func formatTypeSetTermForDiagnostic(term ast.TypeSetTerm) string {
	prefix := ""
	if term.Underlying {
		prefix = "~"
	}
	return prefix + formatTypeRefForDiagnostic(term.Type)
}

func newNativeGoNamed(name string, typeParameters []Type, underlying gotypes.Type) *gotypes.Named {
	object := gotypes.NewTypeName(gotoken.NoPos, nil, name, nil)
	named := gotypes.NewNamed(object, underlying, nil)
	parameters := make([]*gotypes.TypeParam, 0, len(typeParameters))
	for _, parameter := range typeParameters {
		if goParameter, ok := parameter.GoType.(*gotypes.TypeParam); ok {
			parameters = append(parameters, goParameter)
		}
	}
	if len(parameters) == len(typeParameters) && len(parameters) != 0 {
		named.SetTypeParams(parameters)
	}
	return named
}

func (c *Checker) declareNativeTypes(program *ast.Program) {
	for _, declaration := range program.Declarations {
		switch declaration := declaration.(type) {
		case *ast.TypeDecl:
			c.resolveNativeType(c.nativeTypes[declaration.Name])
		case *ast.EnumDecl:
			c.resolveNativeType(c.nativeTypes[declaration.Name])
		}
	}
}

func enumMemberGoName(enumName, memberName string) string {
	return enumName + memberGoName(memberName, ast.Public)
}

func (c *Checker) ensureEnumChecked(decl *ast.EnumDecl) {
	switch c.enumChecks[decl] {
	case globalBindingChecking:
		c.report(decl.NameSpan, "enum has an initialization cycle")
		return
	case globalBindingChecked:
		return
	}
	c.enumChecks[decl] = globalBindingChecking
	dependency := c.initializerChecker()
	dependency.checkEnum(decl)
	c.finishInitializerCheck(dependency)
	c.enumChecks[decl] = globalBindingChecked
}

func (c *Checker) checkEnum(declaration *ast.EnumDecl) {
	symbol := c.nativeTypes[declaration.Name]
	typeInfo := c.resolveNativeType(symbol)
	underlying := c.resolveType(declaration.Underlying)
	if underlying.Kind != Invalid && underlying.Kind != String && !underlying.IsInteger() {
		c.report(declaration.Underlying.Span, fmt.Sprintf("enum underlying type must be an integer type or string, got %s", underlying.String()))
	}
	if len(declaration.Members) == 0 {
		c.report(declaration.Span, "enum must declare at least one member")
		return
	}
	// Enum initializers become literal constants in the generated package.
	previousFolded := c.inFoldedExpression
	c.inFoldedExpression = true
	defer func() { c.inFoldedExpression = previousFolded }()
	previous := big.NewInt(-1)
	for index := range declaration.Members {
		member := &declaration.Members[index]
		if underlying.Kind == String {
			if member.Value == nil {
				c.report(member.Span, "string enum members require explicit constant values")
				continue
			}
			actual := c.checkExpressionExpectedSlot(&member.Value, typeInfo)
			c.requireAssignable(typeInfo, actual, member.Value.GetSpan())
			value, known := c.resolvedStringConstantValue(member.Value, map[source.Span]bool{})
			if !known || !utf8.ValidString(value) {
				c.report(member.Span, "string enum initializer must be a UTF-8 string constant")
				continue
			}
			member.ResolvedValue = strconv.Quote(value)
			continue
		}
		value := new(big.Int)
		if member.Value == nil {
			value.Add(previous, big.NewInt(1))
		} else {
			actual := c.checkExpressionExpectedSlot(&member.Value, typeInfo)
			c.requireAssignable(typeInfo, actual, member.Value.GetSpan())
			resolved, known := c.declarationIntegerConstant(member.Value)
			if !known || !c.enumConstantOperandsAllowed(member.Value) {
				c.report(member.Value.GetSpan(), "enum initializer must be an integer constant expression without enum-member references")
				continue
			}
			value.Set(resolved)
		}
		if typeInfo.Kind != Invalid && !c.integerConstantFitsFixedType(value, typeInfo) {
			c.report(member.Span, fmt.Sprintf("enum value %s cannot be represented as %s", value.String(), declaration.Name))
		}
		member.ResolvedValue = value.String()
		previous.Set(value)
	}
}

func (c *Checker) resolveNativeType(symbol *nativeTypeSymbol) Type {
	return c.resolveNativeTypeReference(symbol, false)
}

func (c *Checker) resolveNativeTypeReference(symbol *nativeTypeSymbol, indirect bool) Type {
	if symbol == nil {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if symbol.state == 2 {
		// An alias may have been resolved before source struct storage was
		// finalized. Refresh that snapshot from the canonical struct symbol,
		// retaining the alias's original generic arguments and source fields.
		if symbol.declaration.Alias && symbol.typeInfo.Kind == Struct && symbol.typeInfo.GoType == nil && c.structGoTypesFinalized {
			if storage, ok := c.goTypeForNativeStorage(symbol.typeInfo); ok {
				symbol.typeInfo.GoType = storage
			}
		}
		return symbol.typeInfo
	}
	if symbol.state == 1 {
		if !symbol.declaration.Alias && symbol.goNamed != nil && c.nativeTypeIndirectionDepth > 0 {
			return symbol.typeInfo
		}
		c.report(symbol.declaration.Underlying.Span, fmt.Sprintf("type declaration cycle contains %q", symbol.declaration.Name))
		symbol.typeInfo = Type{Kind: Invalid, Name: symbol.declaration.Name}
		return symbol.typeInfo
	}
	// An alias can use a distinct type's identity through indirection before
	// its storage is known. Resolving the storage here could re-enter the
	// alias, even though its expansion terminates at the distinct type.
	if indirect && c.resolvingNativeAlias && symbol.goNamed != nil && !symbol.declaration.Alias {
		return symbol.typeInfo
	}
	symbol.state = 1
	c.pushTypeParameterScope(symbol.typeParamScope)
	previousAlias := c.resolvingNativeAlias
	c.resolvingNativeAlias = symbol.declaration.Alias
	underlying := c.resolveTypeRef(symbol.declaration.Underlying, indirect && symbol.declaration.Alias)
	c.resolvingNativeAlias = previousAlias
	c.popTypeParameterScope()
	symbol.underlying = underlying
	if !symbol.declaration.Alias && underlying.Kind == Struct && underlying.GoType == nil && !c.structGoTypesFinalized {
		symbol.state = 0
		return symbol.typeInfo
	}
	if !symbol.declaration.Alias && underlying.Kind == GoNamed && !c.structGoTypesFinalized {
		if dependency := c.nativeDefinedSymbol(underlying); dependency != nil && dependency.state != 2 {
			symbol.state = 0
			return symbol.typeInfo
		}
	}
	invalidBoundary := underlying.Kind == Invalid || underlying.Kind == Void || underlying.Kind == MultiValue || underlying.Kind == Result || underlying.Kind == Task || underlying.Kind == GoPackage || underlying.Kind == GoTypeName || underlying.Kind == Nil || underlying.Kind == Null
	if underlying.Kind == TypeParameter && !symbol.declaration.Alias {
		c.report(symbol.declaration.Underlying.Span, "a generic defined type cannot use a type parameter directly as its underlying type; wrap it in a slice, array, map, pointer, or other concrete type")
		invalidBoundary = true
	}
	if invalidBoundary {
		if underlying.Kind != Invalid && underlying.Kind != TypeParameter {
			c.report(symbol.declaration.Underlying.Span, fmt.Sprintf("type %s cannot be used as the underlying type of %s", underlying.String(), symbol.declaration.Name))
		}
		symbol.typeInfo = Type{Kind: Invalid, Name: symbol.declaration.Name}
	} else if symbol.declaration.Alias {
		symbol.typeInfo = underlying
	} else {
		underlyingGo, ok := goTypeOf(underlying)
		structPointer := underlying.Kind == GoPointer && underlying.Element != nil && underlying.Element.Kind == Struct
		if !ok && (unnamedStorageCollection(underlying) || structPointer) {
			// Resolve source references inside collections and forward struct
			// pointers without allowing a distinct class or interface itself.
			underlyingGo, ok = c.goTypeForNativeStorage(underlying)
		}
		if !ok {
			c.report(symbol.declaration.Underlying.Span, fmt.Sprintf("type %s cannot yet be used as a distinct defined type; use an alias or a native struct", underlying.String()))
			symbol.typeInfo = Type{Kind: Invalid, Name: symbol.declaration.Name}
		} else {
			named := symbol.goNamed
			if named == nil {
				object := gotypes.NewTypeName(gotoken.NoPos, nil, symbol.declaration.Name, nil)
				named = gotypes.NewNamed(object, nil, nil)
				symbol.goNamed = named
			}
			if len(symbol.typeParameters) != 0 {
				parameters := make([]*gotypes.TypeParam, len(symbol.typeParameters))
				for index, parameter := range symbol.typeParameters {
					goParameter, ok := parameter.GoType.(*gotypes.TypeParam)
					if !ok {
						c.report(symbol.declaration.TypeParameters[index].Span, "generic defined type parameter could not be represented in Go")
						symbol.typeInfo = Type{Kind: Invalid, Name: symbol.declaration.Name}
						symbol.state = 2
						return symbol.typeInfo
					}
					parameters[index] = goParameter
				}
				if named.TypeParams().Len() == 0 {
					named.SetTypeParams(parameters)
				}
			}
			named.SetUnderlying(gotypes.Unalias(underlyingGo).Underlying())
			symbol.typeInfo = Type{
				Kind: GoNamed, Name: symbol.declaration.Name, GoType: named,
				TypeParameters: symbol.typeParameters, Generic: len(symbol.typeParameters) != 0,
			}
		}
	}
	symbol.state = 2
	return symbol.typeInfo
}

// Explicit and inferred arguments must instantiate the same Go type. Keep
// source identity and nullability in TypeArguments, separate from Go storage.
func (c *Checker) nativeTypeArgumentStorage(argument Type) (gotypes.Type, bool) {
	if storage, ok := goTypeOf(argument); ok {
		return storage, true
	}
	return c.goTypeForNativeStorage(argument)
}

func (c *Checker) resolveNativeDefinedType(ref ast.TypeRef, symbol *nativeTypeSymbol, indirect bool) Type {
	base := c.resolveNativeTypeReference(symbol, indirect)
	if base.Kind == Invalid {
		return base
	}
	want := len(symbol.typeParameters)
	got := len(ref.GenericArguments)
	if want == 0 {
		if got != 0 {
			c.report(ref.Span, fmt.Sprintf("defined type %s is not generic", ref.Name))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		return base
	}
	if got != want {
		c.report(ref.Span, fmt.Sprintf("generic defined type %s expects %d type arguments, got %d", ref.Name, want, got))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	arguments := make([]Type, got)
	valid := true
	for index := range ref.GenericArguments {
		arguments[index] = c.resolveType(ref.GenericArguments[index])
		argument := arguments[index]
		if argument.Kind == Invalid {
			valid = false
			continue
		}
		if argument.Kind == Void || argument.Kind == Result || argument.Kind == Task || argument.Kind == MultiValue || argument.Kind == GoPackage || argument.Kind == GoTypeName || argument.Kind == Nil || argument.Kind == Null {
			c.report(ref.GenericArguments[index].Span, fmt.Sprintf("type %s cannot be used as a generic defined type argument", argument.String()))
			valid = false
			continue
		}
	}
	if !valid {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if symbol.declaration.Alias {
		if !c.validateNativeTypeArguments(symbol.typeParameters, arguments, ref.GenericArguments, ref.Span, "generic alias "+ref.Name) {
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		bindings := make(nativeTypeBindings, len(symbol.typeParameters))
		for index, parameter := range symbol.typeParameters {
			bindings[parameter.GoType] = arguments[index]
		}
		return c.substituteNativeTypeParameters(base, bindings)
	}
	sourceBounds := c.hasSourceInterfaceBounds(symbol.typeParameters)
	deferred := !c.nativeInterfaceArgumentsReady
	if sourceBounds && !c.validateNativeTypeArguments(symbol.typeParameters, arguments, ref.GenericArguments, ref.Span, "generic defined type "+ref.Name) {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	goArguments := make([]gotypes.Type, got)
	for index, argument := range arguments {
		goArgument, ok := c.nativeTypeArgumentStorage(argument)
		if !ok {
			c.report(ref.GenericArguments[index].Span, fmt.Sprintf("type %s cannot yet be used as a generic defined type argument", argument.String()))
			valid = false
			continue
		}
		goArguments[index] = goArgument
	}
	if !valid {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	instantiated, err := gotypes.Instantiate(nil, base.GoType, goArguments, !sourceBounds && !deferred)
	if err != nil {
		c.report(ref.Span, fmt.Sprintf("cannot instantiate generic defined type %s: %v", ref.Name, err))
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if deferred && !sourceBounds {
		c.pendingNativeGoInstances = append(c.pendingNativeGoInstances, boundInstance{origin: base.GoType, arguments: goArguments, ref: ref})
	}
	names := make([]string, len(arguments))
	for index := range arguments {
		names[index] = arguments[index].String()
	}
	return Type{
		Kind: GoNamed, Name: ref.Name + "<" + strings.Join(names, ", ") + ">", GoType: instantiated,
		TypeArguments: arguments,
	}
}
