package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

const (
	optionalGoMethodValue   = "__kinmokuseiOptionalGoMethod"
	optionalGoMethodChecked = "__kinmokuseiOptionalGoMethodChecked"
)

func generateInferredOptionalGoMethod(expr *ast.OptionalChainExpr, object goast.Expr) (goast.Expr, error) {
	member := expr.Value.(*ast.CallExpr).Callee.(*ast.MemberExpr)
	method := &goast.SelectorExpr{
		X:   &goast.ParenExpr{X: goType(*expr.GoMethodReceiver)},
		Sel: goast.NewIdent(member.ResolvedName),
	}
	helperName := optionalGoMethodValue
	if expr.Checked {
		helperName = optionalGoMethodChecked
	}
	if expr.GoMethodParameters > 0 {
		helperName = fmt.Sprintf("%sWithArgs%d", helperName, expr.GoMethodParameters)
		invoke, err := optionalGoMethodInvocation(expr)
		if err != nil {
			return nil, err
		}
		helper := inferredGoFunction(helperName, func(name string) string {
			return inferredOptionalGoMethodSource(name, expr.GoMethodParameters, expr.Checked)
		})
		return &goast.CallExpr{Fun: helper, Args: []goast.Expr{object, method, invoke}}, nil
	}
	// Compare at the receiver's static type so interface dispatch preserves
	// typed nils. Use the reserved int type for the predicate result because
	// a source declaration can shadow Go's bool in this scope.
	receiver := &goast.Field{Names: []*goast.Ident{goast.NewIdent("receiver")}, Type: goType(*expr.GoMethodReceiver)}
	isNil := &goast.BinaryExpr{X: goast.NewIdent("receiver"), Op: token.EQL, Y: goast.NewIdent("nil")}
	present := &goast.FuncLit{
		Type: &goast.FuncType{
			Params:  &goast.FieldList{List: []*goast.Field{receiver}},
			Results: &goast.FieldList{List: []*goast.Field{{Type: goast.NewIdent("int")}}},
		},
		Body: &goast.BlockStmt{List: []goast.Stmt{
			&goast.IfStmt{Cond: isNil, Body: &goast.BlockStmt{List: []goast.Stmt{
				&goast.ReturnStmt{Results: []goast.Expr{&goast.BasicLit{Kind: token.INT, Value: "0"}}},
			}}},
			&goast.ReturnStmt{Results: []goast.Expr{&goast.BasicLit{Kind: token.INT, Value: "1"}}},
		}},
	}
	helper := inferredGoFunction(helperName, func(name string) string {
		return inferredOptionalGoMethodSource(name, 0, expr.Checked)
	})
	return &goast.CallExpr{Fun: helper, Args: []goast.Expr{object, method, present}}, nil
}

// The actual bound call stays in the callback. In particular, selecting a
// promoted or value method must still happen before argument evaluation.
func optionalGoMethodInvocation(expr *ast.OptionalChainExpr) (*goast.FuncLit, error) {
	value, err := generateExpression(expr.Value)
	if err != nil {
		return nil, err
	}
	receiverType := goType(*expr.GoMethodReceiver)
	used := map[string]bool{}
	reserve := func(node goast.Node) bool {
		if name, ok := node.(*goast.Ident); ok {
			used[name.Name] = true
		}
		return true
	}
	goast.Inspect(value, reserve)
	goast.Inspect(receiverType, reserve)
	name := "__kinmokuseiOptionalReceiver"
	for used[name] {
		name += "_"
	}
	goast.Inspect(value, func(node goast.Node) bool {
		if id, ok := node.(*goast.Ident); ok && id.Name == expr.Receiver.Marker {
			id.Name = name
		}
		return true
	})
	box := inferredGoFunction("__kinmokuseiOptionalGoBox", func(name string) string {
		return fmt.Sprintf("func %s[R any](value R) interface{} { return [1]R{value} }\n", name)
	})
	return &goast.FuncLit{
		Type: &goast.FuncType{
			Params:  &goast.FieldList{List: []*goast.Field{{Names: []*goast.Ident{goast.NewIdent(name)}, Type: receiverType}}},
			Results: &goast.FieldList{List: []*goast.Field{{Type: &goast.InterfaceType{Methods: &goast.FieldList{}}}}},
		},
		Body: &goast.BlockStmt{List: []goast.Stmt{
			&goast.IfStmt{
				Cond: &goast.BinaryExpr{X: goast.NewIdent(name), Op: token.EQL, Y: goast.NewIdent("nil")},
				Body: &goast.BlockStmt{List: []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{goast.NewIdent("nil")}}}},
			},
			&goast.ReturnStmt{Results: []goast.Expr{&goast.CallExpr{Fun: box, Args: []goast.Expr{value}}}},
		}},
	}, nil
}

func inferredOptionalGoMethodSource(name string, parameters int, checked bool) string {
	output, absent, present := "R", "zero", ""
	if checked {
		output, absent, present = "(R, bool)", "zero, false", ", true"
	}
	if parameters == 0 {
		return fmt.Sprintf(`func %s[T, R any](receiver T, method func(T) R, present func(T) int) %s {
	if present(receiver) == 0 { var zero R; return %s }
	return method(receiver)%s
}
`, name, output, absent, present)
	}
	types, _, _ := goCallParameters(parameters+1, false)
	// A non-nil one-element box preserves the exact result type even when
	// the method returns a nil Go interface. Only a skipped call yields nil.
	return fmt.Sprintf(`func %s[%s, R any](receiver P0, _ func(%s) R, invoke func(P0) interface{}) %s {
	result := invoke(receiver)
	if result == nil { var zero R; return %s }
	return result.([1]R)[0]%s
}
`, name, strings.Join(types, ","), strings.Join(types, ","), output, absent, present)
}
