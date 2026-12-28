package codegen

import (
	"fmt"
	goast "go/ast"
	"slices"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func emptyGoCollectionArgument(callee goast.Expr, index int, shape ast.GoEmptyCollectionArgument) goast.Expr {
	kind := "Slice"
	if shape.Map {
		kind = "Map"
	}
	name := fmt.Sprintf("__kinmokuseiEmptyGo%s_%d_%d_%d_%t", kind, shape.Parameters, shape.Results, index, shape.Variadic)
	helper := inferredGoFunction(name, func(name string) string {
		types, params, _ := goCallParameters(shape.Parameters, shape.Variadic)
		target := types[index]
		results, resultList := goCallResults(shape.Results)
		types = append(slices.Delete(types, index, index+1), results...)
		types = append(types, "E")
		bound := target + " ~[]E"
		if shape.Map {
			bound = "K comparable, " + target + " ~map[K]E"
		}
		return fmt.Sprintf("func %s[%s any, %s](_ func(%s)%s) %s { return make(%s, 0) }\n",
			name, strings.Join(types, ","), bound, strings.Join(params, ","), resultList, target, target)
	})
	return &goast.CallExpr{Fun: helper, Args: []goast.Expr{callee}}
}
