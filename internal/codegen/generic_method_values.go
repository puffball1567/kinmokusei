package codegen

import (
	goast "go/ast"
	"go/token"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func generateGenericMethodReceiver(member *ast.MemberExpr) (goast.Expr, error) {
	var receiver goast.Expr
	if member.GenericReceiverSuperBase != "" {
		receiver = &goast.UnaryExpr{
			Op: token.AND,
			X:  &goast.SelectorExpr{X: goast.NewIdent("this"), Sel: goast.NewIdent(member.GenericReceiverSuperBase)},
		}
	} else {
		value, err := generateExpression(member.Object)
		if err != nil {
			return nil, err
		}
		receiver = embeddedReceiver(value, member.EmbeddedPath)
		if member.GenericReceiverAddress {
			receiver = &goast.UnaryExpr{Op: token.AND, X: receiver}
		}
		if member.ReceiverContractDereference {
			receiver = &goast.StarExpr{X: receiver}
		}
	}
	if member.GenericReceiverUpcast != "" {
		receiver = &goast.CallExpr{
			Fun:  indexedGoType(goast.NewIdent(member.GenericReceiverUpcast), member.GenericReceiverTypeArguments),
			Args: []goast.Expr{receiver},
		}
	}
	return receiver, nil
}

func generateInstantiatedValue(expr *ast.IndexExpr) (goast.Expr, error) {
	typeArguments := expr.TypeArguments
	if len(expr.ResolvedTypeArguments) != 0 {
		typeArguments = expr.ResolvedTypeArguments
	}
	var value goast.Expr
	proofs := nativeContractExpressions(expr.NativeContractArguments)
	if member := expr.BoundGenericMethod(); member != nil {
		receiver, err := generateGenericMethodReceiver(member)
		if err != nil {
			return nil, err
		}
		proofs = append(proofs, nativeContractExpressions(member.ReceiverContractArguments)...)
		binder := goast.NewIdent(nativeBindingName(goName(member.ResolvedName)))
		// The binder receives the value or pointer now. Its returned function
		// uses that receiver on every invocation.
		value = &goast.CallExpr{Fun: indexedGoType(binder, typeArguments), Args: append(proofs, receiver)}
	} else {
		object, err := generateExpression(expr.Object)
		if err != nil {
			return nil, err
		}
		if len(proofs) != 0 {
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
