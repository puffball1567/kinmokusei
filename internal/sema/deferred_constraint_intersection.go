package sema

import gotypes "go/types"

// The instantiated Go interface provides exact term identity. Use the source
// shapes in the same order to check contracts that Go storage has erased.
func (c *Checker) specializeConstraintIntersection(symbol *interfaceSymbol, contract *gotypes.Interface, bindings nativeTypeBindings) ([]*gotypes.Term, []Type, string) {
	var terms []*gotypes.Term
	var shapes []Type
	for i, sourceShapes := range symbol.constraintTermGroups {
		union := contract.EmbeddedType(i).(*gotypes.Union)
		var group []*gotypes.Term
		var groupShapes []Type
		for j, sourceShape := range sourceShapes {
			candidate := union.Term(j)
			if !comparableStorageReady(candidate.Type(), map[gotypes.Type]bool{}) {
				return nil, nil, "constraint term depends on source value storage that is unresolved or cyclic"
			}
			shape := substituteNativeTypeParameters(sourceShape, bindings)
			// Alternatives that were disjoint before substitution can now
			// overlap. Check their contracts before keeping the broader term.
			keep := true
			for k := 0; k < len(group); k++ {
				if !typeSetTermsOverlap(group[k], candidate) {
					continue
				}
				if problem := c.constraintIntersectionContractProblem(groupShapes[k], shape); problem != "" {
					return nil, nil, problem
				}
				if group[k].Tilde() || !candidate.Tilde() {
					keep = false
					break
				}
				group = append(group[:k], group[k+1:]...)
				groupShapes = append(groupShapes[:k], groupShapes[k+1:]...)
				k--
			}
			if keep {
				group = append(group, candidate)
				groupShapes = append(groupShapes, shape)
			}
		}
		if i == 0 {
			terms, shapes = group, groupShapes
			continue
		}
		var problem string
		terms, shapes, problem = c.intersectConstraintTerms(terms, shapes, group, groupShapes)
		if problem != "" {
			return nil, nil, problem
		}
	}
	if symbol.constraintComparable {
		terms, shapes = comparableConstraintTerms(terms, shapes)
	}
	if len(terms) == 0 {
		return nil, nil, "constraint intersection has no common types"
	}
	return terms, shapes, ""
}
