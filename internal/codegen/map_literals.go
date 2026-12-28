package codegen

import (
	goast "go/ast"
	"go/token"
	"strconv"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

const inferredMapStartName = "__kinmokuseiMapStart"

// Infer the map type once, then evaluate and insert each subsequent entry
// before the next key and value are evaluated.
func inferredGoMapLiteral(target ast.MapLiteralType, elements []goast.Expr) goast.Expr {
	first := elements[0].(*goast.KeyValueExpr)
	var entries goast.Expr = &goast.CallExpr{
		Fun: goast.NewIdent(inferredMapStartName),
		Args: []goast.Expr{
			contextualMapOperand(first.Key, target.FirstKeyType),
			contextualMapOperand(first.Value, target.FirstValueType),
			&goast.BasicLit{Kind: token.INT, Value: strconv.Itoa(len(elements))},
		},
	}
	for _, element := range elements[1:] {
		entry := element.(*goast.KeyValueExpr)
		entries = &goast.CallExpr{
			Fun:  &goast.SelectorExpr{X: entries, Sel: goast.NewIdent("put")},
			Args: []goast.Expr{entry.Key, entry.Value},
		}
	}
	return &goast.SelectorExpr{X: entries, Sel: goast.NewIdent("values")}
}

func contextualMapOperand(value goast.Expr, target *ast.TypeRef) goast.Expr {
	if target == nil {
		return value
	}
	return &goast.CallExpr{
		Fun:  &goast.IndexExpr{X: goast.NewIdent(evaluationValueName), Index: goType(*target)},
		Args: []goast.Expr{value},
	}
}

const inferredMapLiteralRuntime = `
type __kinmokuseiMapEntries[K comparable, V any] struct {
	values map[K]V
}

func ` + inferredMapStartName + `[K comparable, V any](key K, value V, size int) __kinmokuseiMapEntries[K, V] {
	values := make(map[K]V, size)
	values[key] = value
	return __kinmokuseiMapEntries[K, V]{values: values}
}

func (entries __kinmokuseiMapEntries[K, V]) put(key K, value V) __kinmokuseiMapEntries[K, V] {
	entries.values[key] = value
	return entries
}
`
