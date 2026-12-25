package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"
	"sort"
	"strconv"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

const evaluationValueName = "__kinmokuseiEvalValue"
const initializedPointerName = "__kinmokuseiNewValue"
const inferredSliceStartName = "__kinmokuseiSliceStart"
const inferredFixedArrayPrefix = "__kinmokuseiArrayStart_"

// Infer the slice from its first element. The Go append built-in gives the
// remaining elements that same assignment context. Preallocate the final
// capacity so this has the same length and capacity as a slice literal.
func inferredGoSliceLiteral(elements []goast.Expr) goast.Expr {
	first := &goast.CallExpr{
		Fun: goast.NewIdent(inferredSliceStartName),
		Args: []goast.Expr{
			elements[0], &goast.BasicLit{Kind: token.INT, Value: strconv.Itoa(len(elements))},
		},
	}
	if len(elements) == 1 {
		return first
	}
	elements[0] = first
	return &goast.CallExpr{Fun: goast.NewIdent("append"), Args: elements}
}

// Bind the first typed value before the remaining elements receive their
// assignment context. The helper returns the ordinary unnamed Go array type.
func inferredGoFixedArrayLiteral(elements []goast.Expr) goast.Expr {
	start := &goast.CallExpr{
		Fun:  goast.NewIdent(inferredFixedArrayPrefix + strconv.Itoa(len(elements))),
		Args: elements[:1],
	}
	return &goast.CallExpr{Fun: start, Args: elements[1:]}
}

func evaluatedValue(value goast.Expr) goast.Expr {
	return &goast.CallExpr{Fun: goast.NewIdent(evaluationValueName), Args: []goast.Expr{value}}
}

// A snapshot defaults an untyped boolean to bool. Restore its context
// without naming the destination type, which may be private to a Go package.
func untypedBooleanValue(value goast.Expr) goast.Expr {
	return &goast.BinaryExpr{X: value, Op: token.EQL, Y: goast.NewIdent("true")}
}

func hasUntypedBooleanResult(expression ast.Expression) bool {
	switch expr := expression.(type) {
	case *ast.BinaryExpr:
		return expr.UntypedBoolean
	case *ast.UnaryExpr:
		return expr.UntypedBoolean
	}
	return false
}

// A generic Go function declaration is immutable. Leave it in the receiving
// call when its instantiation needs that call's type context.
func usesGoCallbackContext(expression ast.Expression) bool {
	value, ok := expression.(*ast.IndexExpr)
	return ok && value.InferGoTypeArguments && value.CallbackBinding == nil
}

// A Go call boundary fixes an earlier value before subsequent calls/receives.
// Generic inference retains private/anonymous Go types without naming them.
func snapshotOrderedValue(source ast.Expression, value goast.Expr) goast.Expr {
	if source == nil || isGoConstant(source) {
		return value
	}
	if literal, ok := source.(*ast.LiteralExpr); ok && (literal.Kind == ast.NilLiteral || literal.Kind == ast.NullLiteral) {
		return value
	}
	// Real calls already finish before later calls in Go. Avoid an extra
	// boundary around their completed, typed results.
	if call, ok := source.(*ast.CallExpr); ok && call.Builtin == ast.NotBuiltinCall && !call.Conversion {
		return value
	}
	if _, ok := source.(*ast.NewExpr); ok {
		return value
	}
	if usesGoCallbackContext(source) {
		return value
	}
	if hasUntypedBooleanResult(source) {
		return untypedBooleanValue(evaluatedValue(value))
	}
	if hasContextualShift(source) {
		switch source := source.(type) {
		case *ast.BinaryExpr:
			binary := value.(*goast.BinaryExpr)
			binary.X = snapshotOrderedValue(source.Left, binary.X)
			binary.Y = snapshotOrderedValue(source.Right, binary.Y)
			if (source.Operator == "<<" || source.Operator == ">>") && !isGoConstant(source.Right) {
				binary.Y = &goast.CallExpr{Fun: goast.NewIdent("__kinmokuseiEvalShiftCount"), Args: []goast.Expr{binary.Y}}
			}
		case *ast.UnaryExpr:
			unary := value.(*goast.UnaryExpr)
			unary.X = snapshotOrderedValue(source.Operand, unary.X)
		case *ast.CallExpr:
			call := value.(*goast.CallExpr)
			for i, argument := range source.Arguments {
				call.Args[i] = snapshotOrderedValue(argument, call.Args[i])
			}
		}
		return value
	}
	return evaluatedValue(value)
}

// Runtime shifts of constants inherit their type from the containing call or
// operator. Snapshot their mutable operands rather than defaulting the result
// to int in an unconstrained generic call.
func hasContextualShift(expression ast.Expression) bool {
	if isGoConstant(expression) {
		return false
	}
	switch expr := expression.(type) {
	case *ast.BinaryExpr:
		if expr.Operator == "??" {
			return false
		}
		return (expr.Operator == "<<" || expr.Operator == ">>") && isGoConstant(expr.Left) || hasContextualShift(expr.Left) || hasContextualShift(expr.Right)
	case *ast.UnaryExpr:
		return expr.Operator != "&" && expr.Operator != "*" && expr.Operator != ast.NonNullOperator && hasContextualShift(expr.Operand)
	case *ast.CallExpr:
		if expr.Builtin == ast.MinCall || expr.Builtin == ast.MaxCall || expr.Builtin == ast.ComplexCall || expr.Builtin == ast.RealCall || expr.Builtin == ast.ImagCall {
			for _, argument := range expr.Arguments {
				if hasContextualShift(argument) {
					return true
				}
			}
		}
	}
	return false
}

func evaluationMayHaveEffects(expression ast.Expression) bool {
	if slot := ast.ReferenceReadSlot(expression); slot != nil && *slot != nil {
		return true
	}
	switch expr := expression.(type) {
	case *ast.ArrowExpr, *ast.IdentifierExpr, *ast.LiteralExpr, *ast.RegexExpr, nil:
		return false
	case *ast.CallExpr:
		if expr.NonNullConversion {
			return true
		}
		if isGoConstant(expr) {
			return false
		}
		if expr.Conversion || expr.Builtin == ast.CopyArrayCall || expr.Builtin == ast.ViewArrayCall {
			return expressionListMayHaveEffects(expr.Arguments)
		}
		if expr.Builtin == ast.LenCall || expr.Builtin == ast.CapCall {
			return expressionListMayHaveEffects(expr.Arguments)
		}
		return true
	case *ast.MatchExpr, *ast.OptionalChainExpr, *ast.NewExpr, *ast.TaskStartExpr, *ast.AwaitExpr, *ast.PropagateExpr, *ast.GoTypeAssertionExpr:
		return true
	case *ast.UnaryExpr:
		return expr.Operator == "<-" || expr.Operator == ast.NonNullOperator || evaluationMayHaveEffects(expr.Operand)
	case *ast.BinaryExpr:
		if expr.Operator == "??" {
			return true
		}
		return evaluationMayHaveEffects(expr.Left) || evaluationMayHaveEffects(expr.Right)
	case *ast.MemberExpr:
		return expr.Property || evaluationMayHaveEffects(expr.Object)
	case *ast.IndexExpr:
		if member := expr.InstantiatedGenericMethod(); member != nil {
			return member.MethodExpressionReceiver == nil
		}
		return evaluationMayHaveEffects(expr.Object) || evaluationMayHaveEffects(expr.Index)
	case *ast.SliceExpr:
		return evaluationMayHaveEffects(expr.Object) || evaluationMayHaveEffects(expr.Low) || evaluationMayHaveEffects(expr.High) || evaluationMayHaveEffects(expr.Max)
	case *ast.ArrayLiteralExpr:
		for _, value := range expr.Elements {
			if evaluationMayHaveEffects(value) {
				return true
			}
		}
	case *ast.ObjectLiteralExpr:
		for _, field := range expr.Fields {
			if evaluationMayHaveEffects(field.Key) || evaluationMayHaveEffects(field.Value) {
				return true
			}
		}
	case *ast.GoCompositeLiteralExpr:
		for _, field := range expr.Fields {
			if evaluationMayHaveEffects(field.Key) || evaluationMayHaveEffects(field.Value) {
				return true
			}
		}
	case *ast.ClassUpcastExpr:
		return evaluationMayHaveEffects(expr.Value)
	}
	return false
}

func orderExpressionList(source []ast.Expression, values []goast.Expr) {
	later := false
	for i := len(source) - 1; i >= 0; i-- {
		if later {
			values[i] = snapshotOrderedValue(source[i], values[i])
		}
		later = later || evaluationMayHaveEffects(source[i])
	}
}

func expressionListMayHaveEffects(expressions []ast.Expression) bool {
	for _, expression := range expressions {
		if evaluationMayHaveEffects(expression) {
			return true
		}
	}
	return false
}

func orderFieldValues(source []ast.ObjectField, values []goast.Expr) {
	later := false
	for i := len(source) - 1; i >= 0; i-- {
		field := values[i].(*goast.KeyValueExpr)
		if later {
			field.Value = snapshotOrderedValue(source[i].Value, field.Value)
		}
		later = later || evaluationMayHaveEffects(source[i].Value)
		// A computed map key precedes its own value as well as later
		// entries. Preserve a plain read before either can change it.
		if key := source[i].Key; key != nil {
			if later {
				field.Key = snapshotOrderedValue(key, field.Key)
			}
			later = later || evaluationMayHaveEffects(key)
		}
	}
}

func evaluationRuntimeDeclarations(file *goast.File) ([]goast.Decl, error) {
	needed := false
	needsPointer := false
	needsSlice := false
	needsCopyLiteral := false
	needsMapLiteral := false
	var fixedLengths []int
	seenFixedLengths := map[int]bool{}
	goast.Inspect(file, func(node goast.Node) bool {
		name, ok := node.(*goast.Ident)
		if !ok {
			return true
		}
		switch name.Name {
		case evaluationValueName, "__kinmokuseiEvalShiftCount", "__kinmokuseiEvalMapKey":
			needed = true
		case initializedPointerName:
			needsPointer = true
		case inferredSliceStartName:
			needsSlice = true
		case copySliceTargetName:
			needsCopyLiteral = true
		case inferredMapStartName:
			needsMapLiteral = true
		default:
			if suffix, found := strings.CutPrefix(name.Name, inferredFixedArrayPrefix); found {
				if length, err := strconv.Atoi(suffix); err == nil && length > 0 && !seenFixedLengths[length] {
					seenFixedLengths[length] = true
					fixedLengths = append(fixedLengths, length)
				}
			}
		}
		return true
	})
	if !needed && !needsPointer && !needsSlice && !needsCopyLiteral && !needsMapLiteral && len(fixedLengths) == 0 {
		return nil, nil
	}
	source := "package p\n"
	if needsPointer {
		source += "func " + initializedPointerName + "[T any](value T)*T{return &value}\n"
	}
	if needsSlice {
		source += "func " + inferredSliceStartName + `[T any](first T, size int) []T {
	values := make([]T, 1, size)
	values[0] = first
	return values
}
`
	}
	if needsCopyLiteral {
		source += copySliceLiteralRuntime
	}
	if needsMapLiteral {
		source += inferredMapLiteralRuntime
	}
	sort.Ints(fixedLengths)
	for _, length := range fixedLengths {
		source += fmt.Sprintf(`func %s%d[T any](first T) func(...T) [%[2]d]T {
	return func(rest ...T) (result [%[2]d]T) {
		result[0] = first
		copy(result[1:], rest)
		return result
	}
}
`, inferredFixedArrayPrefix, length)
	}
	if needed {
		source += `
func __kinmokuseiEvalValue[T any](value T)T{return value}
func __kinmokuseiEvalMapKey[K comparable,V any](m map[K]V,key K)K{return key}
func __kinmokuseiEvalShiftCount[T interface{~int|~int8|~int16|~int32|~int64|~uint|~uint8|~uint16|~uint32|~uint64|~uintptr}](value T)T{_ = uint(1)<<value;return value}
`
	}
	return parseDeferSupport(source)
}

func generateOrderedAssignment(source *ast.AssignmentStmt, value goast.Expr) (goast.Stmt, error) {
	plain := source.Operator == "" || source.Operator == "="
	direct := !evaluationMayHaveEffects(source.Value)
	if plain {
		switch target := source.Target.(type) {
		case *ast.IdentifierExpr:
			direct = true
		case *ast.IndexExpr:
			// Generating an index as a read can take the base's address
			// before evaluating its index. A store captures the operands.
			direct = direct && !evaluationMayHaveEffects(target)
		case *ast.MemberExpr:
			direct = direct && (target.StoreReceiver == ast.NoFieldStoreReceiver || !evaluationMayHaveEffects(target.Object))
			if object, ok := target.Object.(*ast.IdentifierExpr); ok && (object.Name == "this" || target.Go && !target.GoField) {
				direct = true
			}
		}
	}
	if direct {
		target, err := generateExpression(source.Target)
		if err != nil {
			return nil, err
		}
		return &goast.AssignStmt{Lhs: []goast.Expr{target}, Tok: goAssignmentToken(source.Operator), Rhs: []goast.Expr{value}}, nil
	}
	body := &goast.BlockStmt{}
	capture := func(kind string, expression goast.Expr) *goast.Ident {
		name := goast.NewIdent(fmt.Sprintf("__kinmokuseiAssignment%s%d", kind, len(body.List)))
		body.List = append(body.List, &goast.AssignStmt{Lhs: []goast.Expr{name}, Tok: token.DEFINE, Rhs: []goast.Expr{expression}})
		return name
	}
	target, err := captureAssignmentTarget(source.Target, false, plain, nil, capture)
	if err != nil {
		return nil, err
	}
	if !plain {
		old := goast.NewIdent("__kinmokuseiAssignmentValue")
		body.List = append(body.List, &goast.AssignStmt{Lhs: []goast.Expr{old}, Tok: token.DEFINE, Rhs: []goast.Expr{target}})
		value = &goast.BinaryExpr{X: old, Op: goToken(source.Operator[:len(source.Operator)-1]), Y: value}
	}
	body.List = append(body.List, &goast.AssignStmt{Lhs: []goast.Expr{target}, Tok: token.ASSIGN, Rhs: []goast.Expr{value}})
	// A zero-result IIFE is also a valid for-post statement.
	return &goast.ExprStmt{X: &goast.CallExpr{Fun: &goast.FuncLit{Type: &goast.FuncType{Params: &goast.FieldList{}}, Body: body}}}, nil
}
