package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// For a receiving function func(A, F, B) R and a callback of type F,
// turn the usual callback binder into a partial application:
//
//	bind(fn, a, proof, receiver) -> func(b B) R { return fn(a, callback, b) }
//
// The generic witness supplies A, F, B and R even when none can be named by
// the caller. Later callbacks can bind another prefix of the remaining call.
func bindCallbackPrefix(helper *goast.FuncDecl, witness *goast.FuncType, context ast.CallbackBinding) {
	callee := goast.NewIdent(callbackCalleeName)
	first := helper.Type.Params.List[0]
	first.Names = []*goast.Ident{callee}
	params := []*goast.Field{first}
	call := &goast.CallExpr{Fun: callee}
	tail := &goast.FuncType{Params: &goast.FieldList{}, Results: witness.Results}
	callback := helper.Body.List[0].(*goast.ReturnStmt).Results[0]
	for i, slot := range witness.Params.List {
		name := goast.NewIdent(fmt.Sprintf("__kinmokuseiArg%d", i))
		field := &goast.Field{Names: []*goast.Ident{name}, Type: slot.Type}
		switch {
		case i < context.Index:
			params = append(params, field)
			call.Args = append(call.Args, name)
		case i == context.Index:
			variadic, ok := slot.Type.(*goast.Ellipsis)
			if !ok {
				call.Args = append(call.Args, callback)
				continue
			}
			// Earlier variadic arguments and this callback form the fixed
			// prefix of the slice. Keep accepting more callbacks in the tail.
			fixed := &goast.CompositeLit{Type: &goast.ArrayType{Elt: variadic.Elt}}
			for j := i; j < context.Consumed-1; j++ {
				value := goast.NewIdent(fmt.Sprintf("__kinmokuseiFixed%d", j))
				params = append(params, &goast.Field{Names: []*goast.Ident{value}, Type: variadic.Elt})
				fixed.Elts = append(fixed.Elts, value)
			}
			fixed.Elts = append(fixed.Elts, callback)
			joined := &goast.CallExpr{Fun: goast.NewIdent("append"), Args: []goast.Expr{fixed, name}, Ellipsis: token.Pos(1)}
			call.Args = append(call.Args, joined)
			tail.Params.List = append(tail.Params.List, field)
		default:
			tail.Params.List = append(tail.Params.List, field)
			call.Args = append(call.Args, name)
		}
	}
	if context.Variadic {
		call.Ellipsis = token.Pos(1)
	}
	helper.Type.Params = &goast.FieldList{List: append(params, helper.Type.Params.List[1:]...)}
	helper.Type.Results = &goast.FieldList{List: []*goast.Field{{Type: tail}}}
	value := &goast.FuncLit{Type: tail, Body: nativeForwardBody(tail, call)}
	helper.Body = &goast.BlockStmt{List: []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{value}}}}
}
