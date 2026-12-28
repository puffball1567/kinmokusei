package sema

import (
	gotypes "go/types"
	"maps"
)

type deferredIntersectionTerm struct {
	shape Type
	tilde bool
}

type deferredIntersection struct {
	groups    [][]deferredIntersectionTerm
	arguments []Type
}

// Only a constraint with an empty type set implements this intersection.
var emptyConstraintTypeSet = gotypes.NewInterfaceType(nil, []gotypes.Type{
	gotypes.Typ[gotypes.Int], gotypes.Typ[gotypes.String],
}).Complete()

func (c *Checker) hasDeferredIntersection(parameters []Type) bool {
	for _, parameter := range parameters {
		if param, ok := parameter.GoType.(*gotypes.TypeParam); ok && len(c.deferredIntersectionTerms[param].groups) != 0 {
			return true
		}
	}
	return false
}

// Retain each operand's alternatives for checking against a concrete value.
// Go checks generic body operations before substitution. If it sees a
// nonempty type set, it can accept operations that fail for a later, different
// instantiation. Defer only when the entire overlap depends on substitution.
func (c *Checker) recordDeferredIntersection(parameter *gotypes.TypeParam, symbol *interfaceSymbol, contract *gotypes.Interface, arguments []Type, bindings nativeTypeBindings, unavailable func(*gotypes.TypeParam) bool) bool {
	if !symbol.constraintComparable {
		unavailable = nil
	}
	groups := make([][]deferredIntersectionTerm, len(symbol.constraintTermGroups))
	for i, shapes := range symbol.constraintTermGroups {
		union := contract.EmbeddedType(i).(*gotypes.Union)
		groups[i] = make([]deferredIntersectionTerm, len(shapes))
		for j, shape := range shapes {
			term := union.Term(j)
			if constraintIntersectionStorageProblem(term.Type(), unavailable) != "" {
				return false
			}
			groups[i][j] = deferredIntersectionTerm{
				shape: c.substituteNativeTypeParameters(shape, bindings),
				tilde: term.Tilde(),
			}
		}
	}
	if !gotypes.Implements(contract, emptyConstraintTypeSet) {
		return false
	}
	c.deferredIntersectionTerms[parameter] = deferredIntersection{groups: groups, arguments: arguments}
	return true
}

func (c *Checker) inferDeferredIntersectionArguments(parameter *gotypes.TypeParam, argument Type, bindings nativeTypeBindings) {
	groups := c.deferredIntersectionTerms[parameter].groups
	if len(groups) == 0 {
		return
	}
	if other, ok := argument.GoType.(*gotypes.TypeParam); argument.Kind == TypeParameter && ok {
		c.inferDeferredIntersectionForwarding(parameter, other, bindings)
		return
	}
	inferred := maps.Clone(bindings)
	for _, group := range groups {
		agreed := c.inferDeferredOperand(group, argument, inferred)
		if agreed == nil {
			return
		}
		maps.Copy(inferred, agreed)
	}
	maps.Copy(bindings, inferred)
}

// Alternatives are tested independently. An operand can settle a binding
// only if all matching alternatives infer the same source type for it.
func (c *Checker) inferDeferredOperand(group []deferredIntersectionTerm, argument Type, bindings nativeTypeBindings) nativeTypeBindings {
	var agreed nativeTypeBindings
	for _, term := range group {
		trial := maps.Clone(bindings)
		if c.inferNativeTypeArguments(term.shape, argument, trial) != nil {
			continue
		}
		shape := c.substituteNativeTypeParameters(term.shape, trial)
		if !c.deferredIntersectionMatchesStorage(term, shape, argument) {
			continue
		}
		if agreed == nil {
			agreed = trial
			continue
		}
		for parameter, previous := range agreed {
			if bindings[parameter].Kind != Invalid {
				continue
			}
			current := trial[parameter]
			left, leftOK := c.constraintTermStorage(previous)
			right, rightOK := c.constraintTermStorage(current)
			if !leftOK || !rightOK || !gotypes.Identical(left, right) ||
				constraintTermMismatch(c.constraintArgumentShape(previous), c.constraintArgumentShape(current)) != "" {
				delete(agreed, parameter)
			}
		}
	}
	return agreed
}

func (c *Checker) deferredIntersectionMatchesStorage(term deferredIntersectionTerm, shape, argument Type) bool {
	expected, expectedOK := c.constraintTermStorage(shape)
	actual, actualOK := c.constraintTermStorage(argument)
	if !expectedOK || !actualOK {
		return false
	}
	if term.tilde {
		expected, actual = expected.Underlying(), actual.Underlying()
	}
	return gotypes.Identical(expected, actual)
}

func (c *Checker) deferredIntersectionContractMismatch(parameter *gotypes.TypeParam, groups [][]deferredIntersectionTerm, argument Type, bindings nativeTypeBindings) string {
	if argument.Kind == TypeParameter {
		if other, ok := argument.GoType.(*gotypes.TypeParam); ok {
			expected, supplied := c.deferredIntersectionForwardingArguments(parameter, other)
			if expected != nil && c.sameDeferredIntersectionArguments(expected, supplied, bindings) {
				return ""
			}
		}
		return "cannot verify source contracts for an unresolved dependent type parameter"
	}
	actual := c.constraintArgumentShape(argument)
	for _, group := range groups {
		for _, term := range group {
			shape := c.substituteNativeTypeParameters(term.shape, bindings)
			if c.deferredIntersectionMatchesStorage(term, shape, argument) {
				if mismatch := constraintTermMismatch(c.constraintArgumentShape(shape), actual); mismatch != "" {
					return mismatch
				}
			}
		}
	}
	return "" // Go satisfaction checks membership in all the storage terms.
}
