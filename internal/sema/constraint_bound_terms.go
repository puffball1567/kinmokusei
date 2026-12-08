package sema

import gotypes "go/types"

const maxJointTermAttempts = 4096

func (cache constraintBoundTermCache) conflictingBindings(bindings *constraintTypeBindings, jointAttempts *int) bool {
	groupIndices := map[*gotypes.TypeParam]int{}
	var linkedBounds []constraintLinkedBounds
	var valueBounds []constraintValueBound
	for _, parameter := range bindings.parameters {
		bound := cache.collect(parameter.Constraint())
		value := bindings.resolve(parameter)
		if other, ok := value.(*gotypes.TypeParam); ok {
			linkedBounds = appendLinkedBounds(linkedBounds, groupIndices, other, bound)
			continue
		}
		if bound.requiresComparable && bindings.provablyNonComparable(value, map[*gotypes.Named]bool{}) {
			return true
		}
		if bound.terms != nil {
			term := gotypes.NewTerm(false, value)
			if !bound.mayOverlap([]*gotypes.Term{term}, bindings, bound.requiresComparable) {
				return true
			}
			if bound.symbolic || constraintTypeHasParameters(value) {
				valueBounds = append(valueBounds, constraintValueBound{bound: bound, value: term})
			}
		}
	}
	// Try linked groups in binding order so a shared search limit has a
	// deterministic effect.
	for _, group := range linkedBounds {
		if !cache.linkedGroupMayMatch(group, bindings, jointAttempts) {
			return true
		}
	}
	if len(valueBounds) > 1 || len(valueBounds) == 1 && len(linkedBounds) != 0 {
		if jointAttempts == nil {
			attempts := maxJointTermAttempts
			jointAttempts = &attempts
		}
		// Keep each selected match's equations until the other values and
		// linked bounds have been checked under the same substitution.
		structural := constraintTypeBindings{values: bindings.values, parameters: bindings.parameters}
		return !cache.maySatisfyValueBounds(&structural, valueBounds, linkedBounds, jointAttempts)
	}
	return false
}

type constraintValueBound struct {
	bound constraintBoundTerms
	value *gotypes.Term
}

type constraintLinkedBounds struct {
	parameter *gotypes.TypeParam
	bounds    []constraintBoundTerms
}

func appendLinkedBounds(groups []constraintLinkedBounds, indices map[*gotypes.TypeParam]int, parameter *gotypes.TypeParam, bounds ...constraintBoundTerms) []constraintLinkedBounds {
	index, exists := indices[parameter]
	if !exists {
		index = len(groups)
		indices[parameter] = index
		groups = append(groups, constraintLinkedBounds{parameter: parameter})
	}
	groups[index].bounds = append(groups[index].bounds, bounds...)
	return groups
}

func (cache constraintBoundTermCache) linkedGroupMayMatch(group constraintLinkedBounds, bindings *constraintTypeBindings, attempts *int) bool {
	bounds := append(group.bounds, cache.collect(group.parameter.Constraint()))
	value := bindings.resolve(group.parameter)
	if _, unresolved := value.(*gotypes.TypeParam); !unresolved {
		// A concrete match can resolve the shared parameter itself. Apply
		// all its linked bounds to that value once its layout is available.
		if named, ok := value.(*gotypes.Named); !ok || named.Origin().Underlying() != nil {
			bounds = append(bounds, constraintBoundTerms{
				terms:    []*gotypes.Term{gotypes.NewTerm(false, value)},
				symbolic: constraintTypeHasParameters(value),
			})
		}
	}
	return !intersectConstraintBounds(bounds, bindings, attempts).empty()
}

func (cache constraintBoundTermCache) linkedBoundsMayMatch(linked []constraintLinkedBounds, bindings *constraintTypeBindings, attempts *int) bool {
	indices := map[*gotypes.TypeParam]int{}
	var merged []constraintLinkedBounds
	for _, group := range linked {
		parameter, unresolved := bindings.resolve(group.parameter).(*gotypes.TypeParam)
		if !unresolved {
			merged = append(merged, group)
			continue
		}
		// Preserve the old representative's own bound when a tentative
		// match makes it share a type with another parameter.
		if parameter != group.parameter {
			group.bounds = append(group.bounds, cache.collect(group.parameter.Constraint()))
		}
		merged = appendLinkedBounds(merged, indices, parameter, group.bounds...)
	}
	for _, group := range merged {
		if !cache.linkedGroupMayMatch(group, bindings, attempts) {
			return false
		}
	}
	return true
}

func (cache constraintBoundTermCache) maySatisfyValueBounds(bindings *constraintTypeBindings, bounds []constraintValueBound, linked []constraintLinkedBounds, attempts *int) bool {
	if len(bounds) == 0 {
		return cache.linkedBoundsMayMatch(linked, bindings, attempts)
	}
	current := bounds[0]
	for _, term := range current.bound.terms {
		if *attempts == 0 {
			return true // A common substitution remains undecided.
		}
		*attempts -= 1
		checkpoint := len(bindings.parameters)
		possible := bindings.matchBoundTerms(term, current.value, current.bound.requiresComparable) &&
			cache.maySatisfyValueBounds(bindings, bounds[1:], linked, attempts)
		bindings.restore(checkpoint)
		if possible {
			return true
		}
	}
	return false
}

// Bound terms are an upper bound on the possible Go identities. Method and
// comparable restrictions can narrow them further. Nil terms mean unknown or
// unrestricted. A non-nil empty list proves that no type can satisfy the bound.
type constraintBoundTerms struct {
	terms              []*gotypes.Term
	symbolic           bool
	requiresComparable bool
}

func (bound constraintBoundTerms) empty() bool {
	return bound.terms != nil && len(bound.terms) == 0
}

func (bound constraintBoundTerms) mayOverlap(other []*gotypes.Term, bindings *constraintTypeBindings, requiresComparable bool) bool {
	for _, left := range bound.terms {
		for _, right := range other {
			checkpoint := len(bindings.parameters)
			possible := bindings.matchBoundTerms(left, right, requiresComparable)
			bindings.restore(checkpoint)
			if possible {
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
	if value == gotypes.Universe.Lookup("comparable").Type() {
		return constraintBoundTerms{requiresComparable: true}
	}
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
		return intersectConstraintBounds(bounds, &constraintTypeBindings{}, nil)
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
// A nil limit gives this intersection its own joint search allowance.
func intersectConstraintBounds(bounds []constraintBoundTerms, bindings *constraintTypeBindings, jointAttempts *int) constraintBoundTerms {
	requiresComparable := false
	for _, bound := range bounds {
		requiresComparable = requiresComparable || bound.requiresComparable
	}
	var fixed []*gotypes.Term
	var symbolic [][]*gotypes.Term
	var smallest constraintBoundTerms
	for _, bound := range bounds {
		if bound.terms == nil {
			continue
		}
		if requiresComparable {
			bound.terms = bindings.possiblyComparableTerms(bound.terms)
			if len(bound.terms) == 0 {
				return bound
			}
		}
		if !bound.symbolic {
			fixed = intersectFixedConstraintTerms(fixed, bound.terms)
			if len(fixed) == 0 {
				return constraintBoundTerms{terms: fixed}
			}
			continue
		}
		for _, other := range symbolic {
			if !bound.mayOverlap(other, bindings, requiresComparable) {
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
			if !result.mayOverlap(bound, bindings, requiresComparable) {
				return constraintBoundTerms{terms: []*gotypes.Term{}}
			}
		}
		symbolic = append(symbolic, fixed)
	}
	// Pairwise checks are enough for two bounds.
	if jointAttempts == nil {
		attempts := maxJointTermAttempts
		jointAttempts = &attempts
	}
	if len(symbolic) > 2 && !bindings.mayChooseCommonTerm(nil, symbolic, requiresComparable, jointAttempts) {
		return constraintBoundTerms{terms: []*gotypes.Term{}}
	}
	result.requiresComparable = requiresComparable
	return result
}

func (bindings *constraintTypeBindings) possiblyComparableTerms(terms []*gotypes.Term) []*gotypes.Term {
	kept := make([]*gotypes.Term, 0, len(terms))
	for _, term := range terms {
		if !bindings.provablyNonComparable(term.Type(), map[*gotypes.Named]bool{}) {
			kept = append(kept, term)
		}
	}
	return kept
}

// Use only storage that is non-comparable under every remaining substitution.
// Go allows ordinary interfaces and otherwise comparable arrays and structs
// containing interfaces to satisfy comparable.
func (bindings *constraintTypeBindings) provablyNonComparable(value gotypes.Type, active map[*gotypes.Named]bool) bool {
	switch value := bindings.resolve(value).(type) {
	case *gotypes.Slice, *gotypes.Map, *gotypes.Signature:
		return true
	case *gotypes.Array:
		return bindings.provablyNonComparable(value.Elem(), active)
	case *gotypes.Struct:
		for i := 0; i < value.NumFields(); i++ {
			if bindings.provablyNonComparable(value.Field(i).Type(), active) {
				return true
			}
		}
	case *gotypes.Named:
		origin := value.Origin()
		if active[origin] || origin.Underlying() == nil {
			return false
		}
		active[origin] = true
		defer delete(active, origin)
		return bindings.provablyNonComparable(value.Underlying(), active)
	}
	return false
}

// Check the match while its equations are still installed. The caller
// restores the bindings before considering another alternative.
func (bindings *constraintTypeBindings) matchBoundTerms(left, right *gotypes.Term, requiresComparable bool) bool {
	checkpoint := len(bindings.parameters)
	if bindings.termsProvablyDistinct(left, right) {
		return false
	}
	if requiresComparable {
		active := map[*gotypes.Named]bool{}
		if bindings.provablyNonComparable(left.Type(), active) || bindings.provablyNonComparable(right.Type(), active) {
			return false
		}
	}
	if bindings.boundTerms == nil || len(bindings.parameters) == checkpoint {
		return true
	}
	// All follow-up searches for this candidate share one joint limit. The
	// structural copy uses those equations for matching without opening
	// another layer of bound checks.
	structural := constraintTypeBindings{values: bindings.values, parameters: bindings.parameters}
	return !bindings.boundTerms.conflictingBindings(&structural, &bindings.nestedJointAttempts)
}

func (bindings *constraintTypeBindings) mayChooseCommonTerm(shared *gotypes.Term, sets [][]*gotypes.Term, requiresComparable bool, attempts *int) bool {
	if len(sets) == 0 {
		return true
	}
	for _, term := range sets[0] {
		if *attempts == 0 {
			return true // A remaining match is undecided.
		}
		*attempts -= 1
		checkpoint := len(bindings.parameters)
		if shared != nil && !bindings.matchBoundTerms(shared, term, requiresComparable) {
			bindings.restore(checkpoint)
			continue
		}
		// Keep the exact type once one is required. Later exact terms
		// must agree on its identity as well as its underlying type.
		next := shared
		if next == nil || next.Tilde() && !term.Tilde() {
			next = term
		}
		possible := bindings.mayChooseCommonTerm(next, sets[1:], requiresComparable, attempts)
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
