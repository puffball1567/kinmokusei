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
func (c *Checker) prepareGenericGoTask(call *ast.CallExpr, probe goGenericCallProbe, instance gotypes.Instance, multiple bool, literal ast.TaskVariadicLiteral) {
	shape := &ast.TaskCallShape{
		Parameters: probe.signature.Params().Len(), Variadic: probe.signature.Variadic(),
		Void: probe.signature.Results().Len() == 0, VariadicLiteral: literal,
	}
	c.taskLaunch.Inferred = shape
	call.ResolvedTypeArguments = nil
	if len(probe.explicit) == instance.TypeArgs.Len() {
		return
	}
	// A spread literal needs a launcher with a known element type. Passing
	// its elements to the inference call can infer a different type.
	if !multiple && literal == ast.NoTaskVariadicLiteral && probe.matches(instance, true) {
		shape.InferCallee = true
		return
	}

	// Prefer an explicit instantiation when possible. It preserves assignment
	// conversions (e.g. int to any) and requires no tuple packing.
	refs, err := c.explicitGoCaptureTypeArguments(call, instance.TypeArgs)
	if err != nil {
		c.report(call.Span, fmt.Sprintf("cannot prepare inferred Go type arguments in this Task: %v", err))
		return
	}
	if refs != nil {
		call.ResolvedTypeArguments = refs
		return
	}
	probe.captureTuple = multiple
	if multiple && probe.matches(instance, true) {
		shape.InferCallee = true
		shape.TupleLayout = strings.Repeat("i", len(probe.actuals))
		return
	}
	if literal == ast.NoTaskVariadicLiteral && c.captureGoTaskAssignments(call, probe, instance) {
		return
	}
	if !multiple {
		// Bind the smallest prefix that infers the original Go function.
		// The returned function supplies the original assignment context
		// for later arguments whose parameter types may be inaccessible.
		for n := 1; n <= min(len(probe.actuals), shape.Parameters-1); n++ {
			probe.boundPrefix = n
			if probe.matches(instance, true) {
				shape.BoundArguments = n
				return
			}
		}
	}
	c.report(call.Span, "cannot preserve the inferred private Go type argument in this Task; use a non-generic wrapper")
}

func (c *Checker) captureGoTaskAssignments(call *ast.CallExpr, probe goGenericCallProbe, instance gotypes.Instance) bool {
	targets := probe.assignmentInputs(instance)
	if targets == nil {
		return false
	}

	shape := c.taskLaunch.Inferred
	shape.InferCallee = true
	c.taskLaunch.InputTypes = make([]ast.TypeRef, len(targets))
	var layout strings.Builder
	for i, target := range targets {
		if target.Kind == Invalid {
			layout.WriteByte('i')
			continue
		}
		layout.WriteByte('e')
		c.prepareGoTypeForEmission(&target, call.Span)
		c.taskLaunch.InputTypes[i] = typeRefFromType(target, call.Span)
	}
	if probe.captureTuple {
		shape.TupleLayout = layout.String()
	}
	return true
}
