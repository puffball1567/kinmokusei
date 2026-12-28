package sema

import (
	"fmt"
	goast "go/ast"
	gotoken "go/token"
	gotypes "go/types"
	"slices"
)

// The arguments here are already checked. Replaying inference must never
// walk source expressions again (including receivers and Task launches).
type goGenericCallProbe struct {
	signature    *gotypes.Signature
	actuals      []Type
	explicit     []gotypes.Type
	expanded     bool
	numeric      []gotypes.TypeAndValue
	callbacks    goCallbackProbes
	captureTuple bool
	boundPrefix  int
}

func (p goGenericCallProbe) matches(want gotypes.Instance, capture bool) bool {
	got, err := p.infer(capture)
	return err == nil && sameGoInstantiation(got, want)
}

// Bind the shortest prefix that infers the original function. The returned
// function supplies the original assignment context for the remaining arguments.
func (p goGenericCallProbe) matchingBoundPrefix(want gotypes.Instance) int {
	for n := 1; n <= min(len(p.actuals), p.signature.Params().Len()-1); n++ {
		p.boundPrefix = n
		if p.matches(want, true) {
			return n
		}
	}
	return 0
}

// A generic capture helper infers each parameter from both fn and its input.
// Ordinary assignment can admit different types, such as a named slice for
// an unnamed parameter or a bidirectional channel for a send-only parameter.
// Use the checked parameter type if the helper can then infer the same call.
func (probe goGenericCallProbe) assignmentInputs(instance gotypes.Instance) []Type {
	sig := instance.Type.(*gotypes.Signature)
	var targets []Type
	for i, actual := range probe.actuals {
		formal := goGenericCallParameter(sig, i, probe.expanded)
		if _, ok := probe.callbacks[i]; ok {
			continue
		}
		if _, param := gotypes.Unalias(formal).(*gotypes.TypeParam); param {
			continue
		}
		typ, typed := goTypeOf(actual)
		if typed && gotypes.Identical(typ, formal) {
			continue
		}
		// Keep numeric literals and runtime shifts in the original context.
		// The interface path also supports nil and native method projections
		// whose expression types the Go probe cannot represent directly.
		if underlyingGoInterface(formal) == nil && (!typed || !gotypes.AssignableTo(typ, formal) || isUntypedCaptureInput(typ)) {
			continue
		}
		target, err := kinmokuseiTypeFromGo(formal)
		if err != nil || !typeNameableForEmission(target) {
			continue
		}
		if targets == nil {
			targets = make([]Type, len(probe.actuals))
			probe.actuals = slices.Clone(probe.actuals)
			probe.numeric = slices.Clone(probe.numeric)
		}
		targets[i] = target
		probe.actuals[i] = target
		if i < len(probe.numeric) {
			probe.numeric[i] = gotypes.TypeAndValue{}
		}
	}
	if targets == nil || !probe.matches(instance, true) {
		return nil
	}
	return targets
}

func isUntypedCaptureInput(typ gotypes.Type) bool {
	basic, _ := typ.(*gotypes.Basic)
	return basic != nil && basic.Info()&gotypes.IsUntyped != 0
}

func sameGoInstantiation(a, b gotypes.Instance) bool {
	if !gotypes.Identical(a.Type, b.Type) || a.TypeArgs.Len() != b.TypeArgs.Len() {
		return false
	}
	for i := 0; i < a.TypeArgs.Len(); i++ {
		if !gotypes.Identical(a.TypeArgs.At(i), b.TypeArgs.At(i)) {
			return false
		}
	}
	return true
}

func inferGoGenericCall(signature *gotypes.Signature, actualTypes []Type, explicitTypeArguments []gotypes.Type, expanded bool, numericArguments []gotypes.TypeAndValue) (gotypes.Instance, error) {
	return goGenericCallProbe{signature: signature, actuals: actualTypes, explicit: explicitTypeArguments, expanded: expanded, numeric: numericArguments}.infer(false)
}

// A partially instantiated function needs the same explicit prefix in
// every synthetic call. The remaining arguments are inferred by go/types.
func probeFunctionReference(pkg *gotypes.Package, id *goast.Ident, signature *gotypes.Signature, explicit []gotypes.Type) goast.Expr {
	pkg.Scope().Insert(gotypes.NewFunc(0, pkg, id.Name, signature))
	if len(explicit) == 0 {
		return id
	}
	indices := make([]goast.Expr, len(explicit))
	for i, typ := range explicit {
		name := fmt.Sprintf("%s_type_%d", id.Name, i)
		pkg.Scope().Insert(gotypes.NewTypeName(0, pkg, name, typ))
		indices[i] = goast.NewIdent(name)
	}
	if len(indices) == 1 {
		return &goast.IndexExpr{X: id, Index: indices[0]}
	}
	return &goast.IndexListExpr{X: id, Indices: indices}
}

func (p goGenericCallProbe) infer(capture bool) (gotypes.Instance, error) {
	packageInfo := gotypes.NewPackage("kinmokusei.synthetic/generic", "generic")
	functionIdentifier := goast.NewIdent("__kinmokusei_generic_function")
	functionExpression := probeFunctionReference(packageInfo, functionIdentifier, p.signature, p.explicit)
	arguments := make([]goast.Expr, len(p.actuals))
	var tupleFields []gotypes.Type
	var candidates []*goast.Ident
	if len(p.callbacks) > 0 {
		candidates = make([]*goast.Ident, len(p.actuals))
	}
	for i, actual := range p.actuals {
		if callback, ok := p.callbacks[i]; ok {
			candidates[i] = goast.NewIdent(fmt.Sprintf("__kinmokusei_callback_%d", i))
			prefix := make([]gotypes.Type, callback.prefix)
			for j := range prefix {
				prefix[j] = callback.want.TypeArgs.At(j)
			}
			arguments[i] = probeFunctionReference(packageInfo, candidates[i], callback.signature, prefix)
			continue
		}
		if i < len(p.numeric) && p.numeric[i].Value != nil {
			name := fmt.Sprintf("__kinmokusei_argument_%d", i)
			info := p.numeric[i]
			packageInfo.Scope().Insert(gotypes.NewConst(0, packageInfo, name, info.Type, info.Value))
			arguments[i] = goast.NewIdent(name)
			continue
		}
		switch actual.Kind {
		case UntypedInt:
			arguments[i] = &goast.BasicLit{Kind: gotoken.INT, Value: "0"}
		case Nil:
			arguments[i] = goast.NewIdent("nil")
		default:
			goType, ok := goTypeOf(actual)
			if !ok {
				return gotypes.Instance{}, fmt.Errorf("argument %d has non-Go-representable type %s", i+1, actual.String())
			}
			if p.captureTuple {
				tupleFields = append(tupleFields, goType)
				continue
			}
			name := fmt.Sprintf("__kinmokusei_argument_%d", i)
			if existing := packageInfo.Scope().Insert(gotypes.NewVar(0, packageInfo, name, goType)); existing != nil {
				return gotypes.Instance{}, fmt.Errorf("cannot create inference argument %d", i+1)
			}
			arguments[i] = goast.NewIdent(name)
		}
	}
	if capture {
		const name = "__kinmokusei_launch"
		tupleArity := 0
		if p.captureTuple {
			// Producer results are already typed. Model the exact anonymous
			// struct returned by the packer without evaluating the producer.
			tupleArity = len(tupleFields)
			if tupleArity != len(arguments) {
				return gotypes.Instance{}, fmt.Errorf("tuple capture requires typed results")
			}
			const tuple = "__kinmokusei_tuple"
			packageInfo.Scope().Insert(gotypes.NewVar(0, packageInfo, tuple, goTaskTupleType(tupleFields)))
			arguments = []goast.Expr{goast.NewIdent(tuple)}
		}
		packageInfo.Scope().Insert(gotypes.NewFunc(gotoken.NoPos, packageInfo, name, goCaptureSignature(p.signature, tupleArity, p.boundPrefix)))
		helper := goast.NewIdent(name)
		if p.boundPrefix > 0 {
			functionExpression = &goast.CallExpr{
				Fun:  helper,
				Args: append([]goast.Expr{functionExpression}, arguments[:p.boundPrefix]...),
			}
			arguments = arguments[p.boundPrefix:]
		} else {
			arguments = append([]goast.Expr{functionExpression}, arguments...)
			functionExpression = helper
		}
	}
	call := &goast.CallExpr{Fun: functionExpression, Args: arguments}
	packageInfo.MarkComplete()
	if p.expanded {
		call.Ellipsis = gotoken.Pos(1)
	}
	info := &gotypes.Info{
		Types:     map[goast.Expr]gotypes.TypeAndValue{},
		Uses:      map[*goast.Ident]gotypes.Object{},
		Instances: map[*goast.Ident]gotypes.Instance{},
	}
	if err := gotypes.CheckExpr(gotoken.NewFileSet(), packageInfo, gotoken.NoPos, call, info); err != nil {
		return gotypes.Instance{}, err
	}
	for i, id := range candidates {
		if id != nil {
			got, ok := info.Instances[id]
			if !ok || !sameGoInstantiation(got, p.callbacks[i].want) {
				return gotypes.Instance{}, fmt.Errorf("callback %d infers different Go type arguments", i+1)
			}
		}
	}
	instance, ok := info.Instances[functionIdentifier]
	if !ok {
		return gotypes.Instance{}, fmt.Errorf("Go type checker did not report an inferred instance")
	}
	if _, ok := instance.Type.(*gotypes.Signature); !ok {
		return gotypes.Instance{}, fmt.Errorf("Go type checker returned %T instead of a function signature", instance.Type)
	}
	return instance, nil
}

// Both Task launch and defer registration can pass the function and its
// arguments to one helper. Model each parameter and result independently.
func goCaptureSignature(signature *gotypes.Signature, tupleArity, boundPrefix int) *gotypes.Signature {
	args := make([]*gotypes.Var, signature.Params().Len())
	results := make([]*gotypes.Var, signature.Results().Len())
	parameters := make([]*gotypes.TypeParam, len(args)+len(results))
	for i := range parameters {
		name := gotypes.NewTypeName(0, nil, fmt.Sprintf("T%d", i), nil)
		parameters[i] = gotypes.NewTypeParam(name, gotypes.Universe.Lookup("any").Type())
		var typ gotypes.Type = parameters[i]
		if i < len(args) {
			if signature.Variadic() && i == len(args)-1 {
				typ = gotypes.NewSlice(typ)
			}
			args[i] = gotypes.NewParam(0, nil, "", typ)
		} else {
			results[i-len(args)] = gotypes.NewParam(0, nil, "", typ)
		}
	}
	fn := gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(args...), gotypes.NewTuple(results...), signature.Variadic())
	var helperResults *gotypes.Tuple
	variadic := signature.Variadic()
	if boundPrefix > 0 {
		tail := gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(args[boundPrefix:]...), nil, variadic)
		helperResults = gotypes.NewTuple(gotypes.NewParam(0, nil, "", tail))
		args = args[:boundPrefix]
		variadic = false
	}
	if tupleArity > 0 {
		fields := make([]gotypes.Type, tupleArity)
		for i := range fields {
			// Repeated variadic inputs use the element parameter, not []T.
			fields[i] = parameters[min(i, len(args)-1)]
		}
		args = []*gotypes.Var{gotypes.NewParam(0, nil, "", goTaskTupleType(fields))}
		variadic = false
	}
	all := append([]*gotypes.Var{gotypes.NewParam(0, nil, "", fn)}, args...)
	return gotypes.NewSignatureType(nil, nil, parameters, gotypes.NewTuple(all...), helperResults, variadic)
}

func goTaskTupleType(types []gotypes.Type) *gotypes.Struct {
	fields := make([]*gotypes.Var, len(types))
	for i, typ := range types {
		fields[i] = gotypes.NewField(0, nil, fmt.Sprintf("A%d", i), typ, false)
	}
	return gotypes.NewStruct(fields, nil)
}
