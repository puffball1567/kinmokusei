package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func (c *Checker) checkNewValue(expr *ast.CallExpr) Type {
	expr.Builtin = ast.NewValueCall
	invalid := Type{Kind: Invalid, Name: "<invalid>"}
	typeCount, argumentCount := len(expr.TypeArguments), len(expr.Arguments)
	if expr.Expanded {
		c.report(expr.Span, "new does not accept spread arguments")
	}
	if typeCount > 1 || argumentCount > 1 {
		c.report(expr.Span, "new accepts at most one type argument and at most one initializer")
		for _, arg := range expr.Arguments {
			c.checkExpression(arg)
		}
		return invalid
	}
	if typeCount == 0 && argumentCount == 0 {
		c.report(expr.Span, "new requires a type argument or an initializer")
		return invalid
	}
	var target Type
	span := expr.Span
	if typeCount == 1 {
		ref := expr.TypeArguments[0]
		span = ref.Span
		target = c.resolveType(ref)
		if argumentCount == 1 {
			slot := &expr.Arguments[0]
			actual := c.checkStorageExpressionExpectedSlot(slot, target)
			c.requireAssignable(target, c.singleValue(actual, (*slot).GetSpan()), (*slot).GetSpan())
		}
	} else {
		slot := &expr.Arguments[0]
		span = (*slot).GetSpan()
		actual := c.singleValue(c.checkExpression(*slot), span)
		target = c.inferredVariableType(actual, span)
		if !c.checkNumericMaterialization(*slot, target) {
			return invalid
		}
		c.applyStorageBoundary(slot, target, actual)
	}
	if target.Kind == Invalid {
		return invalid
	}
	storage, ok := c.goTypeForNativeStorage(target)
	if !ok || !validNativeTypeArgument(target) || containsTaskType(target) {
		c.report(span, fmt.Sprintf("type %s cannot be allocated with new", target))
		return invalid
	}
	// Like named results, raw Go references may have a nil zero value.
	// The pointee's source type still enforces all native reference contracts.
	if argumentCount == 0 && !c.namedResultZeroSafe(target) {
		c.report(span, fmt.Sprintf("new cannot initialize %s with its zero value; provide an initializer or use a nullable type", target))
		return invalid
	}
	result := Type{Kind: GoPointer, Name: "*" + target.String(), Element: &target, GoType: gotypes.NewPointer(storage), GoQualifier: target.GoQualifier}
	expr.Signature = &ast.CallableSignature{Result: result.String()}
	if argumentCount == 1 {
		expr.Signature.ParameterNames = []string{"value"}
		expr.Signature.ParameterTypes = []string{target.String()}
	}
	return result
}
