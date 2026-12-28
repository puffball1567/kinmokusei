package sema

import (
	"fmt"
	"sort"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

type interfaceDeclarationState uint8

const (
	interfaceDeclaring interfaceDeclarationState = iota + 1
	interfaceDeclared
)

func (c *Checker) declareInterfaces(program *ast.Program) {
	for _, declaration := range program.Declarations {
		if decl, ok := declaration.(*ast.InterfaceDecl); ok && !decl.Constraint {
			c.completeSourceInterface(decl.Name, decl.NameSpan)
		}
	}
}

// Struct fields and aliases can contain anonymous types that embed a named
// interface before the ordinary interface-declaration pass. Complete that
// contract in its own lexical scope and detect cycles across either spelling.
func (c *Checker) completeSourceInterface(name string, at source.Span) bool {
	decl, symbol := c.nativeInterfaceDeclarations[name], c.interfaces[name]
	if decl == nil || symbol == nil || symbol.constraint {
		return false
	}
	switch symbol.declarationState {
	case interfaceDeclaring:
		c.report(at, fmt.Sprintf("interface inheritance cycle involving %s", name))
		return false
	case interfaceDeclared:
		return true
	}
	symbol.declarationState = interfaceDeclaring
	previousScopes := c.typeParameterScopes
	c.typeParameterScopes = nil
	c.pushTypeParameterScope(symbol.typeParamScope)
	defer func() { c.typeParameterScopes = previousScopes }()
	decl.InheritedGoMethods = nil
	symbol.methods = map[string]methodSymbol{}
	c.declareSourceInterfaceMethods(decl, symbol)
	c.declareSourceInterfaceBases(decl, symbol)
	c.checkInterfacePropertyContracts(decl.NameSpan, symbol.methods)
	symbol.declarationState = interfaceDeclared
	return true
}

func (c *Checker) declareSourceInterfaceMethods(decl *ast.InterfaceDecl, symbol *interfaceSymbol) {
	for i := range decl.Methods {
		method := &decl.Methods[i]
		key := method.Name
		if method.Accessor != "" {
			key = method.Accessor + " " + key
		}
		if _, exists := symbol.methods[key]; exists {
			c.report(method.Span, fmt.Sprintf("duplicate interface method %q", method.Name))
			continue
		}
		parameters := make([]Type, len(method.Parameters))
		for j, parameter := range method.Parameters {
			resolved := c.resolveType(parameter.Type)
			if method.Accessor == "" {
				c.rejectResultValueType(resolved, parameter.Type.Span, "parameters")
				c.rejectTaskAPIType(resolved, parameter.Type.Span, "interface parameters")
			}
			parameters[j] = c.callableParameterType(parameter, resolved)
		}
		result := c.resolveType(method.ReturnType)
		if method.Accessor == "" {
			c.rejectTaskAPIType(result, method.ReturnType.Span, "interface return types")
		}
		method.GoName = memberGoName(method.Name, ast.Public)
		if method.Accessor != "" {
			method.GoName = memberGoName(method.Accessor+memberGoName(method.Name, ast.Public), ast.Public)
			c.checkAccessorSignature(method.Accessor, parameters, result, hasVariadicParameter(method.Parameters), method.Span)
		}
		names := make([]string, len(method.Parameters))
		for j, parameter := range method.Parameters {
			names[j] = parameter.Name
		}
		symbol.methods[key] = methodSymbol{
			typeInfo:   Type{Kind: Function, Name: "function", Parameters: parameters, ParameterNames: names, Variadic: hasVariadicParameter(method.Parameters), Result: &result},
			visibility: ast.Public, goName: method.GoName, declarationSpan: method.NameSpan,
		}
	}
}

func (c *Checker) declareSourceInterfaceBases(decl *ast.InterfaceDecl, symbol *interfaceSymbol) {
	seen := map[string]bool{}
	for _, ref := range decl.Bases {
		base := c.resolveTypeRef(ref, false)
		if base.Kind == Invalid {
			continue
		}
		if base.Kind == GoInterface {
			for _, method := range base.GoMethods {
				inherited := methodSymbol{typeInfo: method.Type, visibility: ast.Public, goName: method.GoName, declarationSpan: method.DeclarationSpan,
					goDeclaration: method.GoDeclaration, goInterfaceMethod: method.GoDeclaration != nil, fromAnonymousInterface: true}
				if inherited.goName == "" {
					inherited.goName = method.Name
					inherited.goInterfaceMethod = true
				}
				c.inheritSourceInterfaceMethod(decl.Name, symbol, method.Name, inherited, ref.Span)
			}
			symbol.bases = append(symbol.bases, base)
			continue
		}
		if base.Kind == GoNamed && underlyingGoInterface(base.GoType) != nil {
			if seen[base.String()] {
				c.report(ref.Span, fmt.Sprintf("duplicate extended interface %s", base.String()))
				continue
			}
			seen[base.String()] = true
			if c.inheritGoInterface(decl, symbol, base, ref.Span) {
				symbol.bases = append(symbol.bases, base)
			}
			continue
		}
		if base.Kind != Interface {
			c.report(ref.Span, "interface extends expects a source interface")
			continue
		}
		if seen[base.String()] {
			c.report(ref.Span, fmt.Sprintf("duplicate extended interface %s", base.String()))
			continue
		}
		seen[base.String()] = true
		if !c.completeSourceInterface(base.Name, ref.Span) {
			continue
		}
		parent := c.interfaces[base.Name]
		bindings := nativeInterfaceBindings(parent, base)
		if !c.validateInterfaceTextArguments(parent, bindings, ref.Span) {
			continue
		}
		symbol.bases = append(symbol.bases, base)
		names := make([]string, 0, len(parent.methods))
		for methodName := range parent.methods {
			names = append(names, methodName)
		}
		sort.Strings(names)
		for _, methodName := range names {
			inherited := parent.methods[methodName]
			inherited.typeInfo = c.substituteNativeTypeParameters(inherited.typeInfo, bindings)
			c.inheritSourceInterfaceMethod(decl.Name, symbol, methodName, inherited, ref.Span)
		}
	}
}
