package sema

import (
	"go/constant"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// len/cap of an array (or array pointer) is a typed int constant when Go
// does not evaluate the operand. An immutable binding is not required.
func (c *Checker) checkArrayLengthConstant(call *ast.CallExpr, value Type) {
	// Nullable array pointers have the same fixed length as non-null pointers.
	// Only inspect the type: do not narrow the operand or permit dereferencing it.
	if value.Kind == Nullable && value.Element != nil {
		value = *value.Element
	}
	if len(call.Arguments) != 1 || len(call.TypeArguments) != 0 || call.Expanded || value.Kind == Invalid || value.Kind == Nullable || value.Kind == TypeParameter {
		return
	}
	length := int64(-1)
	if value.Kind == FixedArray {
		length = value.Length
	} else if value.Kind == GoPointer && value.Element != nil && value.Element.Kind == FixedArray {
		length = value.Element.Length
	} else if target, ok := goTypeOf(value); ok {
		underlying := gotypes.Unalias(target).Underlying()
		if pointer, ok := underlying.(*gotypes.Pointer); ok {
			underlying = gotypes.Unalias(pointer.Elem()).Underlying()
		}
		if array, ok := underlying.(*gotypes.Array); ok {
			length = array.Len()
		}
	}
	if length < 0 || !arrayLengthOperandUnevaluated(call.Arguments[0]) {
		return
	}
	if c.constantValues == nil {
		c.constantValues = map[ast.Expression]gotypes.TypeAndValue{}
	}
	c.constantValues[call] = gotypes.TypeAndValue{Type: gotypes.Typ[gotypes.Int], Value: constant.MakeInt64(length)}
	call.GoConstant = true
}

// Follow expression syntax, not runtime purity: even a side-effect-free call
// prevents constant len/cap. Conversions are not calls. Function literal bodies
// are not evaluated; checked constant calls may themselves hide unevaluated
// operands. Source operations lowered to runtime helpers stay nonconstant.
func arrayLengthOperandUnevaluated(expression ast.Expression) bool {
	if slot := ast.ReferenceReadSlot(expression); slot != nil && *slot != nil {
		return false
	}
	switch expr := expression.(type) {
	case nil, *ast.IdentifierExpr, *ast.LiteralExpr, *ast.ArrowExpr:
		return true
	case *ast.UnaryExpr:
		return expr.Operator != "<-" && expr.Operator != ast.NonNullOperator && arrayLengthOperandUnevaluated(expr.Operand)
	case *ast.BinaryExpr:
		return expr.Operator != "??" && arrayLengthOperandUnevaluated(expr.Left) && arrayLengthOperandUnevaluated(expr.Right)
	case *ast.MemberExpr:
		return !expr.Property && arrayLengthOperandUnevaluated(expr.Object)
	case *ast.IndexExpr:
		if member := expr.InstantiatedGenericMethod(); member != nil {
			return member.MethodExpressionReceiver != nil && expr.FunctionBoundary == nil
		}
		return arrayLengthOperandUnevaluated(expr.Object) && arrayLengthOperandUnevaluated(expr.Index)
	case *ast.SliceExpr:
		return !expr.InitializedOnly && !expr.UTF8 && arrayLengthOperandUnevaluated(expr.Object) && arrayLengthOperandUnevaluated(expr.Low) && arrayLengthOperandUnevaluated(expr.High) && arrayLengthOperandUnevaluated(expr.Max)
	case *ast.GoTypeAssertionExpr:
		return !expr.ClassDowncast && !expr.NonNull && arrayLengthOperandUnevaluated(expr.Value)
	case *ast.CallExpr:
		if expr.NonNullConversion {
			return false
		}
		if expr.GoConstant {
			// Only nested constant len/cap reset Go's enclosing call scan.
			// Layout arguments (even through constant conversions/min/max)
			// can contain calls/receives that still make outer len nonconstant.
			if expr.Builtin != ast.LenCall && expr.Builtin != ast.CapCall {
				for _, argument := range expr.Arguments {
					if !arrayLengthOperandUnevaluated(argument) {
						return false
					}
				}
			}
			return true
		}
		if !expr.Conversion && expr.Builtin != ast.CopyArrayCall && expr.Builtin != ast.ViewArrayCall {
			return false
		}
		for _, argument := range expr.Arguments {
			if !arrayLengthOperandUnevaluated(argument) {
				return false
			}
		}
		return true
	case *ast.ArrayLiteralExpr:
		for _, element := range expr.Elements {
			if !arrayLengthOperandUnevaluated(element) {
				return false
			}
		}
		return true
	case *ast.ObjectLiteralExpr:
		return arrayLengthFieldsUnevaluated(expr.Fields)
	case *ast.GoCompositeLiteralExpr:
		return arrayLengthFieldsUnevaluated(expr.Fields)
	default:
		return false
	}
}

func arrayLengthFieldsUnevaluated(fields []ast.ObjectField) bool {
	for _, field := range fields {
		if !arrayLengthOperandUnevaluated(field.Key) || !arrayLengthOperandUnevaluated(field.Value) {
			return false
		}
	}
	return true
}
