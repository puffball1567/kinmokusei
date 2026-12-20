package sema

import (
	"fmt"
	gotypes "go/types"
	"strings"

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
			probe.captureTuple = multiple
			if multiple && probe.matches(instance, true) {
				shape.InferCallee = true
				shape.TupleLayout = strings.Repeat("i", len(probe.actuals))
				return
			}
			if c.captureGoTaskInterfaces(call, probe, instance) {
				return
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

func (c *Checker) captureGoTaskInterfaces(call *ast.CallExpr, probe goGenericCallProbe, instance gotypes.Instance) bool {
	targets := probe.interfaceInputs(instance)
	if targets == nil {
		return false
	}

	shape := c.taskLaunch.Inferred
	shape.InferCallee = true
	c.taskLaunch.InterfaceInputs = make([]ast.TypeRef, len(targets))
	var layout strings.Builder
	for i, target := range targets {
		if target.Kind == Invalid {
			layout.WriteByte('i')
			continue
		}
		layout.WriteByte('e')
		c.prepareGoTypeForEmission(&target, call.Span)
		c.taskLaunch.InterfaceInputs[i] = typeRefFromType(target, call.Span)
	}
	if probe.captureTuple {
		shape.TupleLayout = layout.String()
	}
	return true
}
