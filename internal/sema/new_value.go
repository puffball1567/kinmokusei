package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func (c *Checker) checkNewValue(expr *ast.CallExpr) Type {
	expr.Builtin = ast.NewValueCall
	c.checkBuiltinCallShape(expr, "new", 0, 0, 1)
	for _, argument := range expr.Arguments {
		c.checkExpression(argument)
	}
	invalid := Type{Kind: Invalid, Name: "<invalid>"}
	if len(expr.TypeArguments) != 1 {
		return invalid
	}
	ref := expr.TypeArguments[0]
	target := c.resolveType(ref)
	if target.Kind == Invalid {
		return invalid
	}
	storage, ok := c.goTypeForNativeStorage(target)
	if !ok || !validNativeTypeArgument(target) || containsTaskType(target) {
		c.report(ref.Span, fmt.Sprintf("type %s cannot be allocated with new", target))
		return invalid
	}
	// Like named results, raw Go references may have a nil zero value.
	// The pointee's source type still enforces all native reference contracts.
	if !c.namedResultZeroSafe(target) {
		c.report(ref.Span, fmt.Sprintf("new cannot initialize %s with its zero value; use a nullable type or take the address of an initialized variable", target))
		return invalid
	}
	result := Type{Kind: GoPointer, Name: "*" + target.String(), Element: &target, GoType: gotypes.NewPointer(storage), GoQualifier: target.GoQualifier}
	expr.Signature = &ast.CallableSignature{Result: result.String()}
	return result
}
