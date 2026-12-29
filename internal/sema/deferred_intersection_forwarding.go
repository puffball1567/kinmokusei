package sema

import (
	gotypes "go/types"
	"maps"
	"slices"
)

// The same declaration gives a positional correspondence for inference and
// covers its method contracts once the source type arguments agree.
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
		if !c.sameDeferredIntersectionType(c.substituteNativeTypeParameters(formal, bindings), supplied[i]) {
			return false
		}
	}
	return true
}

func (c *Checker) sameDeferredIntersectionType(left, right Type) bool {
	leftGo, leftOK := c.constraintTermStorage(left)
	rightGo, rightOK := c.constraintTermStorage(right)
	return leftOK && rightOK && gotypes.Identical(leftGo, rightGo) && sameComposedMethodContract(left, right)
}

func (c *Checker) canForwardDeferredIntersection(target, source *gotypes.TypeParam, bindings nativeTypeBindings) bool {
	expected, supplied := c.deferredIntersectionForwardingArguments(target, source)
	if expected != nil && c.sameDeferredIntersectionArguments(expected, supplied, bindings) {
		return true
	}
	// A symbolic type set can appear empty to Go, in which case its subset
	// check would accept even an unrelated constraint. Prove equality of
	// the original operands and source contracts after substitution.
	targetBound, targetNamed := target.Constraint().(*gotypes.Named)
	sourceBound, sourceNamed := source.Constraint().(*gotypes.Named)
	if !targetNamed || !sourceNamed {
		return false
	}
	targetInfo, sourceInfo := c.deferredIntersectionTerms[target], c.deferredIntersectionTerms[source]
	if len(sourceInfo.groups) == 0 || targetInfo.comparable != sourceInfo.comparable ||
		targetBound.Underlying().(*gotypes.Interface).NumMethods() != 0 ||
		sourceBound.Underlying().(*gotypes.Interface).NumMethods() != 0 {
		return false
	}
	targetGroups := c.specializeDeferredIntersection(targetInfo, bindings).groups
	return sameDeferredMembers(targetGroups, sourceInfo.groups, func(left, right []deferredIntersectionTerm) bool {
		return sameDeferredMembers(left, right, func(term, other deferredIntersectionTerm) bool {
			return term.tilde == other.tilde && c.sameDeferredIntersectionType(term.shape, other.shape)
		})
	})
}

func sameDeferredMembers[T any](left, right []T, equal func(T, T) bool) bool {
	if len(left) != len(right) {
		return false
	}
	matched := make([]bool, len(right))
	for _, member := range left {
		found := false
		for i, other := range right {
			if !matched[i] && equal(member, other) {
				matched[i] = true
				found = true
				break
			}
		}
		if !found {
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
	bound.arguments = slices.Clone(bound.arguments)
	for i, argument := range bound.arguments {
		bound.arguments[i] = c.substituteNativeTypeParameters(argument, bindings)
	}
	groups := make([][]deferredIntersectionTerm, len(bound.groups))
	for i, group := range bound.groups {
		groups[i] = slices.Clone(group)
		for j, term := range group {
			groups[i][j].shape = c.substituteNativeTypeParameters(term.shape, bindings)
		}
	}
	bound.groups = groups
	return bound
}
