package sema

import (
	gotypes "go/types"
	"maps"
	"slices"
)

// A Go constraint can appear empty until its arguments are substituted.
// Go's subset check then accepts any bound. Forward only the same declared
// constraint, with its source arguments checked separately.
func (c *Checker) deferredIntersectionForwardingArguments(target, source *gotypes.TypeParam) ([]Type, []Type) {
	targetBound, targetNamed := target.Constraint().(*gotypes.Named)
	sourceBound, sourceNamed := source.Constraint().(*gotypes.Named)
	// A direct named bound also rules out an extra inferred comparable
	// requirement attached to only one of the parameters.
	if !targetNamed || !sourceNamed || targetBound.Origin() != sourceBound.Origin() {
		return nil, nil
	}
	expected := c.deferredIntersectionTerms[target].arguments
	supplied := c.deferredIntersectionTerms[source].arguments
	if len(expected) == 0 || len(expected) != len(supplied) {
		return nil, nil
	}
	return expected, supplied
}

func (c *Checker) sameDeferredIntersectionArguments(expected, supplied []Type, bindings nativeTypeBindings) bool {
	for i, formal := range expected {
		left := c.substituteNativeTypeParameters(formal, bindings)
		right := supplied[i]
		leftGo, leftOK := c.constraintTermStorage(left)
		rightGo, rightOK := c.constraintTermStorage(right)
		if !leftOK || !rightOK || !gotypes.Identical(leftGo, rightGo) ||
			!sameComposedMethodContract(left, right) {
			return false
		}
	}
	return true
}

func (c *Checker) inferDeferredIntersectionForwarding(target, source *gotypes.TypeParam, bindings nativeTypeBindings) {
	expected, supplied := c.deferredIntersectionForwardingArguments(target, source)
	if expected == nil {
		return
	}
	trial := maps.Clone(bindings)
	for i, formal := range expected {
		if c.inferNativeTypeArguments(formal, supplied[i], trial) != nil {
			return
		}
	}
	if c.sameDeferredIntersectionArguments(expected, supplied, trial) {
		maps.Copy(bindings, trial)
	}
}

// Generic methods own fresh type parameters after the receiver is specialized.
// Carry the constraint's source arguments and term shapes to those identities.
func (c *Checker) specializeDeferredIntersection(bound deferredIntersection, bindings nativeTypeBindings) deferredIntersection {
	arguments := slices.Clone(bound.arguments)
	for i, argument := range arguments {
		arguments[i] = c.substituteNativeTypeParameters(argument, bindings)
	}
	groups := make([][]deferredIntersectionTerm, len(bound.groups))
	for i, group := range bound.groups {
		groups[i] = slices.Clone(group)
		for j, term := range group {
			groups[i][j].shape = c.substituteNativeTypeParameters(term.shape, bindings)
		}
	}
	return deferredIntersection{groups: groups, arguments: arguments}
}
