package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func privateGoVariadicLiteral(call *ast.CallExpr, callable Type) ast.VariadicLiteral {
	last := len(call.Arguments) - 1
	if !call.Expanded || !callable.Variadic || last < 0 || len(call.Arguments) != len(callable.Parameters) {
		return ast.NoVariadicLiteral
	}
	literal, ok := call.Arguments[last].(*ast.ArrayLiteralExpr)
	if !ok || !literal.ResolvedType.IsArray() {
		return ast.NoVariadicLiteral
	}
	element := callable.Parameters[last]
	native, ok := goTypeOf(element)
	if !ok || underlyingGoInterface(native) == nil || typeNameableForEmission(element) {
		return ast.NoVariadicLiteral
	}
	if len(literal.Elements) == 0 {
		return ast.EmptyVariadicSlice
	}
	return ast.VariadicElements
}

func remainingCallParameters(call *ast.CallExpr, parameters int, variadic bool) int {
	for _, argument := range call.Arguments {
		if index, ok := argument.(*ast.IndexExpr); ok && index.CallbackBinding != nil {
			parameters -= index.CallbackBinding.Consumed
		}
	}
	if variadic {
		parameters = max(1, parameters)
	}
	return parameters
}

func (c *Checker) usesGoSpreadBinder(call *ast.CallExpr) bool {
	// A deferred function must remain the direct caller of recover.
	return !c.isTaskLaunch(call) &&
		(c.callControl == nil || c.callControl.Value != call || c.callControl.Kind != ast.DeferCall)
}

func (c *Checker) prepareGenericGoSpread(call *ast.CallExpr, callable Type, probe goGenericCallProbe, instance gotypes.Instance, literal ast.VariadicLiteral) {
	bound := 0
	if len(probe.explicit) != instance.TypeArgs.Len() {
		refs, err := c.explicitGoCaptureTypeArguments(call, instance.TypeArgs)
		if err != nil {
			c.report(call.Span, fmt.Sprintf("cannot prepare inferred Go type arguments for this spread: %v", err))
			return
		}
		if refs != nil {
			call.ResolvedTypeArguments = refs
		} else {
			bound = probe.matchingBoundPrefix(instance)
			if bound == 0 {
				c.report(call.Span, "cannot preserve the inferred private Go type argument for this spread; use a non-generic Go wrapper")
				return
			}
		}
	}
	c.recordGoSpreadCall(call, callable, literal, bound)
}

func (c *Checker) recordGoSpreadCall(call *ast.CallExpr, callable Type, literal ast.VariadicLiteral, bound int) {
	results := 1
	switch callable.Result.Kind {
	case Void:
		results = 0
	case MultiValue:
		results = len(callable.Result.Results)
	}
	shape := ast.GoSpreadCallShape{
		Parameters: remainingCallParameters(call, len(callable.Parameters), true),
		Results:    results, BoundArguments: bound, Empty: literal == ast.EmptyVariadicSlice,
	}
	call.GoSpread = &shape
	c.goSpreadCalls[shape] = true
}
