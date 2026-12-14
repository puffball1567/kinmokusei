package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// A generic function cannot be passed alone to taskFor(fn) before Go has
// inferred its type arguments. Probe launch(fn, args...) with the same inputs
// as the original call and require the same instantiation. This path also
// works when the inferred arguments themselves are inaccessible.
func (c *Checker) prepareGenericGoTask(call *ast.CallExpr, signature *gotypes.Signature, instance gotypes.Instance, actual []Type, explicit []gotypes.Type, numeric []gotypes.TypeAndValue, multiple bool) {
	shape := &ast.TaskCallShape{Parameters: signature.Params().Len(), Variadic: signature.Variadic()}
	c.taskLaunch.Inferred = shape
	call.ResolvedTypeArguments = nil
	if len(explicit) == instance.TypeArgs.Len() {
		return
	}
	if !multiple {
		probe, err := probeGoGenericCall(signature, actual, explicit, call.Expanded, numeric, true)
		if err == nil && sameGoInstantiation(probe, instance) {
			shape.InferCallee = true
			return
		}
	}

	// Multiple results must be the sole argument. Joint inference can also
	// reject arguments assignable to the original parameter (e.g. an int
	// passed to any). In both cases use taskFor(fn[T,...])(args...).
	refs := make([]ast.TypeRef, instance.TypeArgs.Len())
	copy(refs, call.TypeArguments)
	for i := len(explicit); i < len(refs); i++ {
		value, err := kinmokuseiTypeFromGo(instance.TypeArgs.At(i))
		if err != nil {
			c.report(call.Span, fmt.Sprintf("cannot represent inferred Go type argument %d in this Task: %v", i+1, err))
			return
		}
		value = c.restoreNativeRangeType(value)
		if !typeNameableForEmission(value) {
			c.report(call.Span, "cannot preserve the inferred private Go type argument in this Task; use a non-generic wrapper")
			return
		}
		c.prepareGoTypeForEmission(&value, call.Span)
		refs[i] = typeRefFromType(value, call.Span)
	}
	call.ResolvedTypeArguments = refs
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

// Model the generated launch helper. Its result is immaterial to input
// inference. Each ordinary parameter and the result get a separate variable.
func taskLaunchSignature(signature *gotypes.Signature) *gotypes.Signature {
	count := signature.Params().Len()
	parameters := make([]*gotypes.TypeParam, count+1)
	args := make([]*gotypes.Var, count)
	for i := range parameters {
		name := gotypes.NewTypeName(0, nil, fmt.Sprintf("T%d", i), nil)
		parameters[i] = gotypes.NewTypeParam(name, gotypes.Universe.Lookup("any").Type())
		if i > 0 {
			var typ gotypes.Type = parameters[i]
			if signature.Variadic() && i == count {
				typ = gotypes.NewSlice(typ)
			}
			args[i-1] = gotypes.NewParam(0, nil, "", typ)
		}
	}
	results := gotypes.NewTuple(gotypes.NewParam(0, nil, "", parameters[0]))
	fn := gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(args...), results, signature.Variadic())
	all := append([]*gotypes.Var{gotypes.NewParam(0, nil, "", fn)}, args...)
	return gotypes.NewSignatureType(nil, nil, parameters, gotypes.NewTuple(all...), nil, signature.Variadic())
}
