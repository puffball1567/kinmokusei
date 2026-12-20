package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"
	"sort"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func callbackBinderName(context ast.CallbackBinding) string {
	if context.Consumed > 0 {
		return fmt.Sprintf("__kinmokuseiBindPrefix_%d_%d_%d_%d_%t_%d_%s", context.Consumed, context.Parameters, context.Results, context.Index, context.Variadic, context.Receiver, goName(context.Target))
	}
	return fmt.Sprintf("__kinmokuseiBindCallback_%d_%d_%d_%t_%d_%s", context.Parameters, context.Results, context.Index, context.Variadic, context.Receiver, goName(context.Target))
}

// A callback needs its type arguments before it can capture a receiver or
// the enclosing function's runtime contracts.
// Give the binder an unused argument of the receiving Go function's shape.
// For example, Accept(bind(Accept, proof, k)) can infer T from
// bind[T any, F ~func(T) T, R any](_ func(F) R, proof string, k *Keeper).
// The ~ also admits named callbacks, including unexported ones.
func addCallbackBinders(file *goast.File, contexts map[ast.CallbackBinding]bool) error {
	if len(contexts) == 0 {
		return nil
	}
	binders := make(map[string]*goast.FuncDecl)
	for _, decl := range file.Decls {
		if fn, ok := decl.(*goast.FuncDecl); ok && fn.Recv == nil {
			binders[fn.Name.Name] = fn
		}
	}
	var helpers []*goast.FuncDecl
	for context := range contexts {
		target := goName(context.Target)
		binder := binders[nativeBindingName(target)]
		if binder == nil {
			return fmt.Errorf("missing binder for generic declaration %s", context.Target)
		}
		switch context.Receiver {
		case ast.CallbackExplicitReceiver, ast.CallbackIndirectReceiver, ast.CallbackProjectedReceiver:
			// The ordinary binder captures the receiver after its contracts.
			// Rebuild it from the full method signature without that capture.
			wrapper := binders[target]
			params := binder.Type.Params.List
			if wrapper == nil || len(params) == 0 {
				return fmt.Errorf("missing generic method signature for %s", target)
			}
			binder = nativeBinder(target, wrapper.Type, params[:len(params)-1], context.Receiver)
		}
		signature := *binder.Type
		parameters := append([]*goast.Field(nil), signature.TypeParams.List...)
		witness := &goast.FuncType{Params: &goast.FieldList{}}
		if context.Results > 0 {
			witness.Results = &goast.FieldList{}
		}
		for i := 0; i < context.Parameters+context.Results; i++ {
			name := goast.NewIdent(fmt.Sprintf("__kinmokuseiSlot%d", i))
			var constraint goast.Expr = goast.NewIdent("any")
			if i == context.Index {
				constraint = &goast.UnaryExpr{Op: token.TILDE, X: signature.Results.List[0].Type}
			}
			parameters = append(parameters, &goast.Field{Names: []*goast.Ident{name}, Type: constraint})
			field := &goast.Field{Type: name}
			if i < context.Parameters {
				if context.Variadic && i == context.Parameters-1 {
					field.Type = &goast.Ellipsis{Elt: name}
				}
				witness.Params.List = append(witness.Params.List, field)
			} else {
				witness.Results.List = append(witness.Results.List, field)
			}
		}
		signature.TypeParams = &goast.FieldList{List: parameters}
		extra := &goast.Field{Names: []*goast.Ident{goast.NewIdent("_")}, Type: witness}
		signature.Params = &goast.FieldList{List: append([]*goast.Field{extra}, signature.Params.List...)}
		helper := &goast.FuncDecl{Name: goast.NewIdent(callbackBinderName(context)), Type: &signature, Body: binder.Body}
		if context.Consumed > 0 {
			bindCallbackPrefix(helper, witness, context)
		}
		helpers = append(helpers, helper)
	}
	sort.Slice(helpers, func(i, j int) bool {
		return helpers[i].Name.Name < helpers[j].Name.Name
	})
	for _, helper := range helpers {
		file.Decls = append(file.Decls, helper)
	}
	return nil
}

const callbackCalleeName = "__kinmokuseiCallbackCallee"

// The binder uses the same value as the invocation. Capture before the first
// argument, since a receiver expression can itself reassign the callee.
func saveCallbackCallee(call *goast.CallExpr) goast.Stmt {
	original := call.Fun
	call.Fun = goast.NewIdent(callbackCalleeName)
	return &goast.AssignStmt{Lhs: []goast.Expr{goast.NewIdent(callbackCalleeName)}, Tok: token.DEFINE, Rhs: []goast.Expr{original}}
}

// A normal expression needs a local scope. For go, defer and Task the
// surrounding capture code saves the callee before scheduling the call.
func scopedCallbackCall(call *goast.CallExpr, result ast.TypeRef) goast.Expr {
	results := functionResults(result)
	var invoke goast.Stmt = &goast.ExprStmt{X: call}
	if results != nil {
		invoke = &goast.ReturnStmt{Results: []goast.Expr{call}}
	}
	return &goast.CallExpr{Fun: &goast.FuncLit{
		Type: &goast.FuncType{Params: &goast.FieldList{}, Results: results},
		Body: &goast.BlockStmt{List: []goast.Stmt{saveCallbackCallee(call), invoke}},
	}}
}
