package sema

import (
	gotypes "go/types"
	"maps"
)

type deferredIntersectionTerm struct {
	shape Type
	tilde bool
}

func (c *Checker) hasDeferredIntersection(parameters []Type) bool {
	for _, parameter := range parameters {
		if param, ok := parameter.GoType.(*gotypes.TypeParam); ok && len(c.deferredIntersectionTerms[param]) != 0 {
			return true
		}
	}
	return false
}

// A single term in each operand gives a fixed set of equations for
// inference. Retain the Go bound and every source contract until use.
func (c *Checker) recordDeferredIntersection(parameter *gotypes.TypeParam, symbol *interfaceSymbol, contract *gotypes.Interface, bindings nativeTypeBindings, unavailable func(*gotypes.TypeParam) bool) bool {
	if !symbol.constraintComparable {
		unavailable = nil
	}
	terms := make([]deferredIntersectionTerm, 0, len(symbol.constraintTermGroups))
	for i, group := range symbol.constraintTermGroups {
		if len(group) != 1 {
			return false
		}
		term := contract.EmbeddedType(i).(*gotypes.Union).Term(0)
		if constraintIntersectionStorageProblem(term.Type(), unavailable) != "" {
			return false
		}
		terms = append(terms, deferredIntersectionTerm{
			shape: c.substituteNativeTypeParameters(group[0], bindings),
			tilde: term.Tilde(),
		})
	}
	c.deferredIntersectionTerms[parameter] = terms
	return true
}

func (c *Checker) inferDeferredIntersectionArguments(parameter *gotypes.TypeParam, argument Type, bindings nativeTypeBindings) {
	terms := c.deferredIntersectionTerms[parameter]
	if len(terms) == 0 || argument.Kind == TypeParameter {
		return
	}
	trial := maps.Clone(bindings)
	for _, term := range terms {
		if c.inferNativeTypeArguments(term.shape, argument, trial) != nil {
			return
		}
	}
	for _, term := range terms {
		shape := c.substituteNativeTypeParameters(term.shape, trial)
		if !c.deferredIntersectionMatchesStorage(term, shape, argument) {
			return
		}
	}
	maps.Copy(bindings, trial)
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

func (c *Checker) deferredIntersectionContractMismatch(terms []deferredIntersectionTerm, argument Type, bindings nativeTypeBindings) string {
	if argument.Kind == TypeParameter {
		return "cannot verify source contracts for an unresolved dependent type parameter"
	}
	actual := c.constraintArgumentShape(argument)
	for _, term := range terms {
		shape := c.substituteNativeTypeParameters(term.shape, bindings)
		if c.deferredIntersectionMatchesStorage(term, shape, argument) {
			if mismatch := constraintTermMismatch(c.constraintArgumentShape(shape), actual); mismatch != "" {
				return mismatch
			}
		}
	}
	return "" // Go satisfaction checks membership in all the storage terms.
}
