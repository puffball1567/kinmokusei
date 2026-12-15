package sema

import (
	"fmt"
	"go/constant"
	gotypes "go/types"
	"math/big"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// Use only constants that survive lowering as Go constants. Immutable runtime
// bindings, including three-clause loop variables, must not acquire constants.
func (c *Checker) checkedNumericConstant(expr ast.Expression, actual Type) (gotypes.TypeAndValue, bool) {
	if id, ok := expr.(*ast.IdentifierExpr); ok {
		if symbol, found := c.lookupSymbol(id.Name, id.Span); found {
			actual = symbol.typeInfo
		}
	}
	pkg := gotypes.NewPackage("kinmokusei.synthetic/context", "context")
	if _, ok := c.numericOperand(pkg, "value", expr, actual); !ok {
		return gotypes.TypeAndValue{}, false
	}
	value, ok := pkg.Scope().Lookup("value").(*gotypes.Const)
	if !ok {
		return gotypes.TypeAndValue{}, false
	}
	return gotypes.TypeAndValue{Type: value.Type(), Value: value.Val()}, true
}

func (c *Checker) constantStringLength(expr ast.Expression) int64 {
	if info, known := c.scalarConstant(expr); known && info.Value.Kind() == constant.String {
		return int64(len(constant.StringVal(info.Value)))
	}
	return -1
}

// Array lengths and integer enum values require an exact integer. Use the
// already checked constant, including any rounding imposed by conversions.
// An untyped floating or complex constant may be integral; a typed float
// still needs an explicit conversion.
func (c *Checker) declarationIntegerConstant(expr ast.Expression) (*big.Int, bool) {
	info, known := c.scalarConstant(expr)
	if !known || info.Value == nil || !initializerEmitsConstant(expr) {
		return nil, false
	}
	basic, ok := gotypes.Unalias(info.Type).Underlying().(*gotypes.Basic)
	if !ok || basic.Info()&(gotypes.IsInteger|gotypes.IsUntyped) == 0 {
		return nil, false
	}
	return exactIntegerValue(info.Value)
}

func (c *Checker) integerContextValue(expr ast.Expression) (*big.Int, bool) {
	info, ok := c.checkedNumericConstant(expr, builtins["int"])
	if !ok {
		return nil, false
	}
	return exactIntegerValue(info.Value)
}

func exactIntegerValue(v constant.Value) (*big.Int, bool) {
	value := constant.ToInt(v)
	if value.Kind() != constant.Int {
		return nil, false
	}
	return new(big.Int).SetString(value.ExactString(), 10)
}

func (c *Checker) isIntegerContext(expr ast.Expression, actual Type) bool {
	if (actual.Kind == UntypedInt || isUntypedGoNumeric(actual)) && c.hasDeferredShift(expr) {
		return c.checkShiftAssignment(expr, gotypes.Typ[gotypes.Int]) == nil
	}
	if actual.IsInteger() {
		return true
	}
	info, ok := c.checkedNumericConstant(expr, actual)
	if !ok {
		return false
	}
	basic, ok := info.Type.Underlying().(*gotypes.Basic)
	return ok && basic.Info()&gotypes.IsUntyped != 0 && constant.ToInt(info.Value).Kind() == constant.Int
}

func (c *Checker) checkSequenceIndex(expr ast.Expression, actual Type, length int64, kind string) {
	if actual.Kind == Invalid {
		return
	}
	if !c.isIntegerContext(expr, actual) {
		c.report(expr.GetSpan(), kind+" index must be an integer")
		return
	}
	if value, ok := c.integerContextValue(expr); ok {
		switch {
		case value.Sign() < 0:
			c.report(expr.GetSpan(), kind+" index cannot be negative")
		case !c.integerConstantFitsFixedType(value, builtins["int"]):
			c.report(expr.GetSpan(), kind+" index is out of range for int")
		case length >= 0 && value.Cmp(big.NewInt(length)) >= 0:
			c.report(expr.GetSpan(), fmt.Sprintf("%s index %s is out of bounds for length %d", kind, value, length))
		}
	}
}
