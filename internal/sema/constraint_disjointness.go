package sema

import gotypes "go/types"

// Prove only mismatches that survive substitution, such as array lengths,
// function arity, and struct field identity. Unknown pairs remain conservative.
func constraintTermsProvablyDisjoint(left, right *gotypes.Term) bool {
	a, b := gotypes.Unalias(left.Type()), gotypes.Unalias(right.Type())
	if _, ok := a.(*gotypes.TypeParam); ok {
		return false
	}
	if _, ok := b.(*gotypes.TypeParam); ok {
		return false
	}
	if left.Tilde() || right.Tilde() {
		a, b = a.Underlying(), b.Underlying()
	}
	bindings := constraintTypeBindings{}
	return bindings.provablyDistinct(a, b) || bindings.conflictingScalarBounds()
}

// Each candidate pair gets its own bindings. All corresponding components
// must admit the same substitution for the two types to be identical.
type constraintTypeBindings map[*gotypes.TypeParam]gotypes.Type

func (bindings constraintTypeBindings) provablyDistinct(left, right gotypes.Type) bool {
	left, right = bindings.resolve(left), bindings.resolve(right)
	if left == right {
		return false
	}
	if parameter, ok := left.(*gotypes.TypeParam); ok {
		return !bindings.bind(parameter, right)
	}
	if parameter, ok := right.(*gotypes.TypeParam); ok {
		return !bindings.bind(parameter, left)
	}
	if named, ok := left.(*gotypes.Named); ok {
		other, ok := right.(*gotypes.Named)
		if !ok || named.Origin() != other.Origin() {
			return true
		}
		if named.TypeArgs().Len() != other.TypeArgs().Len() {
			return false
		}
		for i := 0; i < named.TypeArgs().Len(); i++ {
			if bindings.provablyDistinct(named.TypeArgs().At(i), other.TypeArgs().At(i)) {
				return true
			}
		}
		return false
	}
	if _, ok := right.(*gotypes.Named); ok {
		return true
	}
	switch left := left.(type) {
	case *gotypes.Basic:
		return !gotypes.Identical(left, right)
	case *gotypes.Slice:
		other, ok := right.(*gotypes.Slice)
		return !ok || bindings.provablyDistinct(left.Elem(), other.Elem())
	case *gotypes.Array:
		other, ok := right.(*gotypes.Array)
		return !ok || left.Len() != other.Len() || bindings.provablyDistinct(left.Elem(), other.Elem())
	case *gotypes.Pointer:
		other, ok := right.(*gotypes.Pointer)
		return !ok || bindings.provablyDistinct(left.Elem(), other.Elem())
	case *gotypes.Chan:
		other, ok := right.(*gotypes.Chan)
		return !ok || left.Dir() != other.Dir() || bindings.provablyDistinct(left.Elem(), other.Elem())
	case *gotypes.Map:
		other, ok := right.(*gotypes.Map)
		return !ok || bindings.provablyDistinct(left.Key(), other.Key()) || bindings.provablyDistinct(left.Elem(), other.Elem())
	case *gotypes.Signature:
		other, ok := right.(*gotypes.Signature)
		if !ok || left.Variadic() != other.Variadic() {
			return true
		}
		// Generic signatures require comparing bound parameters modulo renaming.
		if left.TypeParams().Len() != 0 || other.TypeParams().Len() != 0 {
			return false
		}
		return bindings.tuplesProvablyDistinct(left.Params(), other.Params()) || bindings.tuplesProvablyDistinct(left.Results(), other.Results())
	case *gotypes.Struct:
		other, ok := right.(*gotypes.Struct)
		if !ok || left.NumFields() != other.NumFields() {
			return true
		}
		for i := 0; i < left.NumFields(); i++ {
			field, compared := left.Field(i), other.Field(i)
			if field.Id() != compared.Id() || field.Embedded() != compared.Embedded() || left.Tag(i) != other.Tag(i) || bindings.provablyDistinct(field.Type(), compared.Type()) {
				return true
			}
		}
		return false
	default:
		// In particular, do not unfold recursive named types or attempt to
		// solve structural interface identity here.
		return false
	}
}

func (bindings constraintTypeBindings) resolve(value gotypes.Type) gotypes.Type {
	value = gotypes.Unalias(value)
	for {
		parameter, ok := value.(*gotypes.TypeParam)
		if !ok || bindings[parameter] == nil {
			return value
		}
		value = bindings[parameter]
	}
}

func (bindings constraintTypeBindings) bind(parameter *gotypes.TypeParam, value gotypes.Type) bool {
	if bindings.parameterOccurs(parameter, value, map[gotypes.Type]bool{}) {
		return false
	}
	bindings[parameter] = value
	return true
}

func (bindings constraintTypeBindings) conflictingScalarBounds() bool {
	allowed := map[*gotypes.TypeParam]uint64{}
	for parameter := range bindings {
		mask := fixedScalarBoundMask(parameter)
		if mask == ^uint64(0) {
			continue
		}
		value := bindings.resolve(parameter)
		if other, ok := value.(*gotypes.TypeParam); ok {
			mask &= fixedScalarBoundMask(other)
			if previous, exists := allowed[other]; exists {
				mask &= previous
			}
			allowed[other] = mask
		} else if value != nil {
			if storage := value.Underlying(); storage != nil {
				basic, ok := storage.(*gotypes.Basic)
				if !ok {
					return true
				}
				// Match by kind only. An exact name may narrow the set further.
				mask &= uint64(1) << uint(basic.Kind())
			}
		}
		if mask == 0 {
			return true
		}
	}
	return false
}

func fixedScalarBoundMask(parameter *gotypes.TypeParam) uint64 {
	bound, ok := gotypes.Unalias(parameter.Constraint()).(*gotypes.Named)
	// A non-generic named bound has a fixed type set. Leave synthetic or
	// generic bounds alone because they may still depend on substitution.
	if !ok || bound.Origin().TypeParams().Len() != 0 {
		return ^uint64(0)
	}
	mask := goTypeSetMask(bound, map[gotypes.Type]bool{})
	if mask == 0 || mask&goTypeSetOther != 0 {
		return ^uint64(0)
	}
	return mask
}

// A finite type cannot be identical to a type that contains it as a proper
// component of its identity. Named types can have recursive underlyings, but
// their identity includes only the declaration and the type arguments.
func (bindings constraintTypeBindings) parameterOccurs(parameter *gotypes.TypeParam, value gotypes.Type, seen map[gotypes.Type]bool) bool {
	value = bindings.resolve(value)
	if seen[value] {
		return false
	}
	seen[value] = true
	contains := func(child gotypes.Type) bool { return bindings.parameterOccurs(parameter, child, seen) }
	switch value := value.(type) {
	case *gotypes.TypeParam:
		return value == parameter
	case *gotypes.Named:
		for i := 0; i < value.TypeArgs().Len(); i++ {
			if contains(value.TypeArgs().At(i)) {
				return true
			}
		}
	case *gotypes.Slice:
		return contains(value.Elem())
	case *gotypes.Array:
		return contains(value.Elem())
	case *gotypes.Pointer:
		return contains(value.Elem())
	case *gotypes.Chan:
		return contains(value.Elem())
	case *gotypes.Map:
		return contains(value.Key()) || contains(value.Elem())
	case *gotypes.Struct:
		for i := 0; i < value.NumFields(); i++ {
			if contains(value.Field(i).Type()) {
				return true
			}
		}
	case *gotypes.Signature:
		return value.TypeParams().Len() == 0 && (contains(value.Params()) || contains(value.Results()))
	case *gotypes.Tuple:
		for i := 0; i < value.Len(); i++ {
			if contains(value.At(i).Type()) {
				return true
			}
		}
	}
	// Interface identity depends on normalized type sets and method sets.
	return false
}

func (bindings constraintTypeBindings) tuplesProvablyDistinct(left, right *gotypes.Tuple) bool {
	if left.Len() != right.Len() {
		return true
	}
	for i := 0; i < left.Len(); i++ {
		// Parameter and result names do not participate in Go type identity.
		if bindings.provablyDistinct(left.At(i).Type(), right.At(i).Type()) {
			return true
		}
	}
	return false
}
