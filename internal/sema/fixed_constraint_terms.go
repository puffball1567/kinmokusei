package sema

import gotypes "go/types"

func (bindings constraintTypeBindings) conflictingFixedBounds() bool {
	cache := fixedConstraintTerms{}
	allowed := map[*gotypes.TypeParam][]*gotypes.Term{}
	for parameter := range bindings {
		terms := cache.forParameter(parameter)
		if terms == nil {
			continue
		}
		value := bindings.resolve(parameter)
		if other, ok := value.(*gotypes.TypeParam); ok {
			previous, seen := allowed[other]
			if !seen {
				previous = cache.forParameter(other)
			}
			terms = intersectFixedConstraintTerms(terms, previous)
			if len(terms) == 0 {
				return true
			}
			allowed[other] = terms
			continue
		}
		if !fixedConstraintTermsMayContain(terms, value) {
			return true
		}
	}
	return false
}

func fixedConstraintTermsMayContain(terms []*gotypes.Term, value gotypes.Type) bool {
	for _, term := range terms {
		compared := value
		if term.Tilde() {
			compared = value.Underlying()
		}
		// A fresh set of bindings leaves other free parameters unconstrained.
		if compared == nil || !(constraintTypeBindings{}).provablyDistinct(term.Type(), compared) {
			return true
		}
	}
	return false
}

// These terms bound the possible Go identities from above. Method and
// comparable restrictions may narrow them further. Nil means unrestricted
// or unknown, while a non-nil empty slice means the terms are disjoint.
type fixedConstraintTerms map[gotypes.Type][]*gotypes.Term

func (cache fixedConstraintTerms) forParameter(parameter *gotypes.TypeParam) []*gotypes.Term {
	bound := gotypes.Unalias(parameter.Constraint())
	// Specialization can leave a named Go instance or a normalized unnamed
	// interface. A later substitution must not change the terms we compare.
	if constraintTypeHasParameters(bound) {
		return nil
	}
	return cache.collect(bound)
}

func (cache fixedConstraintTerms) collect(value gotypes.Type) []*gotypes.Term {
	value = gotypes.Unalias(value)
	if terms, seen := cache[value]; seen {
		return terms
	}
	cache[value] = nil // If we revisit an active embedding, ignore that restriction.
	terms := cache.embeddedTerms(value)
	cache[value] = terms
	return terms
}

func (cache fixedConstraintTerms) embeddedTerms(value gotypes.Type) []*gotypes.Term {
	switch typed := value.(type) {
	case nil, *gotypes.TypeParam:
		return nil
	case *gotypes.Named:
		origin := typed.Origin()
		if typed.TypeArgs().Len() != origin.TypeParams().Len() || constraintTypeHasParameters(typed) {
			return nil
		}
		underlying := origin.Underlying()
		if underlying == nil {
			return nil
		}
		if typed != origin {
			underlying = typed.Underlying()
		}
		if contract, ok := underlying.(*gotypes.Interface); ok {
			return cache.collect(contract)
		}
	case *gotypes.Interface:
		var terms []*gotypes.Term
		for i := 0; i < typed.NumEmbeddeds(); i++ {
			terms = intersectFixedConstraintTerms(terms, cache.collect(typed.EmbeddedType(i)))
		}
		return terms
	case *gotypes.Union:
		terms := make([]*gotypes.Term, 0, typed.Len())
		for i := 0; i < typed.Len(); i++ {
			term := typed.Term(i)
			members := []*gotypes.Term{term}
			if !term.Tilde() {
				members = cache.collect(term.Type())
			} else if constraintTypeHasParameters(term.Type()) {
				return nil
			}
			// Bound the expansion of nested Go unions. Unknown branches of a
			// union cannot be dropped when looking for possible matches.
			if members == nil || len(terms)+len(members) > 100 {
				return nil
			}
			terms = append(terms, members...)
		}
		return terms
	}
	if constraintTypeHasParameters(value) {
		return nil
	}
	return []*gotypes.Term{gotypes.NewTerm(false, value)}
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
