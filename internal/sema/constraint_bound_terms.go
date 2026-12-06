package sema

import gotypes "go/types"

func (bindings *constraintTypeBindings) conflictingBounds() bool {
	cache := constraintBoundTermCache{}
	groups := map[*gotypes.TypeParam][]constraintBoundTerms{}
	for _, parameter := range bindings.parameters {
		bound := cache.collect(parameter.Constraint())
		if bound.terms == nil {
			continue
		}
		value := bindings.resolve(parameter)
		if other, ok := value.(*gotypes.TypeParam); ok {
			groups[other] = append(groups[other], bound)
			continue
		}
		if !bound.mayOverlap([]*gotypes.Term{gotypes.NewTerm(false, value)}, bindings) {
			return true
		}
	}
	for parameter, bounds := range groups {
		if intersectConstraintBounds(append(bounds, cache.collect(parameter.Constraint())), bindings).empty() {
			return true
		}
	}
	return false
}

// Bound terms are an upper bound on the possible Go identities. Method and
// comparable restrictions can narrow them further. Nil terms mean unknown or
// unrestricted. A non-nil empty list proves that no type can satisfy the bound.
type constraintBoundTerms struct {
	terms    []*gotypes.Term
	symbolic bool
}

func (bound constraintBoundTerms) empty() bool {
	return bound.terms != nil && len(bound.terms) == 0
}

func (bound constraintBoundTerms) mayOverlap(other []*gotypes.Term, bindings *constraintTypeBindings) bool {
	for _, left := range bound.terms {
		for _, right := range other {
			checkpoint := len(bindings.parameters)
			distinct := bindings.termsProvablyDistinct(left, right)
			bindings.restore(checkpoint)
			if !distinct {
				return true
			}
		}
	}
	return false
}

type constraintBoundTermCache map[gotypes.Type]constraintBoundTerms

func (cache constraintBoundTermCache) collect(value gotypes.Type) constraintBoundTerms {
	value = gotypes.Unalias(value)
	if bound, seen := cache[value]; seen {
		return bound
	}
	cache[value] = constraintBoundTerms{} // An active embedding gives no restriction.
	bound := cache.embeddedTerms(value)
	cache[value] = bound
	return bound
}

func (cache constraintBoundTermCache) embeddedTerms(value gotypes.Type) constraintBoundTerms {
	switch typed := value.(type) {
	case nil, *gotypes.TypeParam:
		return constraintBoundTerms{}
	case *gotypes.Named:
		origin := typed.Origin()
		underlying := origin.Underlying()
		if typed.TypeArgs().Len() != origin.TypeParams().Len() || underlying == nil {
			return constraintBoundTerms{}
		}
		if _, ok := underlying.(*gotypes.Interface); ok {
			return cache.collect(typed.Underlying())
		}
	case *gotypes.Interface:
		bounds := make([]constraintBoundTerms, 0, typed.NumEmbeddeds())
		for i := 0; i < typed.NumEmbeddeds(); i++ {
			bounds = append(bounds, cache.collect(typed.EmbeddedType(i)))
		}
		return intersectConstraintBounds(bounds, &constraintTypeBindings{})
	case *gotypes.Union:
		bound := constraintBoundTerms{terms: make([]*gotypes.Term, 0, typed.Len())}
		for i := 0; i < typed.Len(); i++ {
			term := typed.Term(i)
			members := constraintBoundTerms{terms: []*gotypes.Term{term}, symbolic: constraintTypeHasParameters(term.Type())}
			if !term.Tilde() {
				members = cache.collect(term.Type())
			}
			// A union with an unknown branch may match any type. Also
			// bound the expansion of nested Go unions.
			if members.terms == nil || len(bound.terms)+len(members.terms) > 100 {
				return constraintBoundTerms{}
			}
			bound.terms = append(bound.terms, members.terms...)
			bound.symbolic = bound.symbolic || members.symbolic
		}
		return bound
	}
	return constraintBoundTerms{
		terms:    []*gotypes.Term{gotypes.NewTerm(false, value)},
		symbolic: constraintTypeHasParameters(value),
	}
}

// Intersect closed sets exactly. Check symbolic restrictions together, then
// return an upper bound whenever a common substitution remains possible.
func intersectConstraintBounds(bounds []constraintBoundTerms, bindings *constraintTypeBindings) constraintBoundTerms {
	var fixed []*gotypes.Term
	var symbolic [][]*gotypes.Term
	var smallest constraintBoundTerms
	for _, bound := range bounds {
		if bound.terms == nil {
			continue
		}
		if !bound.symbolic {
			fixed = intersectFixedConstraintTerms(fixed, bound.terms)
			if len(fixed) == 0 {
				return constraintBoundTerms{terms: fixed}
			}
			continue
		}
		for _, other := range symbolic {
			if !bound.mayOverlap(other, bindings) {
				return constraintBoundTerms{terms: []*gotypes.Term{}}
			}
		}
		symbolic = append(symbolic, bound.terms)
		if smallest.terms == nil || len(bound.terms) < len(smallest.terms) {
			smallest = bound
		}
	}
	result := smallest
	if fixed != nil {
		result = constraintBoundTerms{terms: fixed}
		for _, bound := range symbolic {
			if !result.mayOverlap(bound, bindings) {
				return constraintBoundTerms{terms: []*gotypes.Term{}}
			}
		}
		symbolic = append(symbolic, fixed)
	}
	// Pairwise checks are enough for two bounds. Limit joint search so a
	// large product of alternatives cannot delay the checker indefinitely.
	const maxJointTermAttempts = 4096
	attempts := maxJointTermAttempts
	if len(symbolic) > 2 && !bindings.mayChooseCommonTerm(nil, symbolic, &attempts) {
		return constraintBoundTerms{terms: []*gotypes.Term{}}
	}
	return result
}

func (bindings *constraintTypeBindings) mayChooseCommonTerm(shared *gotypes.Term, sets [][]*gotypes.Term, attempts *int) bool {
	if len(sets) == 0 {
		return true
	}
	for _, term := range sets[0] {
		if *attempts == 0 {
			return true // A remaining match is undecided.
		}
		*attempts -= 1
		checkpoint := len(bindings.parameters)
		if shared != nil && bindings.termsProvablyDistinct(shared, term) {
			bindings.restore(checkpoint)
			continue
		}
		// Keep the exact type once one is required. Later exact terms
		// must agree on its identity as well as its underlying type.
		next := shared
		if next == nil || next.Tilde() && !term.Tilde() {
			next = term
		}
		possible := bindings.mayChooseCommonTerm(next, sets[1:], attempts)
		bindings.restore(checkpoint)
		if possible {
			return true
		}
	}
	return false
}

func intersectFixedConstraintTerms(left, right []*gotypes.Term) []*gotypes.Term {
	if left == nil {
		return right
	}
	if right == nil {
		return left
	}
	terms := make([]*gotypes.Term, 0)
	seen := map[*gotypes.Term]bool{}
	for _, a := range left {
		for _, b := range right {
			if !typeSetTermsOverlap(a, b) {
				continue
			}
			term := a
			if a.Tilde() && !b.Tilde() {
				term = b
			}
			if !seen[term] {
				terms = append(terms, term)
				seen[term] = true
			}
		}
	}
	return terms
}
