package sema

import (
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func inferEmptyGoCollectionArgument(call *ast.CallExpr, signature *gotypes.Signature, index int, expected Type) (Type, bool) {
	target := baseOfNullable(expected)
	if !call.StaticCallee || signature == nil || index >= signature.Params().Len() ||
		signature.Variadic() && index >= signature.Params().Len()-1 {
		return Type{}, false
	}
	member, _ := call.Callee.(*ast.MemberExpr)
	if id, ok := call.Callee.(*ast.IdentifierExpr); ok {
		member = id.GoMember
	}
	if member == nil || !member.Go {
		return Type{}, false
	}
	var mapping bool
	switch literal := call.Arguments[index].(type) {
	case *ast.ArrayLiteralExpr:
		if _, slice := signature.Params().At(index).Type().Underlying().(*gotypes.Slice); !slice || len(literal.Elements) != 0 {
			return Type{}, false
		}
	case *ast.ObjectLiteralExpr:
		if _, isMap := signature.Params().At(index).Type().Underlying().(*gotypes.Map); !isMap || len(literal.Fields) != 0 {
			return Type{}, false
		}
		mapping = true
	default:
		return Type{}, false
	}
	if typeNameableForEmission(target) {
		return Type{}, false
	}
	if call.GoEmptyCollections == nil {
		call.GoEmptyCollections = make(map[int]ast.GoEmptyCollectionArgument)
	}
	call.GoEmptyCollections[index] = ast.GoEmptyCollectionArgument{
		Parameters: signature.Params().Len(),
		Results:    signature.Results().Len(),
		Variadic:   signature.Variadic(),
		Map:        mapping,
	}
	return target, true
}
