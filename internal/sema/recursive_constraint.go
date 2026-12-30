package sema

import (
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

// Never ask Go predicates to expand unfinished or cyclic by-value storage.
// Valid struct-dependent constraints finish after source layouts are installed;
// malformed recursive storage must still be rejected before those predicates.
func (c *Checker) rejectIncompleteConstraintTerm(term ast.TypeSetTerm, value gotypes.Type) bool {
	if comparableStorageReady(value, map[gotypes.Type]bool{}) {
		return false
	}
	c.report(term.Span, "constraint term depends on source value storage that is unresolved or cyclic")
	return true
}

// Do not ask go/types to compute array/struct comparability through a type
// parameter whose constraint is still being installed. A lazy named constraint
// can otherwise try to resolve itself while holding its own resolution lock.
// Include bounds deferred to a later declaration phase. Their provisional
// constraints can cache the wrong comparison result. Methods and pointer terms
// do not need the parameter's comparability.
func (c *Checker) recursiveComparableConstraint(ref ast.TypeRef, bound gotypes.Type, scope map[string]Type, state map[string]uint8) bool {
	if ref.Qualifier != "" {
		return false
	}
	symbol := c.interfaces[ref.Name]
	if symbol == nil || !symbol.constraintComparable {
		return false
	}
	named, ok := bound.(*gotypes.Named)
	if !ok || named.TypeArgs().Len() != len(symbol.typeParameters) {
		return false
	}
	bindings := map[gotypes.Type]gotypes.Type{}
	for i, parameter := range symbol.typeParameters {
		bindings[parameter.GoType] = named.TypeArgs().At(i)
	}
	pending := map[gotypes.Type]bool{}
	for name, parameter := range scope {
		if identity, ok := parameter.GoType.(*gotypes.TypeParam); ok && (state[name] == 1 || c.deferredParameterBounds[identity]) {
			pending[identity] = true
		}
	}
	isPending := func(parameter *gotypes.TypeParam) bool { return pending[parameter] }
	for _, shape := range symbol.constraintTermTypes {
		if value, ok := goTypeOf(shape); ok && comparableDependsOnParameter(value, bindings, isPending, map[gotypes.Type]bool{}) {
			return true
		}
	}
	return false
}

// Drop terms that could match the parameter only if a Go type contained itself
// by value. References through pointers and channels may still use the
// parameter without asking Go to compare its unfinished storage.
func (c *Checker) reduceRecursiveComparableBound(parameter *gotypes.TypeParam, bound gotypes.Type, shapes []Type, span source.Span) (gotypes.Type, []Type, *ast.GoConstraintReduction) {
	contract := underlyingGoInterface(bound)
	if contract == nil || contract.NumEmbeddeds() != 2 ||
		contract.EmbeddedType(1) != gotypes.Universe.Lookup("comparable").Type() {
		return nil, nil, nil
	}
	union, ok := contract.EmbeddedType(0).(*gotypes.Union)
	if !ok || union.Len() != len(shapes) {
		return nil, nil, nil
	}
	var terms []*gotypes.Term
	var retained []Type
	var goTerms []ast.TypeSetTerm
	usesSelfTerm := false
	isSelf := func(candidate *gotypes.TypeParam) bool { return candidate == parameter }
	isParameter := func(*gotypes.TypeParam) bool { return true }
	for i := 0; i < union.Len(); i++ {
		term := union.Term(i)
		if comparableDependsOnParameter(term.Type(), nil, isSelf, map[gotypes.Type]bool{}) {
			continue
		}
		dependent := constraintTypeHasParameters(term.Type())
		if !comparableStorageReady(term.Type(), map[gotypes.Type]bool{}) {
			return nil, nil, nil
		}
		if dependent {
			// A structural term can have an indirect layout even when its
			// syntax stores a named instance by value. An exact named term
			// would also need a proof about its recursive nominal identity.
			if _, named := gotypes.Unalias(term.Type()).(*gotypes.Named); named ||
				comparableDependsOnParameter(term.Type(), nil, isParameter, map[gotypes.Type]bool{}) {
				return nil, nil, nil
			}
		}
		if !strictlyComparableConstraintTerm(term) {
			continue
		}
		ref, ok := reducedComparableConstraintRef(term.Type(), &shapes[i], span, parameter)
		if !ok {
			return nil, nil, nil
		}
		terms = append(terms, term)
		retained = append(retained, shapes[i])
		goTerms = append(goTerms, ast.TypeSetTerm{Type: ref, Underlying: term.Tilde(), Span: span})
		usesSelfTerm = usesSelfTerm || dependent
	}
	if len(terms) == 0 || len(terms) == union.Len() {
		return nil, nil, nil
	}
	methods, goMethods, usesSelfMethod, ok := c.reducedConstraintMethods(contract, parameter)
	if !ok {
		return nil, nil, nil
	}
	reduced := gotypes.NewInterfaceType(methods, []gotypes.Type{gotypes.NewUnion(terms)}).Complete()
	return reduced, retained, &ast.GoConstraintReduction{Terms: goTerms, Methods: goMethods, UsesSelf: usesSelfTerm || usesSelfMethod}
}

// Emit nameable terms after checking their layouts. The source shape retains
// qualifiers and exported Go aliases.
func reducedComparableConstraintRef(value gotypes.Type, shape *Type, span source.Span, subject *gotypes.TypeParam) (ast.TypeRef, bool) {
	ref := ast.TypeRef{Go: true, Span: span}
	if shape != nil && shape.Kind == Nullable {
		shape = shape.Element
	}
	var elementShape *Type
	if shape != nil {
		elementShape = shape.Element
	}
	switch value := gotypes.Unalias(value).(type) {
	case *gotypes.TypeParam:
		ref.Name, ref.TypeParameter = ast.GoConstraintSubject, true
		return ref, value == subject
	case *gotypes.Basic:
		ref.Name = value.Name()
		return ref, value.Info()&(gotypes.IsBoolean|gotypes.IsNumeric|gotypes.IsString) != 0
	case *gotypes.Array:
		element, ok := reducedComparableConstraintRef(value.Elem(), elementShape, span, subject)
		length := value.Len()
		ref.Element, ref.FixedLength = &element, &length
		return ref, ok
	case *gotypes.Pointer:
		pointee, ok := reducedComparableConstraintRef(value.Elem(), elementShape, span, subject)
		ref.Pointee = &pointee
		return ref, ok
	case *gotypes.Chan:
		element, ok := reducedComparableConstraintRef(value.Elem(), elementShape, span, subject)
		ref.Name = "GoChannel"
		switch value.Dir() {
		case gotypes.SendOnly:
			ref.Name = "GoSendChannel"
		case gotypes.RecvOnly:
			ref.Name = "GoReceiveChannel"
		}
		ref.GenericArguments = []ast.TypeRef{element}
		return ref, ok
	case *gotypes.Named:
		return reducedNamedConstraintRef(value, shape, ref, subject)
	}
	return ast.TypeRef{}, false
}

func reducedNamedConstraintRef(value *gotypes.Named, shape *Type, ref ast.TypeRef, subject *gotypes.TypeParam) (ast.TypeRef, bool) {
	object, arguments := value.Obj(), value.TypeArgs()
	if value.TypeParams().Len() != arguments.Len() {
		return ast.TypeRef{}, false
	}
	if object.Pkg() != nil {
		if shape == nil || shape.GoQualifier == "" || shape.GoType == nil || !gotypes.Identical(value, shape.GoType) {
			return ast.TypeRef{}, false
		}
		// A public alias can be the only spelling of a private Go type.
		if alias, ok := shape.GoType.(*gotypes.Alias); ok && alias.Obj().Pkg() != nil {
			object, arguments = alias.Obj(), alias.TypeArgs()
		}
		if !object.Exported() {
			return ast.TypeRef{}, false
		}
		ref.GoPackagePath, ref.Qualifier = object.Pkg().Path(), shape.GoQualifier
	}
	ref.Name = object.Name()
	for i := 0; i < arguments.Len(); i++ {
		var argumentShape *Type
		if shape != nil && i < len(shape.TypeArguments) {
			argumentShape = &shape.TypeArguments[i]
		}
		argument, ok := reducedComparableConstraintRef(arguments.At(i), argumentShape, ref.Span, subject)
		if !ok {
			return ast.TypeRef{}, false
		}
		ref.GenericArguments = append(ref.GenericArguments, argument)
	}
	return ref, true
}

// Walk by-value storage, substituting declaration-local bindings when present.
func comparableDependsOnParameter(value gotypes.Type, bindings map[gotypes.Type]gotypes.Type, matches func(*gotypes.TypeParam) bool, seen map[gotypes.Type]bool) bool {
	if value == nil || seen[value] {
		return false
	}
	value = gotypes.Unalias(value)
	seen[value] = true
	defer delete(seen, value)
	if replacement := bindings[value]; replacement != nil && replacement != value {
		return comparableDependsOnParameter(replacement, bindings, matches, seen)
	}
	child := func(value gotypes.Type) bool { return comparableDependsOnParameter(value, bindings, matches, seen) }
	switch value := value.(type) {
	case *gotypes.TypeParam:
		return matches(value)
	case *gotypes.Array:
		return child(value.Elem())
	case *gotypes.Struct:
		for i := 0; i < value.NumFields(); i++ {
			if child(value.Field(i).Type()) {
				return true
			}
		}
	case *gotypes.Named:
		// Already specialized terms have passed the layout check. Inspect the
		// instance so Holder<Holder<T>> can visit both distinct layouts.
		if bindings == nil || value.TypeArgs().Len() == 0 {
			return child(value.Underlying())
		}
		specialized := make(map[gotypes.Type]gotypes.Type, len(bindings)+value.TypeArgs().Len())
		for from, to := range bindings {
			specialized[from] = to
		}
		for i := 0; i < value.TypeArgs().Len(); i++ {
			specialized[value.Origin().TypeParams().At(i)] = value.TypeArgs().At(i)
		}
		return comparableDependsOnParameter(value.Origin().Underlying(), specialized, matches, seen)
	}
	return false
}
