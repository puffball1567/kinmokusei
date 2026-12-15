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
func (c *Checker) prepareGenericGoTask(call *ast.CallExpr, probe goGenericCallProbe, instance gotypes.Instance, multiple bool) {
	shape := &ast.TaskCallShape{Parameters: probe.signature.Params().Len(), Variadic: probe.signature.Variadic(), Void: probe.signature.Results().Len() == 0}
	c.taskLaunch.Inferred = shape
	call.ResolvedTypeArguments = nil
	if len(probe.explicit) == instance.TypeArgs.Len() {
		return
	}
	if !multiple && probe.matches(instance, true) {
		shape.InferCallee = true
		return
	}

	// Prefer an explicit instantiation when possible. It preserves assignment
	// conversions (e.g. int to any) and requires no tuple packing.
	inferred := make([]Type, instance.TypeArgs.Len())
	for i := len(probe.explicit); i < len(inferred); i++ {
		value, err := kinmokuseiTypeFromGo(instance.TypeArgs.At(i))
		if err != nil {
			c.report(call.Span, fmt.Sprintf("cannot represent inferred Go type argument %d in this Task: %v", i+1, err))
			return
		}
		value = c.restoreNativeRangeType(value)
		if !typeNameableForEmission(value) {
			// Go permits a result list only as the sole argument. Pack it
			// before passing it alongside the generic function to the launcher.
			if multiple {
				probe.captureTuple = true
				if probe.matches(instance, true) {
					shape.InferCallee = true
					shape.TupleArity = len(probe.actuals)
					return
				}
			}
			c.report(call.Span, "cannot preserve the inferred private Go type argument in this Task; use a non-generic wrapper")
			return
		}
		inferred[i] = value
	}
	// Register imports only for type arguments that will appear in Go.
	refs := make([]ast.TypeRef, len(inferred))
	copy(refs, call.TypeArguments)
	for i := len(probe.explicit); i < len(refs); i++ {
		c.prepareGoTypeForEmission(&inferred[i], call.Span)
		refs[i] = typeRefFromType(inferred[i], call.Span)
	}
	call.ResolvedTypeArguments = refs
}
