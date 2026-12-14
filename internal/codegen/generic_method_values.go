package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"
	"strconv"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func generateGenericMethodReceiver(member *ast.MemberExpr) (goast.Expr, error) {
	if member.GenericReceiverSuperBase != "" {
		receiver := &goast.UnaryExpr{
			Op: token.AND,
			X:  &goast.SelectorExpr{X: goast.NewIdent("this"), Sel: goast.NewIdent(member.GenericReceiverSuperBase)},
		}
		return upcastGenericMethodReceiver(member, receiver), nil
	}
	receiver, err := generateExpression(member.Object)
	if err != nil {
		return nil, err
	}
	return projectGenericMethodReceiver(member, receiver), nil
}

func projectGenericMethodReceiver(member *ast.MemberExpr, receiver goast.Expr) goast.Expr {
	receiver = embeddedReceiver(receiver, member.EmbeddedPath)
	if member.GenericReceiverAddress {
		receiver = &goast.UnaryExpr{Op: token.AND, X: receiver}
	}
	if member.ReceiverContractDereference {
		receiver = &goast.StarExpr{X: receiver}
	}
	return upcastGenericMethodReceiver(member, receiver)
}

func upcastGenericMethodReceiver(member *ast.MemberExpr, receiver goast.Expr) goast.Expr {
	if member.GenericReceiverUpcast != "" {
		receiver = &goast.CallExpr{
			Fun:  indexedGoType(goast.NewIdent(member.GenericReceiverUpcast), member.GenericReceiverTypeArguments),
			Args: []goast.Expr{receiver},
		}
	}
	return receiver
}

func generateInstantiatedValue(expr *ast.IndexExpr, callee goast.Expr, prefix ...goast.Expr) (goast.Expr, error) {
	typeArguments := expr.TypeArguments
	if len(expr.ResolvedTypeArguments) != 0 {
		typeArguments = expr.ResolvedTypeArguments
	}
	var value goast.Expr
	proofs := nativeContractExpressions(expr.NativeContractArguments)
	if member := expr.InstantiatedGenericMethod(); member != nil || expr.CallbackBinding != nil {
		if member != nil && member.MethodExpressionReceiver != nil && expr.CallbackBinding == nil {
			value := genericMethodExpression(member, expr.ResolvedType, typeArguments, proofs)
			return generateFunctionValueBoundary(expr.ResolvedType, expr.FunctionBoundary, expr.Span, value)
		}
		args := proofs
		var binder string
		if context := expr.CallbackBinding; context != nil {
			if callee == nil {
				return nil, fmt.Errorf("contextual callback binding requires a receiving Go function")
			}
			binder = callbackBinderName(*context)
			args = append(append([]goast.Expr{callee}, prefix...), args...)
		} else {
			binder = nativeBindingName(goName(member.ResolvedName))
		}
		// Functions and static methods need only type contracts. Bound methods
		// capture the receiver here, before any subsequent argument runs.
		if member != nil {
			args = append(args, nativeContractExpressions(member.ReceiverContractArguments)...)
			if member.MethodExpressionReceiver == nil {
				receiver, err := generateGenericMethodReceiver(member)
				if err != nil {
					return nil, err
				}
				args = append(args, receiver)
			} else if expr.CallbackBinding.Receiver == ast.CallbackProjectedReceiver {
				args = append(args, callbackReceiverProjection(member))
			}
		}
		value = &goast.CallExpr{Fun: indexedGoType(goast.NewIdent(binder), typeArguments), Args: args}
	} else {
		object, err := generateExpression(expr.Object)
		if err != nil {
			return nil, err
		}
		if expr.InferredNativeCallback != 0 {
			name, ok := object.(*goast.Ident)
			if !ok {
				return nil, fmt.Errorf("context-inferred native callback is not a function declaration")
			}
			value = indexedGoType(goast.NewIdent(nativeCallbackName(name.Name, expr.InferredNativeCallback)), typeArguments)
		} else if len(proofs) != 0 {
			if name, ok := object.(*goast.Ident); ok {
				name.Name = nativeBindingName(name.Name)
			}
			value = &goast.CallExpr{Fun: indexedGoType(object, typeArguments), Args: proofs}
		} else {
			value = indexedGoType(object, typeArguments)
		}
	}
	return generateFunctionValueBoundary(expr.ResolvedType, expr.FunctionBoundary, expr.Span, value)
}

// Project on invocation so pointer dereferences and value copies observe
// the receiver passed by Go, even if the callback is stored for later.
func callbackReceiverProjection(member *ast.MemberExpr) *goast.FuncLit {
	receiver := goast.NewIdent("__kinmokuseiReceiver")
	return &goast.FuncLit{
		Type: &goast.FuncType{
			Params:  &goast.FieldList{List: []*goast.Field{{Names: []*goast.Ident{receiver}, Type: goType(*member.MethodExpressionReceiver)}}},
			Results: &goast.FieldList{List: []*goast.Field{{Type: goType(*member.MethodExpressionTarget)}}},
		},
		Body: &goast.BlockStmt{List: []goast.Stmt{
			&goast.ReturnStmt{Results: []goast.Expr{projectGenericMethodReceiver(member, receiver)}},
		}},
	}
}

func genericMethodExpression(member *ast.MemberExpr, signature ast.TypeRef, typeArguments []ast.TypeRef, proofs []goast.Expr) goast.Expr {
	functionType := goType(signature).(*goast.FuncType)
	arguments := append(proofs, nativeContractExpressions(member.ReceiverContractArguments)...)
	for index, field := range functionType.Params.List {
		parameter := goast.NewIdent("__kinmokuseiArgument" + strconv.Itoa(index))
		field.Names = []*goast.Ident{parameter}
		var argument goast.Expr = parameter
		if index == 0 {
			argument = projectGenericMethodReceiver(member, parameter)
		}
		arguments = append(arguments, argument)
	}
	name := goast.NewIdent(nativeImplementationName(goName(member.ResolvedName)))
	call := &goast.CallExpr{Fun: indexedGoType(name, typeArguments), Args: arguments}
	if _, variadic := functionType.Params.List[len(functionType.Params.List)-1].Type.(*goast.Ellipsis); variadic {
		call.Ellipsis = token.Pos(1)
	}
	var invoke goast.Stmt = &goast.ExprStmt{X: call}
	if functionType.Results != nil && len(functionType.Results.List) > 0 {
		invoke = &goast.ReturnStmt{Results: []goast.Expr{call}}
	}
	return &goast.FuncLit{Type: functionType, Body: &goast.BlockStmt{List: []goast.Stmt{invoke}}}
}
