package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// Expand references for checking while retaining the source contracts erased
// by Go storage. Emission keeps the original embeddings.
func (c *Checker) sourceConstraintOperand(term ast.TypeSetTerm, storageBoundReady func(*gotypes.TypeParam) bool) (constraintOperand, bool) {
	ref := term.Type
	if ref.Qualifier != "" || ref.Nullable || ref.IsArray() || ref.IsPointer() || ref.IsFunction() || ref.IsObject() || ref.IsGoStruct() {
		return constraintOperand{}, false
	}
	if _, parameter := c.lookupTypeParameter(ref.Name); parameter {
		return constraintOperand{}, false
	}
	symbol := c.interfaces[ref.Name]
	if symbol == nil || !symbol.constraint || !c.isTopLevelAllowed(ref.Span, ref.Name) {
		return constraintOperand{}, false
	}
	if term.Underlying {
		c.report(term.Span, fmt.Sprintf("underlying constraint term ~%s cannot name a constraint", formatTypeRefForDiagnostic(ref)))
		return constraintOperand{}, true
	}
	instance, shapes, ok := c.instantiateNativeConstraint(ref, symbol, storageBoundReady, nil)
	if !ok || !symbol.constraintValid {
		return constraintOperand{}, true
	}
	contract := underlyingGoInterface(instance)
	if contract == nil {
		return constraintOperand{}, true
	}
	operand := constraintOperand{
		methods: constraintMethods(contract), comparable: symbol.constraintComparable,
		untrackedComparable: symbol.constraintUntrackedComparable, valid: true,
	}
	if symbol.constraintSourceMethods != nil || len(symbol.constraintComparableParameters) != 0 {
		bindings := c.sourceConstraintBindings(ref, symbol)
		for _, parameter := range symbol.typeParameters {
			if symbol.constraintComparableParameters[parameter.GoType.(*gotypes.TypeParam)] {
				if storage, ok := c.goTypeForNativeStorage(bindings[parameter.GoType]); ok {
					operand.comparableStorage = append(operand.comparableStorage, storage)
				} else {
					operand.untrackedComparable = true
				}
			}
		}
		if symbol.constraintSourceMethods != nil {
			operand.sourceMethods = c.substituteConstraintMethods(symbol.constraintSourceMethods, bindings)
			for _, raw := range symbol.constraintRawMethods {
				for _, method := range operand.methods {
					if raw.Id() == method.Id() {
						operand.rawMethods = append(operand.rawMethods, method)
						break
					}
				}
			}
		}
	}
	if len(shapes) == 0 {
		return operand, true
	}
	union, ok := contract.EmbeddedType(0).(*gotypes.Union)
	if !ok || union.Len() != len(shapes) {
		return constraintOperand{}, true
	}
	terms := make([]*gotypes.Term, union.Len())
	for i := range terms {
		terms[i] = union.Term(i)
	}
	operand.terms, operand.shapes, operand.restricted = terms, shapes, true
	return operand, true
}

// The source shapes follow the terms in the returned interface's first
// embedding. An empty slice is a source constraint without type-set terms.
func (c *Checker) instantiateNativeConstraint(ref ast.TypeRef, symbol *interfaceSymbol, storageBoundReady func(*gotypes.TypeParam) bool, parameter *gotypes.TypeParam) (gotypes.Type, []Type, bool) {
	if c.nativeConstraintsReady {
		c.completeNativeConstraint(symbol)
	}
	if symbol.goNamed == nil || symbol.goNamed.Underlying() == nil {
		return nil, nil, false
	}
	if len(ref.GenericArguments) != len(symbol.typeParameters) {
		c.report(ref.Span, fmt.Sprintf("constraint %s expects %d type arguments, got %d", ref.Name, len(symbol.typeParameters), len(ref.GenericArguments)))
		return nil, nil, false
	}
	if len(symbol.typeParameters) == 0 {
		shapes := symbol.constraintTermTypes
		if shapes == nil {
			shapes = []Type{}
		}
		return symbol.goNamed, shapes, true
	}
	arguments := make([]Type, len(ref.GenericArguments))
	goArguments := make([]gotypes.Type, len(arguments))
	bindings := make(nativeTypeBindings, len(arguments))
	valid := true
	for i, argument := range ref.GenericArguments {
		arguments[i] = c.resolveType(argument)
		bindings[symbol.typeParameters[i].GoType] = arguments[i]
		if arguments[i].Kind == Invalid {
			valid = false
			continue
		}
		if !validNativeTypeArgument(arguments[i]) {
			c.report(argument.Span, fmt.Sprintf("type %s cannot be used as a constraint type argument", arguments[i].String()))
			valid = false
			continue
		}
		var ok bool
		goArguments[i], ok = c.goTypeForNativeStorage(arguments[i])
		if !ok {
			c.report(argument.Span, fmt.Sprintf("type %s cannot be represented as a constraint type argument", arguments[i].String()))
			valid = false
		}
	}
	if !valid {
		return nil, nil, false
	}
	dependent := len(symbol.constraintTermGroups) != 0
	unavailable := func(parameter *gotypes.TypeParam) bool { return !storageBoundReady(parameter) }
	for i, argument := range goArguments {
		parameter := symbol.goNamed.TypeParams().At(i)
		if symbol.constraintStorageParameters[parameter] || dependent && symbol.constraintComparableParameters[parameter] {
			if problem := constraintIntersectionStorageProblem(argument, unavailable); problem != "" {
				c.report(ref.Span, fmt.Sprintf("constraint %s: %s", formatTypeRefForDiagnostic(ref), problem))
				return nil, nil, false
			}
		}
	}
	if dependent && symbol.constraintUntrackedComparable {
		for _, argument := range goArguments {
			if constraintTypeHasParameters(argument) {
				// The emitted operand may inspect members removed during
				// normalization when it computes its own comparable type set.
				c.report(ref.Span, fmt.Sprintf("cannot verify Go bound order for a comparable operand of %s; use concrete type arguments", ref.Name))
				return nil, nil, false
			}
		}
	}
	if !c.checkConstraintMethodArguments(symbol.goNamed, arguments, ref.Span) {
		return nil, nil, false
	}
	if c.pendingBoundInstances == nil && !c.validateNativeTypeArguments(symbol.typeParameters, arguments, ref.GenericArguments, ref.Span, "constraint "+ref.Name) {
		return nil, nil, false
	}
	instance, err := gotypes.Instantiate(nil, symbol.goNamed, goArguments, false)
	if err != nil {
		c.report(ref.Span, fmt.Sprintf("cannot instantiate constraint %s: %v", ref.Name, err))
		return nil, nil, false
	}
	var shapes []Type
	if dependent {
		contract := instance.Underlying().(*gotypes.Interface)
		terms, specializedShapes, problem := c.specializeConstraintIntersection(symbol, contract, bindings, unavailable)
		if problem == unresolvedConstraintIntersection && parameter != nil &&
			c.recordDeferredIntersection(parameter, symbol, contract, arguments, bindings, unavailable) {
			// Keep the original constraint for Go and the individual source
			// contracts for each application. No collection shape is proved
			// for the generic body while the intersection is unresolved.
			shapes = []Type{}
		} else if problem != "" {
			if problem == unresolvedConstraintIntersection {
				problem = "type-set overlap still depends on unresolved type arguments"
			}
			c.report(ref.Span, fmt.Sprintf("constraint %s: %s", formatTypeRefForDiagnostic(ref), problem))
			return nil, nil, false
		} else {
			embedded := []gotypes.Type{gotypes.NewUnion(terms)}
			if symbol.constraintComparable {
				embedded = append(embedded, gotypes.Universe.Lookup("comparable").Type())
			}
			// The syntax tree keeps the original embeddings for Go emission.
			instance = gotypes.NewInterfaceType(constraintMethods(contract), embedded).Complete()
			shapes = specializedShapes
		}
	} else {
		shapes = make([]Type, len(symbol.constraintTermTypes))
		for i, term := range symbol.constraintTermTypes {
			shapes[i] = c.substituteNativeTypeParameters(term, bindings)
		}
	}
	if c.pendingBoundInstances != nil {
		*c.pendingBoundInstances = append(*c.pendingBoundInstances, boundInstance{origin: symbol.goNamed, arguments: goArguments, nativeArguments: arguments, ref: ref})
	}
	return instance, shapes, true
}

func (c *Checker) sourceConstraintBindings(ref ast.TypeRef, symbol *interfaceSymbol) nativeTypeBindings {
	bindings := make(nativeTypeBindings, len(symbol.typeParameters))
	for i, argument := range ref.GenericArguments {
		bindings[symbol.typeParameters[i].GoType] = c.resolveType(argument)
	}
	return bindings
}
