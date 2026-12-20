package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/source"
)

func (c *Checker) requireAssignable(target, value Type, span source.Span) {
	if value.Kind == GoPackage {
		c.report(span, "a Go package namespace cannot be used as a value")
		return
	}
	if value.Kind == GoTypeName {
		c.report(span, fmt.Sprintf("Go type %s cannot be used as a value", value.String()))
		return
	}
	if value.Kind == MultiValue {
		if target.Kind == MultiValue && len(target.Results) != len(value.Results) {
			c.report(span, fmt.Sprintf("multiple result count mismatch: got %d results, expected %d", len(value.Results), len(target.Results)))
			return
		}
		if target.Kind == MultiValue && len(target.Results) == len(value.Results) {
			for index := range target.Results {
				// Forwarding a Go result list cannot insert per-element class
				// upcasts or other source coercions. Require storage assignability
				// as well as the source contract.
				expected, actual := target.Results[index], value.Results[index]
				if !c.isDirectlyAssignable(expected, actual) {
					c.report(span, fmt.Sprintf("cannot use result %d of %s as %s", index+1, value.String(), target.Results[index].String())+c.goInterfaceTextDiagnostic(target.Results[index], value.Results[index]))
				}
			}
			return
		}
		c.report(span, fmt.Sprintf("multiple values %s require destructuring", value.String()))
		return
	}
	if value.Kind == Result {
		c.report(span, resultUsageMessage)
		return
	}
	if !c.isAssignable(target, value) {
		c.report(span, fmt.Sprintf("cannot use %s as %s", value.String(), target.String())+c.goInterfaceTextDiagnostic(target, value))
	}
}

func (c *Checker) inferredVariableType(value Type, span source.Span) Type {
	switch value.Kind {
	case Nil, Null:
		c.report(span, "cannot infer a variable type from nil or null; add an explicit nilable or nullable type")
		return Type{Kind: Invalid, Name: "<invalid>"}
	case GoPackage, GoTypeName:
		return value
	case MultiValue:
		c.report(span, fmt.Sprintf("multiple values %s require destructuring", value.String()))
		return Type{Kind: Invalid, Name: "<invalid>"}
	case Result:
		c.report(span, resultUsageMessage)
		return Type{Kind: Invalid, Name: "<invalid>"}
	default:
		return defaultLiteralType(value)
	}
}

func (c *Checker) isAssignable(target, value Type) bool {
	if target.Kind == Invalid || value.Kind == Invalid {
		return true
	}
	if target.Kind == BString && c.constraintArgumentShape(value).Kind == String {
		return assignable(target, value)
	}
	if !compatibleResultFunctionTypes(c.callableType(target), c.callableType(value)) {
		return false
	}
	if target.Kind == Nullable && target.Element != nil {
		if value.Kind == Null {
			return true
		}
		if value.Kind == Nil {
			return false
		}
		if value.Kind == Nullable {
			return value.Element != nil && c.isAssignable(*target.Element, *value.Element)
		}
		return c.isAssignable(*target.Element, value)
	}
	if value.Kind == Nullable || value.Kind == Null || target.Kind == Null {
		return value.Kind == Null && target.Kind == Null
	}
	if value.Kind == Nil {
		return assignable(target, value) && !c.requiresNativeNonNull(target, nil)
	}
	if isSourceAnonymousInterface(target) {
		// Structural source contracts apply to values as well as generic bounds.
		// Go assignability alone would erase string/nullability in method results.
		return c.nativeSourceInterfaceArgumentSatisfies(target, value)
	}
	if target.Kind != TypeParameter && !exactType(target, value) && underlyingGoInterface(target.GoType) != nil && c.textEscapesThroughGoInterface(value) {
		return false
	}
	if c.nativeStructSatisfiesGoInterface(target, value) || c.nativeStructSatisfiesSourceInterface(target, value) {
		return true
	}
	if value.Kind == GoPointer && target.Kind != TypeParameter {
		if contract := underlyingGoInterface(target.GoType); contract != nil && contract.NumMethods() == 0 {
			_, ok := c.goTypeForNativeStorage(value)
			return ok
		}
	}
	if target.Kind == Interface && value.Kind == Class {
		class := c.classes[value.Name]
		if class == nil {
			return false
		}
		bindings := nativeClassBindings(class, value)
		for _, implemented := range class.implementedTypes {
			if c.interfaceExtends(c.substituteNativeTypeParameters(implemented, bindings), target) {
				return true
			}
		}
		return false
	}
	if target.Kind == Interface && value.Kind == Interface {
		return c.interfaceExtends(value, target)
	}
	if target.Kind == Interface && value.Kind == TypeParameter {
		return c.typeParameterExtendsInterface(value, target)
	}
	if value.Kind == Interface && (target.Kind == GoNamed || target.Kind == GoInterface) && underlyingGoInterface(target.GoType) != nil {
		if underlyingGoInterface(target.GoType).NumMethods() == 0 {
			return true
		}
		return c.interfaceHasGoAncestor(value, target.GoType)
	}
	if target.Kind == Class && value.Kind == Class {
		if ancestor, ok := c.classAncestorType(value, target.Name); ok {
			return exactType(target, ancestor) && c.sourceStorageContractsMatch(target, ancestor)
		}
	}
	// A type parameter's underlying interface is a constraint, not an
	// interface value destination. Satisfying any/comparable does not make a
	// concrete receiver assignable to every possible instantiation of T.
	if target.Kind == TypeParameter && (value.Kind == Class || value.Kind == Struct) {
		storage, ok := c.goTypeForNativeStorage(value)
		return ok && target.GoType != nil && gotypes.AssignableTo(storage, target.GoType) && c.sourceStorageContractsMatch(target, value)
	}
	if value.Kind == Struct {
		if contract := underlyingGoInterface(target.GoType); contract != nil && contract.NumMethods() == 0 {
			return true
		}
	}
	if value.Kind == Class && underlyingGoInterface(target.GoType) != nil {
		if underlyingGoInterface(target.GoType).NumMethods() == 0 {
			return true
		}
		class := c.classes[value.Name]
		if class == nil {
			return false
		}
		for _, declared := range class.goImplements {
			if gotypes.AssignableTo(declared, target.GoType) || gotypes.Identical(declared, target.GoType) {
				return true
			}
		}
		bindings := nativeClassBindings(class, value)
		for _, implemented := range class.implementedTypes {
			if c.interfaceHasGoAncestor(c.substituteNativeTypeParameters(implemented, bindings), target.GoType) {
				return true
			}
		}
		return false
	}
	if value.Kind == TypeParameter && unnamedInferenceCollection(target) {
		return c.constrainedCollectionAssignable(target, value)
	}
	if target.Kind == GoChannel && value.Kind == GoChannel {
		// Generic substitution can discard cached Go storage. Rebuild both
		// sides while retaining the invariant source element contract.
		targetStorage, targetOK := c.goTypeForNativeStorage(target)
		valueStorage, valueOK := c.goTypeForNativeStorage(value)
		return targetOK && valueOK && gotypes.AssignableTo(valueStorage, targetStorage) && c.sourceStorageContractsMatch(target, value)
	}
	if target.GoType == nil && unnamedStorageCollection(target) ||
		value.GoType == nil && unnamedStorageCollection(value) && c.nativeDefinedSymbol(target) != nil {
		// Source references and early struct fields can lack cached Go
		// descriptors on either side of a named collection assignment.
		// Rebuild storage without erasing source contracts.
		targetStorage, targetOK := c.goTypeForNativeStorage(target)
		valueStorage, valueOK := c.goTypeForNativeStorage(value)
		if targetOK && valueOK {
			return gotypes.AssignableTo(valueStorage, targetStorage) && c.sourceStorageContractsMatch(target, value)
		}
	}
	return assignable(target, value) && c.sourceStorageContractsMatch(target, value)
}

func exactType(left, right Type) bool { return assignable(left, right) && assignable(right, left) }

func (c *Checker) typeParameterExtendsInterface(value, target Type) bool {
	parameter, ok := value.GoType.(*gotypes.TypeParam)
	if value.Kind != TypeParameter || target.Kind != Interface || !ok {
		return false
	}
	// Preserve declared source-interface ancestry and generic arguments.
	// The Go method set alone erases source text and nullability contracts.
	bound := c.nativeInterfaceBounds[parameter]
	return bound.Kind == Interface && c.interfaceExtends(bound, target)
}

// Go can forward directly assignable results without inserting per-slot
// adapters such as a source class upcast.
func (c *Checker) isDirectlyAssignable(target, value Type) bool {
	return c.isAssignable(target, value) && (assignable(target, value) ||
		c.typeParameterExtendsInterface(value, target) ||
		c.nativeStructSatisfiesGoInterface(target, value) || c.nativeStructSatisfiesSourceInterface(target, value))
}
