package sema

import (
	"fmt"
	goast "go/ast"
	gotoken "go/token"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// The receiving Go call provides the function type without spelling any
// private types. Check that the supported Go inference rules select the same
// instantiation that source checking selected, even with an explicit prefix.
func (c *Checker) inferPrivateGoFunctionValue(expr *ast.IndexExpr, signature *gotypes.Signature, expected Type, arguments []Type) (Type, bool) {
	destination, ok := goTypeOf(expected)
	if !ok {
		return Type{}, false
	}
	pkg := gotypes.NewPackage("kinmokusei.synthetic/functionvalue", "functionvalue")
	candidate := goast.NewIdent("candidate")
	pkg.Scope().Insert(gotypes.NewFunc(gotoken.NoPos, pkg, candidate.Name, signature))
	parameter := gotypes.NewVar(gotoken.NoPos, pkg, "callback", destination)
	accept := gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(parameter), nil, false)
	pkg.Scope().Insert(gotypes.NewFunc(gotoken.NoPos, pkg, "accept", accept))
	var value goast.Expr = candidate
	if len(expr.TypeArguments) != 0 {
		types := make([]goast.Expr, len(expr.TypeArguments))
		for i := range types {
			storage, ok := goTypeOf(arguments[i])
			if !ok {
				return Type{}, false
			}
			name := fmt.Sprintf("Argument%d", i)
			pkg.Scope().Insert(gotypes.NewTypeName(gotoken.NoPos, pkg, name, storage))
			types[i] = goast.NewIdent(name)
		}
		value = &goast.IndexListExpr{X: candidate, Indices: types}
	}
	pkg.MarkComplete()
	call := &goast.CallExpr{Fun: goast.NewIdent("accept"), Args: []goast.Expr{value}}
	info := &gotypes.Info{Instances: map[*goast.Ident]gotypes.Instance{}}
	if err := gotypes.CheckExpr(gotoken.NewFileSet(), pkg, gotoken.NoPos, call, info); err != nil {
		return Type{}, false
	}
	instance, ok := info.Instances[candidate]
	if !ok || instance.TypeArgs.Len() != len(arguments) {
		return Type{}, false
	}
	for i, argument := range arguments {
		storage, ok := goTypeOf(argument)
		if !ok || !gotypes.Identical(storage, instance.TypeArgs.At(i)) {
			return Type{}, false
		}
	}
	applied, ok := instance.Type.(*gotypes.Signature)
	if !ok {
		return Type{}, false
	}
	actual, err := kinmokuseiFunctionFromGo(applied)
	if err != nil || c.containsVerifiedText(actual, nil) || c.functionValueBoundary(actual, expr.Span) != nil {
		return Type{}, false
	}
	expr.Instantiated = true
	expr.InferGoTypeArguments = true
	expr.FunctionBoundary = nil
	expr.ResolvedType = typeRefFromType(actual, expr.Span)
	return actual, true
}
