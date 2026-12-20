package sema

import (
	"fmt"
	"sort"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

// Recognize type receivers only in the source type namespace. A lexically
// shadowing value must retain ordinary selector/dereference semantics.
func (c *Checker) nativeMethodExpressionReceiver(expression ast.Expression) (Type, ast.TypeRef, bool) {
	ref, found := c.nativeMethodExpressionReceiverRef(expression)
	if !found {
		return Type{}, ref, false
	}
	receiver := c.resolveType(ref)
	c.recordNativeMethodExpressionType(expression.GetSpan(), receiver, ref)
	return receiver, ref, true
}

// Build the complete application before resolving it: resolving Box on the
// way to Box<int> would incorrectly diagnose missing type arguments.
func (c *Checker) nativeMethodExpressionReceiverRef(expression ast.Expression) (ast.TypeRef, bool) {
	var ref ast.TypeRef
	switch expression := expression.(type) {
	case *ast.IdentifierExpr:
		if _, exists := c.lookupTypeParameter(expression.Name); exists {
			return ref, false
		}
		for _, scope := range c.scopes {
			if _, exists := scope[expression.Name]; exists {
				return ref, false
			}
		}
		if !c.isTopLevelAllowed(expression.Span, expression.Name) {
			return ref, false
		}
		switch {
		case c.classes[expression.Name] != nil:
			expression.ResolvedDeclaration = c.classes[expression.Name].declarationSpan
		case c.structs[expression.Name] != nil:
			expression.ResolvedDeclaration = c.structs[expression.Name].declarationSpan
		case c.interfaces[expression.Name] != nil:
			expression.ResolvedDeclaration = c.interfaces[expression.Name].declarationSpan
		case c.nativeTypes[expression.Name] != nil:
			expression.ResolvedDeclaration = c.nativeTypes[expression.Name].declaration.NameSpan
		default:
			return ref, false
		}
		ref = ast.TypeRef{Name: expression.Name, NameSpan: expression.Span, Span: expression.Span}
	case *ast.IndexExpr:
		identifier, ok := expression.Object.(*ast.IdentifierExpr)
		if !ok || len(expression.TypeArguments) == 0 {
			return ref, false
		}
		base, found := c.nativeMethodExpressionReceiverRef(identifier)
		if !found {
			return ref, false
		}
		ref = base
		ref.GenericArguments, ref.Span = expression.TypeArguments, expression.Span
		expression.Instantiated, expression.ResolvedType = true, ref
	case *ast.UnaryExpr:
		if expression.Operator != "*" {
			return ref, false
		}
		pointee, found := c.nativeMethodExpressionReceiverRef(expression.Operand)
		if !found {
			return ref, false
		}
		ref = ast.TypeRef{Pointee: &pointee, Span: expression.Span}
	default:
		return ref, false
	}
	return ref, true
}

// Source metadata, rather than a round trip through Go storage, preserves
// verified text, nullable members, native identity and Result signatures.
func (c *Checker) nativeMethodExpressionSet(receiver Type) map[string]methodSymbol {
	base := receiver
	pointer := base.Kind == GoPointer && base.Element != nil
	if pointer {
		base = *base.Element
	}
	var methods map[string]methodSymbol
	var bindings nativeTypeBindings
	switch base.Kind {
	case Class:
		if symbol := c.classes[base.Name]; symbol != nil && !pointer {
			methods, bindings = symbol.methods, nativeClassBindings(symbol, base)
		}
	case Struct:
		if symbol := c.structs[base.Name]; symbol != nil {
			methods, bindings = c.effectiveStructMethods(base, pointer, true)
		}
	case Interface:
		// A pointer to an interface has no interface method set.
		if symbol := c.interfaces[base.Name]; symbol != nil && !pointer && !symbol.constraint {
			methods, bindings = symbol.methods, nativeInterfaceBindings(symbol, base)
		}
	case GoNamed:
		if c.nativeDefinedSymbol(base) != nil {
			methods, bindings = c.effectiveStructMethods(base, pointer, true)
		}
	}
	result := map[string]methodSymbol{}
	for name, method := range methods {
		if strings.Contains(name, " ") || method.static || method.pointerReceiver && !pointer {
			continue
		}
		method.typeInfo = c.substituteNativeMethodOwnerTypeParameters(method.typeInfo, bindings)
		method.typeInfo.Parameters = append([]Type{receiver}, method.typeInfo.Parameters...)
		// The stored signature (if any) belongs to the bound method, not this
		// explicit-receiver function. Reconstruct storage lazily when needed.
		method.typeInfo.GoType = nil
		result[name] = method
	}
	return result
}

func (c *Checker) nativeMethodExpressionVisible(receiver Type, method methodSymbol, span source.Span) bool {
	if receiver.Kind == Class {
		return c.canAccessClassMember(method.visibility, method.declaringClass)
	}
	return method.visibility == ast.Public || method.declarationSpan.Path == span.Path
}

func (c *Checker) checkNativeMethodExpression(expr *ast.MemberExpr, receiver Type, ref ast.TypeRef) Type {
	invalid := Type{Kind: Invalid, Name: "<invalid>"}
	if receiver.Kind == Invalid {
		return invalid
	}
	method, exists := c.nativeMethodExpressionSet(receiver)[expr.Name]
	if !exists {
		c.report(expr.NameSpan, fmt.Sprintf("native type %s has no instance method %q in its method set", receiver.String(), expr.Name))
		return invalid
	}
	if !c.nativeMethodExpressionVisible(receiver, method, expr.Span) {
		if receiver.Kind == Class {
			c.reportInaccessibleClassMember(expr.Span, "method", expr.Name, method.visibility)
			return invalid
		}
		c.report(expr.NameSpan, fmt.Sprintf("method %q is private on native type %s", expr.Name, receiver.String()))
		return invalid
	}
	expr.MethodExpressionReceiver = &ref
	expr.ResolvedName, expr.ResolvedDeclaration = method.goName, method.declarationSpan
	if method.typeInfo.Generic {
		return c.checkNativeGenericMethodExpression(expr, receiver, method)
	}
	if method.goDeclaration != nil {
		c.recordGoReference(expr.NameSpan, method.goDeclaration)
		return method.typeInfo
	}
	owner := receiver
	if owner.Kind == GoPointer && owner.Element != nil {
		owner = *owner.Element
	}
	if owner.Kind == Class {
		// The Go selector names the public dispatch wrapper for a virtual
		// method. Its direct fallback depends on the original method body.
		dependency := method.declarationSpan
		if origin := c.classes[method.virtualOwner]; method.virtual && origin != nil {
			dependency = origin.methods[expr.Name].declarationSpan
		}
		c.recordGlobalDependency(nativeMethodDependency(dependency))
		callable := method.typeInfo
		c.prepareGoTypeForEmission(&callable, expr.Span)
		signature := typeRefFromType(callable, expr.Span)
		// Keep a concrete source alias in the emitted signature. Its underlying
		// class name may be shadowed at this use site.
		if len(ref.GenericArguments) == 0 {
			signature.Parameters[0] = ref
		}
		c.checkMethodExpressionTypeShadowing(signature, expr.Span)
		expr.MethodExpressionSignature = &signature
		expr.MethodExpressionBoundary = c.functionValueBoundary(callable, expr.Span)
		return method.typeInfo
	}
	embedded := method.embeddedMember
	if embedded != nil {
		expr.EmbeddedPath = embedded.path
		recordReceiverContracts(expr, embedded.owner(), embedded.receiver, method.typeInfo, *embedded.method)
	} else if owner.Kind != Interface {
		recordReceiverContracts(expr, owner, receiver, method.typeInfo, method)
	}
	// Go's initialization dependency graph follows concrete method bodies,
	// even for stored method expressions; interface dispatch remains indirect.
	if receiver.Kind != Interface && (embedded == nil || embedded.owner().Kind != Interface) {
		c.recordGlobalDependency(nativeMethodDependency(method.declarationSpan))
	}
	return method.typeInfo
}

func (c *Checker) checkNativeGenericMethodExpression(expr *ast.MemberExpr, receiver Type, method methodSymbol) Type {
	if c.directCallCallee != expr {
		c.report(expr.Span, genericMethodValueRequiresInstantiation)
	}
	c.recordGlobalDependency(nativeMethodDependency(method.declarationSpan))
	if receiver.Kind == Class {
		markGenericClassReceiver(expr, receiver, method)
		return method.typeInfo
	}

	selected := receiver
	owner := receiver
	if receiver.Kind == GoPointer && receiver.Element != nil {
		owner = *receiver.Element
	}
	implementation := method
	if embedded := method.embeddedMember; embedded != nil {
		selected, owner = embedded.receiver, embedded.owner()
		implementation = *embedded.method
		expr.EmbeddedPath = embedded.path
		target := owner
		if implementation.pointerReceiver {
			target = Type{Kind: GoPointer, Element: &owner}
		}
		ref := typeRefFromType(target, expr.Span)
		expr.MethodExpressionTarget = &ref
	}
	expr.GenericMethod = true
	expr.ResolvedName = staticMethodGoName(owner.Name, method.goName, method.visibility)
	expr.GenericReceiverAddress = implementation.pointerReceiver && selected.Kind != GoPointer
	expr.ReceiverContractDereference = !implementation.pointerReceiver && selected.Kind == GoPointer
	recordReceiverContracts(expr, owner, selected, method.typeInfo, implementation)
	return method.typeInfo
}

func (c *Checker) genericMethodExpressionSignature(member *ast.MemberExpr, callable Type, span source.Span) (ast.TypeRef, *ast.FunctionValueBoundary) {
	callable.Parameters = append([]Type(nil), callable.Parameters...)
	c.prepareGoTypeForEmission(&callable, span)
	signature := typeRefFromType(callable, span)
	signature.Parameters[0] = *member.MethodExpressionReceiver
	c.checkMethodExpressionTypeShadowing(signature, span)
	return signature, c.functionValueBoundary(callable, span)
}

// The boundary wrapper spells method types at the use site, outside their
// original declaration scope. Reject a local that would capture a type name.
func (c *Checker) checkMethodExpressionTypeShadowing(signature ast.TypeRef, span source.Span) {
	seen := map[string]bool{}
	var visit func(ast.TypeRef)
	visit = func(ref ast.TypeRef) {
		if ref.Qualifier == "" && !ref.TypeParameter && ref.Name != "" && !seen[ref.Name] {
			seen[ref.Name] = true
			if c.classes[ref.Name] != nil || c.structs[ref.Name] != nil || c.interfaces[ref.Name] != nil || c.nativeTypes[ref.Name] != nil {
				c.checkGeneratedNameShadowing(generatedIdentifier(ref.Name), "method expression type", span)
			}
		}
		for _, child := range []*ast.TypeRef{ref.Pointee, ref.Element, ref.Return} {
			if child != nil {
				visit(*child)
			}
		}
		for _, children := range [][]ast.TypeRef{ref.GenericArguments, ref.Parameters, ref.GoResults} {
			for _, child := range children {
				visit(child)
			}
		}
		for _, field := range ref.ObjectFields {
			visit(field.Type)
		}
	}
	visit(signature)
}

func (c *Checker) recordNativeMethodExpressionType(span source.Span, receiver Type, ref ast.TypeRef) {
	if c.nativeTypeMethodSets == nil {
		c.nativeTypeMethodSets = map[source.Span]ast.NativeTypeMethodSet{}
	}
	members := []ast.ObjectTypeField{}
	for name, method := range c.nativeMethodExpressionSet(receiver) {
		if c.nativeMethodExpressionVisible(receiver, method, span) {
			members = append(members, ast.ObjectTypeField{Name: name, Span: method.declarationSpan, Type: typeRefFromType(method.typeInfo, span)})
		}
	}
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	set := ast.NativeTypeMethodSet{Methods: members}
	set.IncludeSourceStatics = c.classes[ref.Name] != nil && len(ref.GenericArguments) == 0
	if s := c.structs[ref.Name]; s != nil && len(s.variantIndices) > 0 && !ref.IsPointer() && len(ref.GenericArguments) == 0 {
		set.IncludeSourceStatics = true
		visible := set.Methods[:0]
		for _, method := range set.Methods {
			if _, variant := s.variantIndices[method.Name]; !variant {
				visible = append(visible, method)
			}
		}
		set.Methods = visible
	}
	// Only the enum declaration's namespace exposes its constants; aliases
	// share the method set, but do not create new enum constant namespaces.
	if enumeration := c.enums[ref.Name]; enumeration != nil && !ref.IsPointer() {
		visibleMethods := set.Methods[:0]
		for _, method := range set.Methods {
			if enumeration.members[method.Name] == nil {
				visibleMethods = append(visibleMethods, method)
			}
		}
		set.Methods = visibleMethods
		for _, member := range enumeration.declaration.Members {
			set.Constants = append(set.Constants, ast.ObjectTypeField{Name: member.Name, Span: member.NameSpan, Type: ast.TypeRef{Name: ref.Name}})
		}
	}
	c.nativeTypeMethodSets[span] = set
}
