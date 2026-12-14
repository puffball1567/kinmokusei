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

	// Multiple results must be the sole argument. Joint inference can also
	// reject arguments assignable to the original parameter (e.g. an int
	// passed to any). In both cases use taskFor(fn[T,...])(args...).
	refs := make([]ast.TypeRef, instance.TypeArgs.Len())
	copy(refs, call.TypeArguments)
	for i := len(probe.explicit); i < len(refs); i++ {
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
