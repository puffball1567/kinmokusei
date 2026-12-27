package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"
	"path/filepath"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

const (
	optionalGoMethodValue   = "__kinmokuseiOptionalGoMethod"
	optionalGoMethodChecked = "__kinmokuseiOptionalGoMethodChecked"
	optionalGoMethodMarker  = ":"
)

func generateOptionalChain(expr *ast.OptionalChainExpr) (goast.Expr, error) {
	object, err := generateExpression(expr.Object)
	if err != nil {
		return nil, err
	}
	if expr.GoMethodReceiver != nil {
		return generateInferredOptionalGoMethod(expr, object), nil
	}
	value, err := generateExpression(expr.Value)
	if err != nil {
		return nil, err
	}
	if expr.Receiver == nil {
		return nil, fmt.Errorf("optional chain has no receiver")
	}
	resultType := goType(expr.ResultType)
	void := expr.ResultType.Name == "void"
	results := &goast.FieldList{}
	if !void {
		results.List = append(results.List, &goast.Field{Type: resultType})
	}
	if expr.Checked {
		results.List = append(results.List, &goast.Field{Type: goast.NewIdent("bool")})
	}
	used := map[string]bool{}
	reserve := func(node goast.Node) bool {
		if id, ok := node.(*goast.Ident); ok {
			used[id.Name] = true
		}
		return true
	}
	goast.Inspect(value, reserve)
	goast.Inspect(results, reserve)
	name := "__kinmokuseiOptionalReceiver"
	for used[name] {
		name += "_"
	}
	zero := "__kinmokuseiOptionalZero"
	for used[zero] {
		zero += "_"
	}
	goast.Inspect(value, func(node goast.Node) bool {
		if id, ok := node.(*goast.Ident); ok && id.Name == expr.Receiver.Marker {
			id.Name = name
		}
		return true
	})
	var absent, present []goast.Stmt
	if void {
		absent = []goast.Stmt{&goast.ReturnStmt{}}
		present = []goast.Stmt{&goast.ExprStmt{X: value}}
	} else if expr.Checked {
		absent = []goast.Stmt{
			&goast.DeclStmt{Decl: &goast.GenDecl{Tok: token.VAR, Specs: []goast.Spec{&goast.ValueSpec{Names: []*goast.Ident{goast.NewIdent(zero)}, Type: resultType}}}},
			&goast.ReturnStmt{Results: []goast.Expr{goast.NewIdent(zero), goast.NewIdent("false")}},
		}
		values := []goast.Expr{value}
		if !expr.ForwardChecked {
			values = append(values, goast.NewIdent("true"))
		}
		present = []goast.Stmt{&goast.ReturnStmt{Results: values}}
	} else {
		absent = []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{goast.NewIdent("nil")}}}
		present = []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{value}}}
	}
	body := &goast.BlockStmt{List: []goast.Stmt{
		&goast.AssignStmt{Lhs: []goast.Expr{goast.NewIdent(name)}, Tok: token.DEFINE, Rhs: []goast.Expr{object}},
		&goast.IfStmt{Cond: &goast.BinaryExpr{X: goast.NewIdent(name), Op: token.EQL, Y: goast.NewIdent("nil")}, Body: &goast.BlockStmt{List: absent}},
	}}
	body.List = append(body.List, present...)
	return &goast.CallExpr{Fun: &goast.FuncLit{Type: &goast.FuncType{Params: &goast.FieldList{}, Results: results}, Body: body}}, nil
}

func generateInferredOptionalGoMethod(expr *ast.OptionalChainExpr, object goast.Expr) goast.Expr {
	member := expr.Value.(*ast.CallExpr).Callee.(*ast.MemberExpr)
	method := &goast.SelectorExpr{
		X:   &goast.ParenExpr{X: goType(*expr.GoMethodReceiver)},
		Sel: goast.NewIdent(member.ResolvedName),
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
	helper := optionalGoMethodValue
	if expr.Checked {
		helper = optionalGoMethodChecked
	}
	return &goast.CallExpr{Fun: goast.NewIdent(optionalGoMethodMarker + helper), Args: []goast.Expr{object, method, present}}
}

func optionalGoMethodDeclarations(file *goast.File) ([]goast.Decl, error) {
	calls := map[string][]*goast.Ident{}
	goast.Inspect(file, func(node goast.Node) bool {
		if name, ok := node.(*goast.Ident); ok {
			switch name.Name {
			case optionalGoMethodMarker + optionalGoMethodValue, optionalGoMethodMarker + optionalGoMethodChecked:
				helper := name.Name[len(optionalGoMethodMarker):]
				calls[helper] = append(calls[helper], name)
			}
		}
		return true
	})
	if len(calls) == 0 {
		return nil, nil
	}
	used := map[string]bool{}
	goast.Inspect(file, func(node goast.Node) bool {
		if name, ok := node.(*goast.Ident); ok {
			used[name.Name] = true
		}
		return true
	})
	declarations, err := parseDeferSupport(`package p
func __kinmokuseiOptionalGoMethod[T, R any](receiver T, method func(T) R, present func(T) int) R {
	if present(receiver) == 0 { var zero R; return zero }
	return method(receiver)
}
func __kinmokuseiOptionalGoMethodChecked[T, R any](receiver T, method func(T) R, present func(T) int) (R, bool) {
	if present(receiver) == 0 { var zero R; return zero, false }
	return method(receiver), true
}
`)
	if err != nil {
		return nil, err
	}
	var needed []goast.Decl
	for _, declaration := range declarations {
		function := declaration.(*goast.FuncDecl)
		references := calls[function.Name.Name]
		if len(references) == 0 {
			continue
		}
		// A Go import alias can already occupy the preferred helper name.
		for used[function.Name.Name] {
			function.Name.Name += "_"
		}
		used[function.Name.Name] = true
		for _, reference := range references {
			reference.Name = function.Name.Name
		}
		needed = append(needed, function)
	}
	return needed, nil
}

func generateOptionalAssertion(expr *ast.UnaryExpr, operand goast.Expr) goast.Expr {
	value, present := goast.NewIdent("value"), goast.NewIdent("present")
	location := expr.AssertionSpan
	message := fmt.Sprintf("non-null assertion failed at %s:%d:%d", filepath.Base(location.Path), location.Start.Line, location.Start.Column)
	return &goast.CallExpr{Fun: &goast.FuncLit{
		Type: &goast.FuncType{Params: &goast.FieldList{List: []*goast.Field{
			{Names: []*goast.Ident{value}, Type: goType(expr.AssertionType)},
			{Names: []*goast.Ident{present}, Type: goast.NewIdent("bool")},
		}}, Results: &goast.FieldList{List: []*goast.Field{{Type: goType(expr.AssertionType)}}}},
		Body: &goast.BlockStmt{List: []goast.Stmt{
			&goast.IfStmt{Cond: &goast.UnaryExpr{Op: token.NOT, X: present}, Body: &goast.BlockStmt{List: []goast.Stmt{
				&goast.ExprStmt{X: &goast.CallExpr{Fun: goast.NewIdent("panic"), Args: []goast.Expr{stringLiteral(message)}}},
			}}},
			&goast.ReturnStmt{Results: []goast.Expr{value}},
		}},
	}, Args: []goast.Expr{operand}}
}
