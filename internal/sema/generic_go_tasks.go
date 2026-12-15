package sema

import (
	"fmt"
	gotypes "go/types"
	"slices"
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
	call.CaptureArgumentTypes = nil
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

// The plain launch helper infers each parameter from both fn and its input.
// A concrete value assignable to an interface can make those two inferences
// conflict. Apply only the interface conversions in the original checked call,
// then require the helper to reproduce that call's complete instantiation.
func (c *Checker) captureGoTaskInterfaces(call *ast.CallExpr, probe goGenericCallProbe, instance gotypes.Instance) bool {
	sig := instance.Type.(*gotypes.Signature)
	var targets []Type
	for i, actual := range probe.actuals {
		formal := goGenericCallParameter(sig, i, probe.expanded)
		if _, ok := probe.callbacks[i]; ok || underlyingGoInterface(formal) == nil {
			continue
		}
		if _, param := gotypes.Unalias(formal).(*gotypes.TypeParam); param {
			continue
		}
		if typ, ok := goTypeOf(actual); ok && gotypes.Identical(typ, formal) {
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
		return false
	}

	shape := c.taskLaunch.Inferred
	shape.InferCallee = true
	call.CaptureArgumentTypes = make([]ast.TypeRef, len(targets))
	var layout strings.Builder
	for i, target := range targets {
		if target.Kind == Invalid {
			layout.WriteByte('i')
			continue
		}
		layout.WriteByte('e')
		c.prepareGoTypeForEmission(&target, call.Span)
		call.CaptureArgumentTypes[i] = typeRefFromType(target, call.Span)
	}
	if probe.captureTuple {
		shape.TupleLayout = layout.String()
	}
	return true
}
